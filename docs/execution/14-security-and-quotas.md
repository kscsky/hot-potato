# 14 — 安全、运行时与配额（Gate 3）

> 状态：已实施并验收（2026-11-04）
> 前置：[13-deployment-and-observability.md](./13-deployment-and-observability.md) 至少完成配置校验与状态端点
> 目标：Runtime token 可轮换可撤销、日志不含 secret、配额失败有稳定错误码、失败不无限重试。

## 任务目标

把“能执行”收紧为“可控执行”：

- Runtime token 只显示一次，可轮换、可撤销；
- API 与 daemon 双层脱敏，恶意输出不能注入 secret；
- 运行日志有单次上限与保留期限；
- 每个 workspace 有活跃 Run、Agent 并发、每日任务数限制；
- daemon 退出/租约过期不会无限重试或重复执行；
- 服务器不能下发任意可执行文件或参数；
- 危险自动批准默认关闭，开启时有明确提示。

## 前置依赖

- 10 的 Runtime / run 协议与 13 的生产部署。
- 现有 `services/api/internal/service/execution.go` 的参数校验与租约逻辑。
- 现有 `services/daemon/internal/redact/` 与 `process/`。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\middleware\ratelimit.go`
  - 观察点：限流维度与超限响应语义。
- `D:\IdeaProjects\quickwork\server\internal\middleware\plugin_ratelimit.go`
  - 观察点：按 key 限流的实现边界。
- `D:\IdeaProjects\quickwork\server\internal\daemon\`
  - 观察点：daemon 身份校验、租约与心跳的职责划分。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\auth-tokens.mdx`
  - 观察点：token 只显示一次、撤销与轮换的用户语义。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\security-model.mdx`
  - 观察点：权限边界与最小权限原则。

不复制其 token 格式、表结构、错误文案、限流实现和 UI。

## Hot Potato 设计

### 1. Runtime token 轮换与撤销

现状：`runtimes` 已有 `token_hash`、`revoked_at`，创建时返回一次明文 token。

新增：

- 迁移 `0005_runtime_token_rotation.sql`：
  - `runtimes.token_prefix text NOT NULL DEFAULT ''`（展示用，如 `hp_abc1…`）；
  - `runtimes.last_rotated_at timestamptz`；
  - `runtimes.revoked_at` 已有，补索引。
- API：
  - `POST /api/workspaces/{ws}/runtimes/{id}/rotate` → 返回新 token 一次，旧 token 立即失效；
  - `POST /api/workspaces/{ws}/runtimes/{id}/revoke` → 设置 `revoked_at`，daemon 鉴权立即拒绝；
  - `GET /api/workspaces/{ws}/runtimes` 只返回 `token_prefix`、状态、最后在线时间，永不返回明文。
- daemon 鉴权：`RuntimeByTokenHash` 增加 `revoked_at IS NULL` 条件；撤销后返回 401，daemon 停止轮询并提示重新配置。
- UI：`apps/web/src/app/w/[workspace]/runtimes/page.tsx`
  - 每行显示 token 前缀与“轮换/撤销”；
  - 轮换后弹窗只显示一次新 token，提供复制按钮；
  - 撤销需二次确认，并提示在线 daemon 会立即离线。

错误码：

- `runtime_not_found`、`runtime_revoked`、`runtime_token_invalid`。

### 2. 日志脱敏

两层：

- daemon 侧：`services/daemon/internal/redact/` 在读取 stdout/stderr 后立即脱敏。
- API 侧：`services/api/internal/redact/` 在 `AppendEvents` 入库前再次脱敏（daemon 可能是旧版本或恶意）。

规则：

- `Authorization: Bearer <token>`、`Bearer <token>`；
- `sk-*`、`ghp_*`、`github_pat_*`、`xoxb-*`；
- `HP_SESSION_SECRET`、`HP_DATABASE_URL`、`postgres://...`、`redis://...`；
- 绝对用户路径：`C:\Users\<name>`、`/Users/<name>`、`/home/<name>`；
- 平台 token 字段 `runtime_token`、`api_key`、`password`、`secret`。

替换为固定占位符（如 `[REDACTED:bearer]`），保留长度上限。两个模块共享同一组测试向量（各自维护 fixture，断言一致）。

### 3. 日志上限与保留

- 单条事件上限沿用 8000 字符；单批总量沿用 200000 字符。
- 新增每 run 总字节上限：`runs.log_bytes bigint NOT NULL DEFAULT 0`，写入时原子累加，超过 `HP_RUN_EVENT_MAX_BYTES`（默认 1 MiB）后丢弃并写一条 `log_truncated` 事件。
- 保留策略：`HP_RUN_EVENT_RETENTION_DAYS`（默认 30）。
- `Execution.RunMaintenance` 增加清理：
  - 删除超过保留期的 `run_events`；
  - 清理已完成 run 的空壳记录（保留 handoff 与审计所需字段）；
  - 分批删除，避免长事务。

### 4. Workspace 配额

新增迁移 `0006_workspace_quotas.sql`：

```sql
CREATE TABLE workspace_quotas (
    workspace_id          uuid PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    max_active_runs       integer NOT NULL DEFAULT 3,
    max_agent_concurrency integer NOT NULL DEFAULT 1,
    daily_run_limit       integer NOT NULL DEFAULT 50,
    daily_cost_limit_cents integer,
    updated_by            uuid,
    updated_at            timestamptz NOT NULL DEFAULT now()
);
```

规则：

- 活跃 Run：同一 workspace `queued + running` 超过 `max_active_runs` 时拒绝创建新 run。
- Agent 并发：同一 agent 的 `running` run 数超过 `max_agent_concurrency` 时暂停 enqueue。
- 每日任务数：按 UTC 自然日统计 `runs` 创建数，超过 `daily_run_limit` 拒绝。
- 费用：字段预留；在没有可靠 usage 上报前不强制执行，避免误封。
- 并发安全：事务内 `SELECT ... FOR UPDATE` 锁配额行后再计数。
- 错误：稳定错误码 `quota_exceeded`，返回 `{code, message, limit, current, window}`；UI 显示中文提示。

默认配额写在代码常量里，workspace 创建时插入一行；修改配额暂只通过数据库/后续页面，不在本轮做完整管理 UI。

### 5. 有界重试与重复执行防护

- 现有 `daemonMaxAttempts = 2` 保留；达到上限后不再创建 retry run。
- 租约过期回收只对 `running` 且 `lease_expires_at < now()` 的 run 生效。
- complete/fail 用 `lease_id` 做条件更新；重复上报返回幂等成功，不产生第二次 handoff。
- daemon 重启后先查租约，不重复认领仍在有效租约内的 run。
- 测试：daemon 崩溃、网络中断、重复上报、并发 reclaim 四种场景。

### 6. CLI 白名单与最小权限

- 服务器 claim 响应只包含 prompt、工作区信息、run/turn 标识；**不得**包含可执行文件、参数、环境变量。
- daemon 只从本地配置读取 `HP_AGENT_CLI`、`--cli-args`、`--allow-dangerous-args`。
- 现有危险参数检查保留；新增测试：
  - 含 `--dangerously-skip-permissions` / `bypasspermissions` 的配置默认拒绝；
  - `--allow-dangerous-args` 才放行，并在 daemon 启动日志中输出一次警告。
- UI 在 Runtime 创建/绑定处提示：默认不使用危险自动批准；开启需本地配置。
- 新增契约测试：解析 claim 响应，断言不存在 `command`、`args`、`env` 字段。

## 明确不复用

- QuickWork 的 token 明文格式、哈希算法、表结构与轮换接口。
- QuickWork 的限流中间件实现、key 设计、错误响应。
- QuickWork 的脱敏正则、占位符和日志字段。
- QuickWork 的配额表、默认值和提示文案。

## 测试与验收

- [x] 旧 token 轮换后立即失效；撤销后 daemon 401；新 token 可用。
- [x] 列表接口永不返回明文 token。
- [x] 恶意输出中的 Bearer、`sk-*`、数据库 URL、用户路径在 API 入库前被替换。
- [x] 单 run 超过字节上限后停止追加并记录 `log_truncated`。
- [x] 超过活跃 Run / Agent 并发 / 每日任务数时返回 `quota_exceeded`，UI 中文提示。
- [x] 租约过期重试最多 2 次，之后进入 `waiting(agent_failed)`。
- [x] 重复 complete/fail 不产生双重 handoff。
- [x] claim 响应不含命令/参数/环境变量；危险参数默认被拒。

## 完成定义（DoD）

- token 轮换/撤销有 API、UI 和测试。
- 双层脱敏与日志上限生效，保留任务可配置。
- 配额三类限制可验证，错误码稳定。
- 重试有界，重复执行有测试。
- CLI 白名单契约测试通过。

2026-11-04 验收记录：

- 轮换后旧 token 立即 401，新 token 心跳成功；列表只返回前缀；撤销后新 token 也 401。
- API 与 daemon 使用同一组脱敏测试向量；入库日志已替换 Bearer、`sk-*`、数据库 URL 和用户路径。
- `HP_RUN_EVENT_MAX_BYTES=200` 的集成测试验证超限批次被丢弃并写入 `log_truncated`；`HP_RUN_EVENT_RETENTION_DAYS=1` 的清理测试删除旧事件、保留新事件。
- 活跃 Run、Agent 并发、UTC 每日任务数分别返回 `429 quota_exceeded`，details 带 kind/limit/current/window。
- claim 响应契约测试断言不存在 `command/args/env/environment/cli_path`；危险参数默认拒绝的单元测试已存在。

## 风险与待定

- 配额按 workspace 固定值可能不适合大团队；后续再做管理页面与按角色配置。
- 费用限制依赖可靠的 usage 数据，本轮只预留字段。
- 旧 daemon 可能未做本地脱敏，API 侧脱敏是最终防线，不能省略。
- 配额并发控制会增加事务持锁时间；若成为瓶颈，再引入 Redis 计数，但必须保持数据库为最终事实。
