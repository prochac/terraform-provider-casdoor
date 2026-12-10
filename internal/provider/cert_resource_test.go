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

func TestAccCertResource_basic(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_cert.test"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccProviderConfig(config) + testAccCertResourceConfig(rName, "Test Cert"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", rName),
					resource.TestCheckResourceAttr(resourceName, "display_name", "Test Cert"),
					resource.TestCheckResourceAttr(resourceName, "owner", "admin"),
					resource.TestCheckResourceAttr(resourceName, "scope", "JWT"),
					resource.TestCheckResourceAttr(resourceName, "type", "x509"),
					resource.TestCheckResourceAttr(resourceName, "crypto_algorithm", "RS256"),
					resource.TestCheckResourceAttr(resourceName, "bit_size", "4096"),
					resource.TestCheckResourceAttr(resourceName, "expire_in_years", "20"),
					resource.TestCheckResourceAttrSet(resourceName, "certificate"),
					resource.TestCheckResourceAttrSet(resourceName, "private_key"),
				),
			},
			// Update and Read testing
			{
				Config: testAccProviderConfig(config) + testAccCertResourceConfig(rName, "Updated Cert"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", rName),
					resource.TestCheckResourceAttr(resourceName, "display_name", "Updated Cert"),
				),
			},
		},
	})
}

func TestAccCertResource_import(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_cert.test"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			// Create the resource first
			{
				Config: testAccProviderConfig(config) + testAccCertResourceConfig(rName, "Test Cert"),
			},
			// ImportState testing
			{
				Config:                  testAccProviderConfig(config) + testAccCertResourceConfig(rName, "Test Cert"),
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateId:           "admin/" + rName,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"private_key"},
			},
		},
	})
}

const testCertPEM = `-----BEGIN CERTIFICATE-----
MIIBkTCB+wIJAK3MN0KQGsQiMA0GCSqGSIb3DQEBCwUAMBExDzANBgNVBAMMBnRl
c3RDQTAEFW0yNTAxMDEwMDAwMDBaFw0yNjAxMDEwMDAwMDBaMBExDzANBgNVBAMM
BnRlc3RDQTBcMA0GCSqGSIb3DQEBAQUAAwsAMEgCQQC7o96Gv3MR0Iqx3MD0QNKL
HnGGPJkGRvEjBJSFQM5QngVeDB0JsMB/tITFocOFIiD5RVFmGa6s1YODpazVimEd
AgMBAAGjUDBOMB0GA1UdDgQWBBQ5sFpVHs3gNUaXMSBPbJNEX7ZTGB8GA1UdIwQY
MBaAFDmwWlUezeA1RpcxIE9sk0RftlMYMAwGA1UdEwQFMAMBAf8wDQYJKoZIhvcN
AQELBQADQQBxXV7VEOEBi6dAeL0E5MFv3NvNfvg6Y+VlJzb4dLUKYMFkLAGO78Q
Z3MPm0e6T3RBMcfB6DGwKkbq5WHFupoT
-----END CERTIFICATE-----`

const testPrivateKeyPEM = `-----BEGIN RSA PRIVATE KEY-----
MIIBogIBAAJBALuj3oa/cxHQirHcwPRA0osecYY8mQZG8SMElIVAzlCeBV4MHQmw
wH+0hMWhw4UiIPlFUWYZrqzVg4OlrNWKYR0CAwEAAQJAGz5MnQb3BD4ydHDJcdR0
rEMCMQC7o96Gv3MR0Iqx3MD0QNKLHZ3LzTDIDAK7o96Gv3MR0Iqx3MD0QNKLHQ
IhAO+eMIAEsncP1rGVUEXiFiIxLb3K2K0oF7a0w8x8R25AiEA2HfWC7gIKJ0sNF
QJBAfj3o96Gv3MR0Iqx3MD0QNKLHnGGPJk4yB0dJbEMC7xLzL2D5SZ1A0oRqx3
IhAO9dPKGv3MR0Iqx3MD0QNKLHZ3LzCIDAK7o96SZ1A0oRqx3MD0QNKLHZ3LzL
IgEAl87TqD0nH9DFz3BRsF3KxJJvQBXW5z0MF3VqB8JGRp0=
-----END RSA PRIVATE KEY-----`

// TestAccCertResource_preservesUnmanagedFields guards against Update
// resetting fields the provider does not manage.
func TestAccCertResource_preservesUnmanagedFields(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)

	testAccPreservesUnmanagedField(
		t, config,
		testAccCertResourceConfig(rName, "Test Cert"),
		testAccCertResourceConfig(rName, "Updated Cert"),
		unmanagedField[casdoorsdk.Cert]{
			id:     "admin/" + rName,
			get:    (*casdoorsdk.Client).GetCert,
			update: (*casdoorsdk.Client).UpdateCert,
			set:    func(c *casdoorsdk.Cert) { c.Account = "acme@example.com" },
			kept:   func(c *casdoorsdk.Cert) bool { return c.Account == "acme@example.com" },
		},
	)
}

func testAccCertResourceConfig(name, displayName string) string {
	return fmt.Sprintf(`
resource "casdoor_cert" "test" {
  owner        = "admin"
  name         = %q
  display_name = %q
  certificate  = %q
  private_key  = %q
}
`, name, displayName, testCertPEM, testPrivateKeyPEM)
}

// TestAccCertResource_importKeepsKeyPair guards against an update of an
// imported certificate, whose PEM data is not in the configuration, making
// Casdoor generate a new key pair.
func TestAccCertResource_importKeepsKeyPair(t *testing.T) {
	config := setupTestConfig(t)
	rName := "tf-test-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	resourceName := "casdoor_cert.test"
	certConfig := func(displayName string) string {
		return testAccProviderConfig(config) + fmt.Sprintf(`
resource "casdoor_cert" "test" {
  owner        = "admin"
  name         = %q
  display_name = %q
}
`, rName, displayName)
	}

	ok, err := testSDKClient(config).AddCert(&casdoorsdk.Cert{
		Owner: "admin", Name: rName, DisplayName: "Test Cert", Scope: "JWT", Type: "x509",
		CryptoAlgorithm: "RS256", BitSize: 4096, ExpireInYears: 20,
		Certificate: testCertPEM, PrivateKey: testPrivateKeyPEM,
	})
	if err != nil || !ok {
		t.Fatalf("creating certificate %q: ok=%t err=%v", rName, ok, err)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(config),
		Steps: []resource.TestStep{
			{
				Config:             certConfig("Test Cert"),
				ResourceName:       resourceName,
				ImportState:        true,
				ImportStateId:      "admin/" + rName,
				ImportStatePersist: true,
			},
			{
				Config: certConfig("Renamed Cert"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "display_name", "Renamed Cert"),
					func(*terraform.State) error {
						cert, err := testSDKClient(config).GetCert("admin/" + rName)
						if err != nil || cert == nil {
							return fmt.Errorf("get certificate %q: %v", rName, err)
						}
						if cert.Certificate != testCertPEM || cert.PrivateKey != testPrivateKeyPEM {
							return fmt.Errorf("the update replaced the key pair of certificate %q", rName)
						}
						return nil
					},
				),
			},
		},
	})
}
