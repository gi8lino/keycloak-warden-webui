# Getting started

The quickest way to try Warden Web UI is the repository's **local Docker Compose stack**, which starts Warden, Hookglass (a webhook receiver), and Web UI. This demo does **not** start Keycloak or Snitch; use Warden's own E2E stack to test real Keycloak login events.

## Prerequisites

Install Docker with the Compose plugin and GNU Make. The demo pulls a published Warden container image, so a separate Warden source checkout is **not** required.

## Start the demo

```sh
git clone https://github.com/gi8lino/keycloak-warden-webui.git
cd keycloak-warden-webui
make e2e-up
```

The demo uses the Warden image pinned in `test/e2e/compose.yaml`. To test against a different Warden image (for example one you built and tagged locally), override the image:

```sh
E2E_WARDEN_IMAGE=warden:dev make e2e-up
```

The published demo ports remain 18092/18093 (18192/18193 for OIDC); they map to Web UI container ports 8082/8083.

Only the Web UI image is built from this repository; Warden is pulled as a prebuilt image.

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
make e2e-test       # resets the demo volumes, starts the real stack, tests through the browser
make e2e-auth-test  # isolated local/proxy/Keycloak sign-in and UI tests
```

The real-stack test submits signed schema-v2 events to Warden and checks bans, incidents, notification history, retries and worker status through WebUI. It does not run Snitch; Warden's own E2E suite covers actual Keycloak event delivery. The test-only Compose override deliberately rejects one notification destination. The browser suite also creates a two-destination manual ban, releases one destination without notifications, verifies the other destination retains its revision and expiry, and releases the remainder with notifications. Stop the test stack with `make e2e-down`; use `make e2e-reset && make e2e-up` to return to normal demo settings with a clean database.

## Try Keycloak sign-in

```sh
make e2e-oidc-up
```

Open **[http://127.0.0.1:18192/setup](http://127.0.0.1:18192/setup)**, initialize the local account with the same demo-only setup token, then continue to Keycloak and sign in as `operator` with password `test-provider-password`. The demo automatically provisions a separate passwordless account for this user. The `visitor` account is intentionally unauthorized.

Stop this separate OIDC stack with `make e2e-oidc-down` (or reset with `make e2e-oidc-reset`). Both demos listen on loopback addresses only.

## Run the application directly

Run `make run` to start Web UI with its own `warden-webui.dev.db`. Open the printed URL at `/setup` and use `development-setup-token-0123456789abcdef` to create your first administrator.

The development defaults expect Warden at `http://127.0.0.1:57371`. Start it separately with Warden’s `make run`, or use an installed Warden binary with this repository’s self-contained example in another terminal.

```sh
WARDEN__ADMIN_TOKEN=development-admin-token WARDEN__SNITCH_SECRET=development-snitch-secret \
  warden serve --config=dev/warden.yaml --listen-address=127.0.0.1:57371 --management-listen-address=127.0.0.1:57372 --database=warden.dev.db
```

Keep these public demo credentials on loopback. Override `WARDEN_WEBUI__WARDEN_URL`, `WARDEN_WEBUI__WARDEN_ADMIN_TOKEN`, `WARDEN_WEBUI__SETUP_TOKEN` or `DATABASE` as needed. The setup token must contain at least 32 bytes.

Read [Configuration](configuration.md) and [Authentication](authentication.md) before deploying outside a development environment.

## Development against the destination-routing API

The Web UI requires a Warden release that provides paginated `GET /bans` responses (`items` and `nextAfterIp`), `GET /destinations`, scoped `POST /bans/{id}/release`, destination-specific desired revisions, and occurrence notification IDs. Keep the `github.com/gi8lino/keycloak-warden` dependency in `go.mod` and the default image tag in `test/e2e/compose.yaml` aligned with a compatible published release. For unreleased Warden changes, use a Go workspace for local builds and `E2E_WARDEN_IMAGE` to select a locally built Warden image. Docker builds of Web UI require a published dependency or an explicitly prepared local build context.
