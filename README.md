# Warden Web UI

<p align="center">
  <img src="web/static/assets/warden-webui.svg" alt="Warden Web UI" width="200" />
</p>

Use the Web UI to manage IP bans in [Keycloak Warden](https://github.com/gi8lino/keycloak-warden), investigate incidents and retry failed deliveries. You can also check background workers and run database maintenance.

Ban search, unified activity and system status require the Warden management API. See [local development with an unreleased Warden build](docs/content/getting-started.md#testing-an-unreleased-warden-build).

Administrators can sign in with a local account, Keycloak OIDC or a trusted proxy.

The Web UI calls Warden’s administrative API from the server, so the API token stays out of the browser. It stores accounts, sessions and preferences in a separate SQLite database.

## Screenshots

![Warden Web UI dashboard](docs/assets/screenshots/light/dashboard.png)

[View all screenshots in Light and Dark themes](https://gi8lino.github.io/keycloak-warden-webui/screenshots/).

## Quick start

Start the local Docker Compose demo with Warden, Hookglass, and Web UI:

```sh
make e2e-up
```

Open [http://127.0.0.1:18092/setup](http://127.0.0.1:18092/setup) and create the initial administrator using the demo-only setup token:

```text
development-setup-token-0123456789abcdef
```

Never reuse demo credentials in production. Generate a setup token with `openssl rand -hex 32`. This produces 64 hexadecimal characters and meets the 32-byte minimum required until setup is complete.

For the administrator API token, use the exact value configured in Warden. See [Credential lengths and generation](docs/content/configuration.md#credential-lengths-and-generation) for OIDC secrets and other credential requirements.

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
