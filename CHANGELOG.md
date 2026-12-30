# Changelog

[English](CHANGELOG.md) · [Русский](CHANGELOG-RU.md)

Versions 0.3.1 and later describe this fork; earlier entries summarize the upstream history.

## 0.5.2

- Resolve legacy Swarm container routes using authorized task and node hostnames when container inventory omits NodeName.
- Revalidate exact task/container identity before using this fallback for lifecycle actions. No write retries or client-supplied node targets.
- Show Inspect errors and a retry button instead of leaving container actions indefinitely loading.

## 0.5.1

- Fix expanded Swarm service cards being compressed and their task history clipped instead of scrolling.
- Keep sidebar scroll position when selecting a task or refreshing the current stack; reset on navigation/filter changes.

## 0.5.0

- Add individually confirmed Docker container actions: Start, Stop, Restart, Kill, Pause, Resume and non-force Remove without volume deletion. Buttons follow current inspect state.
- Revalidate the exact container, environment, start time, state and server-supplied Agent node before one write. No automatic retry. Swarm tasks may be replaced by the scheduler.
- Keep actions disabled by default; opt in per connection. HTTPS required, separate unverified TLS test-only opt-in. MCP and Kubernetes remain read-only.

## 0.4.1

- Allow Stack Editor to work with an unverified HTTPS certificate only after explicit, per-connection opt-in (disabled by default). Plain HTTP is still rejected.
- Keep separate redeploy opt-in, scope and revision checks, and display a persistent TLS warning in the editor. This mode is for isolated testing, not production.

## 0.4.0

- Expand Docker Swarm stacks by service and show running and historical tasks, slot, node and update time; fall back to grouped containers when history is unavailable.
- Add managed stack YAML editor with local syntax validation, change preview, original/draft export and explicit redeploy confirmation.
- Require verified HTTPS and connection opt-in for stack updates; preserve server environment, reject stale revisions and Git-managed stacks, disable pruning and automatic retries. MCP remains read-only.

## 0.3.4

- Validate connections with an authenticated, paginated endpoint query instead of probing both version routes.
- Bound the full connection test and connection handshake to 8 seconds, before DBX's 10-second RPC timeout.
- Return safe, specific timeout, DNS and certificate diagnostics without exposing credentials.

## 0.3.3

- Route container inspect, logs and live stats to the correct Portainer Agent node using the server-provided NodeName.
- Refresh stale node routing once on HTTP 404; do not retry permission failures across nodes.
- Show node in Overview, display stopped-container stats limitations and report statistics errors in the panel.

## 0.3.2

- Show authorized Portainer-managed stacks (GET /api/stacks) even when no containers exist.
- Group Compose and Docker Swarm containers and match Swarm services by service ID/name; support the legacy SwarmId association.
- Refresh stack members with the stack list; show a warning if managed stack data is unavailable rather than hiding permission errors.
- Keep all stack/resource requests read-only; no secret fields or raw service specifications returned.

## 0.3.1 (local username/password edition)

- Added explicit password authentication via POST /api/auth and bearer JWT, with one refresh on HTTP 401.
- Kept existing API access token authentication; legacy server status fallback /api/status.
- Password is a DBX secret; no resource writes or credential-bearing error bodies.

## 0.3.0 (upstream)

- Expanded MCP from 9 to 23 tools across 7 toolsets, including server information, environments, managed stacks, Docker resources and Kubernetes resources.
- Declared internal AI and external MCP contributions with read-only permissions.
- Extended logs with literal and RE2 search, case insensitivity, context, stdout/stderr, previous logs, time ranges and UTF-8-safe size limits.
- Added environment snapshots, images, volumes, networks, namespaces, nodes, services, deployments and metrics.
- Added upstream five-platform native builds and unified unsigned release candidates (this fork currently automates Windows x64 only).
- Made `backend/mcp/` reusable with strict parameters, connection binding, annotations and result wrappers. MCP sessions use the latest host lifecycle and reject invalid connection IDs.
- Kept resource operations read-only and omitted sensitive configuration values. DBX >= 0.6.79 required.

## 0.2.3 (upstream)

- Reopen the host connection when the workbench starts or sidecar is recreated.
- Added namespace filtering, Pod/container terminology and the `portainer/namespaces` method.
- Added previous Kubernetes container logs and helpful handling when no previous instance exists.
- Show namespace instead of stack in database connection details.

## 0.2.1 (upstream)

- Added Kubernetes environment discovery, Pod containers, namespace groups, inspect, logs and database discovery with Service DNS.
- Introduced compact Kubernetes container IDs shared by UI and MCP.
- Added Kubernetes log parameters with a 512 KiB cap, inspect metadata, restart counts and health state.
- Integrated Kubernetes metrics and resource-limit percentages; Docker behavior remained unchanged.

## 0.2.0 (upstream)

- Introduced 9 read-only MCP tools for overview, environments, stacks, containers, databases, inspect, logs and stats.
- Added dependency-free reusable `backend/mcp/` support; name or ID lookup with ambiguity detection.
- Added bounded log queries; shared existing workbench handlers with MCP.

## 0.1.0 (upstream)

- Initial Portainer endpoint and container browsing, Compose grouping and health badges.
- Database detection and connection parameter suggestions; logs, stats and inspect panels.
- Docker multiplexed log decoding and read-only GET operations.
