# MCP tools / Инструменты MCP

[English README](../README.md) · [Русский README](../README-RU.md)

The plugin registers **23 read-only tools in 7 groups**. It relies on DBX for tool visibility, authorization and connection binding. Enable the tools in the installed plugin's AI/MCP settings and allow the relevant connection. An external MCP client uses DBX's external MCP server; host naming/prefixes depend on DBX. The manifest and registered implementations are authoritative.

Плагин предоставляет **23 инструмента только для чтения в 7 группах**. Видимость, разрешения и привязку подключения контролирует DBX. Включите нужные инструменты установленного плагина в настройках AI/MCP и разрешите соответствующее подключение. Внешние клиенты используют MCP-сервер DBX; префиксы определяет хост. Источник истины — манифест и зарегистрированные обработчики.

| Group / Группа | Tool | Purpose / Назначение |
| --- | --- | --- |
| Environment | `portainer_system_info` | Server identity / Версия и сведения о сервере |
| | `portainer_list_environments` | Available environments / Доступные окружения |
| | `portainer_inspect_environment` | Environment details / Подробности окружения |
| | `portainer_overview` | Resource overview / Обзор ресурсов |
| Stacks | `portainer_list_stacks` | Grouped stacks and namespaces / Группы стеков и namespace |
| | `portainer_list_portainer_stacks` | Managed stacks / Управляемые стеки |
| | `portainer_inspect_portainer_stack` | Safe managed stack metadata / Метаданные стека |
| Containers | `portainer_list_containers` | List containers / Список контейнеров |
| | `portainer_find_containers` | Search by name or ID / Поиск по имени или ID |
| | `portainer_inspect_container` | Inspect metadata / Подробности контейнера |
| Logs & stats | `portainer_container_logs` | Bounded log retrieval / Ограниченная выборка логов |
| | `portainer_container_stats` | Resource sample / Снимок метрик |
| Databases | `portainer_find_databases` | Connection suggestions / Параметры подключения к БД |
| Docker resources | `portainer_docker_info` | Engine information / Сведения о Docker |
| | `portainer_list_images` | Images / Образы |
| | `portainer_list_volumes` | Volumes / Тома |
| | `portainer_list_networks` | Networks / Сети |
| Kubernetes | `portainer_list_kubernetes_namespaces` | Namespaces / Пространства имён |
| | `portainer_list_kubernetes_nodes` | Nodes / Узлы |
| | `portainer_list_kubernetes_services` | Services / Сервисы |
| | `portainer_list_kubernetes_deployments` | Deployments / Развёртывания |
| | `portainer_list_kubernetes_node_metrics` | Node CPU and memory / Метрики узлов |
| | `portainer_list_kubernetes_pod_metrics` | Pod CPU and memory / Метрики Pod |

## Safety and limits / Безопасность и ограничения

- Resource results use safe field allowlists; environment variable values, Compose source, credentials and raw sensitive configuration are not exposed by MCP.
- Logs are bounded but may themselves contain application secrets. Share log queries and output only with approved clients.
- No deployment, container lifecycle action, terminal or arbitrary write is exposed through MCP.
- Metrics depend on the server's available API and account permissions. Container lookups do not guess when names are ambiguous.

- Результаты ресурсов ограничены разрешёнными полями: значения переменных окружения, Compose YAML, учётные данные и чувствительные настройки не выдаются через MCP.
- Логи ограничены по объёму, но сами могут содержать секреты приложения. Передавайте их только разрешённым клиентам.
- MCP не предоставляет redeploy, управление контейнерами, терминал или произвольные операции записи.
- Метрики зависят от API и прав сервера. При неоднозначном имени контейнера инструмент не угадывает нужный.

Implementation / Реализация: [manifest.json](../manifest.json), [backend/mcptools.go](../backend/mcptools.go), [backend/mcp_tools_resources.go](../backend/mcp_tools_resources.go), [backend/mcp/](../backend/mcp/).
