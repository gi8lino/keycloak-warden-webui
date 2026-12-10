# Authentication

Warden Web UI does **not** support anonymous administrative access. It uses one primary authentication mode per deployment: **local**, **OIDC**, or **trusted proxy**. Each mode still requires the server-side Warden administrator API token.

## Local administrators

Local authentication is the default. On first startup, open `/setup` and create the initial administrator using the configured setup token of at least 32 bytes. Local usernames and password hashes, plus hashed browser sessions, are stored in Web UI's private SQLite database. Passwords must be 12–72 bytes. Generate the setup token with `openssl rand -hex 32` (64 hexadecimal ASCII characters); it can be removed after initial setup. See [Credential lengths and generation](configuration.md#credential-lengths-and-generation).

Subsequent sessions use `/login`. Administrators can change their password in the account preferences; changing a password invalidates that account's existing local sessions. Additional local administrators can be created or disabled in **User administration**. The initial administrator cannot be disabled.

## OIDC with Keycloak

Configure the following (use Secrets for credentials):

```sh
WARDEN_WEBUI__AUTH_MODE=oidc
WARDEN_WEBUI__PUBLIC_URL=https://warden-ui.example.com
WARDEN_WEBUI__OIDC_ISSUER=https://keycloak.example.com/realms/services
WARDEN_WEBUI__OIDC_CLIENT_ID=warden-webui
WARDEN_WEBUI__OIDC_CLIENT_SECRET=... # Secret
WARDEN_WEBUI__OIDC_SESSION_SECRET=... # Secret, at least 32 bytes; openssl rand -hex 32
WARDEN_WEBUI__OIDC_GROUP_CLAIM=groups
WARDEN_WEBUI__ADMIN_GROUPS=warden-admins,platform-admins
```

Use the exact client secret issued by Keycloak. Generate the independent OIDC session secret with `openssl rand -hex 32` (64 hexadecimal ASCII characters) and store it securely. Keep it unchanged across restarts. It protects authorization state and is not the Warden admin token or the initial setup token.

In Keycloak, register **`https://warden-ui.example.com/auth/callback`** as the allowed redirect URI. Include the Web UI route prefix if configured. The OIDC client must use the authorization-code flow (PKCE) and, when `ADMIN_GROUPS` is configured, expose at least one matching administrative group in the configured ID-token claim. Web UI verifies the OIDC identity and required group before using the local account mapping.

By default, eligible users must have an approved identity mapping. Enable `--allow-user-registration=true` to provision passwordless administrator accounts automatically after verified identity and any configured group requirement.

## Trusted proxy

Use this mode when an ingress or authentication proxy verifies users and supplies identity headers:

```sh
WARDEN_WEBUI__AUTH_MODE=proxy
WARDEN_WEBUI__TRUSTED_PROXY_CIDRS=10.0.5.12/32
WARDEN_WEBUI__ADMIN_GROUPS=warden-admins,platform-admins
```

The default identity headers include `X-Forwarded-User` and `X-Forwarded-Groups`. The proxy **must replace or remove headers supplied by clients**, and traffic must reach Web UI only through explicitly trusted proxy IP ranges. Do not trust the general internet or unrestricted CIDRs. An enabled administrator account is necessary for access; at least one group must match if `ADMIN_GROUPS` is configured. With registration disabled, unknown identities require explicit approval. Group header names are alternatives in priority order; repeated values of the first nonblank header are combined, not values from other names.

## External authorization policy

Both OIDC and trusted proxy use the optional `--admin-groups` (`WARDEN_WEBUI__ADMIN_GROUPS`), a comma-separated list of exact, case-sensitive group names. If configured, at least one membership must match, and the corresponding proxy group headers or OIDC group claim must be configured. If omitted or empty, WebUI skips group authorization. Identity verification, trusted-peer validation and enabled account requirements still apply.

**Upgrade:** The former `--allow-any-external-group` (`WARDEN_WEBUI__ALLOW_ANY_EXTERNAL_GROUP`) option has been removed. Remove it from deployment configuration. To retain group restrictions, explicitly set `ADMIN_GROUPS`; omitting it now permits any verified external identity to proceed to account resolution. Replace any older singular `ADMIN_GROUP` or provider-specific group options with `ADMIN_GROUPS` before upgrading.

### Automatic registration and recovery

Set `WARDEN_WEBUI__ALLOW_USER_REGISTRATION=true` (`--allow-user-registration=true`) to provision an account and identity link atomically on the first eligible OIDC or proxy sign-in. The default is `false`. This never exposes public password registration, and has no effect in local mode. Without `ADMIN_GROUPS`, automatic registration grants administrator access to every verified external identity that reaches WebUI and is not disabled or revoked. WebUI logs a startup warning (`unrestricted_external_registration`) in this configuration. Use it only when upstream authorization already restricts access to intended administrators. Account ownership is determined only by verified issuer and subject. A conflicting or invalid provider username receives a deterministic alternative name, never ownership of an existing account. Disabled accounts are denied, and unlinked subjects must be explicitly approved again even with registration enabled. Existing mappings continue to work when registration is disabled.

`WARDEN_WEBUI__LOCAL_LOGIN=true` independently enables local password recovery at `/auth/local`. External accounts have no password unless explicitly linked to an existing password account. Existing password hashes are preserved on upgrade. If ingress authentication is unavailable, recovery requires a separately secured route to WebUI that does not depend on that provider; never expose a trusted-proxy listener to untrusted peers.

Group requirements are checked on every proxy request and at OIDC sign-in. Existing OIDC sessions retain their authorization until expiry or revocation; revoke existing sessions when tightening group policy.

## First-time setup with external authentication

On a fresh installation, Web UI reads the initial administrator state **once at startup**. Only when initialization is needed does it register `GET /setup` and `POST /setup`. Visiting the Web UI root (`/`) redirects to `/setup` before proxy or OIDC authentication is evaluated, including with a route prefix (for example, `/ui/setup`). Setup still requires the private setup token; the redirect does not grant administrator access. The external ingress or identity proxy must also allow the browser to reach `/setup`.

After the first administrator is committed to SQLite, an atomic in-memory flag immediately disables both setup handlers: subsequent `GET` and `POST` requests return HTTP 404, and normal authentication applies. On subsequent restarts Web UI reads the persisted state again and never registers the setup routes for an initialized database. Normal HTTP requests do not query the database to determine whether setup is required; the one-time database insertion remains atomic against concurrent setup attempts.

Every deployment starts with a local administrator record, even if external sign-in is the primary mode. First-run setup requires the private setup token and creates the founder password account for possible recovery. External deployments must enable automatic registration (`WARDEN_WEBUI__ALLOW_USER_REGISTRATION=true`) or local recovery (`WARDEN_WEBUI__LOCAL_LOGIN=true`) before first setup, or both. With automatic registration, sign in through the configured provider to create a separate passwordless administrator. With recovery, explicitly sign in at `/auth/local` and approve a verified pending identity. Setup does not automatically link external identities or issue a local session in external modes.

The former `--setup-subject` (`WARDEN_WEBUI__SETUP_SUBJECT`) option has been removed. Existing identity mappings are preserved. Initialized installations can disable both registration and recovery if they already have an eligible enabled external account.

## Recovery and identity approvals

When running OIDC or proxy mode, `WARDEN_WEBUI__LOCAL_LOGIN=true` enables an explicit password-based recovery route at `/auth/local`. Recovery is off by default. Secure this route behind appropriate network and ingress policy; it is not a substitute for securing the external provider.

An externally authenticated subject that passes the configured group policy but has no approved mapping is recorded as **pending** and denied access when automatic registration is disabled or the identity was previously unlinked. An administrator can review verified pending identities in **User administration**, create a passwordless account or link an existing enabled account, and have the user sign in again. Removing an identity mapping or disabling an account revokes that identity's access.

Read [Configuration](configuration.md) for public URL, route prefix, and session storage settings.

### Stable trusted-proxy subjects

Set `--trusted-subject-headers` (`WARDEN_WEBUI__TRUSTED_SUBJECT_HEADERS`) to `X-Auth-Request-Subject` to use the verified provider subject instead of the legacy username/email. This is opt-in; when configured, a missing subject rejects authentication. Keep the previous header configuration until an administrator has explicitly linked existing accounts to their new subjects. Disable automatic registration during migration to avoid duplicate accounts; use the local recovery login to manage identity links. Never adopt an account merely because its email or username matches. The ingress must sanitize all accepted headers.

Account preferences include an optional display name override. Verified nonblank provider email and display-name claims are synchronized after successful external authorization; absent claims retain the last known values. The override takes precedence over the provider name and username, and an empty override resets it. Display names and email metadata never grant access or change identity links.

During rollout, keep the existing username/email header priority unchanged while adding new gateway claims. Otherwise adding a username header can change a legacy subject even before stable subject headers are enabled. When ready, disable registration, enable stable subjects and authenticate through the gateway to record the pending verified subject. Use the local recovery account to assign that subject to the existing account, verify access, and retire obsolete mappings. Keep the same issuer namespace.
