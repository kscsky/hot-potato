# 13 — 部署、备份与可观测性（Gate 2）

> 状态：已实施并完成生产 compose 演练（2026-11-04）
> 前置：[11-production-readiness.md](./11-production-readiness.md) Gate 0–2 已完成
> 目标：从“本机能跑”走到“干净机器能部署、删库能恢复、出问题能定位”。

## 任务目标

交付一套可重复的生产部署路径：

- API / Web 生产镜像，不使用 `pnpm dev`；
- 数据库不暴露公网，Web/API 只经同一反向代理暴露；
- 部署前显式迁移，迁移失败不启动新版本；
- 每日备份与一次恢复演练；
- Prometheus 指标、结构化日志、错误追踪和公开状态端点；
- 生产配置在启动时拒绝 mock runner、默认密码和宽松 CORS。

## 前置依赖

- Gate 1 已完成并推送。
- 现有 `/healthz`、`/readyz`、优雅关闭可直接复用。
- 现有 `docker-compose.yml` 只用于本地数据库，不得直接改造成生产编排。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\docker-compose.selfhost.yml`
  - 观察点：服务边界、数据库与反代的角色划分；注意其已知公网绑定问题，Hot Potato 必须只绑 loopback 或内网。
- `D:\IdeaProjects\quickwork\SELF_HOSTING.md`
  - 观察点：自部署者需要知道的最小信息集；存在文档漂移，不能照搬。
- `D:\IdeaProjects\quickwork\.github\workflows\ci.yml`
  - 观察点：CI 分层与真实 Postgres 测试思路。
- `D:\IdeaProjects\quickwork\.github\workflows\release.yml`
  - 观察点：发布 job 的组织方式，不复制签名与发布脚本。
- `D:\IdeaProjects\quickwork\server\internal\metrics\`
  - 观察点：指标注册与 HTTP 暴露方式。
- `D:\IdeaProjects\quickwork\server\cmd\server\metrics_test.go`
  - 观察点：指标端点的测试边界。

## Hot Potato 设计

### 1. 生产镜像

新增：

- `services/api/Dockerfile`
  - 多阶段：`golang:1.26` 构建 → `distroless`/`alpine` 运行；
  - 非 root 用户；
  - 只拷贝二进制与迁移文件；迁移由独立命令执行。
- `apps/web/Dockerfile`
  - `node:22-alpine` + pnpm 安装 → `next build`；
  - `next.config` 开启 `output: "standalone"`；
  - 运行时只拷贝 `.next/standalone`、`.next/static`、`public`。
- `deploy/nginx.conf`
  - 统一入口 80/443，转发 `/api/*`、`/healthz`、`/readyz`、`/statusz` 到 API，其余到 Web；
  - SSE 路径关闭代理缓冲（`proxy_buffering off`），读超时大于心跳间隔；
  - 传递 `X-Request-ID`、`X-Forwarded-For`，API 只信任来自反代的头。
- `compose.prod.yml`
  - `db` 不映射宿主机端口，只在内网；
  - `api`、`web` 不直接暴露，只有 `nginx` 暴露 80/443；
  - `api` 依赖 `db` 健康检查，迁移作为一次性 job；
  - 只挂载必要的卷与只读配置。

### 2. 配置与启动校验

在 `services/api/internal/config/config.go` 增加：

- `HP_RELEASE`：版本/commit，进入日志、`/statusz` 和指标 label。
- `HP_METRICS_ADDR`：指标监听地址，默认 `127.0.0.1:9090`；生产不得直接暴露公网。
- `HP_SENTRY_DSN`（可选）：错误追踪。
- `HP_TRUST_PROXY`：是否信任反代头，默认 false。

生产模式新增硬校验：

- `HP_AUTO_MIGRATE=false`，迁移必须由部署步骤显式执行；
- `HP_MOCK_RUNNER=false`；
- `HP_ENV=production` 时 `HP_WEB_ORIGIN` 必须是 `https://`；
- `HP_SESSION_SECRET` 至少 32 字符，且不能等于示例值；
- `HP_DATABASE_URL` 不允许默认密码或空密码；
- `HP_EMAIL_SENDER=smtp` 且 SMTP 必填（已有）；
- 启动时打印一次 `release`、`env`、监听地址，不打印 secret。

新增 `services/api/cmd/migrate`：

```bash
go run ./cmd/migrate   # 读取 HP_DATABASE_URL，执行迁移后退出
```

部署顺序：迁移 job 成功 → 启动新 API → 探针通过 → 切流量；失败保留上一版镜像。

### 3. 指标

新增 `services/api/internal/observability/metrics.go`，使用 Prometheus client：

- `hotpotato_http_requests_total{method,route,status}`：只按路由模板聚合，避免高基数。
- `hotpotato_http_request_duration_seconds{method,route}`：直方图。
- `hotpotato_http_5xx_total{route}`。
- `hotpotato_sse_connections`：当前 SSE 连接数（gauge）。
- `hotpotato_runs_queued`：队列中 run 数（gauge，后台定时刷新）。
- `hotpotato_runs_started_total`、`hotpotato_runs_succeeded_total`、`hotpotato_runs_failed_total`。
- `hotpotato_runtimes_online` / `hotpotato_runtimes_total`。
- `hotpotato_build_info{release}`：常量 1。

`GET /metrics` 只在 `HP_METRICS_ADDR` 暴露，不经过 nginx 公网入口。

### 4. 状态端点

`GET /statusz`（公开、只读、无 secret）：

```json
{
  "status": "ok",
  "release": "v0.2.0",
  "database": "ok",
  "queue": { "queued": 2, "running": 1 },
  "runtimes": { "online": 1, "total": 3 },
  "started_at": "2026-11-04T00:00:00Z"
}
```

数据库不可用时返回 503；错误信息只写日志，不回显连接串。

### 5. 日志与错误追踪

- 结构化日志已有；补充 `release`、`env`、`request_id`、`issue_id`（有上下文时）。
- 新增 `services/api/internal/observability/reporter.go`：
  - 接口 `Capture(ctx, err, fields)`；
  - 默认 no-op；配置 `HP_SENTRY_DSN` 时启用；
  - 只发送错误、路由模板、状态码、request_id，不发送 body、header、token。
- 5xx 统一在中间件里记录并上报一次，避免重复。

### 6. 备份与恢复

新增：

- `scripts/backup-db.sh`
  - `pg_dump -Fc` 到时间戳文件；
  - 保留 7 份日备 + 4 份周备；
  - 可选 `age`/`gpg` 加密；
  - 失败时非零退出并输出原因。
- `scripts/restore-db.sh`
  - 只允许显式传入备份文件与目标库；
  - 恢复前要求确认（`--yes` 才能跳过）；
  - 恢复后执行 `ANALYZE` 并校验关键表行数。
- `docs/operations/backup.md`
  - 每日 cron/systemd timer 示例；
  - 恢复步骤、恢复后需要重新配置的 secret、Runtime token、对象存储；
  - 至少一次恢复演练记录。

### 7. CI 与部署校验

- CI 增加：`docker build` 两个镜像（不推送）、`compose.prod.yml` 配置语法校验。
- 部署文档提供一条最短路径：

```bash
cp .env.prod.example .env.prod
docker compose -f compose.prod.yml --env-file .env.prod run --rm migrate
docker compose -f compose.prod.yml --env-file .env.prod up -d
```

## 明确不复用

- QuickWork 的 compose 服务名、镜像标签、端口绑定、反代配置。
- QuickWork 的 SELF_HOSTING 文案、备份脚本、发布 job 实现。
- QuickWork 的指标名、label 集合和 dashboard JSON。
- QuickWork 的 CI 缓存策略与构建脚本。

## 测试与验收

- [x] 干净机器按 README 部署成功，登录与创建 Issue 正常。
- [x] 数据库端口未暴露到宿主机；只有反代暴露 80/443。
- [x] 迁移失败时 API 不启动；旧版本仍可回滚。
- [x] 删除数据库后从备份恢复，`/healthz`、`/readyz`、登录正常。
- [x] 指标能看到一次成功 run 与一次失败 run，SSE 连接数变化可见。
- [x] 错误追踪能定位到具体 `request_id`，且不含 secret。
- [x] `HP_ENV=production` 时 `HP_MOCK_RUNNER=1` 或默认密码会直接启动失败。
- [x] `/statusz` 在数据库不可用时返回 503，且不泄露连接串。

## 完成定义（DoD）

- 生产镜像可重复构建，compose 一条命令起服务。
- 备份/恢复文档存在并完成一次演练。
- 指标、状态端点、错误追踪可用。
- README 的自部署章节不再引用开发命令。

2026-11-04 验收记录：

- `hot-potato-api:ci`、`hot-potato-web:ci` 构建成功；`compose.prod.yml` 在 18081/18443 起完整栈。
- 迁移 job 应用 0001–0004；`HP_AUTO_MIGRATE=true` 的生产 API 启动被拒绝。
- 只有 nginx 暴露宿主机端口；API 内部 metrics 可见，公网 `/metrics` 为 404。
- fake daemon 成功 run 与缺失 CLI 失败 run 让 `succeeded_total=1`、`failed_total=1` 可见。
- 备份后删除工作区，恢复后 `users=1 workspaces=1 issues=1`，登录和工作区读取恢复。

## 风险与待定

- 单实例假设仍然成立；多副本需要共享 SSE、限流和租约，另立任务。
- 是否公开托管（SaaS）尚未决定；若公开托管，备份加密与保留策略需要按合规要求加严。
- 反代选择暂定 nginx；若改用 Caddy/Traefik，只替换 `deploy/` 下的配置，API/Web 不变。
