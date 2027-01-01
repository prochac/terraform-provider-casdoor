// Copyright (c) HashiCorp, Inc.

package provider

import (
	"fmt"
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
// the attribute: left out (the server's value, which Casdoor 4.39 and later set
// to an app-<name> application it creates), set, and empty (cleared).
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
			// Left out on create: whatever the server chose, with a clean plan.
			{
				Config: testAccProviderConfig(config) + testAccOrganizationResourceConfig(rName, "Test Organization"),
				// TestCheckResourceAttrWith treats "" as not set, so read the
				// state: servers before 4.39 leave the attribute empty.
				Check: func(s *terraform.State) error {
					rs, ok := s.RootModule().Resources[resourceName]
					if !ok {
						return fmt.Errorf("%s not found in state", resourceName)
					}
					value := rs.Primary.Attributes["default_application"]
					if value != "" && value != "app-"+rName {
						return fmt.Errorf("default_application = %q, want \"\" or %q", value, "app-"+rName)
					}
					return nil
				},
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
