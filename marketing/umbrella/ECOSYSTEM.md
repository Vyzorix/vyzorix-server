## The Vyzorix ecosystem

Vyzorix is a self-hosted control plane for the Android phones you own: enrol a small estate,
run signed commands, stream telemetry and alerts, and ship apps through an ARM64 build pipeline.

| Repository | What it does |
|:--|:--|
| [`vyzorix-server`](https://github.com/Vyzorix/vyzorix-server) | Server, REST + GraphQL API, web console, API client and UI kit. |
| [`vyzorix-cli`](https://github.com/Vyzorix/vyzorix-cli) | The `vyzorix` command: login, deploy, secrets, logs. |
| [`vyzorix-spec`](https://github.com/Vyzorix/vyzorix-spec) | The `vyzorix.toml` manifest specification. |
| [`vyzorix-builder`](https://github.com/Vyzorix/vyzorix-builder) | Cross-compiles ARM64 artifacts and publishes them to an OCI registry. |
| [`vyzorix-android`](https://github.com/Vyzorix/vyzorix-android) | The Android agent, device runtime and app container. |

Start with the [platform overview](https://github.com/Vyzorix/vyzorix-server/blob/main/DOCUMENTATION/VYZORIX_PLATFORM_OVERVIEW.md)
and the [documentation index](https://github.com/Vyzorix/vyzorix-server/blob/main/DOCUMENTATION/README.md).
Licensed under GPL-3.0.
