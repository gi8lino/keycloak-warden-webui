# Authentication

Warden Web UI does **not** support anonymous administrative access. It uses one primary authentication mode per deployment: **local**, **OIDC**, or **trusted proxy**. Each mode still requires the server-side Warden administrator API token.

## Local administrators

Local authentication is the default. On first startup, open `/setup` and create the initial administrator using the configured 32-character-or-longer setup token. Local usernames and password hashes, plus hashed browser sessions, are stored in Web UI's private SQLite database. Passwords must be 12–72 bytes.

Subsequent sessions use `/login`. Administrators can change their password in the account preferences; changing a password invalidates that account's existing local sessions. Additional local administrators can be created or disabled in **User administration**. The initial administrator cannot be disabled.

## OIDC with Keycloak

Configure the following (use Secrets for credentials):

```sh
WARDEN_WEBUI__AUTH_MODE=oidc
WARDEN_WEBUI__PUBLIC_URL=https://warden-ui.example.com
WARDEN_WEBUI__OIDC_ISSUER=https://keycloak.example.com/realms/services
WARDEN_WEBUI__OIDC_CLIENT_ID=warden-webui
WARDEN_WEBUI__OIDC_CLIENT_SECRET=... # Secret
WARDEN_WEBUI__OIDC_SESSION_SECRET=... # Secret, at least 32 bytes
WARDEN_WEBUI__OIDC_GROUP_CLAIM=groups
WARDEN_WEBUI__ADMIN_GROUPS=warden-admins,platform-admins
```

In Keycloak, register **`https://warden-ui.example.com/auth/callback`** as the allowed redirect URI. Include the Web UI route prefix if configured. The OIDC client must use the authorization-code flow (PKCE) and expose at least one configured administrative group in the configured ID-token claim. Web UI verifies the OIDC identity and required group before using the local account mapping.

By default, eligible users must have an approved identity mapping. Enable `--allow-user-registration=true` to provision passwordless administrator accounts automatically after verified group membership.

## Trusted proxy

Use this mode when an ingress or authentication proxy verifies users and supplies identity headers:

```sh
WARDEN_WEBUI__AUTH_MODE=proxy
WARDEN_WEBUI__TRUSTED_PROXY_CIDRS=10.0.5.12/32
WARDEN_WEBUI__ADMIN_GROUPS=warden-admins,platform-admins
```

The default identity headers include `X-Forwarded-User` and `X-Forwarded-Groups`. The proxy **must replace or remove headers supplied by clients**, and traffic must reach Web UI only through explicitly trusted proxy IP ranges. Do not trust the general internet or unrestricted CIDRs. At least one configured group and an enabled administrator account are necessary for access. With registration disabled, unknown identities require explicit approval. Group header names are alternatives in priority order; repeated values of the first nonblank header are combined, not values from other names.

## External authorization policy

Both OIDC and trusted proxy use `--admin-groups` (`WARDEN_WEBUI__ADMIN_GROUPS`), a comma-separated list of exact, case-sensitive group names. At least one membership must match. External modes require an explicit policy; there is no implicit administrator group. On upgrade, replace `WARDEN_WEBUI__ADMIN_GROUP` (or `--admin-group`) with the plural option, even if you previously relied on the `warden-admins` default. Remove the former Appkit-specific `trusted-admin-group` and `oidc-admin-group` options as well.

If your provider does not supply groups, omit `ADMIN_GROUPS` and explicitly set `WARDEN_WEBUI__ALLOW_ANY_EXTERNAL_GROUP=true` (`--allow-any-external-group=true`). The options are mutually exclusive. With this setting, the group check is skipped, but identity verification, trusted-peer validation, and the approved enabled local administrator mapping remain mandatory. Automatic registration cannot be combined with this option.

### Automatic registration and recovery

Set `WARDEN_WEBUI__ALLOW_USER_REGISTRATION=true` (`--allow-user-registration=true`) to provision an account and identity link atomically on the first eligible OIDC or proxy sign-in. The default is `false`. This never exposes public password registration, and has no effect in local mode. Registration requires `ADMIN_GROUPS`; it cannot be combined with `ALLOW_ANY_EXTERNAL_GROUP`. Account ownership is determined only by verified issuer and subject. A conflicting or invalid provider username receives a deterministic alternative name, never ownership of an existing account. Disabled accounts are denied, and unlinked subjects must be explicitly approved again even with registration enabled. Existing mappings continue to work when registration is disabled.

`WARDEN_WEBUI__LOCAL_LOGIN=true` independently enables local password recovery at `/auth/local`. External accounts have no password unless explicitly linked to an existing password account. Existing password hashes are preserved on upgrade. If ingress authentication is unavailable, recovery requires a separately secured route to WebUI that does not depend on that provider; never expose a trusted-proxy listener to untrusted peers.

Group requirements are checked on every proxy request and at OIDC sign-in. Existing OIDC sessions retain their authorization until expiry or revocation; revoke existing sessions when tightening group policy.

## First-time setup with external authentication

On a fresh installation, Web UI reads the initial administrator state **once at startup**. Only when initialization is needed does it register `GET /setup` and `POST /setup`. Visiting the Web UI root (`/`) redirects to `/setup` before proxy or OIDC authentication is evaluated, including with a route prefix (for example, `/ui/setup`). Setup still requires the private setup token; the redirect does not grant administrator access. The external ingress or identity proxy must also allow the browser to reach `/setup`.

After the first administrator is committed to SQLite, an atomic in-memory flag immediately disables both setup handlers: subsequent `GET` and `POST` requests return HTTP 404, and normal authentication applies. On subsequent restarts Web UI reads the persisted state again and never registers the setup routes for an initialized database. Normal HTTP requests do not query the database to determine whether setup is required; the one-time database insertion remains atomic against concurrent setup attempts.

Every deployment starts with a local administrator record, even if external sign-in is the primary mode. First-run setup requires the private setup token and creates the founder password account for possible recovery. External deployments must enable automatic registration (`WARDEN_WEBUI__ALLOW_USER_REGISTRATION=true`) or local recovery (`WARDEN_WEBUI__LOCAL_LOGIN=true`) before first setup, or both. With automatic registration, sign in through the configured provider to create a separate passwordless administrator. With recovery, explicitly sign in at `/auth/local` and approve a verified pending identity. Setup does not automatically link external identities or issue a local session in external modes.

The former `--setup-subject` (`WARDEN_WEBUI__SETUP_SUBJECT`) option has been removed. Existing identity mappings are preserved. Initialized installations can disable both registration and recovery if they already have an eligible enabled external account.

## Recovery and identity approvals

When running OIDC or proxy mode, `WARDEN_WEBUI__LOCAL_LOGIN=true` enables an explicit password-based recovery route at `/auth/local`. Recovery is off by default. Secure this route behind appropriate network and ingress policy; it is not a substitute for securing the external provider.

An externally authenticated subject that passes the configured group policy but has no approved mapping is recorded as **pending** and denied access. An administrator can review verified pending identities in **User administration**, create a passwordless account or link an existing enabled account, and have the user sign in again. Removing an identity mapping or disabling an account revokes that identity's access.

Read [Configuration](configuration.md) for public URL, route prefix, and session storage settings.
