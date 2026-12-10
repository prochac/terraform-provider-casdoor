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
		},
	})
}

// TestAccUserResource_passwordTypeIgnored checks that a password_type other
// than the organization's does no harm. Such configurations worked in v0.1.0,
// where "plain" was the way to create a user who can sign in.
func TestAccUserResource_passwordTypeIgnored(t *testing.T) {
	config := setupTestConfig(t)
	enableBuiltInUserCreation(t, config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	userConfig := func(label, password, passwordType string) string {
		return testAccProviderConfig(config) + testAccUserResourceConfigWithPassword(config.OrganizationName, rName, label, password, passwordType)
	}
	checkStored := func(*terraform.State) error {
		if got := getCasdoorObject(t, testSDKClient(config), "user", config.OrganizationName+"/"+rName)["passwordType"]; got != "bcrypt" {
			return fmt.Errorf("the password is stored as %v, want bcrypt", got)
		}
		return nil
	}

	// Every step plans again after its apply and expects no changes.
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{
				Config: userConfig("Test User", "Tf-Passw0rd-1", `"plain"`),
				Check:  resource.ComposeAggregateTestCheckFunc(testAccCheckUserPassword(config, rName, "Tf-Passw0rd-1"), checkStored),
			},
			{
				Config: userConfig("Updated User", "Tf-Passw0rd-1", `"plain"`),
				Check:  testAccCheckUserPassword(config, rName, "Tf-Passw0rd-1"),
			},
			{
				Config: userConfig("Updated User", "Tf-Passw0rd-2", `"plain"`),
				Check:  resource.ComposeAggregateTestCheckFunc(testAccCheckUserPassword(config, rName, "Tf-Passw0rd-2"), checkStored),
			},
			{
				Config: userConfig("Updated User", "Tf-Passw0rd-2", `"md5-salt"`),
				Check:  resource.ComposeAggregateTestCheckFunc(testAccCheckUserPassword(config, rName, "Tf-Passw0rd-2"), checkStored),
			},
			{
				Config: userConfig("Updated User", "Tf-Passw0rd-2", "null"),
				Check:  testAccCheckUserPassword(config, rName, "Tf-Passw0rd-2"),
			},
		},
	})
}

// TestAccUserResource_passwordLockout checks that changing a password does not
// use up the user's sign-in attempts.
func TestAccUserResource_passwordLockout(t *testing.T) {
	config := setupTestConfig(t)
	enableBuiltInUserCreation(t, config)
	client := testSDKClient(config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	editCasdoorObject(t, client, "application", "admin/"+config.ApplicationName, func(app map[string]any) {
		app["failedSigninLimit"], app["failedSigninFrozenTime"] = 1, 15
	})

	step := func(password string) resource.TestStep {
		return resource.TestStep{
			Config: testAccProviderConfig(config) + testAccUserResourceConfigWithPassword(config.OrganizationName, rName, "Test User", password, "null"),
			Check: func(*terraform.State) error {
				if n := getCasdoorObject(t, client, "user", config.OrganizationName+"/"+rName)["signinWrongTimes"]; n != float64(0) {
					return fmt.Errorf("the user has %v failed sign-ins", n)
				}
				return testAccCheckUserPassword(config, rName, password)(nil)
			},
		}
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps:                    []resource.TestStep{step("Tf-Passw0rd-1"), step("Tf-Passw0rd-2"), step("Tf-Passw0rd-3")},
	})
}

// TestAccUserResource_managedAccounts checks that the passwords of managed
// accounts, which Casdoor 4.29 masks, do not show as changed on every plan and
// survive an update that does not know them.
func TestAccUserResource_managedAccounts(t *testing.T) {
	config := setupTestConfig(t)
	enableBuiltInUserCreation(t, config)
	client := testSDKClient(config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	id := config.OrganizationName + "/" + rName
	userConfig := func(label, extra string) string {
		return testAccProviderConfig(config) + fmt.Sprintf(`
resource "casdoor_user" "test" {
  owner        = %q
  name         = %q
  display_name = %q
  %s
}
`, config.OrganizationName, rName, label, extra)
	}
	account := func(username, password string) string {
		return fmt.Sprintf(`{ application = "crm", username = %q, password = %q, signin_url = "" },`, username, password)
	}
	checkAccounts := func(want int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			accounts, _ := getCasdoorObject(t, client, "user", id)["managedAccounts"].([]any)
			if len(accounts) != want {
				return fmt.Errorf("%d managed accounts, want %d", len(accounts), want)
			}
			for _, account := range accounts {
				if account, ok := account.(map[string]any); !ok || account["password"] == "" {
					return fmt.Errorf("a managed account lost its password: %v", accounts)
				}
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{Config: userConfig("One", "managed_accounts = ["+account("ann", "s1")+"]"), Check: checkAccounts(1)},
			{Config: userConfig("Two", "managed_accounts = ["+account("bob", "s2")+account("ann", "s3")+"]"), Check: checkAccounts(2)},
			{Config: userConfig("Omitted", ""), Check: checkAccounts(2)},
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

// TestAccUserResource_passwordHash creates a user with the bcrypt hash of a
// password, which v0.1.0 allowed and migrations from other systems rely on.
func TestAccUserResource_passwordHash(t *testing.T) {
	config := setupTestConfig(t)
	enableBuiltInUserCreation(t, config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	const (
		hash      = "$2y$04$nj9NhCSyPoloDLK6GdpXFe3BRduavWC7HSifLCGO668xbpfQtypaa" // of "Tf-Secret-1"
		otherHash = "$2y$04$o9xw6swU72D1YrcW4pwY2eCM8pfdNP2YfU4owdMl4wm4go1Z.JO3S" // of "Tf-Secret-2"
	)
	userConfig := func(displayName, password string) string {
		return testAccProviderConfig(config) + testAccUserResourceConfigWithPassword(config.OrganizationName, rName, displayName, password, `"bcrypt"`)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{Config: userConfig("Test User", hash), Check: testAccCheckUserPassword(config, rName, "Tf-Secret-1")},
			{Config: userConfig("Updated User", hash), Check: testAccCheckUserPassword(config, rName, "Tf-Secret-1")},
			{Config: userConfig("Updated User", otherHash), ExpectError: regexp.MustCompile("Cannot Set a Hashed Password")},
		},
	})
}

// TestAccUserResource_oidcLogin checks that an OIDC link is managed once the
// configuration names it. TestAccUpgrade checks that it is left alone before.
func TestAccUserResource_oidcLogin(t *testing.T) {
	config := setupTestConfig(t)
	enableBuiltInUserCreation(t, config)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	userConfig := func(logins string) string {
		return testAccProviderConfig(config) + fmt.Sprintf(`
resource "casdoor_user" "test" {
  owner         = %q
  name          = %q
  display_name  = "Test User"
  social_logins = %s
}
`, config.OrganizationName, rName, logins)
	}
	checkOidc := func(want string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			user, err := testSDKClient(config).GetUser(config.OrganizationName + "/" + rName)
			if err != nil || user == nil {
				return fmt.Errorf("get user %q: %v", rName, err)
			}
			if user.Oidc != want {
				return fmt.Errorf("oidc is %q, want %q", user.Oidc, want)
			}
			return nil
		}
	}

	// Casdoor 3.x has no OIDC links.
	admin, err := testSDKClient(config).GetUser(config.OrganizationName + "/admin")
	if err != nil || admin == nil {
		t.Fatalf("Failed to get the admin user: %v", err)
	}
	admin.Oidc = "admin-subject"
	if _, err := testSDKClient(config).UpdateUser(admin); err != nil {
		t.Fatalf("Failed to update the admin user: %v", err)
	}
	if admin, err = testSDKClient(config).GetUser(config.OrganizationName + "/admin"); err != nil || admin.Oidc == "" {
		t.Skipf("This Casdoor version does not store oidc (err=%v)", err)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{Config: userConfig(`{ github = "1" }`)},
			{Config: userConfig(`{ github = "1", oidc = "subject" }`), Check: checkOidc("subject")},
			{Config: userConfig(`{ github = "1" }`), Check: checkOidc("")},
		},
	})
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
