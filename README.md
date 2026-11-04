# Hot Potato

**接住再走，别让它掉。** 人与 AI 智能体的接力工作台。

Hot Potato 把一条任务沿有序的回合推进。每个人或智能体负责一棒；没有交接就不能前进，智能体的产出先进入人工审核，跑不动的回合会停在原地，并给出准确原因。

![Hot Potato 落地页](docs/screenshots/landing.png)

## 当前状态

M0、M1、M2 已完成，核心闭环已通过本地验收：

- Go 单元测试通过。
- Go + PostgreSQL 集成测试通过。
- Web 组件测试通过。
- TypeScript 类型检查、ESLint、Prettier 通过。
- Playwright 端到端测试 8/8 通过：完整接力、无智能体停住、双标签冲突、智能体增删停用、移动端布局。

当前仍是**演示版**：认证为演示级，智能体执行为模拟执行，SSE、限流和 worker 都假设单个 API 进程。真实 Agent daemon、桌面端、移动端、计费和外部集成尚未开始。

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

API 默认监听 `127.0.0.1:18080`。如果端口被占用，需要同时修改 `.env` 里的 `HP_HTTP_ADDR`、`HP_HEALTH_URL` 和 `HP_API_BASE_URL`。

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

## 测试

```bash
pnpm test                 # Go 单元测试 + Web 组件测试
pnpm lint                 # ESLint
pnpm format:check         # Prettier
pnpm typecheck            # TypeScript strict
pnpm --filter web build   # Web 生产构建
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

- 密码使用 Argon2id；session token 只保存 SHA-256 哈希。
- `hp_session` 为 HttpOnly、SameSite=Lax，生产环境 Secure。
- 已认证写操作使用签名的 double-submit CSRF token。
- 跨工作区资源返回 `404`，不返回 `403`。
- 幂等键按用户和请求体隔离，保留 24 小时。
- 登录、注册和创建接口有固定窗口限流。
- 内部错误原因只进日志，不返回客户端。

## 当前限制

- 认证是演示级：没有邮箱验证、密码重置或邀请。
- 智能体始终是模拟执行：没有真实 CLI、沙箱或模型凭证。
- SSE、限流和模拟 worker 只支持单 API 进程。
- 没有部署、计费、GitHub 集成、桌面端或移动端。
- 仓库尚未选择许可证。
- 第三方依赖使用 MIT、BSD 或 Apache-2.0 兼容许可证；内置的 Fraunces、DM Sans 和 IBM Plex Mono 字体使用 SIL OFL 1.1。

本仓库是从 [docs/execution/](docs/execution/) 独立实现的 clean-room 项目，不包含 QuickWork 或 Multica 的代码、样式、文案、迁移、资产或 Git 历史。
