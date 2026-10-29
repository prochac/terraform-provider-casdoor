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

// enableBuiltInUserCreation enables user creation in the built-in org by
// setting HasPrivilegeConsent to true.
func enableBuiltInUserCreation(t *testing.T, config CasdoorTestConfig) {
	t.Helper()

	client := casdoorsdk.NewClient(
		config.Endpoint,
		config.ClientID,
		config.ClientSecret,
		config.Certificate,
		config.OrganizationName,
		config.ApplicationName,
	)

	org, err := client.GetOrganization(config.OrganizationName)
	if err != nil {
		t.Fatalf("Failed to get organization: %v", err)
	}
	if org == nil {
		t.Fatalf("Organization %q not found", config.OrganizationName)
	}

	org.HasPrivilegeConsent = true
	_, err = client.UpdateOrganization(org)
	if err != nil {
		t.Fatalf("Failed to update organization: %v", err)
	}
}

func TestAccUserResource_basic(t *testing.T) {
	config := setupTestConfig(t)
	enableBuiltInUserCreation(t, config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_user.test"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccProviderConfig(config) + testAccUserResourceConfig(config.OrganizationName, rName, "Test User"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", rName),
					resource.TestCheckResourceAttr(resourceName, "display_name", "Test User"),
					resource.TestCheckResourceAttr(resourceName, "owner", config.OrganizationName),
					resource.TestCheckResourceAttr(resourceName, "type", "normal-user"),
					resource.TestCheckResourceAttr(resourceName, "uid_number", "0"),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
				),
			},
			// Update and Read testing
			{
				Config: testAccProviderConfig(config) + testAccUserResourceConfig(config.OrganizationName, rName, "Updated User"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", rName),
					resource.TestCheckResourceAttr(resourceName, "display_name", "Updated User"),
				),
			},
		},
	})
}

// TestAccUserResource_password covers the password lifecycle: the configured
// password must be hashed by Casdoor (not stored as is because password_type
// is set), an unchanged password must not be resent on update, which Casdoor
// 4.18.0+ rejects as reusing the current password, and a changed one must
// replace the old one, which update-user does not do before Casdoor 4.x.
func TestAccUserResource_password(t *testing.T) {
	config := setupTestConfig(t)
	enableBuiltInUserCreation(t, config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_user.test"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig(config) + testAccUserResourceConfigWithPassword(config.OrganizationName, rName, "Test User", "Tf-Passw0rd-1", `"bcrypt"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "password_type", "bcrypt"),
					testAccCheckUserPassword(config, rName, "Tf-Passw0rd-1"),
				),
			},
			// Update another attribute while the password stays the same.
			{
				Config: testAccProviderConfig(config) + testAccUserResourceConfigWithPassword(config.OrganizationName, rName, "Updated User", "Tf-Passw0rd-1", "null"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "display_name", "Updated User"),
					resource.TestCheckResourceAttr(resourceName, "password_type", "bcrypt"),
					testAccCheckUserPassword(config, rName, "Tf-Passw0rd-1"),
				),
			},
			// Rotate the password.
			{
				Config: testAccProviderConfig(config) + testAccUserResourceConfigWithPassword(config.OrganizationName, rName, "Updated User", "Tf-Passw0rd-2", "null"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "password_type", "bcrypt"),
					testAccCheckUserPassword(config, rName, "Tf-Passw0rd-2"),
					testAccCheckUserPasswordRejected(config, rName, "Tf-Passw0rd-1"),
				),
			},
			// Casdoor sets the password type only when it hashes a password.
			{
				Config:      testAccProviderConfig(config) + testAccUserResourceConfigWithPassword(config.OrganizationName, rName, "Updated User", "Tf-Passw0rd-2", `"md5-salt"`),
				ExpectError: regexp.MustCompile("Cannot Change Password Type"),
			},
		},
	})
}

// TestAccUserResource_passwordImport imports a user created outside Terraform
// and applies its current password, which the state does not know. Casdoor
// 4.18.0+ rejects setting the password the user already has.
func TestAccUserResource_passwordImport(t *testing.T) {
	config := setupTestConfig(t)
	enableBuiltInUserCreation(t, config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_user.test"
	userConfig := testAccProviderConfig(config) + testAccUserResourceConfigWithPassword(config.OrganizationName, rName, "Test User", "Tf-Passw0rd-1", "null")

	ok, err := testAccClient(config).AddUser(&casdoorsdk.User{
		Owner:       config.OrganizationName,
		Name:        rName,
		DisplayName: "Test User",
		Type:        "normal-user",
		Password:    "Tf-Passw0rd-1",
	})
	if err != nil || !ok {
		t.Fatalf("creating user %q: ok=%t err=%v", rName, ok, err)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{
				Config:             userConfig,
				ResourceName:       resourceName,
				ImportState:        true,
				ImportStateId:      config.OrganizationName + "/" + rName,
				ImportStatePersist: true,
			},
			{
				Config: userConfig,
				Check:  testAccCheckUserPassword(config, rName, "Tf-Passw0rd-1"),
			},
		},
	})
}

// testAccCheckUserPassword verifies that the user can sign in with password.
func testAccCheckUserPassword(config CasdoorTestConfig, name, password string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		ok, err := testAccClient(config).CheckUserPassword(&casdoorsdk.User{Owner: config.OrganizationName, Name: name, Password: password})
		if err != nil {
			return fmt.Errorf("checking password of user %q: %w", name, err)
		}
		if !ok {
			return fmt.Errorf("user %q cannot sign in with the configured password", name)
		}

		return nil
	}
}

// testAccCheckUserPasswordRejected verifies that the user cannot sign in with
// password.
func testAccCheckUserPasswordRejected(config CasdoorTestConfig, name, password string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		ok, err := testAccClient(config).CheckUserPassword(&casdoorsdk.User{Owner: config.OrganizationName, Name: name, Password: password})
		if err == nil && ok {
			return fmt.Errorf("user %q can still sign in with password %q", name, password)
		}

		return nil
	}
}

func testAccClient(config CasdoorTestConfig) *casdoorsdk.Client {
	return casdoorsdk.NewClient(
		config.Endpoint,
		config.ClientID,
		config.ClientSecret,
		config.Certificate,
		config.OrganizationName,
		config.ApplicationName,
	)
}

func TestAccUserResource_import(t *testing.T) {
	config := setupTestConfig(t)
	enableBuiltInUserCreation(t, config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_user.test"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			// Create the resource first
			{
				Config: testAccProviderConfig(config) + testAccUserResourceConfig(config.OrganizationName, rName, "Test User"),
			},
			// ImportState testing
			{
				Config:                  testAccProviderConfig(config) + testAccUserResourceConfig(config.OrganizationName, rName, "Test User"),
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateId:           config.OrganizationName + "/" + rName,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "password_salt", "totp_secret", "recovery_codes", "id_card"},
			},
		},
	})
}

// TestAccUserResource_preservesUnmanagedFields guards against Update
// resetting fields the provider does not manage.
func TestAccUserResource_preservesUnmanagedFields(t *testing.T) {
	config := setupTestConfig(t)
	enableBuiltInUserCreation(t, config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)

	testAccPreservesUnmanagedField(
		t, config,
		testAccUserResourceConfig(config.OrganizationName, rName, "Test User"),
		testAccUserResourceConfig(config.OrganizationName, rName, "Updated User"),
		unmanagedField[casdoorsdk.User]{
			id:     config.OrganizationName + "/" + rName,
			get:    (*casdoorsdk.Client).GetUser,
			update: (*casdoorsdk.Client).UpdateUser,
			set:    func(u *casdoorsdk.User) { u.Telegram = "tf_user" },
			kept:   func(u *casdoorsdk.User) bool { return u.Telegram == "tf_user" },
		},
	)
}

func testAccUserResourceConfig(owner, name, displayName string) string {
	return fmt.Sprintf(`
resource "casdoor_user" "test" {
  owner        = %q
  name         = %q
  display_name = %q
}
`, owner, name, displayName)
}

func testAccUserResourceConfigWithPassword(owner, name, displayName, password, passwordType string) string {
	return fmt.Sprintf(`
resource "casdoor_user" "test" {
  owner         = %q
  name          = %q
  display_name  = %q
  password      = %q
  password_type = %s
}
`, owner, name, displayName, password, passwordType)
}
