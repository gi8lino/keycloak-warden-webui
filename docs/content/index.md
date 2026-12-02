# Warden Web UI

**Manage Keycloak Warden bans from an authenticated browser interface.**

Warden Web UI is a small, optional companion to [Keycloak Warden](https://github.com/gi8lino/keycloak-warden). It uses Warden's administrative API to display active decisions, release or create bans, and inspect maintenance status. It does not access Warden's enforcement database or expose its administrative token to the browser.

## What is an incident?

An **incident** is a record that a detection rule reached its threshold—for example, five failed logins from one IP address within a minute. It signals activity worth investigating, not necessarily a confirmed attack. Depending on the rule, Warden may only record it, send a notification, request a ban, or do both. An incident does not prove that an IP was successfully blocked.

| Term             | Meaning                                                                                                                                    |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| **Event**        | An individual action reported by Keycloak through Snitch, such as a failed login or an administrator creating a user.                      |
| **Incident**     | A recorded rule threshold crossing. Rules with a threshold of one record each matching event.                                              |
| **Ban decision** | Warden's desired blocking state for an IP address at selected enforcement destinations. It can result from a rule or a manual action.      |
| **Delivery**     | The work of sending a ban-state update or a notification to one destination. Delivery has its own status and may require several attempts. |

Notifications and enforcement are independent: a notification can arrive even when no ban was requested or a blocking update has failed. Repeated events above a rule's threshold may extend a ban without creating another incident.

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
