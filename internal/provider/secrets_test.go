// Copyright (c) HashiCorp, Inc.

package provider

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// secretResource describes a resource with attributes that Casdoor returns
// masked as "***", or empty when they are not set.
type secretResource struct {
	address, kind, id string
	// config returns the configuration with a label to update and the lines of
	// extra attributes.
	config func(label, extra string) string
	// object is the resource as the API creates it, for import.
	object map[string]any
	// secrets maps the attributes to their JSON fields.
	secrets map[string]string
	// required is set if Casdoor does not accept an empty secret.
	required bool
}

func secretResources(config CasdoorTestConfig) map[string]secretResource {
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)

	return map[string]secretResource{
		"organization": {
			address: "casdoor_organization.test", kind: "organization", id: "admin/" + rName,
			config: func(label, extra string) string {
				return fmt.Sprintf(`
resource "casdoor_organization" "test" {
  name          = %q
  display_name  = %q
  password_type = "bcrypt"
  %s
}
`, rName, label, extra)
			},
			object: map[string]any{"owner": "admin", "name": rName, "displayName": "One", "passwordType": "bcrypt"},
			secrets: map[string]string{
				"master_password":          "masterPassword",
				"default_password":         "defaultPassword",
				"master_verification_code": "masterVerificationCode",
			},
		},
		"provider": {
			address: "casdoor_provider.test", kind: "provider", id: "admin/" + rName,
			config: func(label, extra string) string {
				return fmt.Sprintf(`
resource "casdoor_provider" "test" {
  owner        = "admin"
  name         = %q
  display_name = %q
  category     = "OAuth"
  type         = "WeChat"
  %s
}
`, rName, label, extra)
			},
			object:  map[string]any{"owner": "admin", "name": rName, "displayName": "One", "category": "OAuth", "type": "WeChat"},
			secrets: map[string]string{"client_secret": "clientSecret", "client_secret_2": "clientSecret2", "content": "content"},
		},
		"google_chat": {
			address: "casdoor_provider.test", kind: "provider", id: "admin/" + rName,
			config: func(label, extra string) string {
				return fmt.Sprintf(`
resource "casdoor_provider" "test" {
  owner        = "admin"
  name         = %q
  display_name = %q
  category     = "Notification"
  type         = "Google Chat"
  %s
}
`, rName, label, extra)
			},
			object:  map[string]any{"owner": "admin", "name": rName, "displayName": "One", "category": "Notification", "type": "Google Chat"},
			secrets: map[string]string{"metadata": "metadata"},
		},
		"syncer": {
			address: "casdoor_syncer.test", kind: "syncer", id: "admin/" + rName,
			config: func(label, extra string) string {
				return fmt.Sprintf(`
resource "casdoor_syncer" "test" {
  owner        = "admin"
  name         = %q
  organization  = %q
  type          = "Database"
  database_type = "mysql"
  is_enabled    = false
  host          = %q
  %s
}
`, rName, config.OrganizationName, label, extra)
			},
			object:  map[string]any{"owner": "admin", "name": rName, "organization": config.OrganizationName, "type": "Database", "databaseType": "mysql", "host": "One"},
			secrets: map[string]string{"password": "password"},
		},
		"ldap": {
			address: "casdoor_ldap.test", kind: "ldap", id: config.OrganizationName + "/" + rName,
			config: func(label, extra string) string {
				return fmt.Sprintf(`
resource "casdoor_ldap" "test" {
  id          = %q
  owner       = %q
  server_name = %q
  host        = "ldap.example.com"
  port        = 389
  username    = "cn=admin"
  base_dn     = "dc=example,dc=com"
  %s
}
`, rName, config.OrganizationName, label, extra)
			},
			object: map[string]any{
				"id": rName, "owner": config.OrganizationName, "serverName": "One", "host": "ldap.example.com",
				"port": 389, "username": "cn=admin", "baseDn": "dc=example,dc=com",
			},
			secrets:  map[string]string{"password": "password"},
			required: true,
		},
	}
}

// maskedOnly drops the attributes that this Casdoor version returns unmasked.
// Those show in the plan like any other.
func (r secretResource) maskedOnly(t *testing.T, config CasdoorTestConfig) secretResource {
	t.Helper()

	client := testSDKClient(config)
	probe := maps.Clone(r.object)
	for _, field := range r.secrets {
		probe[field] = "probe"
	}
	addCasdoorObject(t, client, r.kind, probe)
	object := getCasdoorObject(t, client, r.kind, r.id)
	data, err := json.Marshal(probe)
	if err != nil {
		t.Fatalf("Failed to encode %s: %v", r.kind, err)
	}
	if _, err := client.DoPost("delete-"+r.kind, nil, data, false, false); err != nil {
		t.Fatalf("Failed to delete %s: %v", r.kind, err)
	}
	// Casdoor 4.39 and later add an application to the probe organization and
	// keep it when the organization is deleted; creating the organization
	// again would refuse while it is left.
	if name, ok := probe["name"].(string); ok && r.kind == "organization" {
		for _, app := range serverCreatedApplications(t, config, name) {
			if err := deleteServerApplication(client, app); err != nil {
				t.Fatalf("Failed to delete the application Casdoor added to the probe organization: %v", err)
			}
		}
	}

	r.secrets = maps.Clone(r.secrets)
	maps.DeleteFunc(r.secrets, func(_, field string) bool { return object[field] != maskedSecret })
	if len(r.secrets) == 0 {
		t.Skipf("This Casdoor version does not mask the secrets of %s", r.address)
	}

	return r
}

// withSecrets returns the configuration with every secret set to value.
func (r secretResource) withSecrets(label, value string) string {
	var extra strings.Builder
	for attribute := range r.secrets {
		fmt.Fprintf(&extra, "%s = %q\n  ", attribute, value)
	}

	return r.config(label, extra.String())
}

// check verifies whether the secrets are set on the server.
func (r secretResource) check(t *testing.T, config CasdoorTestConfig, set bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		object := getCasdoorObject(t, testSDKClient(config), r.kind, r.id)
		for attribute, field := range r.secrets {
			if got := object[field] != ""; got != set {
				return fmt.Errorf("%s is set on the server: %t, want %t", attribute, got, set)
			}
		}

		return nil
	}
}

func (r secretResource) setInConsole(t *testing.T, config CasdoorTestConfig) {
	t.Helper()

	editCasdoorObject(t, testSDKClient(config), r.kind, r.id, func(object map[string]any) {
		for _, field := range r.secrets {
			object[field] = "console-secret"
		}
	})
}

// TestAccSecrets_setOutsideTerraform checks that an update keeps the secrets
// that only the server knows, and that the configuration can still clear them.
func TestAccSecrets_setOutsideTerraform(t *testing.T) {
	for _, name := range []string{"organization", "provider", "google_chat", "syncer"} {
		t.Run(name, func(t *testing.T) {
			config := setupTestConfig(t)
			r := secretResources(config)[name].maskedOnly(t, config)
			plain := func(label string) string { return testAccProviderConfig(config) + r.config(label, "") }
			secret := func(value string) string { return testAccProviderConfig(config) + r.withSecrets("Two", value) }
			updates := resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(r.address, plancheck.ResourceActionUpdate)},
			}

			resource.Test(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
				Steps: []resource.TestStep{
					{Config: plain("One")},
					{
						PreConfig: func() { r.setInConsole(t, config) },
						Config:    plain("One"),
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
						},
					},
					{Config: plain("Two"), Check: r.check(t, config, true)},
					// An explicit empty value clears it, and the plan says so.
					{Config: secret(""), ConfigPlanChecks: updates, Check: r.check(t, config, false)},
					// Setting it again does not plan to clear it once more.
					{
						PreConfig: func() { r.setInConsole(t, config) },
						Config:    secret(""),
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
						},
						Check: r.check(t, config, true),
					},
					{Config: secret("configured"), ConfigPlanChecks: updates, Check: r.check(t, config, true)},
					// Removing a configured secret clears it, as in v0.1.0.
					{Config: plain("Two"), ConfigPlanChecks: updates, Check: r.check(t, config, false)},
				},
			})
		})
	}
}

// TestAccSecrets_import checks that updating an imported object keeps the
// secrets that its configuration leaves out.
func TestAccSecrets_import(t *testing.T) {
	for _, name := range []string{"organization", "provider", "google_chat", "syncer", "ldap"} {
		t.Run(name, func(t *testing.T) {
			config := setupTestConfig(t)
			r := secretResources(config)[name].maskedOnly(t, config)
			for _, field := range r.secrets {
				r.object[field] = "console-secret"
			}
			addCasdoorObject(t, testSDKClient(config), r.kind, r.object)

			imported := testAccProviderConfig(config) + r.config("One", "")
			resource.Test(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
				Steps: []resource.TestStep{
					{
						Config:             imported,
						ResourceName:       r.address,
						ImportState:        true,
						ImportStateId:      r.id,
						ImportStatePersist: true,
					},
					{Config: testAccProviderConfig(config) + r.config("Two", ""), Check: r.check(t, config, true)},
				},
			})
		})
	}
}

// TestAccSecrets_importEmpty checks that importing an object whose configuration
// sets its secrets to "" clears them. TestSecretDefault covers the warning.
func TestAccSecrets_importEmpty(t *testing.T) {
	for _, name := range []string{"organization", "provider", "google_chat", "syncer"} {
		t.Run(name, func(t *testing.T) {
			config := setupTestConfig(t)
			r := secretResources(config)[name].maskedOnly(t, config)
			for _, field := range r.secrets {
				r.object[field] = "console-secret"
			}
			addCasdoorObject(t, testSDKClient(config), r.kind, r.object)
			empty := testAccProviderConfig(config) + r.withSecrets("One", "")

			resource.Test(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
				Steps: []resource.TestStep{
					{
						Config: empty, ResourceName: r.address,
						ImportState: true, ImportStateId: r.id, ImportStatePersist: true,
					},
					{Config: empty, Check: r.check(t, config, false)},
				},
			})
		})
	}
}

// TestAccIdpResource_maskedFields checks that values Casdoor 4.x masks in its
// answers, although the schema does not call them secrets, do not show as
// changed on every plan. Every step plans again after its apply.
func TestAccIdpResource_maskedFields(t *testing.T) {
	config := setupTestConfig(t)
	r := secretResources(config)["provider"]
	extra := `
  content      = "wechat-token"
  http_headers = { Authorization = "Bearer one", Empty = "" }
`
	client := testSDKClient(config)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{Config: testAccProviderConfig(config) + r.config("One", extra)},
			{
				Config: testAccProviderConfig(config) + r.config("Two", strings.ReplaceAll(extra, "one", "two")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(r.address, "http_headers.Authorization", "Bearer two"),
					resource.TestCheckResourceAttr(r.address, "content", "wechat-token"),
				),
			},
			// A header added outside Terraform still shows, and is removed.
			{
				PreConfig: func() {
					editCasdoorObject(t, client, r.kind, r.id, func(object map[string]any) {
						object["httpHeaders"] = map[string]string{"Authorization": "Bearer two", "Empty": "", "Console": "x"}
					})
				},
				Config: testAccProviderConfig(config) + r.config("Two", strings.ReplaceAll(extra, "one", "two")),
				Check: func(*terraform.State) error {
					headers, _ := getCasdoorObject(t, client, r.kind, r.id)["httpHeaders"].(map[string]any)
					if len(headers) != 2 {
						return fmt.Errorf("headers are %v, want the header set outside Terraform removed", headers)
					}
					return nil
				},
			},
		},
	})
}

// TestAccUpgrade_emptySecrets checks that the upgrade never clears a secret by
// itself: one that the configuration sets to "", while its value was set in the
// Casdoor console, is kept until the configuration changes.
func TestAccUpgrade_emptySecrets(t *testing.T) {
	config := setupUpgradeTest(t)

	for _, name := range []string{"organization", "provider", "google_chat", "syncer", "ldap"} {
		t.Run(name, func(t *testing.T) {
			r := secretResources(config)[name].maskedOnly(t, config)
			secrets := func(label, value string) string {
				return upgradeProviderConfig(config) + r.withSecrets(label, value)
			}
			published := map[string]resource.ExternalProvider{
				"casdoor": {Source: upgradeRegistry + "/prochac/casdoor", VersionConstraint: upgradeFromVersion},
			}
			current := testAccProtoV6ProviderFactories(config)
			emptyPlan := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}
			updates := resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(r.address, plancheck.ResourceActionUpdate)},
			}

			first := resource.TestStep{ExternalProviders: published, Config: secrets("One", "")}
			if r.kind == "organization" && serverAddsApplication(t, config) {
				// v0.1.0 does not settle on default_application, which Casdoor
				// 4.39 and later set on create. The current build has to, in
				// the next step.
				first.ExpectNonEmptyPlan = true
			}
			if r.required {
				// Casdoor does not create it without a secret, but v0.1.0 writes
				// an empty one to the state of an imported object. It can import
				// LDAP servers only from Casdoor 3.x, which ignores the owner.
				for _, field := range r.secrets {
					r.object[field] = "console-secret"
				}
				addCasdoorObject(t, testSDKClient(config), r.kind, r.object)
				id := fmt.Sprint(r.object["id"])
				if ldap, err := testSDKClient(config).GetLdap("/" + id); err != nil || ldap == nil {
					t.Skipf("v0.1.0 cannot import from this Casdoor version: %v", err)
				}
				first.ResourceName, first.ImportStateId = r.address, id
				first.ImportState, first.ImportStatePersist = true, true
			}
			steps := []resource.TestStep{
				first,
				{
					PreConfig:                func() { r.setInConsole(t, config) },
					ProtoV6ProviderFactories: current,
					Config:                   secrets("One", ""),
					ConfigPlanChecks:         emptyPlan,
					Check:                    r.check(t, config, true),
				},
				{ProtoV6ProviderFactories: current, Config: secrets("Two", ""), ConfigPlanChecks: updates, Check: r.check(t, config, true)},
				{ProtoV6ProviderFactories: current, Config: secrets("Two", "configured"), ConfigPlanChecks: updates, Check: r.check(t, config, true)},
			}
			if !r.required {
				steps = append(steps, resource.TestStep{
					ProtoV6ProviderFactories: current, Config: secrets("Two", ""), ConfigPlanChecks: updates, Check: r.check(t, config, false),
				})
			}
			resource.Test(t, resource.TestCase{Steps: steps})
		})
	}
}

// TestAccUpgrade_emptyManagedAccountPassword checks the same for the passwords
// of managed accounts, which Casdoor masks since 4.27.
func TestAccUpgrade_emptyManagedAccountPassword(t *testing.T) {
	config := setupUpgradeTest(t)
	enableBuiltInUserCreation(t, config)
	client := testSDKClient(config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	id := config.OrganizationName + "/" + rName
	userConfig := func(label, password string) string {
		return upgradeProviderConfig(config) + fmt.Sprintf(`
resource "casdoor_user" "test" {
  owner            = %q
  name             = %q
  display_name     = %q
  managed_accounts = [{ application = "crm", username = "ann", password = %q, signin_url = "" }]
}
`, config.OrganizationName, rName, label, password)
	}
	password := func() any {
		accounts, _ := getCasdoorObject(t, client, "user", id)["managedAccounts"].([]any)
		if len(accounts) != 1 {
			t.Fatalf("The user has managed accounts %v, want one", accounts)
		}
		account, _ := accounts[0].(map[string]any)

		return account["password"]
	}
	check := func(want any) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if got := password(); got != want {
				return fmt.Errorf("the password is %q, want %q", got, want)
			}
			return nil
		}
	}
	current := testAccProtoV6ProviderFactories(config)

	resource.Test(t, resource.TestCase{Steps: []resource.TestStep{
		{
			ExternalProviders: map[string]resource.ExternalProvider{
				"casdoor": {Source: upgradeRegistry + "/prochac/casdoor", VersionConstraint: upgradeFromVersion},
			},
			Config: userConfig("One", ""),
		},
		{
			PreConfig: func() {
				editCasdoorObject(t, client, "user", id, func(user map[string]any) {
					user["managedAccounts"] = []map[string]string{{"application": "crm", "username": "ann", "password": "console-secret"}}
				})
				if password() != maskedSecret {
					t.Skip("This Casdoor version does not mask the passwords of managed accounts")
				}
			},
			ProtoV6ProviderFactories: current,
			Config:                   userConfig("One", ""),
			ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		},
		{ProtoV6ProviderFactories: current, Config: userConfig("Two", ""), Check: check(maskedSecret)},
		{ProtoV6ProviderFactories: current, Config: userConfig("Two", "configured"), Check: check(maskedSecret)},
		{ProtoV6ProviderFactories: current, Config: userConfig("Two", ""), Check: check("")},
	}})
}

// TestAccIdpResource_typeChange checks that a masked value is not stored as
// "***" when the new type of the provider has no such secret.
func TestAccIdpResource_typeChange(t *testing.T) {
	types := map[string][2]string{"provider": {"WeChat", "QQ"}, "google_chat": {"Google Chat", "Slack"}}
	for name, names := range types {
		t.Run(name, func(t *testing.T) {
			config := setupTestConfig(t)
			r := secretResources(config)[name].maskedOnly(t, config)
			attribute := "content"
			if name == "google_chat" {
				attribute = "metadata"
			}
			if r.secrets[attribute] == "" {
				t.Skipf("This Casdoor version does not mask %s", attribute)
			}
			changed := testAccProviderConfig(config) + strings.ReplaceAll(r.config("One", ""), names[0], names[1])

			resource.Test(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
				Steps: []resource.TestStep{
					{Config: testAccProviderConfig(config) + r.config("One", "")},
					{PreConfig: func() { r.setInConsole(t, config) }, RefreshState: true},
					{
						Config: changed,
						ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
							plancheck.ExpectKnownValue(r.address, tfjsonpath.New(attribute), knownvalue.StringExact("")),
						}},
						Check: func(*terraform.State) error {
							if got := getCasdoorObject(t, testSDKClient(config), r.kind, r.id)[attribute]; got != "" {
								return fmt.Errorf("%s is %q, want it empty", attribute, got)
							}
							return nil
						},
					},
				},
			})
		})
	}
}

func addCasdoorObject(t *testing.T, client *casdoorsdk.Client, kind string, object map[string]any) {
	t.Helper()

	data, err := json.Marshal(object)
	if err != nil {
		t.Fatalf("Failed to encode %s: %v", kind, err)
	}
	if _, err := client.DoPost("add-"+kind, nil, data, false, false); err != nil {
		t.Fatalf("Failed to add %s: %v", kind, err)
	}
}
