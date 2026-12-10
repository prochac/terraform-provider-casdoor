// Copyright (c) HashiCorp, Inc.

package provider

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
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
			secrets: map[string]string{"client_secret": "clientSecret", "client_secret_2": "clientSecret2"},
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
	for _, name := range []string{"organization", "provider", "syncer"} {
		t.Run(name, func(t *testing.T) {
			config := setupTestConfig(t)
			r := secretResources(config)[name]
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
	for _, name := range []string{"organization", "provider", "syncer", "ldap"} {
		t.Run(name, func(t *testing.T) {
			config := setupTestConfig(t)
			r := secretResources(config)[name]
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
