# OpenTofu/Terraform Provider for Casdoor

[![OpenTofu](https://img.shields.io/badge/OPENTOFU-FFDA18?style=for-the-badge&logo=opentofu&logoColor=white)](https://search.opentofu.org/provider/prochac/casdoor/)
[![Terraform](https://img.shields.io/badge/terraform-%235835CC.svg?style=for-the-badge&logo=terraform&logoColor=white)](https://registry.terraform.io/providers/prochac/casdoor)

This is the official OpenTofu/Terraform provider for
managing [Casdoor](https://casdoor.org/) resources. It allows you to define
Organizations, Applications, Users, and Roles as Infrastructure as Code.

## Requirements

- [OpenTofu](https://opentofu.org/) 1.11+
  or [Terraform](https://www.terraform.io/) 1.14+
- [Go](https://golang.org/doc/install) 1.26+ (for development)

## Installation

Add the following to your `main.tf`:

```hcl
terraform {
  required_providers {
    casdoor = {
      source = "registry.terraform.io/prochac/casdoor"
      # version = "0.2.0"
    }
  }
}

provider "casdoor" {
  endpoint          = "http://localhost:8000"
  client_id         = "YOUR_CLIENT_ID"
  client_secret     = "YOUR_CLIENT_SECRET"
  certificate       = file("path/to/certificate.pem")
  organization_name = "built-in"
  application_name  = "app-built-in"
}
```

## Usage Example

```hcl
resource "casdoor_organization" "example_org" {
  name         = "acme-corp"
  display_name = "Acme Corporation"
  website      = "https://example.com"
}

resource "casdoor_application" "app" {
  organization  = casdoor_organization.example_org.name
  name          = "crm-app"
  display_name  = "CRM System"
  client_id     = "crm-app" # optional, generated when omitted
  redirect_uris = [
    "https://callback.example.com"
  ]
}
```

## Import init resources

Some resources are created by Casdoor automatically during its first start.
For example, the `built-in` organization.

You can import it by defining skeleton resource,

```hcl
resource "casdoor_organization" "built-in" {
  name = "built-in"
}
```

importing the resource,

```shell
tofu import casdoor_organization.built-in built-in
```

and replacing the skeleton by the retrieved state.

```shell
tofu state show -show-sensitive casdoor_organization.built-in > built-in.tf
```

You may need to remove read-only attributes, like `created_time`.

> [!NOTE]  
> Casdoor's `POST /api/update-{resource}` endpoints replace the whole object.
> The provider reads the object first and sends back what your configuration
> does not mention, including fields newer than the Go SDK it uses. Attributes
> that have a default in the provider docs are still set to it.

Or you can use the script located in [examples/import](examples/import)

## Debugging

1. Run the `terraform-provider-casdoor` binary with `--debug` flag.
2. Copy `TF_REATTACH_PROVIDERS` variable the binary prints to stdout.
3. Set with `export TF_...` in the shell.
4. Run `terraform init` or `tofu init`.

You can start a demo Casdoor container

```shell
docker run -d -p 8000:8000 --name casdoor casbin/casdoor-all-in-one:latest
```

And setup provider using default admin user.

```hcl
terraform {
  required_providers {
    casdoor = {
      source = "registry.terraform.io/prochac/casdoor"
    }
  }
}

provider "casdoor" {
  endpoint          = "http://localhost:8000"
  organization_name = "built-in"
  application_name  = "app-built-in"
  username          = "admin"
  password          = "123"
}
```
