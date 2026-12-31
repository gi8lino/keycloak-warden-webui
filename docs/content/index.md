# Warden Web UI

Use the Web UI to manage [Keycloak Warden](https://github.com/gi8lino/keycloak-warden) bans and investigate incidents. The server calls Warden’s administrative API and keeps the token out of the browser.

## What is an incident?

Suppose a rule triggers after five failed logins from one IP in a minute. The fifth failure creates an incident. To see whether the IP was blocked, check the ban and its deliveries. A notification can succeed even if the rule requested no ban or the firewall update failed.

| Term             | Meaning                                                                                                            |
| ---------------- | ------------------------------------------------------------------------------------------------------------------ |
| **Event**        | A Keycloak action that Snitch reports, such as a failed login or an administrator creating a user.                 |
| **Incident**     | A record that a rule reached its threshold. A threshold of one produces an incident for every matching event.      |
| **Ban decision** | Whether Warden should block an IP at each selected destination. A rule or an administrator can make this decision. |
| **Delivery**     | A ban update or notification for one destination. Warden tracks its status across attempts.                        |

Learn how to [check delivery status for an incident](administration.md#incidents-and-notifications).

```mermaid
flowchart LR
    A[Administrator] -->|Authenticated browser| B[Warden Web UI]
    B -->|Admin API, server-side token| C[Keycloak Warden]
    C --> D[(Warden SQLite)]
    B --> E[(Web UI SQLite)]
```

[View screenshots in Light and Dark themes](screenshots.md).

## Get started

1. [Run the Compose demo](getting-started.md) with Warden and Hookglass.
2. [Configure the Web UI](configuration.md) and [choose authentication](authentication.md).
3. [Deploy with Kustomize](deployment.md) as a Warden sidecar or standalone service.

## After setup

- [Manage bans and accounts](administration.md), review delivery attempts and approve external identities.
- [Check housekeeping](operations.md), clean up old records or run SQLite maintenance.
- [Choose a theme](themes.md) or supply a custom YAML palette.

[Browse the source on GitHub](https://github.com/gi8lino/keycloak-warden-webui) · [View releases](https://github.com/gi8lino/keycloak-warden-webui/releases)
