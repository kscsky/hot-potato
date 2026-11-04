# 09 — E2E 与发布

> 状态：E2E 已验收；公开发布未执行
> 依赖：[01](./01-foundation.md) 到 [08](./08-mock-runner.md)
> 用户可见结果：评审者从干净 clone 启动项目，能走完核心接力闭环，CI 也能自动证明同一条路径。

## 目标

把核心闭环变成可复现 demo 和 release candidate：

- 一条启动命令、一条演示路径。
- 后端、前端和 E2E 全部进 CI。
- 可重复的种子数据与演示 workspace。
- 来自真实应用的截图和简短 README。
- 在公开部署前完成安全与运维基础。

## 参考行为

- `QW:e2e/auth.spec.ts`、`navigation.spec.ts`、`comments.spec.ts`
  - 观察：关键流程必须有浏览器级覆盖，不只依靠单测。
- `QW:.github/workflows/ci.yml`
  - 观察：独立 job 分层；集成测试使用真实 PostgreSQL service。
- `QW:SELF_HOSTING.md`
  - 观察：自部署者需要前置条件、环境变量、启动和恢复说明。
  - Hot Potato 必须按自己的真实架构重写。

不复制测试用例、CI YAML、部署文件或文档文本。

## Hot Potato 实现

### 自动化层次

1. **Go 单元**：状态机、auth token、handoff 校验。
2. **Go 集成**：真实 Postgres 上的 handler。
3. **Web 单元/组件**：Dashboard 分区、交棒表单、冲突处理。
4. **Playwright**：一条 happy path + 两条关键边界。
5. **契约**：OpenAPI 与生成客户端一致性。
6. **安全检查**：跨 workspace、CSRF、session 过期。

### Playwright 验收路径

```text
使用种子用户登录
→ 创建 workspace（如果未种子）
→ 创建 Agent → Human → Agent 路线
→ 第一棒 Agent 运行并进入 review
→ Approve
→ 人类回合变 ready
→ 填写 summary + next brief 交棒
→ 最后一棒 Agent 运行到 review
→ 最终 Approve
→ Issue 显示 done；刷新后状态不变
```

边界路径：

- 路线没有绑定 Agent：显示 waiting，不自动推进。
- 两个 tab 同时 pass 同一回合：一个成功，另一个收到冲突并安全刷新。

### Demo 数据

通过显式命令种子，不在生产启动时自动执行：

```bash
pnpm demo:seed
```

写入：

- 用户：`demo@hotpotato.local`
- Workspace：“Spud Lab”
- 两个 Agent：“Mash”和“Fry”
- 一条已完成路线、一条有 waiting 回合的进行中路线

生产环境未显式开启时，禁止 demo 登录和种子数据。

### CI

```text
install
  → format/lint/typecheck
  → Go unit
  → Go integration (Postgres service)
  → web component tests
  → build web
  → Playwright (API + web + Postgres)
  → 失败上传截图/trace
```

规则：

- 默认分支合并前 CI 必须绿。
- 测试数据库独立，不使用生产 secret。
- Playwright 失败自动上传 trace 和截图。

### README

保持简短：

1. 一句话产品承诺。
2. Hot Potato 自己的截图或短 GIF。
3. 前置条件。
4. `pnpm install` → `docker compose up -d db` → `pnpm dev`。
5. Demo 登录与三步路线演示。
6. 架构文档位置。
7. 当前限制：mock runner、未接真实 Agent 和交付集成。

### 公开演示前安全清单

- [ ] 非本地环境 session cookie 为 HTTP-only + Secure。
- [ ] 写请求启用 CSRF。
- [ ] 生产不存在默认 secret 或数据库密码。
- [ ] 登录、创建 workspace、创建 issue 有基础限流。
- [ ] 跨 workspace 访问被拒绝且有测试。
- [ ] 错误响应不暴露 SQL、token、栈。
- [ ] `.env.example` 只有占位符，无真实 secret。
- [ ] demo 账号和 workspace 有数据删除路径。
- [ ] 做过一次数据库备份/恢复演练。
- [ ] 所有视觉资产原创或具备兼容许可证。

### 发布门禁

满足以下全部条件才能称为“可以给别人用”：

- [ ] 干净 clone 可复现核心闭环。
- [ ] CI 绿且为必需检查。
- [ ] README 路径无需作者帮助即可完成。
- [ ] 有 demo 数据，并明确标注 Mock execution。
- [ ] 仓库没有旧项目代码、样式、文案、迁移、图片或历史。
- [ ] 已选择新仓库许可证。
- [ ] 公开演示则有隐私/条款路径。
- [ ] 数据库只允许内网/loopback，secret 随机生成。

## 明确不复用

- QuickWork 的测试、fixtures、CI YAML、截图、视频、README 和自部署文档。
- 它的 release artifact 或桌面打包流水线。

## 测试与验收

- `pnpm test` 与 `go test ./...` 本地通过。
- Playwright happy path 和两条边界通过。
- CI 在默认分支执行这些检查。
- 空白环境按 README 可启动并 seed。
- 公开 URL 分享前完成安全清单。
- 截图和网络请求中无旧项目资产。

## 完成定义

- [ ] 自动化测试全绿。
- [ ] Demo seed 和 README 可复现。
- [ ] 核心路径有浏览器截图/录屏。
- [ ] 安全清单完成。
- [ ] 没有旧项目 artifact。

## 风险与待定

- 正式部署、备份和公开隐私政策属于 MVP 后工作。
- 在真实 Agent 执行达到生产安全前，公开站点应保持只读/演示性质。
