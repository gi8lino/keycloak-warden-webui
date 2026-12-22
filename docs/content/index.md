# Warden Web UI

Use the Web UI to manage [Keycloak Warden](https://github.com/gi8lino/keycloak-warden) bans and investigate incidents. The server calls Warden’s administrative API and keeps the token out of the browser.

## What is an incident?

Suppose a rule triggers after five failed logins from one IP in a minute. The fifth failure creates an incident. To see whether the IP was blocked, check the ban and its deliveries. A notification can succeed even if the rule requested no ban or the firewall update failed.

| Term             | Meaning                                                                                                                                    |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| **Event**        | An individual action reported by Keycloak through Snitch, such as a failed login or an administrator creating a user.                      |
| **Incident**     | A record of when a rule reached its threshold. Rules with a threshold of one record each matching event.                                              |
| **Ban decision** | Warden's desired blocking state for an IP address at selected enforcement destinations. It can result from a rule or a manual action.      |
| **Delivery**     | A ban update or notification sent to one destination. Delivery has its own status and may require several attempts. |

See [Administration](administration.md#incidents-and-notifications) for investigating incidents and checking delivery status.

```mermaid
flowchart LR
    A[Administrator] -->|Authenticated browser| B[Warden Web UI]
    B -->|Admin API, server-side token| C[Keycloak Warden]
    C --> D[(Warden SQLite)]
    B --> E[(Web UI SQLite)]
```

[View screenshots in Light and Dark themes](screenshots.md).

## What you can do

- **Manage bans:** list effective bans, create manual bans, inspect details and release bans.
- **Investigate delivery:** view sources, revisions, and destination acknowledgements.
- **Run maintenance:** inspect housekeeping and manually request retention cleanup or SQLite optimization and incremental compaction.
- **Choose authentication:** local administrators, Keycloak OIDC, or a trusted identity proxy.
- **Manage accounts:** provision local users and approve verified external identities.
- **Personalize the UI:** choose from 16 embedded color themes or provide a custom YAML palette.

## Get started

1. [Run the Compose demo](getting-started.md) with Warden and Hookglass.
2. [Configure the Web UI](configuration.md) and [choose authentication](authentication.md).
3. [Deploy with Kustomize](deployment.md) as a Warden sidecar or standalone service.

For day-to-day workflows, see [Administration](administration.md), [Operations](operations.md), and [Themes](themes.md).

[Browse the source on GitHub](https://github.com/gi8lino/keycloak-warden-webui) · [View releases](https://github.com/gi8lino/keycloak-warden-webui/releases)
