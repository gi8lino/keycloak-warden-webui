# Operations

## Health and readiness

Warden Web UI has two HTTP listeners. By default, the application listens on `127.0.0.1:8082`, and the management listener on `127.0.0.1:8083`.

| Path       | Listener    | Purpose                          |
| ---------- | ----------- | -------------------------------- |
| `/`        | Application | Authenticated dashboard          |
| `/setup`   | Application | One-time administrator bootstrap |
| `/healthz` | Management  | Process health                   |
| `/readyz`  | Management  | Database readiness               |

Only the **application** listener is subject to `--route-prefix`. Keep the management listener private; it does not serve the administrative UI.

See the [screenshot gallery](screenshots.md) for examples of the worker and maintenance views.

## Background workers

The **System** page reports three independent Warden workers. Open **Deliveries → Overview** and expand the enforcement or notification queue to inspect counts and timing.

- **Enforcement:** ban expiry, current-revision pending/retrying/exhausted delivery counts, active bans, next deadline and last attempt.
- **Notifications:** occurrence delivery lifecycle (or not configured), retained delivered/pending/retrying/exhausted counts, next deadline and last attempt.
- **Maintenance:** process state, schedule and last successful prune/optimize tasks.

The Web UI reads worker status, destination health and maintenance schedules from `GET /system`. Delivery counts do not confirm that a firewall applied a change.

## Read-only configuration

Open **Administration → Configuration** to check whether Warden enforces bans or only observes events. **Detection rules** shows the enabled rules, including built-in defaults and overrides. Each row lists the matching events, grouping key, threshold, counting window, ban duration and destinations. In observe-only mode, the configured duration describes the ban the rule would request.

The enforcement and notification tables show each provider and which destinations are selected by default for manual actions.

Edit Warden’s YAML file to change the policy. The page omits credentials, webhook URLs and request headers.

## Database maintenance

Under **System → Maintenance**, check **Retention** for the cleanup interval and retention periods. Expand **Run details** to compare the last attempt and last success. Select the play button beside a task and confirm with **Run now**. Warden runs one task at a time and disables both controls while it runs.

- **Database cleanup** removes expired observations, old incidents, completed notification history and eligible decision records. Warden keeps active bans, pending notifications and unacknowledged enforcement work, including exhausted releases.
- **SQLite optimization** refreshes query statistics and requests a passive WAL checkpoint. With incremental auto-vacuum enabled, it reclaims up to 4,096 free pages per run. Open readers can delay file truncation.

Check Warden’s logs for deletion counts by table. After cleanup removes a resolved decision, a new ban on that IP gets a new decision ID. Both tasks leave Web UI accounts and sessions untouched.

New Warden databases use incremental auto-vacuum. Check Warden’s operations guide before converting an older database offline.

## Persistent state and backups

Web UI stores local accounts, password hashes, identity links, pending sign-ins, theme preferences, and hashed sessions in its **own** SQLite database. Keep the database file and companion WAL/SHM files on writable persistent storage. Back up this database before making operational changes. Keep it separate from Warden's enforcement database.

Web UI takes a nonblocking exclusive file lock at `<database>.lock` before opening SQLite or applying migrations. A second Web UI process using the same canonical database path fails startup immediately. Closing the store or exiting the process releases the lock; the lock file stays on disk and must not be removed while an instance is running.

For Kubernetes, use a single replica per database and `Recreate` update strategy. The included manifests do this for both deployment variants. Use storage that supports file locking, keep the database directory writable, and do not run independent copies against the same database through different hard-link or mount aliases. The lock is advisory and does not prevent external SQLite tools from accessing the database.

## Logs and diagnostics

Enable `--access-log` to see HTTP requests, and `--debug` for additional diagnostics. For errors retrieving bans or maintenance information, verify Warden's application URL, token, API compatibility, and network connectivity. An inaccessible Warden API does not grant browser users direct administrative access.

Startup logs warn with `unrestricted_external_registration` when automatic external registration is enabled without administrator groups.

For authentication failures, temporarily set `WARDEN_WEBUI__DEBUG=true` (or `--debug`). Structured authentication events identify the failed stage without including passwords, tokens, cookies, raw identity headers, subjects or received group names. Check `reason`:

| Reason                                                                                    | What to check                                                                                       |
| ----------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `untrusted_proxy`                                                                         | Immediate peer is outside the trusted CIDRs or has an invalid address.                              |
| `missing_identity_headers`                                                                | Proxy forwards a nonblank username or email in a configured header.                                 |
| `missing_groups`                                                                          | Configured proxy group header or OIDC group claim contains memberships.                             |
| `group_mismatch`                                                                          | At least one membership exactly matches an administrator group, including case and leading slashes. |
| `no_enabled_account_mapping`                                                              | Verified identity is linked to an enabled local administrator.                                      |
| `credentials_rejected`                                                                    | Local credentials are valid and the account is enabled.                                             |
| `provider_discovery_failed`, `authorization_start_failed`, `callback_verification_failed` | OIDC provider connectivity, client settings and browser flow.                                       |

Group rejection logs include the configured administrator groups and the number of received memberships, not their values. Initial setup completion is logged at INFO after the administrator commits, even if session creation subsequently fails. HTTP authorization decisions and responses are unchanged. Proxy trust failures are classified from Appkit errors without repeating the trust check. Expected authentication denials are logged at DEBUG; unexpected request authentication errors are logged once by the protected-route middleware (or the local login/setup endpoint), and OIDC operational failures are logged once by the public OIDC flow. OIDC provider errors are logged by stage only because raw provider responses can contain credentials.

Use `make test` for Go unit tests, `make test-race` for the race detector, and `make e2e-auth-test` for Playwright's local/proxy/Keycloak browser sign-in and UI suite, and `make e2e-test` for the real Warden Compose integration (requires Node.js, Chromium and Docker). See [Getting started](getting-started.md) for local Compose testing.

### Web UI schema upgrades

Web UI applies embedded, numbered SQL migrations automatically on startup. Each upgrade and its `schema_migrations` records commit together; a failed migration rolls back the upgrade. Existing unversioned databases require the one-time manual upgrade below. A database from a newer schema version is rejected rather than opened by an older binary. Back up the database before upgrading; downgrades require a compatible backup.

Migration files live in `internal/sqlite/migrations`. Add new changes as a new numbered SQL file instead of editing an applied migration. The external-account migration preserves existing password hashes in `local_credentials`, along with accounts, identity mappings, preferences and sessions. New external accounts need no local credential row. It also records explicitly unlinked identities to prevent automatic re-registration. Connection setup stays in `store.go`, migration execution in `migrations.go`, and account/session queries in their respective files.

Like Warden, `make merge-migrations` generates and validates a consolidated baseline under `build/migrations`; `make cleanup-migrations` explicitly replaces the source migrations with it. Before adopting a consolidated baseline, existing installations must first reach the version it replaces. `make test-migrations` tests these maintenance tools.

The Go migration tests discover the embedded migration versions and any `*_baseline.sql` automatically. `make verify` includes the Python consolidation regression tests; the application schema tests do not depend on historical migration filenames.

#### Upgrade an unversioned database

Stop Web UI and back up its SQLite database (including any outstanding WAL data). Use the `sqlite3` CLI on the Web UI database, not Warden's database. From the repository root, set `DB` to the existing Web UI database path:

```sh
DB=/path/to/warden-webui.db
test -f "$DB" && sqlite3 -bail "$DB" < scripts/db/upgrade_unversioned.sql
sqlite3 -readonly "$DB" 'SELECT version, applied_at FROM schema_migrations;'
```

The script creates missing initial schema objects, checks the resulting schema against version 1 and checks foreign-key integrity before recording version 1. Existing accounts, sessions, identity links and preferences are not rewritten. It rejects already-versioned databases and incompatible columns, constraints or extra schema objects. Do not bypass these checks or blindly add a migration record. If it fails, leave Web UI stopped and investigate the schema or first upgrade using a compatible previous release.

Run this only once, using the script for the initial versioned release. Restart Web UI after it succeeds; future numbered migrations run automatically. Fresh installations do not need the script.
