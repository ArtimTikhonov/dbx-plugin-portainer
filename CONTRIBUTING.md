# Contributing / Участие в разработке

[English README](README.md) · [Русский README](README-RU.md)

## English

Bug reports and pull requests are welcome. Describe the DBX, plugin and Portainer versions, operating system, environment type, expected behavior and a sanitized error. For changes that introduce new write operations, discuss scope and safety controls in an issue first.

### Development

- Workbench: static HTML/CSS/JavaScript; use only the DBX bridge for backend access.
- Backend: Go standard library and vendored DBX Go SDK; do not modify the SDK locally.
- Default resource access and all MCP tools are read-only. Existing confirmed Docker and stack operations are the only write exceptions.
- Never log credentials or return sensitive raw server responses.

```bash
# From the repository root
gofmt -l backend
(cd backend && go test ./... && go build ./... && go vet ./...)
node --check ui/app.js
node --check ui/stack_ui.js
node --check ui/container_actions.js
node tools/verify-manifest.mjs

# Browser regression, using mock data only
npm install --no-save --no-package-lock --ignore-scripts playwright@1.56.1
npx playwright install chromium --only-shell
node tools/verify-stack-layout.cjs

# Package
python build_windows.py
```

For feature or fix releases, synchronize the manifest and backend version and update both changelogs. Documentation-only changes need not increment the version. The existing CI publishes a new unsigned version only if the release tag is absent.

## Русский

Приветствуются отчёты об ошибках и pull request. Укажите версии DBX, плагина, Portainer, операционную систему, тип окружения, ожидаемое поведение и обезличенный текст ошибки. Новые операции записи сначала обсуждаются в Issue с описанием области и защиты.

### Правила разработки

- Интерфейс: статические HTML/CSS/JavaScript; доступ к backend только через API DBX.
- Backend: стандартная библиотека Go и локальный DBX SDK. Не изменяйте SDK на месте.
- Чтение по умолчанию; MCP всегда только на чтение. Исключения — существующие подтверждённые операции Docker и стеков.
- Не выводите секреты в логи и полные чувствительные ответы сервера.
- Перед отправкой изменений запустите команды проверки выше, включая браузерный тест на искусственных данных.
- Для выпуска изменений синхронизируйте версии манифеста и backend, обновите оба журнала изменений. Для изменений документации версия плагина не повышается.

Подробнее: [AGENTS.md](AGENTS.md) · [SECURITY.md](SECURITY.md).
