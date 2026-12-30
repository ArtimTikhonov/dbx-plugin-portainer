<div align="center">
  <img src="assets/plugin.svg" width="76" height="76" alt="Portainer plugin icon">

  <h1>Portainer for DBX</h1>

  <p>Manage Docker, Swarm and Kubernetes environments directly from your database workspace.</p>

  <p>
    <a href="https://github.com/ArtimTikhonov/dbx-plugin-portainer/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/ArtimTikhonov/dbx-plugin-portainer?label=release&color=13a8e0"></a>
    <a href="https://github.com/ArtimTikhonov/dbx-plugin-portainer/actions/workflows/windows.yml"><img alt="Windows build" src="https://github.com/ArtimTikhonov/dbx-plugin-portainer/actions/workflows/windows.yml/badge.svg"></a>
    <a href="LICENSE"><img alt="Apache-2.0 license" src="https://img.shields.io/badge/license-Apache--2.0-64748b"></a>
    <img alt="Windows x64" src="https://img.shields.io/badge/platform-Windows%20x64-2563eb">
  </p>

  <p><strong>English</strong> · <a href="README-RU.md">Русский</a></p>
  <p><a href="https://github.com/ArtimTikhonov/dbx-plugin-portainer/releases/latest"><strong>Download .dbxp</strong></a> · <a href="#getting-started">Installation</a> · <a href="CHANGELOG.md">Changelog</a> · <a href="https://github.com/ArtimTikhonov/dbx-plugin-portainer/issues">Issues</a></p>
</div>

## Overview

An independent extension for [DBX](https://dbxio.com) that connects to an existing [Portainer](https://www.portainer.io/) server. Browse workloads and logs, discover databases, operate containers and edit managed Docker stacks without leaving DBX.

This fork of [summery-yk/dbx-plugin-portainer](https://github.com/summery-yk/dbx-plugin-portainer) adds username/password authentication, legacy Portainer compatibility work, extended Swarm navigation, a YAML editor and container lifecycle controls. It is not an official DBX or Portainer release.

## Features

| Area | Capabilities |
| --- | --- |
| Authentication | API access token or username/password via JWT; password stored in DBX's secret store |
| Environments | Docker, Portainer Agent and Kubernetes environment discovery |
| Stacks and services | Managed stacks, Compose projects and Swarm services with expandable task history, state, node, slot and update time |
| Container controls | Start, Stop, Restart, Kill, Pause, Resume and non-force Remove; explicit confirmation and separate opt-in |
| Stack YAML | Edit an existing managed Docker stack, highlight YAML syntax, preview changes, export original/draft and explicitly redeploy |
| Observability | Inspect, logs, resource stats, health badges, timestamps, search, copy and export |
| Database discovery | Suggested DBX connection parameters for recognized services including PostgreSQL, Redis, SQL Server, MySQL, MongoDB, ClickHouse and others |
| Kubernetes | Namespace filters, Pod containers, current/previous logs and metrics when exposed by the cluster |
| AI / MCP | 23 read-only tools across 7 toolsets; see the [MCP reference](docs/MCP.md) |

The interface defaults to **read-only**. Docker lifecycle operations and stack redeploy are separate connection-level opt-ins; MCP and Kubernetes remain read-only.

## Getting started

### Requirements

- DBX **0.6.79 or newer** (manifest requirement).
- Windows x64 for the downloadable build produced by this repository.
- An accessible Portainer instance and permissions for the resources you need.
- HTTPS with a trusted certificate for normal use.

The fork includes targeted compatibility changes for Portainer **1.23.0**, including JWT login and Swarm routing. Automated tests use mock servers and a browser fixture; compatibility with every deployment and version is not guaranteed.

### Install or update

1. Download the Windows x64 `.dbxp` from [Releases](https://github.com/ArtimTikhonov/dbx-plugin-portainer/releases/latest).
2. In DBX, open **Plugin Center → Settings → Third-party developer options**.
3. If you are authorized to install unsigned development packages, enable the relevant manual-install option.
4. Install the downloaded `.dbxp` and reopen the Portainer connection.
5. Back up your configuration before upgrading. The original plugin ID is retained, so the fork and the official package are not separate installations.

> **Security:** packages from this repository are unsigned native code. Only install a build you trust and follow your organization's software approval policy. This is not a DBX Store-signed package.

### Connect to Portainer

Open **New connection → Portainer**, then configure the following:

| Setting | Value |
| --- | --- |
| Protocol | `https` |
| Host | Portainer hostname or IP, without the URL scheme |
| Port | Actual HTTPS port exposed by your server |
| Authentication | **API access token** or **Username / password (JWT)** |
| Username / password | Your Portainer account, particularly useful on older servers |
| Verify TLS certificate | On (recommended) |

Click **Test**, save and connect. Passwords and tokens must be entered in the designated secret fields. A password is exchanged for a JWT using `/api/auth`; a rejected JWT can be refreshed once on HTTP 401.

## Usage

### Browse a stack

Open **Stacks / Namespaces → stack → service**. Each service expands into current and historical Swarm tasks. Use the scrollable sidebar to switch between tasks. Existing containers can be opened in **Overview**, **Logs**, **Inspect** and **Stats**.

If the server cannot provide task history, the plugin falls back to grouping containers it can access. Deleted task containers cannot provide live container details.

### Control a container

1. Enable **Allow container actions** in the connection settings and reconnect.
2. Choose a Docker container and open **Overview**.
3. Select the action and review the confirmation.

| Start / Resume | Stop / Pause | Restart | Kill | Remove |
| --- | --- | --- | --- | --- |
| Start or resume an eligible container | Gracefully stop or pause a running container | Restart a running container | Immediately terminate a running container | Remove an eligible stopped container |

Kill and Remove require typing the container name. Remove does not force-stop the container or remove volumes. Swarm may replace a stopped or removed task automatically. Actions can interrupt services.

### Edit a stack

1. Enable **Allow stack update / redeploy** in the connection settings and reconnect.
2. Open a Portainer-managed Docker stack and select **Stack Editor**.
3. Download the original YAML, edit the draft, validate syntax and review the change preview.
4. Acknowledge the backup, type the stack name and select **Update stack / redeploy**.

The editor preserves server-side environment variables, does not prune services, and does not edit Git-managed stacks. Local validation checks YAML syntax; full Compose validation and deployment are handled by Portainer. The revision check is best-effort, not an atomic lock. Deployment may restart workloads.

If an action or deployment has an uncertain result, check the server before trying again. Neither operation is automatically retried.

### TLS and permissions

Verified HTTPS is the default for sensitive operations. For isolated test environments only, the connection has separate **Allow unverified TLS for Stack Editor** and **Allow unverified TLS for container actions** switches. These require HTTPS even when certificate verification is disabled.

Do not use unverified TLS in production: server identity is not authenticated and credentials or YAML can be intercepted or modified. See [Security](SECURITY.md).

Every API request is also subject to the permissions of the Portainer account. The plugin does not grant extra access or bypass server-side authorization.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| Plugin Center rejects the file | This release is unsigned. Use only an authorized manual installation or build the source yourself. |
| Authentication fails | Host, actual port, protocol, auth method and account permissions. Use JWT login when access tokens are unavailable. |
| Stack Editor says verified TLS is required | Configure a trusted server certificate and keep TLS verification enabled. In an isolated test environment the explicit Stack Editor TLS override must be saved, then reconnect. |
| Stack Editor is read-only | Enable stack updates; verify the stack is managed by Portainer, not Git or an external Compose project. |
| Container actions are greyed out | Enable the separate action opt-in, reconnect, and wait for Inspect. Some actions are unavailable for the current state. |
| Inspect fails on a Swarm task | Use **Retry Inspect** and check the Agent/manager route, node and server permissions. Tasks whose containers no longer exist cannot be inspected. |
| Stats are unavailable | Stopped containers have no live metrics; Kubernetes needs a working metrics API. |

Do not share passwords, tokens, production YAML, private registry URLs or internal infrastructure identifiers in public issues.

## Build from source

Requires Go 1.22+, Python 3.9+ and (for JS/manifest checks) Node.js.

```bash
git clone https://github.com/ArtimTikhonov/dbx-plugin-portainer.git
cd dbx-plugin-portainer
python build_windows.py
```

The script tests and vets the Go backend, checks the JavaScript and manifest when Node is present, and produces an unsigned Windows x64 package under `dist/`. The DBX Go SDK is vendored; Go builds do not require fetching external modules.

CI additionally runs a Chromium regression test with a simulated DBX bridge and 40 Swarm tasks. See [Contributing](CONTRIBUTING.md) for development and test commands.

## Architecture

```text
DBX host → sandboxed workbench (HTML/CSS/JS)
         → JSON-RPC sidecar (Go)
         → authenticated Portainer REST API
         → Docker / Swarm / Kubernetes
```

| Path | Purpose |
| --- | --- |
| `manifest.json` | Connection provider, workbench, MCP and context-menu contracts |
| `ui/` | Workbench, stack and container controls |
| `backend/` | Session lifecycle, routing, resources, logs, stack editor and actions |
| `backend/mcp/` | Read-only tools, arguments and result wrappers |
| `backend/third_party/` | Vendored official DBX Go SDK |
| `tools/` | Manifest verification and browser regression |
| `build_windows.py` | Windows x64 package builder |

## Project

- [Changelog](CHANGELOG.md) · [Русский журнал изменений](CHANGELOG-RU.md)
- [MCP tools](docs/MCP.md)
- [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)
- [Apache License 2.0](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)

Original project: [summery-yk/dbx-plugin-portainer](https://github.com/summery-yk/dbx-plugin-portainer). The original license and attribution are retained. DBX and Portainer are the respective projects of their owners.
