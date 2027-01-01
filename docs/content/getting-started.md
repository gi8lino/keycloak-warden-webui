# Getting started

The quickest way to try Warden Web UI is the repository's **local Docker Compose stack**, which starts Warden, Hookglass (a webhook receiver), and Web UI. This demo does **not** start Keycloak or Snitch; use Warden's own E2E stack to test real Keycloak login events.

## Prerequisites

Install Docker with the Compose plugin, Go and GNU Make.

## Start the demo

```sh
git clone https://github.com/gi8lino/keycloak-warden-webui.git
cd keycloak-warden-webui
make e2e-up
```

The demo uses the Warden version from `go.mod`. To test against a different Warden image (for example one you built and tagged locally), override the image:

```sh
E2E_WARDEN_IMAGE=warden:dev make e2e-up
```

The published demo ports remain 18092/18093 (18192/18193 for OIDC); they map to Web UI container ports 8082/8083.

Open **[http://127.0.0.1:18092/setup](http://127.0.0.1:18092/setup)**. The demo-only setup token is `development-setup-token-0123456789abcdef`. Choose an administrator username and a password of 12–72 bytes.

After setup, you can create a manual ban for the documentation IP `203.0.113.42` with duration `15m` and a reason, inspect it, and release it. Hookglass receives the resulting webhook notifications.

```sh
make e2e-logs   # Follow the services
make e2e-down   # Stop; keep the demo volumes
make e2e-reset  # Stop and delete demo volumes
```

**Never reuse demo credentials or tokens in production.**

## Run automated E2E tests

Install Node.js, then run `npm ci` and `npx playwright install chromium` (add `--with-deps` on Linux if needed).

```sh
make test-e2e       # resets the demo volumes, starts the real stack, tests through the browser
make test-e2e-auth  # isolated local/proxy/Keycloak sign-in and UI tests
```

The real-stack test submits signed schema-v2 events to Warden and checks bans, incidents, notification history, retries and worker status through WebUI. It does not run Snitch; Warden's own E2E suite covers actual Keycloak event delivery. The test-only Compose override deliberately rejects one notification destination. The browser suite also creates a two-destination manual ban, releases one destination without notifications, verifies the other destination retains its revision and expiry, and releases the remainder with notifications. Stop the test stack with `make e2e-down`; use `make e2e-reset && make e2e-up` to return to normal demo settings with a clean database.

## Try Keycloak sign-in

```sh
make e2e-oidc-up
```

Open **[http://127.0.0.1:18192/setup](http://127.0.0.1:18192/setup)**, initialize the local account with the same demo-only setup token, then continue to Keycloak and sign in as `operator` with password `test-provider-password`. The demo automatically provisions a separate passwordless account for this user. The `visitor` account is intentionally unauthorized.

Stop this separate OIDC stack with `make e2e-oidc-down` (or reset with `make e2e-oidc-reset`). Both demos listen on loopback addresses only.

## Run the Web UI locally

Run `make run` with Go, Make, curl and Docker Compose 2.24.4 or newer. Compose starts Warden and Hookglass on loopback. Once both are ready, Go starts the Web UI with `warden-webui.dev.db`. The browser opens automatically. On the first visit, go to `/setup` and use `development-setup-token-0123456789abcdef` to create your first administrator.

Make selects the Warden image from the client version in `go.mod`. For an unreleased commit it builds the image from the module selected by Go, including any local workspace override. Set `WARDEN_IMAGE` to select another image. The development stack uses the same enforcement and notification destinations as the demo. Use `make ports` to see all saved URLs, including Hookglass.

`make dev-up` starts only Warden and Hookglass. Use `make serve` to run the local Go application against those services and `make open` to reopen the browser. Ctrl+C stops the Go application. Run `make dev-down` to stop the containers and preserve data. Stop all services before using `make ports-reset`. Setting `WARDEN_WEBUI__WARDEN_URL` skips Compose during `make run`.

Ctrl+C stops the development stack. Warden keeps its data in the `warden-webui-dev` project's named volume, separate from the E2E tests. Set `WARDEN_WEBUI__WARDEN_URL` to skip Compose and connect to an existing Warden API.

### Testing an unreleased Warden build

To test local changes to both the Go client and the Warden server, run these commands from the Web UI checkout. Replace `/absolute/path/to/warden` with your Warden checkout path. The temporary workspace leaves `go.mod` unchanged.

```sh
WARDEN_SOURCE=/absolute/path/to/warden
WEBUI_SOURCE="$PWD"
work=$(mktemp -d)
(cd "$work" && go work init "$WEBUI_SOURCE" && go work edit -replace="github.com/gi8lino/keycloak-warden=$WARDEN_SOURCE")
docker build -t warden:dev "$WARDEN_SOURCE"
GOWORK="$work/go.work" WARDEN_IMAGE=warden:dev WARDEN_PULL_POLICY=never make run
```

### Sample data

Start the local dependencies with `make dev-up` or `make run`. Run `make seed` in another terminal (Node.js 22 or later). It uses 45 example IP addresses, skips active bans and sends enforcement and notification webhooks to Hookglass. On an empty database, you’ll see three pages of active bans and sample login incidents. The bans expire within 24 hours. The command creates no administrator accounts.

Keep these public demo credentials on loopback. Override `WARDEN_WEBUI__WARDEN_URL`, `WARDEN_WEBUI__WARDEN_ADMIN_TOKEN`, `WARDEN_WEBUI__SETUP_TOKEN` or `DATABASE` as needed. The setup token must contain at least 32 bytes.

Read [Configuration](configuration.md) and [Authentication](authentication.md) before deploying outside a development environment.
