# 11 — 可交付版本：真实 Agent 稳定化与生产化

> 状态：Gate 0–1 已实施，Gate 0 尾项见 12，Gate 2–4 见 13–15（2026-11-04）  
> 前置：[10-real-agent-runtime.md](./10-real-agent-runtime.md) 已实现并通过 FakeDaemon E2E  
> 目标：从“本地可演示、协议已验证”走到“外部用户可以安全使用”的版本，而不是继续堆新功能。  
> 拆分：本文件是总览；具体执行按 [12 失败矩阵](./12-agent-failure-matrix.md)、[13 部署与可观测性](./13-deployment-and-observability.md)、[14 安全与配额](./14-security-and-quotas.md)、[15 公开发布](./15-public-launch.md) 逐份完成。

## 当前基线

已验证通过：

- API Go 单元测试、PostgreSQL 集成测试。
- Daemon Go 单元测试。
- Web 组件测试、TypeScript、ESLint、Prettier、生产构建。
- Playwright 10/10：完整接力、Runtime 创建、Agent 绑定、FakeDaemon 执行、运行日志、取消、Runtime 离线等待、双标签冲突。

Gate 0 进展：

- 真实 Claude Code smoke 已通过：41s，返回单条合法 JSON 交接，日志未泄露 runtime token。
- 仍需补真实 CLI 的取消、超时、未登录、非零退出等失败路径验收。

Gate 1 进展：

- 邮箱验证、密码重置、成员邀请、数据导出、账号删除及其集成测试/E2E 已完成。
- 生产环境强制 SMTP；开发环境使用日志发送器并暴露一次性链接。

当前架构不需要再整体重写。下一步是**完成部署运维、安全配额和公开发布门禁**。

## 本阶段范围

### 要做

1. 真实 Claude Code 冒烟、修正适配器与取消链路。
2. 生产级认证：邮箱验证、密码重置、邀请成员、账号删除/数据导出。
3. 部署与运维：镜像、反向代理、迁移、备份恢复、错误追踪、指标。
4. 安全与配额：Runtime token 轮换、运行日志脱敏、每工作区任务/费用限制。
5. 公开发布门禁：隐私/条款、许可证、演示数据隔离、支持入口。

### 暂不做

- 桌面端、移动端。
- 知识库、Autopilot、GitHub/PR 集成。
- 26 个 Agent 适配器。
- 完整多节点集群；如果需要多副本，另立任务把 hub/限流/worker 迁到共享基础设施。
- 计费系统；如果目标是公开 SaaS，再作为独立阶段。

## Gate 0 — 真实 Claude Code 先跑通

> 成功路径已通过；失败与取消矩阵拆分到 [12-agent-failure-matrix.md](./12-agent-failure-matrix.md)。

这是下一步第一件事。FakeDaemon 只能证明协议，不证明真实 CLI 的输出、身份和取消行为。

### 实施

- 使用真实账号跑 `services/daemon/internal/adapter/claude_smoke_test.go`：
  ```bash
  HP_RUN_REAL_AGENT_SMOKE=1 \
  HP_AGENT_CLI=claude \
  go test -tags=agentintegration ./services/daemon/internal/adapter -run TestClaudeCodeSmoke -count=1 -v
  ```
- 检查真实 CLI 是否支持当前 `-p` 非交互调用和最终 JSON 交接格式。
- 如果输出不是单个 JSON：
  - 优先使用 CLI 的 structured output/stream-json 模式；
  - 不要通过正则硬拆人类可读文本；
  - 保留原始文本到运行日志，交接解析失败时明确进入 `agent_failed`。
- 验证取消：运行中发送取消，daemon 必须终止进程树并上报 `cancelled`。
- 验证 CLI 找不到、未登录、超时、非零退出、输出无效等失败路径。

### 验收

- 一条真实 Issue 由真实 Claude Code 完成第一棒并进入待审核。
- 运行日志可见，但 Runtime token、API key 等 secret 不出现在日志或交接中。
- 取消后进程退出，不残留子进程。
- 失败原因进入 `waiting(agent_failed)`，不会悄悄推进路线。

### 参考代码

Hot Potato：

- `services/daemon/internal/adapter/claude.go`：参数、输出流、解析、取消。
- `services/daemon/internal/adapter/prompt.go`：交接 JSON 契约。
- `services/daemon/internal/adapter/claude_smoke_test.go`：真实 CLI 冒烟。
- `services/daemon/internal/process/`：进程组清理。
- `services/daemon/internal/loop/loop.go`：取消与上报。
- `services/api/internal/service/execution.go`：complete/fail/lease 语义。

QuickWork 行为参考（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\pkg\agent\claude.go`
- `D:\IdeaProjects\quickwork\server\pkg\agent\launch.go`
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\daemon-runtimes.mdx`

不要照搬它的权限绕过参数、CLI 字段或 prompt 文案。

## Gate 1 — 账号生命周期与邀请

当前登录是演示级，只能用于内部验收。外部用户上线前必须补：

### 功能

- 邮箱验证：注册后发送一次性验证链接，未验证账号限制创建 Runtime/Agent。
- 密码重置：一次性 token，过期和单次使用。
- 邀请成员：owner/admin 生成邀请，邀请 token 绑定 workspace，可撤销和过期。
- 账号删除：删除用户、session、个人 token；处理其创建的 workspace/issue 归属。
- 个人数据导出：导出账号资料、所属 workspace、创建的 Issue/评论/交接记录。
- 生产环境禁止默认密码和演示账号。

### 数据模型

- `email_verification_tokens`：user_id、token_hash、expires_at、used_at。
- `password_reset_tokens`：user_id、token_hash、expires_at、used_at。
- `workspace_invitations`：workspace_id、email、role、invited_by、token_hash、expires_at、accepted_at。
- `data_export_jobs`（可选）：user_id、status、object_key、requested_at、finished_at。

### 实现点

Hot Potato：

- `services/api/internal/service/auth.go`
- `services/api/internal/httpapi/auth_handlers.go`
- `services/api/internal/httpapi/auth_middleware.go`
- `services/api/internal/store/sessions.go`
- `apps/web/src/app/login/`、`apps/web/src/app/register/`
- `apps/web/src/app/w/[workspace]/members/page.tsx`
- `packages/contracts/openapi.yaml`

行为参考（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\handler\auth.go`
- `D:\IdeaProjects\quickwork\server\internal\handler\workspace.go`
- `D:\IdeaProjects\quickwork\apps\web\app\(auth)\login\page.tsx`
- `D:\IdeaProjects\quickwork\apps\web\app\(auth)\workspaces\new\page.tsx`
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\workspaces.mdx`
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\members-roles.mdx`

只参考流程覆盖范围，不复制页面、字段、错误文案和认证实现。

### 验收

- 注册 → 验证邮箱 → 创建 workspace → 邀请成员 → 接受邀请，全链路 Playwright 通过。
- 重放验证/重置/邀请 token 被拒绝。
- 注销账号后 session 全部失效，数据删除/导出记录可查询。
- 未验证用户不能创建 Runtime。

## Gate 2 — 部署、备份与可观测性

> 执行细节见 [13-deployment-and-observability.md](./13-deployment-and-observability.md)。

### 部署

- 为 API 和 Web 增加生产 Dockerfile；不要使用开发 `pnpm dev`。
- 增加 `compose.prod.yml`：数据库不暴露公网，Web/API 只通过同一反向代理暴露。
- 生产配置校验：
  - 必须设置 `HP_SESSION_SECRET`、数据库密码、`HP_WEB_ORIGIN`。
  - 生产禁止 MockRunner、默认 demo 密码和宽松 CORS。
- 迁移策略：部署前显式运行迁移，失败不启动新版本；保留上一版回滚镜像。
- API/Web 健康检查和优雅关闭已有基础，补部署探针配置。

### 备份与恢复

- 增加 `scripts/backup-db.sh` / `scripts/restore-db.sh`（或等价命令文档）。
- 每日 `pg_dump`，保留策略和加密存储，至少做一次恢复演练。
- 文档写清楚恢复后需要重新配置的 secret、Runtime token 和对象存储。

### 可观测性

- 增加 Prometheus `/metrics`：请求数、延迟、5xx、队列长度、运行成功/失败、Runtime 在线数。
- 增加错误追踪（可选 Sentry 或等价服务），带 request_id 和 issue_id，不发送 secret。
- 增加基本信息页/状态端点：版本、数据库、队列、Runtime 在线状态。
- 结构化日志已存在；补齐部署环境和 release/commit 标识。

### 参考

- `D:\IdeaProjects\quickwork\.github\workflows\ci.yml`：只参考 CI 分层与真实 Postgres 测试思路。
- `D:\IdeaProjects\quickwork\.github\workflows\release.yml`：只参考发布 job 结构，不复制签名/发布脚本。
- `D:\IdeaProjects\quickwork\SELF_HOSTING.md`：只参考自部署者需要知道的内容；其中已知文档漂移不能照搬。

### 验收

- 从干净机器按 README 部署成功。
- 删除数据库后能从备份恢复，健康检查和登录正常。
- 指标能看到一次成功/失败 run；错误追踪能定位到具体 request_id。
- 生产环境无法启动 mock runner 或未加密数据库的 compose。

## Gate 3 — 安全、运行时与配额

> 执行细节见 [14-security-and-quotas.md](./14-security-and-quotas.md)。

### 必须补

- Runtime token 轮换和撤销 UI；token 只显示一次。
- runtime 事件红action：API key、Authorization、token、数据库 URL、绝对用户路径。
- 运行日志保留期限、单次总量上限和清理任务。
- 每 workspace 限制：活跃 Run 数、每 Agent 并发、每日任务数/费用。
- daemon 退出：当前会 fail 并进入重试，验证不会无限重试或重复执行。
- CLI 参数白名单：不允许服务器下发任意可执行文件或参数；daemon 只接受本地配置。
- 最小权限运行：默认不使用危险自动批准；需要时显式 opt-in，并在 UI 上提示。

### 验收

- 伪造/轮换/撤销 token 都有测试。
- 恶意 Agent 输出不能把 secret 注入运行日志。
- 超过配额时 API 返回稳定错误码，UI 有中文提示。
- 取消/超时/daemon 重启不会产生双重 handoff。

## Gate 4 — 公开发布门禁

> 执行细节见 [15-public-launch.md](./15-public-launch.md)。

- 选择并加入新仓库许可证（不要沿用 QuickWork/Multica 的许可证）。
- 增加隐私政策、服务条款、数据删除说明（若公开托管）。
- 准备状态页、支持邮箱/反馈入口和故障说明模板。
- 公开演示使用独立 workspace + 只读/演示权限，禁止生产数据。
- 确认没有 QuickWork/Multica 的代码、样式、文案、迁移、图片和 Git 历史。
- 发布前重新跑完整 E2E + 真实 CLI smoke。

## 建议提交顺序

1. `test(daemon): add real CLI failure and cancellation matrix`（12）
2. `fix(daemon): bound retries and harden process cleanup`（12）
3. `feat(ops): add production images, compose, migrations and proxy`（13）
4. `feat(ops): add metrics, status endpoint and error reporting`（13）
5. `feat(ops): add backup and restore scripts`（13）
6. `feat(security): add runtime token rotation, redaction and retention`（14）
7. `feat(security): add workspace quotas and claim whitelist`（14）
8. `docs(launch): add license, legal pages, support and demo isolation`（15）

每个提交必须能单独通过对应测试；不要在一个提交里同时改认证、数据库和部署。

## 完成定义

- [ ] 真实 Claude Code 完整跑通一条 Agent → Human → Agent 路线（第一棒与审核已跑通）。
- [ ] 取消真实 CLI 后无残留进程，turn 进入明确等待态。
- [x] 新用户能验证邮箱、创建工作区、邀请成员、重置密码。
- [x] 注销账号与数据导出可用。
- [ ] 生产部署、迁移、备份恢复有文档并演练过。
- [ ] 指标和错误追踪能覆盖 API、Runtime、Daemon。
- [ ] token 轮换/撤销、日志脱敏、workspace 配额有测试。
- [ ] 隐私/条款/许可证/支持入口齐备。
- [ ] CI + E2E + 真实 smoke 全部通过后才允许对外演示。

## 风险与待定

- 真实 Claude Code 需要用户自己的账号和额度，不能作为默认 CI。
- 容器沙箱仍未实现；在补沙箱前，公开演示只开放受控 workspace。
- 多 API 实例需要共享 SSE/限流/租约基础设施，暂按单实例发布。
- 计费、组织和 SSO 不在此阶段，避免拖慢首个真实可用版本。
