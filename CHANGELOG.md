# Changelog

## Unreleased

Supports Casdoor 4.x. The pinned test server moves to 4.23.0, and CI tests
3.0.0 and 4.23.0.

BUG FIXES:

* `casdoor_user`: the configured `password` was stored unhashed when
  `password_type` was set, so the user could not sign in with it. The password
  is now always sent as plaintext for Casdoor to hash with the organization's
  password type, and `password_type` is read back from the server, so it no
  longer has to be declared to avoid a perpetual diff.
* `casdoor_user`: an update no longer resends an unchanged `password`.
  Casdoor 4.18.0+ rejected it with "The new password must be different from
  your current password", failing every update of a user with a password. The
  first apply after an import, which does not know the password, keeps a
  password the user already has.
* `casdoor_user`: changing `password` had no effect on Casdoor 3.x, whose
  update-user API ignores the password. It is now set through the set-password
  API, and `password_type`, `password_salt` and `last_change_password_time`
  are read back after it.
* `casdoor_user`: an update no longer clears `last_change_password_time`.
* `casdoor_ldap`: import accepts `owner/id`. A bare `id` now defaults the owner
  to the provider's `organization_name`; Casdoor 4.x looks LDAP servers up by
  owner, so importing by `id` alone failed.

DEPRECATIONS:

* `casdoor_user`: configuring `password_type` is deprecated. Casdoor sets it to
  the organization's password type when it hashes `password`. A configured
  value that differs now fails with an explanation instead of an inconsistent
  result, and changing it without changing `password` fails at plan time.

ENHANCEMENTS:

* Updated `casdoor-go-sdk` to v1.59.0.
* Settings added in Casdoor 4.x are now attributes. Previously every update
  reset them to their zero values, discarding anything set in the 4.x console:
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
* `casdoor_application`: `client_id` can now be set in configuration. Casdoor
  still generates one when it is omitted. Changing it updates the application
  in place. ([#1](https://github.com/prochac/terraform-provider-casdoor/issues/1))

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
