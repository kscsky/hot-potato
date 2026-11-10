# 10 — 真实 Agent Runtime 接入（下一阶段）

> 状态：已实施（默认测试使用 FakeAdapter，真实 CLI smoke 需显式开启）  
> 前置：[00 clean-room 规则](./00-clean-room-rules.md) 到 [09 E2E](./09-e2e-and-release.md) 已通过  
> 目标：把当前进程内的 MockRunner 替换成可独立部署的 daemon + 一个真实 Agent CLI 适配器；保留 Mock 作为测试和演示模式。

## 先冻结基线

当前仓库尚未 commit，任何重构之前先完成：

1. 提交当前全部已验证代码到 private 仓库。
2. 打 tag：`v0.1.0-mvp`。
3. 确认 CI 在提交上全绿。
4. 本文件作为下一阶段第一个新增文档一起提交。

这一步是回退点，不是产品功能，不能跳过。

## 本阶段范围

### 要做

- Runtime 实体、一次性 token、在线状态和 agent 绑定。
- 独立 `hotpotato-daemon` 进程。
- 第一个真实 CLI 适配器：默认 Claude Code；接口不得写死某个 CLI。
- 服务端 claim / lease / heartbeat / complete / fail 协议。
- 运行事件流、取消、租约回收和幂等完成。
- Runtime 管理 UI、Agent 绑定 Runtime、Issue 运行日志。
- 用 FakeDaemon + FakeAdapter 做默认自动化测试。
- 用真实 Claude Code 做可选 smoke test，不进入默认 CI。

### 不做

- 26 个 Agent 适配器。
- 桌面端、移动端。
- Git 仓库克隆、项目工作区、PR 集成。
- 生产级认证、邀请、计费。
- 多节点 broker；本阶段仍假设单 API 实例。
- 完整容器沙箱；先做最小进程隔离和显眼的风险确认，沙箱另立任务。

## 参考代码地图（只读，不复制）

### A. 应重构的 Hot Potato 代码

实现代理先读这些文件，然后按本方案改造：

| 文件 | 现在的职责 | 本阶段动作 |
|---|---|---|
| `services/api/internal/runner/runner.go` | `Runner` 接口和 `Failure` | 拆出本地 mock 与远程 daemon 两种执行来源；不要改变 API/UI 对 run 状态的依赖 |
| `services/api/internal/runner/worker.go` | 进程内 claim、执行、重试 | 保留为 MockWorker；把 claim 逻辑抽象到 store，新增 daemon claim |
| `services/api/internal/runner/mock.go` | 确定性模拟输出 | 保留，只在 `HP_MOCK_RUNNER=1` 时启用 |
| `services/api/internal/store/runs.go` | run 队列 SQL | 新增 runtime claim、lease_id、事件、取消、心跳响应 |
| `services/api/cmd/api/main.go` | 启动 mock worker | 不再把真实 daemon 放进 API 进程；保留 mock 开关 |
| `services/api/internal/httpapi/router.go` | 用户路由 + 全局中间件 | 增加 `/api/daemon/*` 路由组和 Runtime Bearer 鉴权 |
| `services/api/internal/httpapi/auth_middleware.go` | cookie session、CSRF | 保持用户鉴权；新增 daemon token 中间件，不走 cookie/CSRF |
| `services/api/internal/httpapi/issue_handlers.go` | Issue 命令和详情 | 返回最新 run、runtime 状态和运行事件；增加取消入口 |
| `services/api/internal/httpapi/dto.go` | HTTP DTO | 增加 Runtime、Run、RunEvent、Agent.runtime 信息 |
| `services/api/internal/httpapi/sse.go` | Issue SSE | 通过 outbox 发送 run 状态/事件变化，不直接把大段输出塞进 SSE |
| `services/api/internal/service/issues.go` | 激活回合、创建 run | 绑定 runtime 的 Agent 不在 API 内直接执行；创建 queued run 等待 daemon claim |
| `services/api/internal/service/agents.go` | Agent CRUD | 增加 Runtime 绑定校验和 online/offline 对 turn 的影响 |
| `services/api/internal/relay/relay.go` | 回合状态机 | 增加 `runtime_offline`（必要时加 `no_runtime`）等待原因 |
| `services/api/migrations/` | 当前 schema | 新增 0003 runtime/lease/events migration，不修改已应用的 0001/0002 |
| `packages/contracts/openapi.yaml` | HTTP 契约 | 先改契约，再生成 TypeScript |
| `apps/web/src/lib/api/schema.d.ts` | 生成类型 | 由 `pnpm contracts:gen` 重新生成，不手改 |
| `apps/web/src/components/issues/current-turn-panel.tsx` | 当前回合 | 显示运行状态、执行日志、取消、runtime 离线原因 |
| `apps/web/src/lib/hooks/use-issue-events.ts` | Issue SSE | 收到 run 事件后刷新 issue/run 查询 |
| `apps/web/src/components/app/app-shell.tsx` | 导航 | 增加“运行时”入口 |
| `apps/web/src/app/w/[workspace]/agents/page.tsx` | Agent 名册 | 显示 mock/remote、绑定的 runtime 和在线状态 |
| `apps/web/src/app/w/[workspace]/runtimes/page.tsx` | 尚不存在 | 新增运行时管理页 |
| `scripts/dev.mjs` | 启动 API/Web | 增加可选 daemon 启动或只提供独立运行说明 |

### B. QuickWork 行为参考（只读，不复制代码）

以下文件只用于理解产品边界、失败处理和生命周期；实现必须重新设计。

| 参考路径 | 需要观察的行为 |
|---|---|
| `D:\IdeaProjects\quickwork\server\internal\daemon\daemon.go` | 长驻进程如何领取工作、保活、重启恢复 |
| `D:\IdeaProjects\quickwork\server\internal\daemon\client.go` | daemon 与 server 的 HTTP 边界、错误返回、请求身份 |
| `D:\IdeaProjects\quickwork\server\internal\daemon\reconcile.go` | 服务重启/断线后的任务对账，而不是简单丢任务 |
| `D:\IdeaProjects\quickwork\server\internal\handler\daemon.go` | daemon claim / heartbeat / finalize 的路由边界 |
| `D:\IdeaProjects\quickwork\server\internal\handler\daemon_rpc.go` | daemon 与 server 的命令边界，可观察但不照搬协议 |
| `D:\IdeaProjects\quickwork\server\pkg\agent\claude.go` | Claude Code 参数、输出流、取消和错误分类 |
| `D:\IdeaProjects\quickwork\server\pkg\agent\codex.go` | 第二个 CLI 适配器的差异，只用于验证接口是否足够抽象 |
| `D:\IdeaProjects\quickwork\server\pkg\agent\launch.go` | 子进程启动、Windows wrapper、stderr 处理 |
| `D:\IdeaProjects\quickwork\server\internal\daemon\sandbox\session.go`、`env.go`、`shim.go` | 工作目录、环境变量、隔离边界和清理时机 |
| `D:\IdeaProjects\quickwork\packages\views\runtimes\components\runtimes-page.tsx` | Runtime 列表的信息层级 |
| `D:\IdeaProjects\quickwork\packages\views\runtimes\components\runtime-detail.tsx` | 机器详情、在线状态和 CLI 接入说明 |
| `D:\IdeaProjects\quickwork\packages\views\runtimes\components\connect-remote-dialog.tsx` | 新 runtime 接入流程 |
| `D:\IdeaProjects\quickwork\packages\views\runtimes\components\machine-cli-section.tsx` | 安装/验证 CLI 的状态呈现 |
| `D:\IdeaProjects\quickwork\apps\docs\content\docs\daemon-runtimes.mdx` | 用户如何理解 server、runtime、agent 三者关系 |
| `D:\IdeaProjects\quickwork\apps\docs\content\docs\security-model.mdx` | 运行权限、数据边界和风险提示 |

禁止：

- 复制 daemon、agent adapter、handler、store 或 UI 源码。
- 复制 QuickWork 的接口字段、错误文案、CSS、图标或测试 fixture。
- 把 QuickWork 的 `--dangerously-skip-permissions`、`--yolo` 等行为默认搬过来。
- 直接修改 `D:\IdeaProjects\quickwork`；那是只读行为参考。

## 目标架构

```text
Browser ──cookie/session──> Hot Potato API (Go)
                                  │
                                  │ runtime token (Bearer)
                                  ▼
                         hotpotato-daemon (local Go process)
                                  │
                                  │ exec.CommandContext
                                  ▼
                          Claude Code CLI (first)
```

- API 永远不直接启动用户机器上的 CLI。
- daemon 只领取属于自己 runtime 的 run。
- 用户通过网页创建 Runtime token，把一次性 token 配置到本机 daemon。
- Agent 可以被绑定到一个 Runtime；未绑定 Runtime 的 Agent 仍可使用 mock 模式（仅开发/演示）。
- Runtime 离线时，当前回合进入 `waiting(runtime_offline)`，不会跳过。

## Step 1 — 数据库与领域模型

新增 migration `services/api/migrations/0003_runtime_execution.sql`：

### runtimes

- `id uuid primary key`
- `workspace_id uuid not null`
- `name text not null`
- `token_hash text not null unique`
- `status text not null check in ('online','offline') default 'offline'`
- `version text not null default ''`
- `last_seen_at timestamptz`
- `created_by uuid not null`
- `revoked_at timestamptz`
- timestamps

### agents

- 增加 `runtime_id uuid null`。
- 不复制旧项目的 runtime/model 字段；本阶段只绑定执行机器。

### runs

- 增加 `runtime_id uuid null`
- 增加 `lease_id uuid null`
- 增加 `lease_expires_at timestamptz`
- 增加 `cancel_requested_at timestamptz`
- 增加 `started_at timestamptz`（若现有 schema 缺失）
- 增加 partial unique index：同一 turn 只能有一个 `queued/running` run（防止客户端重试制造并发执行）

### run_events

- `id bigserial primary key`
- `run_id uuid not null`
- `seq integer not null`
- `kind text not null`：`status` / `stdout` / `stderr` / `heartbeat`
- `content text not null default ''`
- `payload jsonb not null default '{}'`
- `created_at timestamptz not null default now()`
- unique `(run_id, seq)`

### 等待原因

在 `internal/relay/relay.go` 和数据库约束中新增：

- `runtime_offline`：绑定的 Runtime 不在线。
- `no_runtime`：Agent 没有绑定 Runtime，且 Mock 未启用。

不要改动现有 `no_agent` 的语义。

## Step 2 — Runtime 鉴权与用户 API

新增 server 侧 Runtime service：

- `POST /api/workspaces/{ws}/runtimes`：创建 runtime，返回一次性 token（只在创建响应显示一次）。
- `GET /api/workspaces/{ws}/runtimes`：列表和在线状态。
- `DELETE /api/workspaces/{ws}/runtimes/{id}`：撤销 token 并下线。
- `POST /api/workspaces/{ws}/runtimes/{id}/rotate-token`：可选，后做。

实现规则：

- 用户接口继续走 session + workspace membership + CSRF。
- token 随机 32 字节，数据库只存 SHA-256。
- `status` 初始为 `offline`；daemon heartbeat 后变为 `online`。
- `last_seen_at` 超过阈值（建议 30 秒）自动视为 offline，查询时计算，不依赖定时任务。

新增 daemon 鉴权中间件：

- 读取 `Authorization: Bearer <runtime-token>`。
- 按 token hash 查 runtime。
- 把 runtime 身份写入 context。
- daemon 路由不读取用户 cookie，不吃 CSRF；使用独立 handler 分组。

## Step 3 — daemon claim / lease 协议

新增接口：

```text
POST /api/daemon/heartbeat
GET  /api/daemon/runs/claim?wait=25s
POST /api/daemon/runs/{id}/heartbeat
POST /api/daemon/runs/{id}/events
POST /api/daemon/runs/{id}/complete
POST /api/daemon/runs/{id}/fail
```

### claim 条件

```sql
WHERE runs.status = 'queued'
  AND runs.available_at <= now()
  AND agents.runtime_id = current_runtime.id
  AND agents.enabled
  AND turn is current and held by this agent
ORDER BY created_at
FOR UPDATE SKIP LOCKED
LIMIT 1
```

Claim 后：

- 生成新的 `lease_id`。
- 写 `lease_expires_at = now() + lease_duration`。
- 同一事务切换 run 为 `running`，turn 为 `running`。
- 返回 `run_id`、`lease_id`、issue、turn brief、agent instructions、上一棒 accepted handoff、工作目录策略。

### heartbeat

- daemon 每 5 秒提交。
- 服务端延长 lease。
- 返回 `cancel_requested` 和当前 lease 状态。
- lease 不匹配返回 `stale_lease`。

### result

- complete 必须带 `lease_id`。
- complete/fail 使用幂等语义，重复请求返回第一次结果。
- 超过 lease 的 daemon 不能完成该 run。
- 服务端在事务中写 handoff / turn / activity / outbox。

### 取消

- 用户从 Issue 页请求取消：设置 `cancel_requested_at`。
- daemon 下一次 heartbeat 看到取消，终止子进程并上报 `cancelled`。
- turn 进入 `waiting(runtime_offline?)` 还是 `waiting(agent_failed)` 由产品规则明确；本阶段建议 `waiting(agent_failed)` 并保留取消原因。

### lease 回收

- API 定时扫描 `running` 且 `lease_expires_at < now()` 的 run。
- 标记 run `failed(worker_lost)`。
- 重试策略沿用当前 `max_attempts=2`，第二次失败后 turn 进入 `waiting(agent_failed)`。

## Step 4 — 独立 daemon

新增独立 Go 模块或独立 cmd；建议 `services/daemon`，不把 daemon 链接进 API 二进制。

```text
services/daemon/
  cmd/hotpotato-daemon/main.go
  internal/client/        API client + bearer token
  internal/claim/         long poll、lease、心跳
  internal/adapter/       Adapter 接口和 Claude Code 实现
  internal/process/       exec、stdout/stderr、取消、进程组清理
  internal/workdir/       每次 run 的目录和 issue context 文件
  internal/redact/        token/secret/路径脱敏
```

### daemon 生命周期

1. 读取 `~/.hotpotato/daemon.json` 或环境变量：server URL、runtime token、work root、CLI 命令。
2. 启动 heartbeats。
3. 长轮询 claim。
4. 创建 run 工作目录；写入 `ISSUE.md` 和 `PREVIOUS_HANDOFF.json`。
5. 调用 Adapter。
6. 每 250ms 或 20 行批量上传事件。
7. 成功 complete，失败 fail；网络失败重试，不重复执行已完成 run。
8. SIGINT/SIGTERM 停止领取、终止子进程、上报失败或 requeue。

### Adapter 接口

```go
type Adapter interface {
    Name() string
    Run(ctx context.Context, invocation Invocation, emit func(Event) error) (Result, error)
}
```

第一个 `ClaudeCodeAdapter`：

- 通过配置读取 CLI 路径和允许的额外参数。
- 使用 `exec.CommandContext`，不拼 shell 字符串。
- 工作目录必须是本 run 创建的目录。
- env 使用 allowlist；不把 runtime token、数据库 URL、用户密码传给子进程。
- 默认禁止危险自动批准参数；如确需，要求显式配置并在 UI 中标注风险。
- stdout/stderr 分 kind 上传；对 token 和 secret 做脱敏。
- 取消时终止进程树并上报取消。

测试不得调用真实 CLI；用 `FakeAdapter` 和临时脚本。

## Step 5 — API 聚合与 UI

### API

- `IssueDetail` 增加当前/最近 run 摘要、runtime 状态、运行事件游标。
- 新增 `GET /api/workspaces/{ws}/issues/{id}/runs` 或把最新 run 放进 IssueDetail。
- 新增 `GET /api/workspaces/{ws}/runs/{runId}/events?after=seq`（分页，限制大小）。
- 取消接口：`POST /api/workspaces/{ws}/runs/{runId}/cancel`。
- SSE 只发 `run.updated` / `run.event`，正文由查询接口拉取，避免大日志过 SSE。

### UI

新增 `/w/[workspace]/runtimes`：

- Runtime 列表：名称、在线状态、最后心跳、绑定的 Agent 数。
- 创建对话框：一次性 token、下一步命令、复制按钮。
- Runtime 详情：在线、版本、心跳、绑定 Agent、撤销。

Agent 页面：

- 创建/编辑时选择 Runtime，或明确选择“Mock（仅演示）”。
- 卡片展示 `Mock` / `Runtime 在线` / `Runtime 离线`。

Issue 详情：

- `running` 时显示实时运行状态和可折叠执行日志。
- `waiting(runtime_offline)` 显示“机器离线，等待 Runtime 恢复”以及检查命令。
- 提供取消按钮，确认后显示取消中。
- 日志自动滚动到底部，但用户滚动离开后停止自动跟随。

所有新增 UI 文案使用中文，品牌名保留 Hot Potato。

## Step 6 — 测试与验收

### 默认 CI

- 迁移测试：新建 runtime、绑定 agent、claim、唯一 active run 约束。
- Runtime token：跨 runtime 无法 claim 别人的 run；撤销 token 立即失败。
- Lease：过期不能 complete；重复 complete 幂等；新 lease 不能让旧 daemon 完成。
- Claim：一个 run 只被一个 runtime claim。
- Heartbeat：返回 cancel_requested；取消终止进程。
- 事件：seq 唯一、分页有序、批量上传可重试。
- Fake daemon：端到端跑一次 Agent → Human → Agent，不调用真实 CLI。
- Web：runtime 创建、在线/离线状态、Agent 绑定、日志面板。
- Playwright：运行中日志出现、取消、离线等待、最后进入审核。

### 可选真实 smoke

放在 build tag + 环境变量后面，默认测试绝不执行用户机器上的 CLI：

```bash
HP_RUN_REAL_AGENT_SMOKE=1 go test -tags=agentintegration ./internal/adapter -run TestClaudeCodeSmoke -count=1 -v
```

真实 smoke 必须由用户显式授权，因为会消耗模型额度并可能修改工作目录。

## 分步提交顺序

1. `chore: freeze core-loop mvp baseline`
2. `feat(runtime): add runtime identity and token auth`
3. `feat(daemon): add claim lease and heartbeat protocol`
4. `feat(daemon): run first local agent adapter`
5. `feat(api): expose run events and cancellation`
6. `feat(web): add runtime setup and execution log`
7. `test(daemon): add fake daemon end-to-end coverage`
8. `docs(runtime): document setup and security boundaries`

每一步都必须能单独通过对应测试，不能把数据库、daemon、UI 一次性混在一个提交里。

## 完成定义

- [ ] 当前 MVP 已有 commit/tag，能回退。
- [ ] 用户可以在 UI 创建 Runtime 并得到一次性 token。
- [ ] 本机 daemon 可以用 token 上线、离线、重连。
- [ ] Agent 只能领取绑定到自身 Runtime 的 run。
- [ ] Claude Code 真实执行一次，输出进入 Issue 详情。
- [ ] 人工审核交接后路线正常前进。
- [ ] 断线、超时、取消、重复 complete 都有可验证行为。
- [ ] 默认测试完全使用 FakeDaemon/FakeAdapter，不执行真实 CLI。
- [ ] 没有复制 QuickWork/Multica 源码、样式或文案。
- [ ] README 和架构文档补充 runtime 设置与安全边界。

## 风险与待定

- 第一个 CLI 的真实非交互参数可能涉及“跳过权限”风险；默认必须保守，用户显式确认后才能开启。
- daemon 的本地工作目录和代码仓库隔离需要明确；本阶段只做 per-run 目录，不做 Git 克隆。
- 多 API 实例时 lease/SSE 需改为数据库或 broker；本阶段明确单实例。
- Runtime token 泄露影响整个 runtime；必须支持撤销和轮换，token 只在创建时显示一次。
- 真实 Agent 输出可能包含 secret；事件上传前必须脱敏并限制大小。
