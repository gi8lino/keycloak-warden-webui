# Warden Web UI

<p align="center">
  <img src="web/static/assets/warden-webui.svg" alt="Warden Web UI" width="200" />
</p>

**A lightweight administration interface for [Keycloak Warden](https://github.com/gi8lino/keycloak-warden).**

Warden Web UI provides an authenticated browser interface for managing IP bans, investigating security incidents, monitoring deliveries, and performing database maintenance through Warden's administrative API.

It maintains its own SQLite database for administrators, sessions, and preferences without accessing Warden's database or exposing administrative API credentials to browsers.

## Screenshots

![Warden Web UI dashboard](docs/assets/screenshots/light/dashboard.png)

[View all screenshots in Light and Dark themes](https://gi8lino.github.io/keycloak-warden-webui/screenshots/).

## Features

- Manage active bans and inspect decision history.
- Investigate user and administrative security incidents.
- Monitor enforcement and notification deliveries.
- Inspect delivery attempts and retry exhausted deliveries.
- Monitor background workers and perform database maintenance.
- Authenticate using local accounts, Keycloak OIDC, or a trusted proxy.
- Manage administrators and customize the interface with built-in or custom themes.

## Quick start

Start the local Docker Compose demo with Warden, Hookglass, and Web UI:

```sh
make e2e-up
```

Open [http://127.0.0.1:18092/setup](http://127.0.0.1:18092/setup) and create the initial administrator using the demo-only setup token:

```text
development-setup-token-0123456789abcdef
```

For production, generate an independent setup token with `openssl rand -hex 32` (64 hexadecimal ASCII characters; at least 32 bytes required until setup is complete). Reuse Warden’s existing administrator API token exactly. See [Credential lengths and generation](docs/content/configuration.md#credential-lengths-and-generation) for OIDC secrets and other credential requirements. Never reuse demo credentials in production.

Follow the logs or stop the demo:

```sh
make e2e-logs
make e2e-down
```

## Documentation

Full documentation is available at **[gi8lino.github.io/keycloak-warden-webui](https://gi8lino.github.io/keycloak-warden-webui/)**.

- [Getting started](https://gi8lino.github.io/keycloak-warden-webui/getting-started/)
- [Configuration](https://gi8lino.github.io/keycloak-warden-webui/configuration/)
- [Authentication](https://gi8lino.github.io/keycloak-warden-webui/authentication/)
- [Administration](https://gi8lino.github.io/keycloak-warden-webui/administration/)
- [Architecture](https://gi8lino.github.io/keycloak-warden-webui/architecture/)
- [Deployment](https://gi8lino.github.io/keycloak-warden-webui/deployment/)
- [Operations](https://gi8lino.github.io/keycloak-warden-webui/operations/)
- [Themes](https://gi8lino.github.io/keycloak-warden-webui/themes/)
- [Screenshots](https://gi8lino.github.io/keycloak-warden-webui/screenshots/)

## License

Licensed under the [Apache License, Version 2.0](LICENSE).
