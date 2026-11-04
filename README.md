# Hot Potato

**接住再走，别让它掉。** 人与 AI 智能体的接力工作台。

Hot Potato 把一条任务沿有序的回合推进。每个人或智能体负责一棒；没有交接就不能前进，智能体的产出先进入人工审核，跑不动的回合会停在原地，并给出准确原因。

![Hot Potato 落地页](docs/screenshots/landing.png)

## 当前状态

M0–M4 与账号生命周期（Gate 1）已完成并通过本地验收：

- Go 单元测试、PostgreSQL 集成测试通过。
- Web 组件测试、TypeScript、ESLint、Prettier、生产构建通过。
- Playwright 端到端测试 11/11 通过：完整接力、无智能体停住、双标签冲突、智能体增删停用、移动端布局、运行时接入、fake daemon 执行日志与取消、注册→验证→邀请→接受。
- 真实 Claude Code smoke 已跑通（显式开启，消耗模型额度，默认 CI 不执行）。

M4 已接入真实 Agent Runtime：运行时 token、独立 daemon、租约/心跳/取消/日志和 Claude Code 适配器均已实现；默认演示仍使用 Mock。Gate 1 补齐了邮箱验证、密码重置、成员邀请、数据导出和账号删除。SSE、限流、worker 和 daemon 协议仍假设单个 API 进程；部署、安全配额与公开发布门禁（Gate 2–4）尚未完成。

## 运行环境

- Docker（PostgreSQL 17）
- Go 1.26+
- Node.js 22+
- pnpm 10+

## 快速开始

```bash
cp .env.example .env
```

在 `.env` 中填写 `HP_DB_PASSWORD` 和 `HP_SESSION_SECRET`（例如使用 `openssl rand -hex 32` 生成），然后：

```bash
pnpm install
pnpm dev
```

`pnpm dev` 会启动数据库容器、等待健康检查，再同时启动 API 和 Web。打开 <http://localhost:3000>。

API 默认监听 `127.0.0.1:8080`。如果端口被占用，需要同时修改 `.env` 里的 `HP_HTTP_ADDR`、`HP_HEALTH_URL` 和 `HP_API_BASE_URL`。

## 演示数据

显式执行种子命令（不会在生产环境启动时自动执行）：

```bash
pnpm demo:seed
```

演示账号：

```text
邮箱：demo@hotpotato.local
密码：hot-potato-demo（可通过 HP_DEMO_PASSWORD 覆盖）
```

种子会创建 **土豆实验室**、智能体 **土豆泥** 和 **薯条**、一条已完成路线，以及一条因未绑定智能体而停住的路线。清除演示数据：

```bash
pnpm demo:seed --reset
```

完整体验路径：

1. 打开 **任务 → 发起接力**。默认路线是“智能体 → 你 → 智能体”。
2. 第一棒由模拟执行器运行，并自动进入 **待审核**，不需要刷新页面。
3. 批准交接后，人类回合进入 **待处理**。
4. 写摘要和下一棒说明，点击 **交棒**。
5. 最后一棒交付后再次审核，任务进入 **已完成**；刷新页面状态仍然一致。

![已完成任务](docs/screenshots/issue-done.png)

## 账号生命周期

注册后会自动发送一次性验证邮件。开发环境默认 `HP_EMAIL_SENDER=log`，验证/重置/邀请链接会写进 API 日志，并直接在页面显示“开发环境”链接；生产环境必须使用 SMTP：

```bash
HP_EMAIL_SENDER=smtp
HP_SMTP_ADDR=smtp.example.com:587
HP_SMTP_USERNAME=...
HP_SMTP_PASSWORD=...
HP_SMTP_FROM="Hot Potato <no-reply@example.com>"
HP_PUBLIC_URL=https://your-public-url
```

- 未验证邮箱不能创建智能体或运行时，但可以浏览工作区；工作区页和账号页都能重新发送验证邮件。
- 密码重置 token 一小时有效、只能使用一次；重置成功后该账号所有 session 立即失效。
- 成员页支持管理员/所有者邀请成员、撤销邀请；邀请 token 绑定邮箱和工作区，7 天有效。
- 账号设置页可以导出个人数据（资料、所属工作区、创建的 Issue、交接记录、发出的邀请），也可以密码确认后删除账号。独占工作区会删除，有其他人的工作区会转交所有权。

## 真实 Agent Runtime（M4）

默认演示使用 Mock。要让真实 CLI 执行某一棒：

1. 打开 **运行时 → 接入运行时**，创建运行时并复制一次性 token。
2. 构建并启动本机 daemon：

```bash
cd services/daemon
go build -o hotpotato-daemon ./cmd/hotpotato-daemon
./hotpotato-daemon --server http://localhost:8080 --token <runtime-token> --adapter claude
```

3. 创建或编辑智能体时选择这台运行时。绑定后，智能体回合会由 daemon 领取；运行时离线时回合停在 `runtime_offline`，daemon 恢复心跳后自动继续。
4. Issue 详情可以查看实时执行日志，并由工作区管理者或任务创建者取消运行。

daemon 配置也可以放在 `~/.hotpotato/daemon.json`，或使用 `HP_SERVER_URL`、`HP_RUNTIME_TOKEN`、`HP_AGENT_ADAPTER`、`HP_AGENT_CLI`、`HP_AGENT_CLI_ARGS`。`--adapter fake` 是不调用真实 CLI 的演示适配器。默认 CLI 参数保守；包含自动批准权限的参数必须显式加 `--allow-dangerous-args`。

安全边界：

- Runtime token 只在创建时显示一次，数据库只存 SHA-256；撤销立即生效。
- daemon 不继承 API 的数据库、session 或 runtime token 环境变量；子进程只拿到 OS 基础变量和 CLI 自己的模型凭证。
- 每次运行使用独立工作目录，写入 `ISSUE.md` 与 `HANDOFF.json`；当前不做 Git 克隆或容器沙箱。
- 日志在上传前脱敏 runtime token，服务端限制单条/单批大小。

可选的真实 CLI smoke（会消耗模型额度，默认 CI 不执行）：

```bash
cd services/daemon
HP_RUN_REAL_AGENT_SMOKE=1 go test -tags=agentintegration ./internal/adapter -run TestClaudeCodeSmoke -count=1 -v
```

## 测试

```bash
pnpm test                 # Go 单元测试 + daemon 测试 + Web 组件测试
pnpm lint                 # ESLint
pnpm format:check         # Prettier
pnpm typecheck            # TypeScript strict
pnpm --filter web build   # Web 生产构建
pnpm build:daemon         # 构建本机 daemon
```

集成测试会清空测试表，必须使用独立数据库并串行执行：

```bash
TEST_DATABASE_URL='postgres://hotpotato:<password>@127.0.0.1:55432/hotpotato_test?sslmode=disable' \
  (cd services/api && go test -p 1 ./...)
```

浏览器验收需要开发服务和演示数据：

```bash
pnpm demo:seed
pnpm --filter web e2e
```

## 架构

实现说明见 [docs/architecture.md](docs/architecture.md)，逐步执行方案见 [docs/execution/](docs/execution/)。HTTP 契约的唯一来源是 [packages/contracts/openapi.yaml](packages/contracts/openapi.yaml)；TypeScript 类型由它生成，Go 端有契约测试保持一致。

核心边界：

- `internal/relay`：纯回合状态机
- `internal/service`：命令、校验、事务、交接
- `internal/runner`：队列 worker 和可替换的执行边界
- `internal/realtime`：outbox 发布器和进程内事件中心
- `internal/httpapi`：认证、租户隔离、命令和 SSE

## 安全基线

- 密码使用 Argon2id；session、邮箱验证、密码重置和邀请 token 都只保存 SHA-256 哈希。
- 验证/重置/邀请 token 在数据库中一次性使用并带过期时间；重置密码会清空该用户全部 session。
- `hp_session` 为 HttpOnly、SameSite=Lax，生产环境 Secure。
- 已认证写操作使用签名的 double-submit CSRF token。
- 跨工作区资源返回 `404`，不返回 `403`。
- 幂等键按用户和请求体隔离，保留 24 小时。
- 登录、注册、验证、重置、重发验证和创建接口有固定窗口限流。
- 内部错误原因只进日志，不返回客户端。

## 当前限制

- 部署、备份恢复、指标、错误追踪、日志保留与配额尚未实现（Gate 2–3）。
- 公开托管前仍需补 Runtime token 轮换、日志保留/清理和每工作区配额。
- Mock 仍是默认演示执行方式；真实执行通过可选 daemon + Claude Code，尚未提供容器沙箱。
- SSE、限流、模拟 worker 和 daemon 协议只支持单 API 进程。
- daemon 的安全边界是最小进程隔离与脱敏，不是生产级沙箱。
- 没有计费、GitHub 集成、桌面端或移动端。
- 仓库尚未选择许可证。
- 第三方依赖使用 MIT、BSD 或 Apache-2.0 兼容许可证；内置的 Fraunces、DM Sans 和 IBM Plex Mono 字体使用 SIL OFL 1.1。

本仓库是从 [docs/execution/](docs/execution/) 独立实现的 clean-room 项目，不包含 QuickWork 或 Multica 的代码、样式、文案、迁移、资产或 Git 历史。
