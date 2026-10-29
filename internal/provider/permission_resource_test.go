// Copyright (c) HashiCorp, Inc.

package provider

import (
	"fmt"
	"testing"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccPermissionResource_basic(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_permission.test"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccProviderConfig(config) + testAccPermissionResourceConfig(rName, "Test Permission"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", rName),
					resource.TestCheckResourceAttr(resourceName, "display_name", "Test Permission"),
					resource.TestCheckResourceAttr(resourceName, "owner", "built-in"),
					resource.TestCheckResourceAttr(resourceName, "effect", "Allow"),
					resource.TestCheckResourceAttr(resourceName, "is_enabled", "true"),
				),
			},
			// Update and Read testing
			{
				Config: testAccProviderConfig(config) + testAccPermissionResourceConfig(rName, "Updated Permission"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", rName),
					resource.TestCheckResourceAttr(resourceName, "display_name", "Updated Permission"),
				),
			},
		},
	})
}

func TestAccPermissionResource_import(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_permission.test"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			// Create the resource first
			{
				Config: testAccProviderConfig(config) + testAccPermissionResourceConfig(rName, "Test Permission"),
			},
			// ImportState testing
			{
				Config:            testAccProviderConfig(config) + testAccPermissionResourceConfig(rName, "Test Permission"),
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     "built-in/" + rName,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccPermissionResource_preservesUnmanagedFields guards against Update
// resetting fields the provider does not manage.
func TestAccPermissionResource_preservesUnmanagedFields(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)

	testAccPreservesUnmanagedField(
		t, config,
		testAccPermissionResourceConfig(rName, "Test Permission"),
		testAccPermissionResourceConfig(rName, "Updated Permission"),
		unmanagedField[casdoorsdk.Permission]{
			id:     "built-in/" + rName,
			get:    (*casdoorsdk.Client).GetPermission,
			update: (*casdoorsdk.Client).UpdatePermission,
			set:    func(p *casdoorsdk.Permission) { p.ExpireTime = "2099-01-01T00:00:00Z" },
			kept:   func(p *casdoorsdk.Permission) bool { return p.ExpireTime == "2099-01-01T00:00:00Z" },
		},
	)
}

func testAccPermissionResourceConfig(name, displayName string) string {
	return fmt.Sprintf(`
resource "casdoor_permission" "test" {
  owner        = "built-in"
  name         = %q
  display_name = %q
}
`, name, displayName)
}
