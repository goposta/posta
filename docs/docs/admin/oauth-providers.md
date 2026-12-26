---
sidebar_position: 6
title: OAuth Providers
description: Configure OAuth / SSO providers for user authentication
---

# OAuth Providers

Administrators can configure OAuth 2.0 / OpenID Connect providers to allow users to log in via single sign-on. Any OIDC-compliant identity provider is supported.

:::tip
For the full request/response schema, see the interactive API Reference at `/docs` on your Posta instance.
:::

:::info Posta Enterprise
Posta Community signs in through **one** OAuth provider. Adding a second needs a
[Posta Enterprise](https://goposta.dev/enterprise) license; installations that already
had several keep them. For LDAP or Active Directory, see
[LDAP Directories](./ldap-directories.md).
:::

## Supported Provider Types

| Type | Description |
|------|-------------|
| `google` | Google OAuth 2.0 (pre-configured endpoints) |
| `oidc` | Generic OpenID Connect (custom endpoints) |

## Creating a Provider

```
POST /api/v1/admin/oauth/providers
```

### Google

```json
{
  "name": "Google",
  "type": "google",
  "client_id": "your-google-client-id",
  "client_secret": "your-google-client-secret",
  "auto_register": true,
  "allowed_domains": "example.com,company.org"
}
```

### Generic OIDC (Keycloak, authentik, etc.)

```json
{
  "name": "Keycloak",
  "type": "oidc",
  "client_id": "posta",
  "client_secret": "your-client-secret",
  "issuer": "https://keycloak.example.com/realms/main",
  "auth_url": "https://keycloak.example.com/realms/main/protocol/openid-connect/auth",
  "token_url": "https://keycloak.example.com/realms/main/protocol/openid-connect/token",
  "userinfo_url": "https://keycloak.example.com/realms/main/protocol/openid-connect/userinfo",
  "scopes": "openid email profile",
  "auto_register": true
}
```

### Fields

| Field | Required | Default | Description |
|-------|----------|---------|-------------|
| `name` | Yes | — | The provider's name, as shown on the sign-in button. Its identifier in the sign-in URLs (`/auth/oauth/{name}/authorize`) is derived from it: `Google` becomes `google`. Unique, and cannot change later. |
| `type` | Yes | — | `google` or `oidc` |
| `client_id` | Yes | — | OAuth client ID |
| `client_secret` | Yes | — | OAuth client secret |
| `issuer` | No | — | OIDC issuer URL |
| `auth_url` | No | — | Authorization endpoint (required for `oidc`) |
| `token_url` | No | — | Token endpoint (required for `oidc`) |
| `userinfo_url` | No | — | User info endpoint (required for `oidc`) |
| `scopes` | No | `openid email profile` | OAuth scopes to request |
| `auto_register` | No | `true` | Automatically create accounts for new users |
| `trust_email` | No | `false` | Accept emails from a provider that sends no `email_verified` claim. See [Verified Emails](#verified-emails) |
| `allowed_domains` | No | — | Comma-separated list of allowed email domains |

:::caution
`client_id` and `client_secret` are never returned in API responses.
:::

## Verified Emails

The first time someone signs in through a provider, Posta uses their email address to find or create their account. It only does so when the provider confirms the address with `email_verified: true`, in the ID token or at the user info endpoint. Otherwise the sign-in page shows "email not verified by the provider". People who have already signed in through the provider are not affected.

Some providers, such as Microsoft Entra ID, don't send this claim. For those, select **Trust emails without a verification claim** (`trust_email`). Only do this if users can't set their own email address at the provider: anyone who can would be able to sign in to the Posta account with that address, including an administrator's. An explicit `email_verified: false` is always refused.

## Two-Factor Authentication

An account with 2FA enabled in Posta is asked for its code after signing in through a provider, just as after a password. This applies even if the provider has already asked for a second factor.

## Linking Existing Accounts

The first sign-in through a provider links to the Posta account with the same email address. Posta refuses the link when that account was self-registered and its address was never confirmed, since someone else may have registered it. The sign-in page then shows "existing account email not verified".

To allow the link, the user can confirm the address through the verification email. Otherwise, once you have checked that the account belongs to them, open the user in the admin console and select **Mark verified**. If the account already shows as verified, select **Revoke** first. If you don't recognize the account, delete it instead.

## Listing Providers

```
GET /api/v1/admin/oauth/providers
```

## Updating a Provider

```
PUT /api/v1/admin/oauth/providers/{id}
```

All fields are optional.

## Deleting a Provider

```
DELETE /api/v1/admin/oauth/providers/{id}
```

## Workspace SSO

Workspace owners can enforce SSO for their workspace members by linking an OAuth provider.

### Set Workspace SSO

```
PUT /api/v1/workspaces/current/sso
```

```json
{
  "provider_id": 1,
  "enforce_sso": true,
  "auto_provision": true,
  "allowed_domains": "company.org"
}
```

| Field | Description |
|-------|-------------|
| `provider_id` | ID of the OAuth provider to use |
| `enforce_sso` | When `true`, workspace members must log in via SSO |
| `auto_provision` | Automatically add authenticated users as workspace members |
| `allowed_domains` | Restrict access to specific email domains |

### Get Workspace SSO

```
GET /api/v1/workspaces/current/sso
```

### Remove Workspace SSO

```
DELETE /api/v1/workspaces/current/sso
```
