# Warden WebUI: local end-to-end stack

This development-only environment runs WebUI, the pinned Warden release and Hookglass. The optional OIDC overlay starts Keycloak for real browser sign-in. Warden's own E2E suite tests Keycloak → Snitch; this suite tests WebUI → Warden against the actual API and signed schema-v2 event ingestion without requiring a second repository checkout.

## Start

From the WebUI repository root:

```sh
make e2e-up          # build WebUI and start the published Warden image and Hookglass
make e2e-logs        # follow service logs
make e2e-down        # stop services, preserve SQLite volumes
make e2e-reset       # stop services and delete demo volumes
make e2e-oidc-up     # separate Keycloak OIDC stack
make e2e-oidc-down   # stop the OIDC stack
```

Open http://127.0.0.1:18092/setup and use `development-setup-token-0123456789abcdef` to create a local administrator. For OIDC, use http://127.0.0.1:18192/setup and sign in to Keycloak as `operator` / `test-provider-password`. The `visitor` account is intentionally unauthorized. All credentials are local demo values; never reuse them in production.

## Run automated tests

Install Docker with Compose, Go, Node.js, GNU Make and curl. Install the browser dependencies:

```sh
npm ci
npx playwright install chromium
```

On Linux, add `--with-deps` if Chromium system dependencies are missing.

```sh
make e2e-test       # reset the base stack, start it and exercise real Warden APIs
make e2e-auth-test  # isolated Playwright authentication and UI fixtures
```

**`e2e-test` deletes the base stack's test volumes** to start with a fresh setup. It uses `compose.test.yaml` and `warden-test.yaml`, which configure a deliberately rejected incident notification alongside a working destination. The browser test first verifies the paginated `GET /bans` contract (`items` and optional `nextAfterIp`), then creates an administrator, sends authenticated user and admin events, verifies automatic bans, filters incidents, observes successful and exhausted deliveries, retries a failed notification and checks attempt history and worker status, then releases the ban and confirms enforcement delivery. The retry is deliberately rejected again so the test verifies that both attempts remain recorded. The stack remains running for inspection. To return to the normal demo with a clean database, run `make e2e-reset && make e2e-up`. This also removes any test-only pending delivery obligations.

`e2e-auth-test` builds a local WebUI binary, uses isolated temporary databases and a fake Warden API, and launches real Keycloak only for OIDC browser tests. It does not require the Compose demo. Both suites write Playwright output under `build/`.

## Documentation screenshots

From the repository root, install the existing Playwright dependencies and run:

```sh
npm ci
npx playwright install chromium
make screenshots
```

The target builds WebUI, starts an isolated loopback mock Warden API and a real WebUI process with a temporary SQLite database, creates a demo administrator, and captures both built-in Light and Dark themes. No Docker, Keycloak, external service, or real credentials are required. It uses fixed fictional events, IP addresses, and timestamps, a 1440 × 1000 Chromium viewport, and a scale factor of 1.

The generated PNGs are stored in `docs/assets/screenshots/{light,dark}/`. Additional captures show lower sections of the fixed-shell interface, which a full-page browser screenshot would not expand. Images are staged under `build/screenshot-results/` until every capture succeeds. Review and commit the PNGs together with any documentation changes; the root README and GitHub Pages share these assets. Generate the images before publishing the gallery. Run `make build-docs` to preview the resulting documentation build.

Screenshot generation is opt-in and independent of the automated test and documentation build targets. Font rendering can differ between operating systems and Chromium versions.

## Endpoints

| Service                    | Local URL                                 |
| -------------------------- | ----------------------------------------- |
| WebUI                      | http://127.0.0.1:18092/                   |
| WebUI management           | http://127.0.0.1:18093/readyz             |
| Warden                     | http://127.0.0.1:18081/                   |
| Warden management          | http://127.0.0.1:18082/readyz             |
| Hookglass                  | http://127.0.0.1:18090/header             |
| Keycloak (OIDC stack only) | http://127.0.0.1:18180/realms/warden-test |

The OIDC stack uses ports 18181, 18182, 18190, 18192 and 18193 for the corresponding services. Override `E2E_PROJECT`, `E2E_WARDEN_PORT`, `E2E_WARDEN_MANAGEMENT_PORT`, `E2E_HOOKGLASS_PORT`, `E2E_WEBUI_PORT`, `E2E_WEBUI_MANAGEMENT_PORT` and `E2E_KEYCLOAK_PORT` through Make as needed. `E2E_WARDEN_IMAGE` overrides the published Warden image; keep it compatible with the Go client in `go.mod`.

WebUI and Hookglass share Warden's network namespace to keep internal HTTP connections on loopback. Stop and restart the entire stack rather than recreating Warden alone. Production Kubernetes manifests remain under `deploy/kubernetes/`.
