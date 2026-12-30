# 更新日志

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

## 0.3.0

### 主要更新

- 将插件 MCP 工具从 9 个扩展到 23 个，按 7 个 toolsets 分组，覆盖服务器信息、环境详情、Portainer 托管堆栈、Docker 引擎资源与 Kubernetes 资源
- 新增 Manifest `mcp` contribution，同时启用内置 AI 与外部 `dbx` MCP 工具；每个工具均声明只读权限，并可在 DBX MCP 工具栏中按工具集配置
- 日志工具支持字面搜索、RE2 正则、忽略大小写、上下文行、stdout/stderr、previous、时间范围与 UTF-8 安全字节上限
- 增加环境快照、Docker images / volumes / networks，以及 Kubernetes namespaces / nodes / services / deployments / metrics 只读查询
- Kubernetes 环境支持命名空间筛选、Pod 内容器、当前与上一轮容器日志、inspector 信息及 metrics 统计

### 发布与安全

- 新增五平台原生构建与统一发布：`windows-x64`、`darwin-x64`、`darwin-arm64`、`linux-x64`、`linux-arm64`；Release 统一提供未签名 `.dbxp`、`.artifact.json` 与 `release-candidates.json`
- `backend/mcp/` 升级为可复用的通用工具层：严格参数解析、连接 ID 绑定、只读 annotations 与 MCP 结果封装
- 每次 MCP 调用按宿主最新 `lifecycle` 重建会话，支持 token 轮换与宿主隧道地址变化；stale、空白或显式无效的 `connectionId` 不会回退到其他连接
- 所有 Portainer 请求保持 GET-only；结果采用白名单脱敏，不返回 Compose 内容、环境变量值、Webhook、Git 凭据、TLS、EdgeKey 与访问策略
- 使用 MCP 功能需要 DBX `>=0.6.79`

## 0.2.3

- 修复工作台打开或插件进程重建后 `Portainer connection is not established` 错误：启动时通过宿主 `host.reopenConnection` 重新建立 sidecar 会话
- Kubernetes 环境新增专属 namespace 筛选器，可一次查看全部命名空间或只看指定 namespace 的 Pod 内容器
- Kubernetes 视图改为显示 namespace / Pod 内容器，列表、徽章和统计文案不再沿用 Docker 堆栈语义
- 新增 `portainer/namespaces` 方法；`portainer/containers`、`portainer/stacks`、`portainer/databases` 支持 `namespace` 参数
- Kubernetes 日志新增「上一轮容器日志」开关，便于排查 CrashLoopBackOff / OOMKilled 等重启问题；没有上一轮实例时返回友好提示而不是 HTTP 400
- 数据库连接面板在 Kubernetes 环境下显示 Namespace 而非 Stack

## 0.2.1

- 新增 Kubernetes 环境支持：Portainer 的 Docker 与 Kubernetes（`Type=5`）端点现在自动识别，分别调用对应的只读 API
- Kubernetes 端点支持：列出 Pod 内容器、按命名空间分组、查看容器详情、读取容器日志、识别数据库容器并生成集群内 Service DNS
- Kubernetes 容器 ID 使用可解码的紧凑编码（namespace / pod / container），UI 与 MCP 均可直接复用
- 日志面板支持 Kubernetes `tailLines` / `timestamps` / `sinceSeconds` / `sinceTime` 参数，并保持 512 KiB 体积上限
- 检查面板增加命名空间、Pod、容器、节点、重启次数与健康状态；环境变量仍只返回名称
- 统计面板接入 Kubernetes metrics API；有 resource limits 时按 limit 计算 CPU / 内存百分比，无 CPU limit 时按单核基准展示
- 统计、数据库发现、堆栈与 MCP 工具全部复用同一套 endpoint 类型路由，Docker 环境行为保持不变

## 0.2.0

- 新增 MCP 工具层：插件现在实现 DBX 的 `mcp/tools` 与 `mcp/call` 协议，向 AI 客户端暴露 9 个只读工具
- 新增通用 MCP 支撑包 `backend/mcp/`（零依赖、与业务无关，可整目录复用到其他 DBX 插件）
- 工具清单：`portainer_overview`、`portainer_list_environments`、`portainer_list_stacks`、`portainer_list_containers`、`portainer_find_containers`、`portainer_find_databases`、`portainer_inspect_container`、`portainer_container_logs`、`portainer_container_stats`
- 容器参数支持按名字或 ID 定位（模糊匹配会在歧义时报错并列出候选）
- 日志工具支持范围、行数、时间戳与关键字过滤，并限制返回体积
- 全部工具复用工作台已有的 sidecar 方法，UI 与 AI 的行为不会分叉

## 0.1.0

首个版本。

- 连接 Portainer 实例并列出环境（endpoint）与容器
- 堆栈视图：按 `com.docker.compose.project` 分组，显示运行数与服务数
- 容器状态徽章：healthy / unhealthy / starting / running / exited
- 数据库容器识别，覆盖 MySQL、MariaDB、Percona、TiDB、PostgreSQL、Redis / Valkey、MongoDB、Elasticsearch / OpenSearch、ClickHouse、Neo4j、MinIO、SQL Server、Oracle、Kingbase、达梦、Nacos
- 连接参数推导：从端口映射生成 host / port / 类型，可在 DBX 中直接建连
- 日志面板：自动刷新、自动换行、时间戳、获取范围、搜索、行数、下载、复制、复制所选行、取消选择
- 统计面板：CPU、内存、网络 I/O、块设备 I/O、PID
- 检查面板：镜像、状态、重启策略、端口、挂载、网络、环境变量名
- Docker 日志多路复用帧解码
- 只读实现：全部为 GET 请求
