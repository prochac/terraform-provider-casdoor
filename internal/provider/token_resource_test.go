// Copyright (c) HashiCorp, Inc.

package provider

import (
	"fmt"
	"testing"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccTokenResource_basic(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_token.test"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccProviderConfig(config) + testAccTokenResourceConfig(config, rName, "read", 7200),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", rName),
					resource.TestCheckResourceAttr(resourceName, "owner", "admin"),
					resource.TestCheckResourceAttr(resourceName, "application", config.ApplicationName),
					resource.TestCheckResourceAttr(resourceName, "organization", config.OrganizationName),
					resource.TestCheckResourceAttr(resourceName, "user", "admin"),
					resource.TestCheckResourceAttr(resourceName, "scope", "read"),
					resource.TestCheckResourceAttr(resourceName, "token_type", "Bearer"),
					resource.TestCheckResourceAttr(resourceName, "expires_in", "7200"),
					resource.TestCheckResourceAttr(resourceName, "id_token", ""),
					resource.TestCheckResourceAttr(resourceName, "id_token_hash", ""),
					resource.TestCheckResourceAttr(resourceName, "session_id", ""),
				),
			},
			// Update and Read testing
			{
				Config: testAccProviderConfig(config) + testAccTokenResourceConfig(config, rName, "read write", 3600),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", rName),
					resource.TestCheckResourceAttr(resourceName, "scope", "read write"),
					resource.TestCheckResourceAttr(resourceName, "expires_in", "3600"),
				),
			},
		},
	})
}

func TestAccTokenResource_import(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_token.test"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			// Create the resource first
			{
				Config: testAccProviderConfig(config) + testAccTokenResourceConfig(config, rName, "read", 7200),
			},
			// ImportState testing
			{
				Config:                  testAccProviderConfig(config) + testAccTokenResourceConfig(config, rName, "read", 7200),
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateId:           "admin/" + rName,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"code", "access_token", "refresh_token"},
			},
		},
	})
}

// TestAccTokenResource_preservesUnmanagedFields guards against Update
// resetting fields the provider does not manage.
func TestAccTokenResource_preservesUnmanagedFields(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)

	testAccPreservesUnmanagedField(
		t, config,
		testAccTokenResourceConfig(config, rName, "read", 7200),
		testAccTokenResourceConfig(config, rName, "write", 7200),
		unmanagedField[casdoorsdk.Token]{
			id:     "admin/" + rName,
			get:    (*casdoorsdk.Client).GetToken,
			update: (*casdoorsdk.Client).UpdateToken,
			set:    func(tok *casdoorsdk.Token) { tok.GrantType = "client_credentials" },
			kept:   func(tok *casdoorsdk.Token) bool { return tok.GrantType == "client_credentials" },
		},
	)
}

func testAccTokenResourceConfig(config CasdoorTestConfig, name, scope string, expiresIn int) string {
	return fmt.Sprintf(`
resource "casdoor_token" "test" {
  owner        = %q
  name         = %q
  application  = %q
  organization = %q
  user         = "admin"
  scope        = %q
  expires_in   = %d
}
`, "admin", name, config.ApplicationName, config.OrganizationName, scope, expiresIn)
}
