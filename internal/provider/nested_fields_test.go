// Copyright (c) HashiCorp, Inc.

package provider

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// editItem changes the fields of the named entry of a nested list that the
// server has, so that older versions skip those they lack.
func editItem(object map[string]any, list, name string, fields map[string]any) {
	items, _ := object[list].([]any)
	for _, item := range items {
		if item, ok := item.(map[string]any); ok && item["name"] == name {
			for field, value := range fields {
				item[field] = value
			}
		}
	}
}

// itemFields returns "name=value" for every entry of a nested list.
func itemFields(object map[string]any, list, field string) []string {
	var values []string
	items, _ := object[list].([]any)
	for _, item := range items {
		if item, ok := item.(map[string]any); ok {
			values = append(values, fmt.Sprintf("%v=%#v", item["name"], item[field]))
		}
	}

	return values
}

// TestAccApplicationResource_keepsNestedFields checks that an update keeps what
// the server has in the entries of nested lists beyond the attributes: losing a
// provider's empty bindingRule links accounts by email and phone again.
func TestAccApplicationResource_keepsNestedFields(t *testing.T) {
	config := setupTestConfig(t)
	client := testSDKClient(config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	id := "admin/" + rName

	for _, name := range []string{"a", "b"} {
		addCasdoorObject(t, client, "provider", map[string]any{
			"owner": "admin", "name": rName + "-" + name, "displayName": name, "category": "OAuth", "type": "GitHub",
		})
	}
	provider := func(name, rule string) string {
		return fmt.Sprintf(`{
      owner = "admin", name = "%s-%s", can_sign_up = true, can_sign_in = true, can_unlink = true
      prompted = false, rule = %q, signup_group = ""
    },`, rName, name, rule)
	}
	appConfig := func(label, lists string) string {
		return testAccProviderConfig(config) + fmt.Sprintf(`
resource "casdoor_application" "test" {
  name         = %q
  display_name = %q
  organization = %q
  %s
}
`, rName, label, config.OrganizationName, lists)
	}
	lists := func(providers ...string) string {
		return `
  providers = [` + strings.Join(providers, "\n") + `]
  token_attributes = [
    { name = "x", value = "$user.tag", type = "String" },
    { name = "y", value = "$user.name", type = "String" },
  ]
  signin_methods = [{ name = "Password", display_name = "Password", rule = "All" }]
`
	}
	// wantProviders are the bindingRule values by provider.
	check := func(wantProviders ...string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			app := getCasdoorObject(t, client, "application", id)
			for i, want := range wantProviders {
				wantProviders[i] = strings.TrimPrefix(want, rName+"-")
			}
			got := itemFields(app, "providers", "bindingRule")
			for i := range got {
				got[i] = strings.TrimPrefix(got[i], rName+"-")
			}
			if !reflect.DeepEqual(got, wantProviders) {
				return fmt.Errorf("bindingRule: %q, want %q", got, wantProviders)
			}
			// skipMfa is unknown to the SDK as of v1.63.0 and to Casdoor 3.x.
			for _, list := range []string{"providers", "signinMethods"} {
				for _, value := range itemFields(app, list, "skipMfa") {
					if strings.HasSuffix(value, "=false") && !strings.Contains(value, "-b=") {
						return fmt.Errorf("skipMfa of %s: %s", list, value)
					}
				}
			}
			want := []string{`x="Existing Field"`, `y="Static Value"`}
			if got := itemFields(app, "tokenAttributes", "category"); !reflect.DeepEqual(got, want) {
				return fmt.Errorf("token attribute category: %q, want %q", got, want)
			}

			return nil
		}
	}
	const never, byDefault = "[]interface {}{}", "<nil>"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{Config: appConfig("One", lists(provider("a", "")))},
			{
				PreConfig: func() {
					editCasdoorObject(t, client, "application", id, func(app map[string]any) {
						editItem(app, "providers", rName+"-a", map[string]any{"bindingRule": []string{}, "skipMfa": true})
						editItem(app, "signinMethods", "Password", map[string]any{"skipMfa": true})
						editItem(app, "tokenAttributes", "x", map[string]any{"category": "Existing Field"})
						editItem(app, "tokenAttributes", "y", map[string]any{"category": "Static Value"})
					})
				},
				Config: appConfig("One", lists(provider("a", ""))),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{Config: appConfig("Lists configured", lists(provider("a", ""))), Check: check("a=" + never)},
			{Config: appConfig("Lists omitted", ""), Check: check("a=" + never)},
			{Config: appConfig("Entry changed", lists(provider("a", "x"))), Check: check("a=" + never)},
			{Config: appConfig("Added in front", lists(provider("b", ""), provider("a", ""))), Check: check("b="+byDefault, "a="+never)},
			{Config: appConfig("Reordered", lists(provider("a", ""), provider("b", ""))), Check: check("a="+never, "b="+byDefault)},
			{Config: appConfig("Removed", lists(provider("b", ""))), Check: check("b=" + byDefault)},
		},
	})
}

// TestAccApplicationResource_duplicateNames checks that fields without an
// attribute never move to another entry with the same name. Casdoor has a use
// for such entries: it picks a provider by rule and country code.
func TestAccApplicationResource_duplicateNames(t *testing.T) {
	config := setupTestConfig(t)
	client := testSDKClient(config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	id := "admin/" + rName
	addCasdoorObject(t, client, "provider", map[string]any{
		"owner": "admin", "name": rName, "displayName": "Mail", "category": "Email", "type": "Default",
	})
	appConfig := func(label string, rules, values []string) string {
		var providers, attributes strings.Builder
		for _, rule := range rules {
			fmt.Fprintf(&providers, `{
      owner = "admin", name = %q, can_sign_up = true, can_sign_in = true, can_unlink = true
      prompted = false, rule = %q, signup_group = ""
    },
`, rName, rule)
		}
		for _, value := range values {
			fmt.Fprintf(&attributes, "{ name = \"x\", value = %q, type = \"String\" },\n", value)
		}
		return testAccProviderConfig(config) + fmt.Sprintf(`
resource "casdoor_application" "test" {
  name             = %q
  display_name     = %q
  organization     = %q
  providers        = [%s]
  token_attributes = [%s]
}
`, rName, label, config.OrganizationName, providers.String(), attributes.String())
	}
	check := func(bindingRules, categories []string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			app := getCasdoorObject(t, client, "application", id)
			for field, want := range map[string][]string{"bindingRule": bindingRules, "category": categories} {
				list := map[string]string{"bindingRule": "providers", "category": "tokenAttributes"}[field]
				var got []string
				for _, value := range itemFields(app, list, field) {
					_, value, _ = strings.Cut(value, "=")
					got = append(got, value)
				}
				if !reflect.DeepEqual(got, want) {
					return fmt.Errorf("%s: %q, want %q", field, got, want)
				}
			}
			return nil
		}
	}
	const never, field, none = "[]interface {}{}", `"Existing Field"`, `""`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{Config: appConfig("One", []string{"signup"}, []string{"Email"})},
			{
				PreConfig: func() {
					editCasdoorObject(t, client, "application", id, func(app map[string]any) {
						editItem(app, "providers", rName, map[string]any{"bindingRule": []string{}})
						editItem(app, "tokenAttributes", "x", map[string]any{"category": "Existing Field"})
					})
				},
				Config: appConfig("Two", []string{"signup"}, []string{"Email"}),
				Check:  check([]string{never}, []string{field}),
			},
			// Inserted in front. The binding rule is about the provider, so
			// both entries get it.
			{
				Config: appConfig("Two", []string{"reset", "signup"}, []string{"static", "Email"}),
				Check:  check([]string{never, never}, []string{none, none}),
			},
			{
				Config: appConfig("Three", []string{"signup", "reset"}, []string{"static", "Email"}),
				Check:  check([]string{never, never}, []string{none, none}),
			},
		},
	})
}

// TestAccApplicationResource_emptyLists checks that empty lists can be applied.
// grant_types, signin_methods, signin_items and signup_items are missing,
// because Casdoor fills in defaults.
func TestAccApplicationResource_emptyLists(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	lists := `
  providers        = []
  saml_attributes  = []
  token_attributes = []
  scopes           = []
  redirect_uris    = []
  token_fields     = []
  tags             = []
  other_domains    = []
`
	appConfig := func(label, lists string) string {
		return testAccProviderConfig(config) + fmt.Sprintf(`
resource "casdoor_application" "test" {
  name         = %q
  display_name = %q
  organization = %q
  %s
}
resource "casdoor_user" "test" {
  owner            = %q
  name             = %q
  display_name     = %q
  groups           = []
  managed_accounts = []
}
resource "casdoor_role" "test" {
  owner        = %q
  name         = %q
  display_name = %q
  users        = []
  groups       = []
  roles        = []
  domains      = []
}
`, rName, label, config.OrganizationName, lists, config.OrganizationName, rName, label, config.OrganizationName, rName, label)
	}
	enableBuiltInUserCreation(t, config)

	// Every step plans again after its apply and expects no changes.
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{Config: appConfig("One", lists)},
			{Config: appConfig("Two", lists)},
			{Config: appConfig("Three", "")},
		},
	})
}

// TestAccOrganizationResource_keepsNestedFields checks the same for the tab of
// account items.
func TestAccOrganizationResource_keepsNestedFields(t *testing.T) {
	config := setupTestConfig(t)
	client := testSDKClient(config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	id := "admin/" + rName
	orgConfig := func(label, extra string) string {
		return testAccProviderConfig(config) + fmt.Sprintf(`
resource "casdoor_organization" "test" {
  name         = %q
  display_name = %q
  %s
}
`, rName, label, extra)
	}
	item := func(name string) string {
		return fmt.Sprintf(`{ name = %q, visible = true, view_rule = "Public", modify_rule = "Self", regex = "" },`, name)
	}
	checkTab := func(want ...string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			got := itemFields(getCasdoorObject(t, client, "organization", id), "accountItems", "tab")
			if !reflect.DeepEqual(got, want) {
				return fmt.Errorf("account item tabs are %q, want %q", got, want)
			}

			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{Config: orgConfig("One", "account_items = ["+item("Display name")+"]")},
			{
				PreConfig: func() {
					editCasdoorObject(t, client, "organization", id, func(org map[string]any) {
						editItem(org, "accountItems", "Display name", map[string]any{"tab": "Profile"})
					})
				},
				Config: orgConfig("Items configured", "account_items = ["+item("ID")+item("Display name")+"]"),
				Check:  checkTab(`ID=""`, `Display name="Profile"`),
			},
			{Config: orgConfig("Items omitted", ""), Check: checkTab(`ID=""`, `Display name="Profile"`)},
		},
	})
}
