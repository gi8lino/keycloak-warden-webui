# Architecture

Warden Web UI is deliberately separate from Warden's detection and enforcement engine. It is an administrative frontend with its own authentication state and a **server-to-server** Warden client.

```mermaid
flowchart LR
    U[Browser] -->|Authenticated UI| UI[Warden Web UI]
    UI -->|Bearer-token API client| W[Keycloak Warden]
    UI --> D[(Web UI SQLite)]
    W --> E[(Warden SQLite)]
    W --> A[Cloudflare / webhooks]
```

## Responsibility boundaries

- **Warden** owns the security event receiver, detection policy, automatic and manual ban decisions, ban expiry, retries, and destination delivery.
- **Web UI** owns browser authentication, its own administrator records and sessions, page rendering, and requests to Warden's administrative API.
- **Browsers** receive only HTML, CSS, and a session cookie. Warden's administrator bearer token stays in the Web UI process.

Account administration lives in `internal/accounts`: credential policy, account access, and external identity management. `internal/http/auth` adapts browser sign-in and sessions to Appkit. Both consume persistence interfaces; `internal/sqlite` implements them. HTTP authentication does not depend on the concrete SQLite store.

Web UI is a server-rendered Go application with embedded assets and minimal progressive JavaScript. Account/session data lives in a private SQLite file unrelated to Warden's own enforcement database.

## Listener and deployment models

The application listener serves the UI and static files; the management listener serves health and readiness. Web UI can run beside Warden in a single Kubernetes Pod (loopback upstream) or independently (HTTPS by default, with explicit non-loopback HTTP opt-in for restricted Kubernetes Services). Both use **separate** SQLite storage.

For setup and security configuration, see [Authentication](authentication.md) and [Deployment](deployment.md).
