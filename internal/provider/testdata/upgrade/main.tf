# Every resource of the provider, once with only the required attributes and
# once with many. Only attributes that v0.1.0 has may be used here: the
# released provider applies this file before the current build plans it.
# %LABEL% is replaced to trigger an update.

resource "casdoor_organization" "min" {
  name         = "up-org-min"
  display_name = "%LABEL%"
}

resource "casdoor_organization" "full" {
  name                  = "up-org-full"
  display_name          = "%LABEL%"
  website_url           = "https://example.com"
  favicon               = "https://example.com/favicon.ico"
  has_privilege_consent = true
  password_type         = "bcrypt"
  password_options      = ["AtLeast6"]
  country_codes         = ["CZ", "US"]
  languages             = ["en", "cs"]
  tags                  = ["one", "two"]
  default_password      = "Tf-Default-1"
  init_score            = 10
  enable_soft_deletion  = false
  is_profile_public     = true
  mfa_remember_in_hours = 12
  theme_data = {
    theme_type    = "default"
    color_primary = "#112233"
    border_radius = 4
    is_compact    = false
    is_enabled    = true
  }
}

resource "casdoor_cert" "min" {
  owner        = "admin"
  name         = "up-cert-min"
  display_name = "%LABEL%"
  certificate  = <<-EOT
%CERTIFICATE%
  EOT
  private_key  = <<-EOT
%PRIVATE_KEY%
  EOT
}

resource "casdoor_application" "min" {
  name         = "up-app-min"
  display_name = "%LABEL%"
  organization = casdoor_organization.min.name
}

resource "casdoor_application" "full" {
  name                    = "up-app-full"
  display_name            = "%LABEL%"
  organization            = casdoor_organization.full.name
  cert                    = casdoor_cert.min.name
  description             = "Upgrade test"
  homepage_url            = "https://example.com"
  enable_password         = true
  enable_sign_up          = true
  redirect_uris           = ["https://example.com/callback"]
  grant_types             = ["authorization_code", "refresh_token"]
  token_format            = "JWT"
  expire_in_hours         = 24
  refresh_expire_in_hours = 168
  tags                    = ["one"]
  signin_methods = [
    { name = "Password", display_name = "Password", rule = "All" },
  ]
  providers = [
    {
      owner        = "admin"
      name         = casdoor_provider.min.name
      can_sign_up  = true
      can_sign_in  = true
      can_unlink   = true
      prompted     = false
      rule         = ""
      signup_group = ""
    },
  ]
  token_attributes = [
    { name = "dept", value = "data", type = "String" },
  ]
  # Spelled out because v0.1.0 and later plan a change for each omitted
  # signup_items attribute on every run.
  signup_items = [
    {
      name     = "ID"
      visible  = false
      required = true
      prompted = false
      rule     = "Random"

      custom_css  = ""
      label       = ""
      placeholder = ""
      regex       = ""
      type        = ""
    },
  ]
}

resource "casdoor_provider" "min" {
  owner        = "admin"
  name         = "up-provider-min"
  display_name = "%LABEL%"
  category     = "OAuth"
  type         = "GitHub"
}

resource "casdoor_provider" "full" {
  owner         = "admin"
  name          = "up-provider-full"
  display_name  = "%LABEL%"
  category      = "Email"
  type          = "Default"
  client_id     = "mailer"
  client_secret = "mailer-secret"
  host          = "smtp.example.com"
  port          = 465
  title         = "Code"
  content       = "Your code is %s"
}

resource "casdoor_user" "min" {
  owner        = casdoor_organization.min.name
  name         = "up-user-min"
  display_name = "%LABEL%"

  # Casdoor adds users only to an organization that has an application.
  depends_on = [casdoor_application.min]
}

resource "casdoor_user" "full" {
  owner              = casdoor_organization.full.name
  name               = "up-user-full"
  display_name       = "%LABEL%"
  email              = "up@example.com"
  phone              = "777123456"
  country_code       = "CZ"
  password           = "Tf-Passw0rd-1"
  password_type      = "bcrypt"
  signup_application = casdoor_application.full.name
  groups             = ["${casdoor_organization.full.name}/${casdoor_group.min.name}"]
  properties         = { team = "data" }
}

# v0.1.0 plans a password_type change for this user on every run.
resource "casdoor_user" "password" {
  owner        = casdoor_organization.full.name
  name         = "up-user-password"
  display_name = "%LABEL%"
  password     = "Tf-Passw0rd-1"

  depends_on = [casdoor_application.full]
}

# The way to create a user who can sign in with v0.1.0.
resource "casdoor_user" "plain" {
  owner         = casdoor_organization.full.name
  name          = "up-user-plain"
  display_name  = "%LABEL%"
  password      = "Tf-Passw0rd-1"
  password_type = "plain"

  depends_on = [casdoor_application.full]
}

resource "casdoor_group" "min" {
  owner        = casdoor_organization.full.name
  name         = "up-group-min"
  display_name = "%LABEL%"
}

resource "casdoor_role" "min" {
  owner        = casdoor_organization.full.name
  name         = "up-role-min"
  display_name = "%LABEL%"
}

resource "casdoor_role" "full" {
  owner        = casdoor_organization.full.name
  name         = "up-role-full"
  display_name = "%LABEL%"
  description  = "Upgrade test"
  users        = ["${casdoor_user.full.owner}/${casdoor_user.full.name}"]
  is_enabled   = true
}

resource "casdoor_model" "min" {
  owner        = casdoor_organization.full.name
  name         = "up-model-min"
  display_name = "%LABEL%"
  model_text   = <<-EOT
    [request_definition]
    r = sub, obj, act

    [policy_definition]
    p = sub, obj, act

    [policy_effect]
    e = some(where (p.eft == allow))

    [matchers]
    m = r.sub == p.sub && r.obj == p.obj && r.act == p.act
  EOT
}

resource "casdoor_adapter" "min" {
  owner       = casdoor_organization.full.name
  name        = "up-adapter-min"
  table       = "%TABLE%"
  use_same_db = true
}

resource "casdoor_enforcer" "min" {
  owner        = casdoor_organization.full.name
  name         = "up-enforcer-min"
  display_name = "%LABEL%"
  model        = "${casdoor_model.min.owner}/${casdoor_model.min.name}"
}

resource "casdoor_permission" "min" {
  owner        = casdoor_organization.full.name
  name         = "up-permission-min"
  display_name = "%LABEL%"
}

resource "casdoor_permission" "full" {
  owner         = casdoor_organization.full.name
  name          = "up-permission-full"
  display_name  = "%LABEL%"
  users         = ["${casdoor_user.full.owner}/${casdoor_user.full.name}"]
  resource_type = "Application"
  resources     = [casdoor_application.full.name]
  actions       = ["Read"]
  effect        = "Allow"
  is_enabled    = true
}

resource "casdoor_plan" "min" {
  owner        = casdoor_organization.full.name
  name         = "up-plan-min"
  display_name = "%LABEL%"
  currency     = "USD"
}

resource "casdoor_pricing" "min" {
  owner        = casdoor_organization.full.name
  name         = "up-pricing-min"
  display_name = "%LABEL%"
}

resource "casdoor_pricing" "full" {
  owner          = casdoor_organization.full.name
  name           = "up-pricing-full"
  display_name   = "%LABEL%"
  plans          = [casdoor_plan.min.name]
  is_enabled     = true
  trial_duration = 7
  application    = casdoor_application.full.name
}

resource "casdoor_product" "min" {
  owner        = casdoor_organization.full.name
  name         = "up-product-min"
  display_name = "%LABEL%"
  currency     = "USD"
  price        = 10
  quantity     = 5
}

resource "casdoor_ldap" "min" {
  id          = "up-ldap-min"
  owner       = casdoor_organization.full.name
  server_name = "%LABEL%"
  host        = "ldap.example.com"
  port        = 389
  username    = "cn=admin,dc=example,dc=com"
  password    = "admin_password"
  base_dn     = "dc=example,dc=com"
}

resource "casdoor_syncer" "min" {
  owner         = "admin"
  name          = "up-syncer-min"
  organization  = casdoor_organization.full.name
  type          = "Database"
  host          = "%HOST%"
  port          = 3306
  user          = "root"
  password      = "password"
  database_type = "mysql"
  database      = "testdb"
  table         = "users"
  is_enabled    = false
}

resource "casdoor_token" "min" {
  owner        = "admin"
  name         = "up-token-min"
  application  = casdoor_application.full.name
  organization = casdoor_organization.full.name
  user         = casdoor_user.full.name
  scope        = "%LABEL%"
  expires_in   = 7200
}

resource "casdoor_webhook" "min" {
  owner        = casdoor_organization.full.name
  name         = "up-webhook-min"
  organization = casdoor_organization.full.name
  url          = "https://%HOST%/hook"
  content_type = "application/json"
  events       = ["signup"]
}

resource "casdoor_resource" "min" {
  user           = "admin"
  tag            = "txt"
  file_name      = "/casdoor/up-resource.txt"
  content_base64 = "aGVsbG8gd29ybGQ="
}
