# Changelog

## Unreleased

BUG FIXES:

* `casdoor_organization`: `default_application` no longer plans a reset to
  `""` when it is left out of the configuration. Casdoor 4.39 creates an
  `app-<name>` application with every organization and sets it as the
  default, so against 4.39 every plan showed a change. Left out, the attribute
  now keeps what the server has. Tested with Casdoor 4.39.0 as well.

* `casdoor_organization`: creates the organization only, also on Casdoor
  4.39 and later, which add an `app-<name>` application with password sign-in
  and sign-up enabled to every new organization. The resource deletes that
  application right after creating the organization and clears
  `default_application` if Casdoor set it, so a declared `casdoor_application`
  can take the name. If the application cannot be deleted, the organization is
  deleted again and the apply fails.

BEHAVIOR CHANGES:

* `casdoor_organization`: against Casdoor 4.39 and later, a new organization
  has no application unless one is declared, as on earlier Casdoor versions.
  Casdoor refuses users in an organization without an application, so declare
  one and have the users depend on it (for example through
  `signup_application`). To make it the default, name both through a local:

  ```terraform
  locals {
    app = "app-acme"
  }

  resource "casdoor_organization" "acme" {
    name                = "acme"
    default_application = local.app
  }

  resource "casdoor_application" "acme" {
    name         = local.app
    organization = casdoor_organization.acme.name
  }
  ```

* `casdoor_organization`: creating an organization fails while an
  application Casdoor created with an earlier organization of that name is
  left, for example after deleting the organization in the console or
  destroying one created by an earlier release. Delete the leftover
  application first. Imported organizations and their applications are not
  changed.

* `casdoor_organization`: removing `default_application` from a configuration
  no longer clears it in Casdoor; set `default_application = ""` to clear it.
  State written by earlier releases plans without changes.

NOTES:

* Updated indirect dependencies, including `grpc` to v1.86.0 and `go-plugin`
  to v1.8.0.

## 0.2.0

Supports Casdoor 4.x. Tested with 3.0.0, 3.153.0, 4.29.0 and 4.35.0.

UPGRADE NOTES:

No attribute was removed, renamed or made required, and state written by 0.1.0
plans without changes where 0.1.0 did. The upgrade never clears a secret by
itself:

* A secret configured as `""` that has a value set in the Casdoor console is
  kept, with a warning. It is cleared only when the configuration changes to
  `""`, or after an import, see below. State written by 0.1.0 does not tell an omitted secret from an empty one,
  so until the first update with 0.2.0, adding `""` for an omitted secret keeps
  it as well. To clear it then, apply any other value first.
* Importing an object whose configuration sets a secret to `""` clears the secret
  on the first apply, because the configuration asks for it. So does adding `""`
  for a secret that was omitted. Terraform shows such a change without naming the
  attribute, so the plan has a warning that does. To keep the secret, leave the
  attribute out. For a password in `managed_accounts`, leave out the whole list.
* This covers secrets that Casdoor masks. One that it returns, such as
  `ssh_password` of a `casdoor_syncer` or, before Casdoor 4.27, passwords in
  `managed_accounts`, is compared like any other attribute: a value set in the
  console shows as a change that resets it, as with 0.1.0.
* On Casdoor 4.x, configured `http_headers` of a `casdoor_provider` and, from
  4.27, passwords in `managed_accounts` of a `casdoor_user` show a change once if
  the state was refreshed with 0.1.0, which replaced them with `***`.

These things behave differently:

* Omitted secrets: an update keeps a secret set in the Casdoor console, where
  0.1.0 cleared it. This covers `client_secret`, `client_secret_2` and, where
  Casdoor masks them, `content` and `metadata` of `casdoor_provider`;
  `master_password`, `default_password` and `master_verification_code` of
  `casdoor_organization`; and `password` of `casdoor_syncer` and `casdoor_ldap`.
  Changing a secret to `""` clears it, and so does removing a configured one,
  as in 0.1.0. Casdoor does not accept an empty LDAP password.
* `casdoor_provider`: changing `type` clears a `content` or `metadata` that only
  Casdoor knows, because it keeps them only for the old type. The plan shows it.
* `casdoor_user`: a plaintext `password` with `password_type` set is now hashed
  when the user is created. 0.1.0 stored it as it was, so the user could not
  sign in. Casdoor uses the organization's password type. Configurations with
  another `password_type`, such as `plain`, keep working and get a warning.
* `casdoor_user`: changing `password` now changes it on Casdoor 3.x as well,
  where 0.1.0 did so only in the state. Passwords changed in the configuration
  while on 0.1.0 are not applied until they change again.
* `casdoor_user`: a hashed `password` is still stored as it is when the user is
  created, but only for `password_type` `bcrypt` and `argon2id`. Hashes of other
  types cannot be told from a plaintext password and are hashed again. Changing
  `password` to a hash on an existing user now fails at plan time.
* Every update sends one or two more read requests to Casdoor.

BUG FIXES:

* All resources: an update no longer resets fields that the provider has no
  attribute for, including fields the Casdoor SDK does not know. Casdoor
  overwrites the whole object on update, so 0.1.0 cleared, for example, an
  application's `disableSelfSignup` or a webhook's `maxRetries`.
* The same for entries of nested lists, matched by their name: for example
  `bindingRule` and `skipMfa` of an application's providers, `category` of its
  token attributes and `tab` of an organization's account items. Losing an empty
  `bindingRule` made Casdoor link accounts by email and phone again. An entry
  that is renamed or removed and added again starts with Casdoor's defaults.
  Entries with the same name cannot be told apart: they keep only the settings
  they have in common, and the plan warns about them.
* `casdoor_application`, `casdoor_ldap`, `casdoor_organization`,
  `casdoor_permission`, `casdoor_role`, `casdoor_syncer`, `casdoor_user`,
  `casdoor_webhook`: an empty list such as `providers = []` no longer fails with
  "Provider produced inconsistent result after apply".
* `casdoor_provider`, `casdoor_organization`, `casdoor_syncer`: an update no
  longer clears a secret the configuration does not mention, also after an
  import.
* `casdoor_ldap`: an imported server can be updated without `password`. It
  failed with "Missing parameter".
* `casdoor_provider`: `http_headers`, and `content` or `metadata` where Casdoor
  masks them, no longer show a change on every plan on Casdoor 4.x. Neither do
  passwords in `managed_accounts` of `casdoor_user`.
* `casdoor_cert`: updating an imported certificate without `certificate` and
  `private_key` in the configuration made Casdoor generate a new key pair,
  which invalidated every token signed with the old one.
* `casdoor_user`: an update no longer sets an unconfigured `ranking` to 0, and
  no longer clears an unconfigured `avatar` or `last_change_password_time`.
  `avatar` and `ranking` no longer show as "known after apply" on every update.
* `casdoor_user`: an update no longer resends an unchanged `password`. Casdoor
  4.18.0+ rejected it with "The new password must be different from your current
  password", failing every update of a user with a password. The first apply
  after an import sends `password` once, because the state does not know it. A
  password the user already has is kept; another must meet the organization's
  password rules.
* `casdoor_user`: `password_type` is read back from the server, so a user with a
  `password` no longer shows a change on every plan without it.
* `casdoor_webhook`: a webhook with an `organization` can be deleted. Casdoor
  matches the organization too and deleted nothing.
* `casdoor_ldap`: import accepts `owner/id`. A bare `id` now defaults the owner
  to the provider's `organization_name`; Casdoor 4.x looks LDAP servers up by
  owner, so importing by `id` alone failed.

DEPRECATIONS:

* `casdoor_user`: `password_type`, except to create a user with a hashed
  password. Casdoor sets it to the organization's password type when it hashes
  `password` and ignores any other, which the provider warns about.

ENHANCEMENTS:

* `casdoor_application`: `client_id` can now be set in configuration. Casdoor
  still generates one when it is omitted. Changing it updates the application
  in place, and removing it keeps the current one. Changing it on the
  application the provider itself signs in with cuts off the provider's access
  until its own `client_id` is changed as well.
  ([#1](https://github.com/prochac/terraform-provider-casdoor/issues/1))
* Settings added in Casdoor 4.x are now attributes. One that is not configured
  keeps the value set in the Casdoor console:
  * `casdoor_application`: `logo_dark`, `max_sessions`,
    `saml_single_logout_url`, `token_group_format`
  * `casdoor_group`: `gid_number`
  * `casdoor_ldap`: `enable_password_reset`
  * `casdoor_organization`: `default_token_fields`, `disable_console`,
    `enable_exclusive_signin`, `max_sessions`, `password_history_count`
  * `casdoor_pricing`: `is_invite_only`, `users`
  * `casdoor_provider`: `require_message_authenticator`
  * `casdoor_token`: `id_token`, `id_token_hash`, `session_id`
  * `casdoor_user`: `uid_number`, and `oidc` in `social_logins`
* Updated `casdoor-go-sdk` to v1.63.0 and the other dependencies. Building the
  provider needs Go 1.26.

KNOWN ISSUES:

* Without a license, Casdoor 4.29.0 and 4.35.0 reject
  `enable_exclusive_signin = true`, a second `casdoor_syncer`, a syncer of type
  `Keycloak` and a new ABAC `casdoor_model`. Where `enable_exclusive_signin` was
  already on, they also reject every other update of that application or
  organization.
* `casdoor_application`: an attribute omitted from a `signup_items` entry shows
  a change on every plan, as in 0.1.0. Set it to `""` or `false`.
* `casdoor_application`: `grant_types`, `signin_methods`, `signin_items` and
  `signup_items` show a change on every plan when they are set to `[]`, because
  Casdoor fills in its defaults. Omit them instead.
* `casdoor_user`: in an organization with the password type `plain`, a user
  created by 0.1.0 with another `password_type`, such as `bcrypt`, cannot sign
  in: the password is stored as plaintext but marked as `bcrypt`. The upgrade
  does not repair it; a new `password` does. Importing the user and applying the
  same `password` repairs it on 4.35.0 but not on 3.0.0, which takes it for the
  current password.

## 0.1.0

BREAKING CHANGES:

This release targets the Casdoor 3.x schema. Casdoor 3.0.0 removed a number of
fields that earlier provider versions exposed, and configurations that set any
of the attributes below will now fail with `Unsupported argument`. Remove them
from your configuration before upgrading:

* `casdoor_adapter`: `table_name_prefix`, `is_enabled`
* `casdoor_cert`: `authority_public_key`, `authority_root_public_key`
* `casdoor_enforcer`: `is_enabled`
* `casdoor_model`: `manager`, `contact_email`, `type`, `parent_id`,
  `is_top_model`, `is_enabled`, `updated_time`
* `casdoor_pricing`: `submitter`, `approver`, `approve_time`, `state`
* `casdoor_user`: `access_key`, `access_secret`

`casdoor_model` carried `casdoor_group`'s fields by mistake; the server's model
object only has `owner`, `name`, `created_time`, `display_name`, `description`
and `model_text`.

Requires Casdoor >= 3.0.0. Provider 0.0.13 and earlier target the pre-3.x
schema and are not compatible with a 3.x server.

ENHANCEMENTS:

* Dropped the `casdoor-go-sdk` fork in favour of upstream v1.53.0, which merged
  the fork's owner-handling and struct-sync changes.

BUG FIXES:

* `casdoor_organization`: `Create` populated state from the request rather than
  the server response, so server-assigned defaults never reached state and
  produced a diff on the next refresh.
* `casdoor_organization`: `account_items`, `country_codes`, `languages` and
  `password_options` are now `Optional`/`Computed`, so the defaults Casdoor
  populates no longer show as perpetual drift.
* `casdoor_user`: `avatar` and `ranking` no longer force empty defaults over the
  values Casdoor assigns on create, and `Update` now reads server state back.
