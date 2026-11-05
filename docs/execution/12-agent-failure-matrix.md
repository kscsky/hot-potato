# 12 — 真实 Agent 失败矩阵（Gate 0 收尾）

> 状态：已实施（2026-11-04）；默认失败矩阵、API 幂等测试与真实 CLI 取消验收均通过
> 前置：[10-real-agent-runtime.md](./10-real-agent-runtime.md) 已实现；真实 Claude Code 成功路径 smoke 已通过
> 目标：证明执行器在真实 CLI 的失败与取消路径上行为确定，不残留进程、不重复交接、不泄露 secret。

## 任务目标

补齐真实 CLI 的失败矩阵，使一条 Agent 回合在以下任意情况下都落到明确状态：

- CLI 不存在或不可执行；
- 未登录、无额度、非零退出；
- 输出不是合法交接 JSON；
- 运行超时；
- 用户主动取消；
- daemon 进程退出或崩溃；
- 网络中断导致 complete/fail 未送达。

每一项必须映射到固定的 run 状态与 `waiting_reason`，并保证最多一次交接（at-most-once handoff）。

## 前置依赖

- 10 的 daemon、adapter、claim/lease/heartbeat/complete/fail 已实现。
- 真实 Claude Code 成功路径 smoke 已通过一次。
- 默认测试只使用测试自建的 fake 可执行文件，不解析、不执行用户安装的 CLI。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\pkg\agent\claude.go`
  - 观察点：CLI 退出码、stdout/stderr 分离、超时与取消后的状态归类。
- `D:\IdeaProjects\quickwork\server\pkg\agent\launch.go`
  - 观察点：子进程启动失败与工作目录错误如何向上返回。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\daemon-runtimes.mdx`
  - 观察点：用户可见的“运行时离线/执行失败/取消”语义。
- `D:\IdeaProjects\quickwork\server\internal\daemonws\metrics.go`
  - 观察点：daemon 连接与执行结果的指标命名思路。

只参考状态覆盖和用户语义；参数、错误文案、重试策略和进程管理实现全部重写。

## Hot Potato 设计

### 错误分类

Adapter 返回统一错误类型，由 `loop` 映射为 run 结果：

| 场景 | Adapter 判定 | run 状态 | turn waiting_reason | 是否重试 |
|---|---|---|---|---|
| CLI 路径不存在/无执行权限 | `ErrExecutableNotFound` | `failed` | `agent_failed` | 否（配置错误） |
| 进程启动失败（工作目录等） | `ErrStart` | `failed` | `agent_failed` | 否 |
| 非零退出 | `ErrExit{Code, StderrTail}` | `failed` | `agent_failed` | 否 |
| 输出无合法交接 JSON | `ErrInvalidHandoff` | `failed` | `agent_failed` | 否 |
| 超时 | `ErrTimeout` | `cancelled` | `agent_failed` | 否 |
| 用户取消 | `ErrCancelled` | `cancelled` | `agent_failed` | 否 |
| daemon 丢失租约/崩溃 | 无上报 | 租约过期回收 | `agent_failed` | 最多 `MaxAttempts` 次 |
| complete/fail 网络失败 | 无上报 | 租约过期回收 | `agent_failed` | 最多 `MaxAttempts` 次 |

重试上限沿用 `services/api/internal/service/execution.go` 的 `daemonMaxAttempts = 2`；达到上限后必须停止重试并落 `agent_failed`，不得无限循环。

### 取消链路

- `POST /api/workspaces/{ws}/runs/{id}/cancel` 只设置 `cancel_requested_at`，由 daemon 在下一次轮询/心跳响应中读取。
- daemon 收到取消后终止整个进程树：
  - Unix：对进程组发 `SIGTERM`，宽限后 `SIGKILL`；
  - Windows：Job Object 或 `taskkill /T /F` 等价实现，确保子进程一起退出。
- 取消后 daemon 上报 `cancelled`；API 以 `lease_id` 做条件更新，重复上报幂等。

### 输出与日志

- 保留完整 stdout/stderr 到 `run_events`，但先经过 daemon 与 API 双层脱敏（见 14）。
- 交接解析失败时：
  - run 事件记录 `invalid_handoff` 与原始输出尾部（有上限）；
  - 不把人类可读文本用正则硬拆成 JSON；
  - turn 进入 `waiting(agent_failed)`，issue 不自动推进。
- 交接成功时只提交结构化 handoff，不把 CLI 原始输出写进 handoff。

### 需要改动的代码

- `services/daemon/internal/adapter/claude.go`：错误分类、超时、取消、输出上限。
- `services/daemon/internal/adapter/prompt.go`：交接 JSON 契约与解析失败的明确错误。
- `services/daemon/internal/loop/loop.go`：取消轮询、complete/fail 重试与上报。
- `services/daemon/internal/process/`：进程树终止与孤儿进程检测。
- `services/daemon/internal/redact/`：secret 脱敏。
- `services/api/internal/service/execution.go`：租约过期回收、重试上限、幂等上报。
- `services/api/internal/httpapi/daemon_handlers.go`：取消标记与上报校验。

### 测试分层

1. **默认单元测试（CI 可跑）**
   - fake 可执行文件返回非零退出、输出垃圾、sleep 后被杀；
   - fake 可执行文件路径不存在；
   - 超时与取消；
   - 进程树终止后无子进程残留（平台相关测试分别用 build tag）。
2. **API 集成测试**
   - 上报失败后 turn 进入 `waiting(agent_failed)`；
   - 重复 complete/fail 不产生第二次 handoff；
   - 租约过期后重试，达到 `MaxAttempts` 后停止。
3. **真实 smoke（显式授权，不进 CI）**
   ```bash
   HP_RUN_REAL_AGENT_SMOKE=1 \
   HP_AGENT_CLI=claude \
   go test -tags=agentintegration ./services/daemon/internal/adapter -run TestClaudeCodeSmoke -count=1 -v
   ```
   - 成功后追加一次人工取消：运行中发送取消，确认进程退出且上报 `cancelled`。

## 明确不复用

- QuickWork 的 CLI 参数字符串、权限绕过开关、prompt 文案、JSON 字段名。
- QuickWork 的 daemon 连接协议、重试节奏与错误码。
- QuickWork 的进程管理实现与 Windows 处理方式。
- 不复制其日志格式、指标名或测试夹具。

## 测试与验收

- [x] 六类失败各自有自动化测试，且断言 run 状态、`waiting_reason`、是否重试。
- [x] 取消真实 CLI 后无残留子进程（Unix 检查进程组，Windows 检查任务列表）。
- [x] 输出无效时 run 日志保留原始文本尾部，但交接未被写入，路线未推进。
- [x] 重复上报 complete/fail 不产生双重 handoff。
- [x] CLI 路径不存在时 daemon 不崩溃，错误进入 `agent_failed`。
- [x] 超时与取消都不会触发无限重试。
- [x] 日志与 handoff 中不出现 runtime token、API key、Authorization。

## 完成定义（DoD）

- 默认测试、API 集成测试、daemon 测试全部通过。
- 真实 smoke 至少完成一次成功 + 一次取消的人工验收，并把结果写回本文档状态行。
- `docs/execution/README.md` 中“真实 CLI 失败路径”标记完成。

2026-11-04 验收记录：

- 默认测试：adapter 使用测试自建 helper 可执行文件覆盖成功、CLI 缺失、启动失败、非零退出、非法 JSON、超时、取消和进程树清理。
- API 集成测试：非重试失败只产生一个 run；超时/取消进入 `cancelled + agent_failed`；取消后 complete 返回 `cancel_requested`；重复 complete/fail 不产生第二个 handoff；重连重试受 `MaxAttempts` 限制。
- 真实 CLI：成功 smoke 41s；取消 smoke 约 9.5s，返回 `ErrCancelled`，Windows 进程树清理后测试临时目录可正常删除。

## 风险与待定

- 真实 Claude Code 需要用户账号和额度，不能作为默认 CI；失败矩阵主要靠 fake 可执行文件覆盖。
- Windows 进程树终止依赖平台 API，需要单独的 Windows 测试；Linux CI 不能替代。
- “未登录”在 Claude CLI 中可能表现为非零退出或特定错误文本，不能按文本硬匹配；只按退出码和输出解析结果归类。
