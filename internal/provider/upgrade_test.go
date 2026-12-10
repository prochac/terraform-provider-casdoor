// Copyright (c) HashiCorp, Inc.

package provider

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// upgradeFromVersion is the published release whose state the upgrade test
// starts from. Move it to the latest release after publishing one.
const upgradeFromVersion = "0.1.0"

//go:embed testdata/upgrade/main.tf
var upgradeConfig string

// upgradeRegistry serves the same signed release as registry.terraform.io.
const upgradeRegistry = "registry.opentofu.org"

// upgradeObject is a Casdoor object the upgrade test manages with Terraform
// and also edits behind its back.
type upgradeObject struct {
	address string
	// kind and id address the object in the Casdoor API: get-<kind>?id=<id>.
	kind, id string
	// changed lists the JSON fields the second configuration changes.
	changed []string
	// console holds values set outside Terraform before the upgrade, in fields
	// v0.1.0 has no attribute for. Servers without a field drop it.
	console map[string]any
	// nested makes the same kind of changes in the entries of nested lists.
	nested func(object map[string]any)
}

func upgradeObjects() []upgradeObject {
	const org = "up-org-full/"
	name := []string{"displayName"}

	organization := map[string]any{
		"defaultTokenFields": []string{"Email"}, "disableConsole": true,
		"maxSessions": 3, "passwordHistoryCount": 4, "tokenRetentionDays": 5, "usePermanentAvatar": true,
		// Unknown to the SDK as of v1.63.0.
		"disableRadiusMfa": true, "useOrganizationIssuer": true,
		// Secrets, returned masked.
		"masterPassword": "console-secret", "masterVerificationCode": "console-secret", "kerberosKeytab": "console-secret",
	}
	accountItems := func(org map[string]any) {
		editItem(org, "accountItems", "Display name", map[string]any{"tab": "Profile"})
	}
	application := map[string]any{
		"logoDark": "https://example.com/dark.png", "maxSessions": 3, "tokenGroupFormat": "Name",
		"samlSingleLogoutUrl": "https://example.com/slo", "enableGuestSignin": true,
		// Unknown to the SDK as of v1.63.0.
		"disableSelfSignup": true, "disableRefreshRotation": true, "tokenEndpointAuthMethod": "client_secret_basic",
	}
	applicationItems := func(app map[string]any) {
		// An empty bindingRule never links accounts, none links by email.
		editItem(app, "providers", "up-provider-min", map[string]any{"bindingRule": []string{}, "skipMfa": true})
		editItem(app, "tokenAttributes", "dept", map[string]any{"category": "Static Value"})
		editItem(app, "signinMethods", "Password", map[string]any{"skipMfa": true})
	}
	provider := map[string]any{"requireMessageAuthenticator": true, "bodyTemplate": "{}"}
	providerWithSecret := maps.Clone(provider)
	providerWithSecret["clientSecret"] = "console-secret"
	providerWithSecret["clientSecret2"] = "console-secret"
	user := map[string]any{"uidNumber": 1001, "oidc": "oidc-subject", "telegram": "tg-id"}
	pricing := map[string]any{"isInviteOnly": true, "users": []string{"up-user-full"}}

	return []upgradeObject{
		{"casdoor_organization.min", "organization", "admin/up-org-min", name, organization, accountItems},
		{"casdoor_organization.full", "organization", "admin/up-org-full", name, organization, accountItems},
		{"casdoor_cert.min", "cert", "admin/up-cert-min", name, map[string]any{"account": "acme"}, nil},
		{"casdoor_application.min", "application", "admin/up-app-min", name, application, nil},
		{"casdoor_application.full", "application", "admin/up-app-full", name, application, applicationItems},
		{"casdoor_provider.min", "provider", "admin/up-provider-min", name, providerWithSecret, nil},
		{"casdoor_provider.full", "provider", "admin/up-provider-full", name, provider, nil},
		{"casdoor_user.min", "user", "up-org-min/up-user-min", name, user, nil},
		{"casdoor_user.full", "user", org + "up-user-full", name, user, nil},
		{"casdoor_user.password", "user", org + "up-user-password", name, user, nil},
		{"casdoor_user.plain", "user", org + "up-user-plain", name, user, nil},
		{"casdoor_group.min", "group", org + "up-group-min", name, map[string]any{"gidNumber": 2001}, nil},
		{"casdoor_role.min", "role", org + "up-role-min", name, nil, nil},
		{"casdoor_role.full", "role", org + "up-role-full", name, nil, nil},
		{"casdoor_model.min", "model", org + "up-model-min", name, nil, nil},
		{"casdoor_adapter.min", "adapter", org + "up-adapter-min", []string{"table"}, nil, nil},
		{"casdoor_enforcer.min", "enforcer", org + "up-enforcer-min", name, nil, nil},
		{"casdoor_permission.min", "permission", org + "up-permission-min", name, map[string]any{"expireTime": "2099-01-01T00:00:00Z"}, nil},
		{"casdoor_permission.full", "permission", org + "up-permission-full", name, nil, nil},
		{"casdoor_plan.min", "plan", org + "up-plan-min", name, map[string]any{"isExclusive": true, "autoRenew": true}, nil},
		{"casdoor_pricing.min", "pricing", org + "up-pricing-min", name, pricing, nil},
		{"casdoor_pricing.full", "pricing", org + "up-pricing-full", name, pricing, nil},
		{"casdoor_product.min", "product", org + "up-product-min", name, map[string]any{"properties": map[string]string{"k": "v"}}, nil},
		{"casdoor_ldap.min", "ldap", org + "up-ldap-min", []string{"serverName"}, map[string]any{"enablePasswordReset": true}, nil},
		{"casdoor_syncer.min", "syncer", "admin/up-syncer-min", []string{"host"}, map[string]any{"sshHostKey": "host-key"}, nil},
		{"casdoor_token.min", "token", "admin/up-token-min", []string{"scope"}, map[string]any{
			"idToken": "id-token", "sessionId": "session-id", "grantType": "client_credentials",
		}, nil},
		{"casdoor_webhook.min", "webhook", org + "up-webhook-min", []string{"url"}, map[string]any{
			"maxRetries": 7, "title": "Hook", "receivers": []string{"ops@example.com"},
		}, nil},
	}
}

// TestAccUpgrade guards existing users: state written by the last published
// provider must plan without changes, and the first update after the upgrade
// must leave every field the configuration does not mention as it was.
func TestAccUpgrade(t *testing.T) {
	config := setupUpgradeTest(t)
	ensureStorageProvider(t, config)
	client := testSDKClient(config)

	objects := upgradeObjects()
	before := make(map[string]map[string]any, len(objects))

	v1 := upgradeTestConfig(config, "One", "up_table_one", "one.example.com")
	v2 := upgradeTestConfig(config, "Two", "up_table_two", "two.example.com")

	updates := []plancheck.PlanCheck{
		// Files are immutable, so the second configuration leaves this one.
		plancheck.ExpectResourceAction("casdoor_resource.min", plancheck.ResourceActionNoop),
	}
	for _, o := range objects {
		updates = append(updates, plancheck.ExpectResourceAction(o.address, plancheck.ResourceActionUpdate))
	}

	resource.Test(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"casdoor": {Source: upgradeRegistry + "/prochac/casdoor", VersionConstraint: upgradeFromVersion},
				},
				Config: v1,
				// v0.1.0 does not settle on casdoor_user.password. The current
				// build has to, in the next step.
				ExpectNonEmptyPlan: true,
			},
			{
				PreConfig: func() {
					for _, o := range objects {
						editCasdoorObject(t, client, o.kind, o.id, func(object map[string]any) {
							for field, value := range o.console {
								// Set only what this server version has.
								if _, ok := object[field]; ok {
									object[field] = value
								}
							}
							if o.nested != nil {
								o.nested(object)
							}
						})
						before[o.address] = getCasdoorObject(t, client, o.kind, o.id)
					}
				},
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
				Config:                   v1,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
				Config:                   v2,
				ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: updates},
				Check: func(*terraform.State) error {
					var changes []string
					for _, o := range objects {
						changes = append(changes, diffUpgradeObject(o, before[o.address], getCasdoorObject(t, client, o.kind, o.id))...)
					}
					if len(changes) > 0 {
						return fmt.Errorf("the update changed fields the configuration does not:\n%s", strings.Join(changes, "\n"))
					}
					return nil
				},
			},
		},
	})
}

// setupUpgradeTest starts Casdoor for a test that upgrades from the published
// provider.
func setupUpgradeTest(t *testing.T) CasdoorTestConfig {
	t.Helper()

	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skipf("Acceptance tests skipped unless env '%s' set", resource.EnvTfAcc)
	}

	// Makes the test build serve upgradeRegistry/prochac/casdoor, the address in the state of
	// the published provider. Setenv rules out t.Parallel, so this test does
	// not use setupTestConfig.
	t.Setenv(resource.EnvTfAccProviderHost, upgradeRegistry)
	t.Setenv(resource.EnvTfAccProviderNamespace, "prochac")

	ctx := context.Background()
	env := setupTestEnv(ctx, t)
	t.Cleanup(func() { cleanupTestEnv(ctx, t, env) })

	return env.Config
}

// upgradeProviderConfig is testAccProviderConfig with the address of the
// published provider.
func upgradeProviderConfig(config CasdoorTestConfig) string {
	return `
terraform {
  required_providers {
    casdoor = {
      source = "` + upgradeRegistry + `/prochac/casdoor"
    }
  }
}
` + testAccProviderConfig(config)
}

func upgradeTestConfig(config CasdoorTestConfig, label, table, host string) string {
	return upgradeProviderConfig(config) +
		strings.NewReplacer(
			"%LABEL%", label, "%TABLE%", table, "%HOST%", host,
			"%CERTIFICATE%", testCertPEM, "%PRIVATE_KEY%", testPrivateKeyPEM,
		).Replace(upgradeConfig)
}

// getCasdoorObject returns the object as the server sends it, so that fields
// the SDK does not know are compared too.
func getCasdoorObject(t *testing.T, client *casdoorsdk.Client, kind, id string) map[string]any {
	t.Helper()

	data, err := client.DoGetBytes(client.GetUrl("get-"+kind, map[string]string{"id": id}))
	if err != nil {
		t.Fatalf("Failed to get %s %s: %v", kind, id, err)
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil || object == nil {
		t.Fatalf("Failed to decode %s %s: %v: %s", kind, id, err, data)
	}

	return object
}

// editCasdoorObject changes an object behind the provider's back.
func editCasdoorObject(t *testing.T, client *casdoorsdk.Client, kind, id string, edit func(object map[string]any)) {
	t.Helper()

	object := getCasdoorObject(t, client, kind, id)
	edit(object)
	data, err := json.Marshal(object)
	if err != nil {
		t.Fatalf("Failed to encode %s %s: %v", kind, id, err)
	}
	if _, err := client.DoPost("update-"+kind, map[string]string{"id": id}, data, false, false); err != nil {
		t.Fatalf("Failed to edit %s %s: %v", kind, id, err)
	}
}

func diffUpgradeObject(o upgradeObject, before, after map[string]any) []string {
	// organizationObj and providerObjs are other objects, which this test
	// updates as well, and so are the roles and permissions of a user and the
	// provider in an application's list of providers.
	ignored := append([]string{"updatedTime", "organizationObj", "providerObjs"}, o.changed...)
	if o.kind == "user" {
		ignored = append(ignored, "roles", "permissions")
	}

	for _, object := range []map[string]any{before, after} {
		providers, _ := object["providers"].([]any)
		for _, item := range providers {
			if item, ok := item.(map[string]any); ok {
				delete(item, "provider")
			}
		}
	}

	var changes []string
	for _, field := range slices.Sorted(maps.Keys(before)) {
		if !slices.Contains(ignored, field) && !isEmptyJSON(before[field], after[field]) && !reflect.DeepEqual(before[field], after[field]) {
			changes = append(changes, fmt.Sprintf("%s: %s: %v -> %v", o.address, field, before[field], after[field]))
		}
	}

	return changes
}

// isEmptyJSON reports whether both values are null or an empty array, which
// Casdoor does not tell apart.
func isEmptyJSON(values ...any) bool {
	for _, value := range values {
		if array, ok := value.([]any); value != nil && (!ok || len(array) > 0) {
			return false
		}
	}

	return true
}
