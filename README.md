# Hot Potato

**一棒接一棒，事事有交代。** 人与 AI 智能体的接力工作台。

Hot Potato 把一条任务沿有序的回合推进。每个人或智能体负责一棒；没有交接就不能前进，智能体的产出先进入人工审核，跑不动的回合会停在原地，并给出准确原因。

![Hot Potato 落地页](docs/screenshots/landing.png)

## Handoff 协议：带责任的交付

> MCP 管工具，A2A 管通信，**Hot Potato 管带责任的交付**。

每个 agent 平台都会给你一段「我完成了」的总结。Hot Potato 给出的是一张**可校验的交接单**（`hotpotato.handoff/2`）：

- **提交 ≠ 验收**：模型提交交接，人验收，分开记录。
- **自报 ≠ 事实**：模型声明的交付物由执行环境实测存在性、大小和 SHA-256；「说了但没产出」会直接阻断批准。
- **自检 ≠ 机检**：检查项区分模型自报（`authority: self`）与平台实测（`authority: daemon`），平台不为自报背书。
- **信封与正文分离**：身份、血缘（`parents` 链）、时间戳由平台注入，模型伪造会被剥掉。
- **机器结论**：`effective_status` = 自报状态 ∧ 机器校验，路由和下一棒只认它。

```json
{
  "schema": "hotpotato.handoff/2",
  "handoff_id": "9c2f…",
  "parents": ["51cd…"],
  "from": { "kind": "agent", "name": "小序" },
  "status": "done",
  "effective_status": "partial",
  "artifacts": [
    { "path": "resume/简历.pdf", "verified": true, "sha256": "9f2c…", "hash_status": "hashed" }
  ],
  "checks": [
    { "name": "版式 QA", "status": "pass", "authority": "self" }
  ],
  "review": { "decision": "approved", "reviewer": "kscsky" }
}
```

规范全文：[docs/spec/handoff-v2.md](docs/spec/handoff-v2.md)；JSON Schema：[packages/contracts/handoff-v2.schema.json](packages/contracts/handoff-v2.schema.json)。

## 功能全景

- **接力路线**：任务按「棒」推进，支持智能体与成员混排；交接必须带摘要、下一棒说明和未决问题，否则不能前进。
- **需求预检**：创建任务时可选澄清流程——模型追问、你作答，确认理解一致才开工；某一轮失败可从断点续跑，不必从头再来。
- **Handoff v2 契约**：交付物机器核验、检查分级（自检/机检/人检）、`effective_status` 机器结论、跨棒血缘链。
- **验收向导**：交付物 → 检查来源 → 验收决定三步走；「接受交接」与「接受代码」是两个独立动作。
- **退回与接管**：支持「基于现状修正」（保留运行目录，告诉模型哪里错了）与「全部重做」；运行卡住可就地人工介入，处理后原回合继续。
- **失败治理**：错误四分类（网关/超时/解析/退出码），基础设施故障自动指数退避重试，原始输出留档可查。
- **MCP 与 Skills**：工作区级 MCP 服务器维护（stdio/HTTP、探活、密钥保管），按智能体绑定并配置工具白名单——预检放行哪些工具由你决定；Skills 同理。
- **多适配器**：Claude Code、Codex、Gemini、DeepSeek（dsh）、Pi，按智能体选择运行时与 harness。
- **桌面客户端**：Windows 安装包内捆绑 daemon，一键接入本机；本地目录绑定走客户端（浏览器无法触碰文件系统），绑定后浏览器同步可见、可访问。
- **协作面**：Inbox、评论（@智能体直接触发调用）、Squad、Playbook、记忆（注入与引用回存）、Autopilot。
- **仓库执行**：支持 worktree 隔离与 direct 本机目录两种模式，非 git 目录也可直接执行。

## 当前状态

- Go 单元测试与 PostgreSQL 集成测试通过；Web 组件测试 50 个、TypeScript、ESLint、Prettier、生产构建通过。
- Playwright 端到端测试 19 个通过：完整接力、预检澄清、验收向导、就地接管、仓库绑定、MCP 配置、移动端布局等。
- 真实 Claude Code smoke 已跑通（显式开启，消耗模型额度，默认 CI 不执行）。
- 项目定位为**自部署**，不提供仓库维护者运营的公共托管服务；SSE、限流和 daemon 协议仍假设单个 API 进程。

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

开发模式还会启动一个独立的 Prometheus 监听（默认 `127.0.0.1:9090/metrics`）；可用 `HP_METRICS_ADDR=off` 关闭。

## 生产自部署

生产路径不使用 `pnpm dev`。它使用两个生产镜像、独立迁移 job、PostgreSQL 内网、nginx 统一入口和 TLS：

```bash
cp .env.prod.example .env.prod
# 填写数据库密码、session secret、HTTPS 域名和 SMTP
docker compose -f compose.prod.yml --env-file .env.prod build
docker compose -f compose.prod.yml --env-file .env.prod run --rm migrate
docker compose -f compose.prod.yml --env-file .env.prod up -d
```

只有 nginx 暴露宿主机 80/443；API、Web、数据库和指标都在 compose 内网。日常迭代可用一键部署脚本
`scripts/deploy-dogfood.sh`（构建 → 迁移 → 替换 → 健康检查 → daemon 版本回报）。部署、回滚、
`/statusz`、指标、错误追踪和备份恢复见：

- [部署与可观测性](docs/operations/deployment.md)
- [备份与恢复](docs/operations/backup.md)

## 桌面客户端

桌面端（Electron）复用 Web 界面，额外提供浏览器做不到的本机能力：捆绑并托管 daemon、选择本地目录绑定为仓库资源、托盘常驻：

```bash
pnpm dev:desktop        # 开发模式
pnpm package:desktop    # 打出 Windows 安装包（内捆绑 daemon，开箱即用）
```

在客户端里把本机目录绑定给仓库后，浏览器端同步可见该资源；direct 模式下任务直接在所选目录执行。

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

## 真实 Agent Runtime

默认演示使用 Mock。要让真实 CLI 执行某一棒：

1. 打开 **运行时 → 接入运行时**，创建运行时并复制一次性 token（或直接用桌面客户端，daemon 已捆绑）。
2. 手动接入则构建并启动本机 daemon：

```bash
cd services/daemon
go build -o hotpotato-daemon ./cmd/hotpotato-daemon
./hotpotato-daemon --server http://localhost:8080 --token <runtime-token> --adapter claude
```

3. 创建或编辑智能体时选择适配器（`claude` / `codex` / `gemini` / `deepseek` / `pi`）和这台运行时，按需绑定 MCP 服务器与 Skills。绑定后，智能体回合会由 daemon 领取；运行时离线时回合停在 `runtime_offline`，daemon 恢复心跳后自动继续。
4. Issue 详情可以查看实时执行日志与心跳进度（静默 harness 也有 30 秒心跳），并由工作区管理者或任务创建者取消运行。

daemon 配置也可以放在 `~/.hotpotato/daemon.json`，或使用 `HP_SERVER_URL`、`HP_RUNTIME_TOKEN`、`HP_AGENT_ADAPTER`、`HP_AGENT_CLI`、`HP_AGENT_CLI_ARGS`。`--adapter fake` 是不调用真实 CLI 的演示适配器。默认 CLI 参数保守；包含自动批准权限的参数必须显式加 `--allow-dangerous-args`。

失败与恢复：

- 失败按四类归因：**网关故障**（自动指数退避重试）、**超时**、**结果解析失败**（原始输出留档可展开）、**进程退出码**；UI 明确区分「模型犯蠢」与「平台故障」。
- CLI 不存在、启动失败、非零退出等不可重试错误：run 进入 `failed`，回合停在 `waiting(agent_failed)`。
- 超时或用户取消：run 进入 `cancelled`；取消会终止整个进程树，不会无限重试。
- daemon 崩溃、租约过期或 complete/fail 未送达：API 按租约回收并重试，最多 `MaxAttempts` 次，之后停在 `agent_failed`。
- 重复 complete/fail 是幂等的；取消请求到达后，迟到的 complete 会被拒绝，不会产生第二个 handoff。
- 澄清会话任一轮失败可从断点续跑，已问已答保留。

安全边界：

- Runtime token 只在创建时显示一次，数据库只存 SHA-256；撤销立即生效。
- daemon 不继承 API 的数据库、session 或 runtime token 环境变量；子进程只拿到 OS 基础变量和 CLI 自己的模型凭证。
- worktree 模式每次运行使用独立工作目录；direct 模式在本机所选目录直接执行（由桌面客户端显式绑定）。
- MCP 服务器密钥（env/请求头）只在服务端保管、不下发界面回显；预检模式只放行你配置的工具白名单。
- daemon 与 API 双层脱敏 Bearer、API key、数据库 URL、绝对用户路径等敏感内容。
- 单条事件 8000 字符、单批 200000 字符；每个 run 默认最多 1 MiB 日志，超限后写入 `log_truncated` 并停止保存。
- 运行日志默认保留 30 天；每个工作区默认 3 个活跃 run、每 Agent 1 个并发、每日 50 个 run，超限返回 `quota_exceeded`。
- Runtime token 支持轮换和撤销；轮换后旧 token 立即失效，新 token 只显示一次。

可选的真实 CLI smoke（会消耗模型额度，默认 CI 不执行）：

```bash
cd services/daemon
HP_RUN_REAL_AGENT_SMOKE=1 go test -tags=agentintegration ./internal/adapter -run TestClaudeCodeSmoke -count=1 -v
```

## 测试

```bash
pnpm test                 # CLI + API + daemon + Web 组件测试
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
pnpm e2e
```

## 架构

实现说明见 [docs/architecture.md](docs/architecture.md)，逐步执行方案见 [docs/execution/](docs/execution/)。HTTP 契约的唯一来源是 [packages/contracts/openapi.yaml](packages/contracts/openapi.yaml)；TypeScript 类型由它生成，Go 端有契约测试保持一致。交接协议规范见 [docs/spec/handoff-v2.md](docs/spec/handoff-v2.md)。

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
- Runtime token 可轮换/撤销，旧 token 立即失效；列表只展示前缀。
- 运行日志在 daemon 和 API 双层脱敏，并有单条、单批、单 run 上限与保留期限。
- 每工作区限制活跃 run、Agent 并发和每日任务数，超限返回稳定的 `quota_exceeded`。
- 内部错误原因只进日志，不返回客户端。

## 当前限制

- 仅面向自部署；不提供由仓库维护者运营的公共托管服务。
- 配额使用固定默认值，管理页面和费用限制尚未实现。
- 运行日志按保留期清理；已完成 run 的空壳记录保留用于审计。
- 检查项的平台复跑（`authority: daemon` 自动重跑命令）尚未实现，目前机检仅覆盖交付物存在性与哈希。
- SSE、限流、模拟 worker 和 daemon 协议只支持单 API 进程。
- direct 模式的执行边界是桌面客户端显式授权的本机目录，不是容器沙箱。
- 桌面端目前只打 Windows 安装包；没有计费与 GitHub 集成。

## 许可证

本项目以 **Apache License 2.0** 发布，仅面向自部署。见 [LICENSE](LICENSE)、
[NOTICE](NOTICE) 和 [许可证决策记录](docs/legal/licensing.md)。

法律与运行信息：

- 部署后提供 `/privacy`、`/terms`、`/data-deletion`、`/status`、`/support` 页面。
- [故障响应](docs/operations/incidents.md)
- [公开演示隔离](docs/operations/public-demo.md)
- [Clean-room 审计](docs/legal/clean-room-audit.md)

本仓库是从 [docs/execution/](docs/execution/) 独立实现的 clean-room 项目，不包含任何 fork 项目的代码、样式、文案、迁移、资产或 Git 历史。
