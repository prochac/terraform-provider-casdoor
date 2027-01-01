// Copyright (c) HashiCorp, Inc.

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestCasdoorSDKClient tests the Casdoor SDK client directly to verify connectivity.
func TestCasdoorSDKClient(t *testing.T) {
	config := setupTestConfig(t)

	client := casdoorsdk.NewClient(
		config.Endpoint,
		config.ClientID,
		config.ClientSecret,
		config.Certificate,
		config.OrganizationName,
		config.ApplicationName,
	)

	// Test getting existing organizations
	orgs, err := client.GetOrganizations()
	if err != nil {
		t.Fatalf("Failed to get organizations: %v", err)
	}

	t.Logf("Found %d organizations", len(orgs))
	for _, org := range orgs {
		t.Logf("  - %s/%s (%s)", org.Owner, org.Name, org.DisplayName)
	}

	// Test CRUD operations with a test organization
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)

	// Create
	newOrg := &casdoorsdk.Organization{
		Owner:        "admin",
		Name:         rName,
		DisplayName:  "Test Organization",
		PasswordType: "bcrypt",
	}

	success, err := client.AddOrganization(newOrg)
	if err != nil {
		t.Fatalf("Failed to create organization: %v", err)
	}
	if !success {
		t.Fatal("AddOrganization returned false")
	}
	t.Logf("Created organization: %s", rName)

	// Read
	org, err := client.GetOrganization(rName)
	if err != nil {
		t.Fatalf("Failed to get organization: %v", err)
	}
	if org == nil {
		t.Fatal("GetOrganization returned nil")
	}
	t.Logf("Read organization: %s/%s", org.Owner, org.Name)

	// Update
	org.DisplayName = "Updated Test Organization"
	success, err = client.UpdateOrganization(org)
	if err != nil {
		t.Fatalf("Failed to update organization: %v", err)
	}
	if !success {
		t.Fatal("UpdateOrganization returned false")
	}
	t.Logf("Updated organization: %s", rName)

	// Verify update
	org, err = client.GetOrganization(rName)
	if err != nil {
		t.Fatalf("Failed to get updated organization: %v", err)
	}
	if org.DisplayName != "Updated Test Organization" {
		t.Fatalf("Expected DisplayName 'Updated Test Organization', got '%s'", org.DisplayName)
	}

	// Delete
	success, err = client.DeleteOrganization(&casdoorsdk.Organization{Owner: "admin", Name: rName})
	if err != nil {
		t.Fatalf("Failed to delete organization: %v", err)
	}
	if !success {
		t.Fatal("DeleteOrganization returned false")
	}
	t.Logf("Deleted organization: %s", rName)

	// Verify deletion
	org, err = client.GetOrganization(rName)
	if err != nil {
		t.Logf("GetOrganization after delete returned error (expected): %v", err)
	}
	if org != nil {
		t.Fatal("GetOrganization returned non-nil after deletion")
	}
}

func TestAccOrganizationResource_basic(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_organization.test"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccProviderConfig(config) + testAccOrganizationResourceConfig(rName, "Test Organization"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", rName),
					resource.TestCheckResourceAttr(resourceName, "display_name", "Test Organization"),
					resource.TestCheckResourceAttr(resourceName, "owner", "admin"),
					resource.TestCheckResourceAttr(resourceName, "password_type", "bcrypt"),
					resource.TestCheckResourceAttr(resourceName, "password_history_count", "0"),
					resource.TestCheckResourceAttr(resourceName, "default_token_fields.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "enable_exclusive_signin", "false"),
					resource.TestCheckResourceAttr(resourceName, "max_sessions", "0"),
					resource.TestCheckResourceAttr(resourceName, "disable_console", "false"),
				),
			},
			// Update and Read testing
			{
				Config: testAccProviderConfig(config) + testAccOrganizationResourceConfig(rName, "Updated Organization"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", rName),
					resource.TestCheckResourceAttr(resourceName, "display_name", "Updated Organization"),
				),
			},
		},
	})
}

func TestAccOrganizationResource_import(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_organization.test"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			// Create the resource first
			{
				Config: testAccProviderConfig(config) + testAccOrganizationResourceConfig(rName, "Test Organization"),
			},
			// ImportState testing - use explicit ImportStateId
			{
				Config:                  testAccProviderConfig(config) + testAccOrganizationResourceConfig(rName, "Test Organization"),
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateId:           "admin/" + rName,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"master_password", "default_password", "master_verification_code"},
			},
		},
	})
}

// TestAccOrganizationResource_preservesUnmanagedFields guards against Update
// resetting fields the provider does not manage.
func TestAccOrganizationResource_preservesUnmanagedFields(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)

	testAccPreservesUnmanagedField(
		t, config,
		testAccOrganizationResourceConfig(rName, "Test Organization"),
		testAccOrganizationResourceConfig(rName, "Updated Organization"),
		unmanagedField[casdoorsdk.Organization]{
			id:     "admin/" + rName,
			get:    (*casdoorsdk.Client).GetOrganization,
			update: (*casdoorsdk.Client).UpdateOrganization,
			set:    func(o *casdoorsdk.Organization) { o.TokenRetentionDays = 42 },
			kept:   func(o *casdoorsdk.Organization) bool { return o.TokenRetentionDays == 42 },
		},
	)
}

func testAccOrganizationResourceConfig(name, displayName string) string {
	return fmt.Sprintf(`
resource "casdoor_organization" "test" {
  name         = %q
  display_name = %q
}
`, name, displayName)
}

// TestAccOrganizationResource_defaultApplication covers the three meanings of
// the attribute: left out (the server's value), set, and empty (cleared).
func TestAccOrganizationResource_defaultApplication(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_organization.test"

	withDefaultApplication := func(value string) string {
		return testAccProviderConfig(config) + fmt.Sprintf(`
resource "casdoor_organization" "test" {
  name                = %q
  display_name        = "Test Organization"
  default_application = %q
}
`, rName, value)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			// Left out on create: empty, also on servers that add an application.
			{
				Config: testAccProviderConfig(config) + testAccOrganizationResourceConfig(rName, "Test Organization"),
				Check:  resource.TestCheckResourceAttr(resourceName, "default_application", ""),
			},
			{
				Config: withDefaultApplication(config.ApplicationName),
				Check:  resource.TestCheckResourceAttr(resourceName, "default_application", config.ApplicationName),
			},
			// Left out on update: kept as it is.
			{
				Config: testAccProviderConfig(config) + testAccOrganizationResourceConfig(rName, "Test Organization"),
				Check:  resource.TestCheckResourceAttr(resourceName, "default_application", config.ApplicationName),
			},
			{
				Config: withDefaultApplication(""),
				Check:  resource.TestCheckResourceAttr(resourceName, "default_application", ""),
			},
		},
	})
}

// TestAccOrganizationResource_defaultTokenFields covers the three meanings of
// the list: set, left out (kept as it is) and empty (cleared).
func TestAccOrganizationResource_defaultTokenFields(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_organization.test"

	org, err := testSDKClient(config).GetOrganization("admin/" + config.OrganizationName)
	if err != nil || org == nil {
		t.Fatalf("Failed to get organization: %v", err)
	}
	org.DefaultTokenFields = []string{"Email"}
	if _, err := testSDKClient(config).UpdateOrganization(org); err != nil {
		t.Fatalf("Failed to update organization: %v", err)
	}
	if org, err = testSDKClient(config).GetOrganization("admin/" + config.OrganizationName); err != nil || len(org.DefaultTokenFields) == 0 {
		t.Skipf("This Casdoor version does not store defaultTokenFields (err=%v)", err)
	}

	orgConfig := func(displayName, attributes string) string {
		return testAccProviderConfig(config) + fmt.Sprintf(`
resource "casdoor_organization" "test" {
  name         = %q
  display_name = %q
  %s
}
`, rName, displayName, attributes)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{
				Config: orgConfig("One", `default_token_fields = ["Email", "Phone"]`),
				Check:  resource.TestCheckResourceAttr(resourceName, "default_token_fields.#", "2"),
			},
			{
				Config: orgConfig("Two", ""),
				Check:  resource.TestCheckResourceAttr(resourceName, "default_token_fields.#", "2"),
			},
			{
				Config: orgConfig("Two", "default_token_fields = []"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "default_token_fields.#", "0"),
					func(*terraform.State) error {
						org, err := testSDKClient(config).GetOrganization("admin/" + rName)
						if err != nil || org == nil {
							return fmt.Errorf("get organization %q: %v", rName, err)
						}
						if len(org.DefaultTokenFields) != 0 {
							return fmt.Errorf("the list was not cleared: %v", org.DefaultTokenFields)
						}
						return nil
					},
				),
			},
		},
	})
}

// serverCreatedApplications lists the applications Casdoor 4.39 and later
// create with an organization. Older servers create none.
func serverCreatedApplications(t *testing.T, config CasdoorTestConfig, organization string) []*casdoorsdk.Application {
	t.Helper()

	apps, err := testSDKClient(config).GetApplications()
	if err != nil {
		t.Fatalf("Failed to list applications: %v", err)
	}
	var created []*casdoorsdk.Application
	for _, app := range apps {
		if app != nil && isServerCreatedApplication(app, organization) {
			created = append(created, app)
		}
	}

	return created
}

// TestAccOrganizationResource_noServerCreatedApplication checks that creating
// an organization creates nothing else: the application Casdoor 4.39 and later
// add is deleted again, and the default application stays empty.
func TestAccOrganizationResource_noServerCreatedApplication(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{{
			Config: testAccProviderConfig(config) + testAccOrganizationResourceConfig(rName, "Test Organization"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("casdoor_organization.test", "default_application", ""),
				func(*terraform.State) error {
					if left := serverCreatedApplications(t, config, rName); len(left) > 0 {
						return fmt.Errorf("create left application %s/%s", left[0].Owner, left[0].Name)
					}
					return nil
				},
			),
		}},
	})
}

// testAccDeclaredDefaultApplicationConfig declares the organization's default
// application, named as Casdoor would name its own, through a shared local so
// that the two resources do not depend on each other both ways.
func testAccDeclaredDefaultApplicationConfig(config CasdoorTestConfig, organization string) string {
	return testAccProviderConfig(config) + fmt.Sprintf(`
locals {
  app = "app-%[1]s"
}

resource "casdoor_organization" "test" {
  name                = %[1]q
  display_name        = "Test Organization"
  default_application = local.app
}

resource "casdoor_application" "test" {
  name         = local.app
  display_name = "Declared"
  organization = casdoor_organization.test.name
}
`, organization)
}

// TestAccOrganizationResource_declaredDefaultApplication checks that an
// application named like the one Casdoor adds can be declared, and that
// replacing the organization keeps it: Casdoor adds none to an organization
// that already has an application, so there is nothing to delete.
func TestAccOrganizationResource_declaredDefaultApplication(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	var clientID string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{
				Config: testAccDeclaredDefaultApplicationConfig(config, rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("casdoor_organization.test", "default_application", "app-"+rName),
					resource.TestCheckResourceAttr("casdoor_application.test", "display_name", "Declared"),
					func(s *terraform.State) error {
						clientID = s.RootModule().Resources["casdoor_application.test"].Primary.Attributes["client_id"]
						return nil
					},
				),
			},
			{
				Config: testAccDeclaredDefaultApplicationConfig(config, rName),
				Taint:  []string{"casdoor_organization.test"},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("casdoor_organization.test", "default_application", "app-"+rName),
					func(*terraform.State) error {
						app, err := testSDKClient(config).GetApplication("app-" + rName)
						if err != nil || app == nil {
							return fmt.Errorf("replacing the organization deleted the declared application: %v", err)
						}
						if app.DisplayName != "Declared" || app.ClientId != clientID {
							return fmt.Errorf("application changed: display name %q, client id %q, want %q", app.DisplayName, app.ClientId, clientID)
						}
						return nil
					},
				),
			},
		},
	})
}

// TestAccOrganizationResource_keepsApplicationCreatedFirst checks that an
// application created before its organization, naming it by a literal, is
// kept even with the name Casdoor uses for its own.
func TestAccOrganizationResource_keepsApplicationCreatedFirst(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{{
			Config: testAccProviderConfig(config) + fmt.Sprintf(`
resource "casdoor_application" "test" {
  name         = "app-%[1]s"
  display_name = "Declared"
  organization = %[1]q
}

resource "casdoor_organization" "test" {
  name         = %[1]q
  display_name = "Test Organization"
  depends_on   = [casdoor_application.test]
}
`, rName),
			Check: func(*terraform.State) error {
				app, err := testSDKClient(config).GetApplication("app-" + rName)
				if err != nil || app == nil || app.DisplayName != "Declared" {
					return fmt.Errorf("creating the organization deleted the application created first: %v", err)
				}
				return nil
			},
		}},
	})
}

// TestAccOrganizationResource_undeletedServerApplication checks that when the
// application Casdoor added cannot be deleted, create fails and deletes the
// organization again, and that the next create refuses while the leftover
// application exists, as it would sign users up into the new organization.
func TestAccOrganizationResource_undeletedServerApplication(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	if !serverAddsApplication(t, config) {
		t.Skip("this Casdoor does not add an application to a new organization")
	}
	client := testSDKClient(config)
	orgConfig := testAccProviderConfig(config) + testAccOrganizationResourceConfig(rName, "Test Organization")

	failServerApplicationDeletes.Store(rName, true)
	t.Cleanup(func() { failServerApplicationDeletes.Delete(rName) })

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{
				Config:      orgConfig,
				ExpectError: regexp.MustCompile(`Error Deleting Application`),
			},
			{
				PreConfig: func() {
					failServerApplicationDeletes.Delete(rName)
					if org, _ := client.GetOrganization("admin/" + rName); org != nil {
						t.Fatalf("failed create left organization %s", rName)
					}
					if len(serverCreatedApplications(t, config, rName)) == 0 {
						t.Fatal("expected the application that could not be deleted to be left")
					}
				},
				Config:      orgConfig,
				ExpectError: regexp.MustCompile(`Leftover Casdoor Application`),
			},
			{
				PreConfig: func() {
					for _, app := range serverCreatedApplications(t, config, rName) {
						if err := deleteServerApplication(client, app); err != nil {
							t.Fatalf("deleting leftover application: %v", err)
						}
					}
				},
				Config: orgConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("casdoor_organization.test", "default_application", ""),
					func(*terraform.State) error {
						if left := serverCreatedApplications(t, config, rName); len(left) > 0 {
							return fmt.Errorf("create left application %s/%s", left[0].Owner, left[0].Name)
						}
						return nil
					},
				),
			},
		},
	})
}

// serverAddsApplication tells whether the test server is Casdoor 4.39 or later,
// which adds an application to a new organization.
func serverAddsApplication(t *testing.T, config CasdoorTestConfig) bool {
	t.Helper()

	client := testSDKClient(config)
	name := "tf-probe-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	ok, err := client.AddOrganization(&casdoorsdk.Organization{Owner: "admin", Name: name, DisplayName: "Probe", PasswordType: "bcrypt"})
	if err != nil || !ok {
		t.Fatalf("AddOrganization failed: ok=%v err=%v", ok, err)
	}
	apps := serverCreatedApplications(t, config, name)
	for _, app := range apps {
		_, _ = client.DeleteApplication(&casdoorsdk.Application{Owner: app.Owner, Name: app.Name, Organization: app.Organization})
	}
	_, _ = client.DeleteOrganization(&casdoorsdk.Organization{Owner: "admin", Name: name})

	return len(apps) > 0
}

// TestAccOrganizationResource_importKeepsServerCreatedApplications checks that
// destroying an imported organization leaves its applications alone: the
// provider did not create them.
func TestAccOrganizationResource_importKeepsServerCreatedApplications(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	client := testSDKClient(config)

	ok, err := client.AddOrganization(&casdoorsdk.Organization{Owner: "admin", Name: rName, DisplayName: "Test Organization", PasswordType: "bcrypt"})
	if err != nil || !ok {
		t.Fatalf("AddOrganization failed: ok=%v err=%v", ok, err)
	}
	before := serverCreatedApplications(t, config, rName)
	t.Cleanup(func() {
		for _, app := range before {
			_, _ = client.DeleteApplication(&casdoorsdk.Application{Owner: app.Owner, Name: app.Name, Organization: app.Organization})
		}
		_, _ = client.DeleteOrganization(&casdoorsdk.Organization{Owner: "admin", Name: rName})
	})

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{{
			Config: testAccProviderConfig(config) + fmt.Sprintf(`
import {
  to = casdoor_organization.test
  id = "admin/%s"
}
`, rName) + testAccOrganizationResourceConfig(rName, "Test Organization"),
		}},
		CheckDestroy: func(*terraform.State) error {
			if left := serverCreatedApplications(t, config, rName); len(left) != len(before) {
				return fmt.Errorf("destroy deleted applications of an imported organization: %d before, %d after", len(before), len(left))
			}
			return nil
		},
	})
}
