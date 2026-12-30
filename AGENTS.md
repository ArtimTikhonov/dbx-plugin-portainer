# Repository instructions / Правила репозитория

See [CONTRIBUTING.md](CONTRIBUTING.md) for build and test commands.

## Structure

- `manifest.json`: runtime contract; validate with `tools/verify-manifest.mjs`. Manifest v1 does not accept unknown fields.
- `dbx-plugin.toml`: packaging contract; `[package].include` controls package directories.
- `ui/`: sandboxed static HTML/CSS/JS, communicate exclusively through `window.dbxPlugin`.
- `backend/`: Go sidecar, use Go standard library and the locally vendored official DBX SDK only.
- `backend/third_party/dbx-plugin-sdk/`: keep aligned with upstream unchanged (Apache-2.0).

## Required

1. Read-only by default. Resource queries use GET; password authentication is limited to POST /api/auth. Issue #1 approved explicitly enabled and confirmed PUT /api/stacks/{id}?endpointId=... only. Issue #2 approved individually enabled and confirmed Docker lifecycle actions POST start/stop/restart/kill/pause/unpause and non-force DELETE without volume removal. MCP remains read-only. Discuss any new write operation in an issue before implementation.
2. API tokens and passwords must use secret bindings, never config, logs, events or error messages.
3. Do not add Go dependencies beyond the official local SDK.
4. Before committing code changes, run gofmt, Go tests/build/vet, relevant Node syntax checks, manifest verification, and browser regression where relevant. See CI and CONTRIBUTING.
5. Increment manifest/backend version in sync for functionality changes; update both changelogs. Documentation-only changes do not require a release increment.

## Русский

1. По умолчанию только чтение. Существующие согласованные операции Issue #1 и Issue #2 ограничены перечисленными выше действиями, явными разрешениями и подтверждениями. MCP всегда только для чтения. Новые операции записи предварительно обсуждаются в Issue.
2. Токены и пароли хранятся в secret binding, не в config, логах, событиях или сообщениях ошибок.
3. Go-зависимости не добавляются, официальный SDK сохраняется без изменений.
4. Перед изменениями кода — gofmt, тесты, сборка, go vet, проверки JS/манифеста и браузерный тест при необходимости.
5. Для функциональных изменений синхронизируйте версии и оба журнала изменений. Документация не требует новой версии.
