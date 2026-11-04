# 01 — 基础工程

> 状态：已实现并验收
> 依赖：[00](./00-clean-room-rules.md)
> 用户可见结果：新开发者从干净 checkout 启动数据库、API 和 Web 壳。

## 目标

建立最小可复现的开发环境：

- PostgreSQL，端口只绑定本机。
- Go API 的 `/healthz` 和 `/readyz`。
- Next.js Web 壳和 Hot Potato 设计 tokens。
- 根目录一条 `pnpm dev` 启动前后端，不依赖 `make`。
- `.env.example` 解释所有必需变量。
- CI 能安装依赖、类型检查并跑第一批测试。

## 参考行为

- `QW:README.md`
  - 只参考交付标准：陌生人按一条短路径就能启动。
  - 不复制命令、文案和结构。
- `QW:docker-compose.selfhost.yml`
  - 只参考“用 Compose 管理数据库”的方式。
  - 必须修正其端口暴露问题：Hot Potato 所有开发端口只绑 `127.0.0.1`，数据库密码不能有弱默认值。
- `QW:Makefile`
  - 只参考“常见开发任务有可发现入口”。
  - Hot Potato 用 pnpm scripts 和直接 Go 命令。

## Hot Potato 实现

### 目录结构

```text
apps/web/                 Next.js App Router
services/api/             Go API
  cmd/api/main.go
  internal/config/
  internal/store/
  internal/httpapi/
  migrations/
packages/contracts/       OpenAPI 源文件
docs/execution/
docker-compose.yml
.env.example
package.json
pnpm-workspace.yaml
```

### 数据库

- PostgreSQL 17。
- Compose 服务名 `db`；宿主机端口从 `HP_DB_PORT` 读取，默认 `55432`，绑定 `127.0.0.1`。
- 密码来自 `HP_DB_PASSWORD`；为空时拒绝启动。
- 数据卷 `hot-potato-db`。
- 健康检查使用 `pg_isready`。

### Go API

- 环境变量加载配置；缺少数据库 URL、session secret、监听地址时 fail closed。
- `/healthz` 只返回进程存活。
- `/readyz` 检查数据库连接。
- 请求日志包含 request ID、方法、路径、状态码、耗时。
- 收到 SIGINT/SIGTERM 时优雅关闭。

### Web

- Next.js 16 App Router、TypeScript strict、Tailwind 4。
- `/` 暂时展示 Hot Potato wordmark 和 “Pass it before it drops.”
- API 基地址在服务端读取，浏览器不接触服务端密钥。
- 设计 tokens 使用 [06](./06-web-shell-and-landing.md) 的定义，不用旧项目样式。

### 根命令

```json
{
  "scripts": {
    "dev": "node scripts/dev.mjs",
    "dev:web": "pnpm --filter web dev",
    "dev:api": "go run ./cmd/api",
    "test": "pnpm run test:go && pnpm run test:web",
    "test:go": "cd services/api && go test ./...",
    "test:web": "pnpm --filter web test",
    "typecheck": "pnpm --filter web typecheck"
  }
}
```

`scripts/dev.mjs` 负责启动/等待 Postgres，再并行启动 API 和 Web；Ctrl+C 同时停止两个进程。

## 明确不复用

- QuickWork 的 Compose、Makefile、环境变量命名、目录结构、迁移器和脚本。
- Web 壳、字体、tokens、颜色和文案。

## 测试与验收

- API：`/healthz` 返回 200；数据库不可达时 `/readyz` 失败。
- 配置：缺 secret 或无密码数据库配置时拒绝启动；测试环境可显式覆盖安全值。
- Web：`/` 渲染无服务端异常。
- 手工：新建 `.env` → `pnpm install` → `pnpm dev` → 两个进程均就绪。

## 完成定义

- [ ] `docker compose up -d db` 在 Windows/macOS/Linux 都能运行。
- [ ] `pnpm dev` 同时启动 API 和 Web。
- [ ] `curl http://127.0.0.1:8080/healthz` 返回 `{"status":"ok"}`。
- [ ] Web 显示 Hot Potato 品牌，没有任何旧项目资产。
- [ ] CI 通过安装、Go 测试、Web 类型检查和测试。
- [ ] 仓库中没有复制的代码、资产或迁移。

## 风险与待定

- 数据库端口暂时固定 `55432`，通过 env 可覆盖；后续再考虑每个 worktree 自动分配。
- 开发期允许前端直连 API；生产环境改为同源代理，避免 CORS 和 cookie 复杂度。
