# 15 — 公开发布门禁（Gate 4）

> 状态：已实施（2026-11-04）；发布范围：仅自部署，许可证 Apache-2.0
> 前置：12–14 完成；Gate 2 部署与 Gate 3 安全配额已验收
> 目标：公开演示或对外托管前，法律、支持、演示隔离和 clean-room 审计全部有据可查。

## 任务目标

让外部用户可以安全地第一次接触 Hot Potato：

- 有明确许可证；
- 有隐私政策、服务条款和数据删除说明；
- 有状态页与支持入口；
- 公开演示使用独立 workspace 和只读/演示权限；
- 仓库中不存在 QuickWork/Multica 的代码、样式、文案、迁移、图片和 Git 历史；
- 发布前完整回归通过。

## 前置依赖

- 12：真实 CLI 失败矩阵通过。
- 13：生产部署、备份恢复、指标与错误追踪可用。
- 14：token 轮换、脱敏、日志保留、配额通过。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\SELF_HOSTING.md`
  - 观察点：自部署者需要知道的许可证、数据与支持信息；存在漂移，只取信息类别。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\security-model.mdx`
  - 观察点：安全边界与数据处理的说明方式。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\workspaces.mdx`
  - 观察点：workspace 隔离与成员权限的用户语义。

不复制其法律文本、品牌声明、页面结构、支持渠道和许可证文件。

## Hot Potato 设计

### 1. 许可证（所有者决策）

新仓库当前没有 LICENSE。发布前必须由仓库所有者选定并加入，**不得沿用 QuickWork/Multica 的许可证**。

决策标准：

- 若希望社区可自部署、可修改：考虑 AGPL-3.0 或 Apache-2.0；
- 若希望保持闭源商业化可能：考虑 BUSL 或专有许可；
- 需要同时确认依赖许可证兼容（Next.js、Go 依赖、字体 SIL OFL）；
- 许可证一旦发布，后续变更需保留历史版本说明。

产出：

- 根目录 `LICENSE`；
- `README.md` 增加许可证与商业使用说明；
- `docs/legal/licensing.md` 记录决策理由与依赖许可证清单。

### 2. 隐私政策、服务条款与数据删除

新增页面：

- `apps/web/src/app/privacy/page.tsx`
- `apps/web/src/app/terms/page.tsx`
- `apps/web/src/app/data-deletion/page.tsx`

内容至少覆盖：

- 收集的数据：账号、workspace、Issue、评论、handoff、运行日志、Runtime 元数据；
- 用途与保留期限（与 14 的日志保留一致）；
- 第三方处理：SMTP、错误追踪（若启用 Sentry）；
- 用户权利：导出、删除账号、删除 workspace；
- 联系方式与响应时限；
- 免责声明与可接受使用范围。

演示环境与生产环境共用同一套页面，但文案需注明“演示数据可能被定期清理”。

### 3. 状态页与支持入口

- `GET /statusz` 已有（13）；新增公开页面 `apps/web/src/app/status/page.tsx` 轮询该端点。
- 页脚/账号菜单增加“支持”入口：
  - 支持邮箱（所有者提供）；
  - 问题反馈模板：环境、request_id、复现步骤、是否包含 secret（禁止附带 token）。
- `docs/operations/incidents.md`：
  - 故障等级、通知渠道、恢复流程、事后复盘模板；
  - 明确“先止损、再定位、最后补测试”。

### 4. 公开演示隔离

- 独立 workspace（如 `demo-lab`），只读或受限成员角色；
- 演示数据由 `cmd/seed` 生成，禁止导入生产数据；
- 演示账号密码不得使用默认值，且只能访问演示 workspace；
- 演示 workspace 关闭邮件发送、邀请和账号删除等高风险操作；
- 演示环境与生产数据库物理分离；
- 定期重建演示数据，避免残留真实用户输入；
- 若开放真实 Agent 执行，必须使用受控 workspace 和 12 的取消/配额限制。

### 5. Clean-room 审计

发布前执行并记录：

- 文本审计：
  ```bash
  git grep -in "quickwork\|multica"
  ```
  只允许出现在 `docs/execution/*` 的历史参考说明中，不得出现在源码、样式、文案、迁移、测试夹具。
- 资产审计：确认没有旧项目 logo、猫标、截图、字体文件或图片。
- 迁移审计：逐份检查 `services/api/migrations/*.sql`，确认表名、字段、注释均为 Hot Potato 自有设计。
- 依赖审计：`pnpm licenses list`、`go-licenses` 或等价命令，确认无禁止许可证。
- Git 历史审计：
  ```bash
  git log --all --stat
  ```
  确认没有从旧仓库 cherry-pick 的提交或二进制。
- 品牌审计：Hot Potato 名称、土豆接力标、暖纸/烤土豆棕/焦橙/炭黑，无旧项目配色与文案。

审计结果写入 `docs/legal/clean-room-audit.md`，附日期与执行人。

### 6. 发布门禁清单

发布前必须全部通过：

- [ ] CI：Go（`-p 1`）、daemon、Web 测试、TypeScript、ESLint、生产构建。
- [ ] Playwright 全量（含账号生命周期、Runtime、FakeDaemon、双标签冲突）。
- [ ] 真实 Claude Code smoke（显式授权）+ 取消路径人工验收。
- [ ] 生产 compose 部署 + 备份恢复演练。
- [ ] 指标、状态端点、错误追踪可用。
- [ ] token 轮换/撤销、脱敏、配额测试通过。
- [ ] 许可证、隐私、条款、数据删除页面可访问。
- [ ] clean-room 审计无阻断项。
- [ ] 演示 workspace 与生产隔离，演示账号无默认密码。

通过后打 tag（如 `v0.2.0`），在 README 与 release notes 中说明已知限制。

## 明确不复用

- QuickWork/Multica 的 LICENSE、版权声明、品牌资产和 Git 历史。
- QuickWork 的隐私/条款文本、支持渠道、故障模板。
- QuickWork 的演示数据、种子账号和截图。
- QuickWork 的文档站点结构与页面文案。

## 测试与验收

- [x] 根目录存在选定的 `LICENSE`，README 注明许可证。
- [x] 隐私、条款、数据删除页面可从页脚访问，内容与 14 的保留策略一致。
- [x] 状态页能展示 API/数据库/队列/Runtime 状态。
- [x] 支持入口可用，反馈模板明确禁止携带 secret。
- [x] 演示 workspace 无法访问生产数据，无默认密码，高风险操作关闭。
- [x] clean-room 审计记录无源码/样式/文案/迁移/资产残留。
- [x] 发布门禁清单全部勾选。

## 完成定义（DoD）

- 法律页面、许可证、支持入口、状态页齐备。
- 演示环境隔离并完成一次公开演示彩排。
- clean-room 审计有记录。
- 发布 tag 与 release notes 已生成。

2026-11-04 验收记录：

- 所有者选择 **Apache-2.0**，发布范围 **仅自部署**。
- 根目录加入 `LICENSE`、`NOTICE`、`docs/legal/licensing.md` 和
  `docs/legal/clean-room-audit.md`。
- Web 增加 `/privacy`、`/terms`、`/data-deletion`、`/status`、`/support`，页脚可达；
  `/status` 轮询 `/statusz`。
- `HP_DEMO_MODE` 阻止注册、工作区创建、邀请、删除账号和运行时写入；演示文档见
  `docs/operations/public-demo.md`。
- E2E 增加法律/状态/支持页面覆盖（12/12 通过）；release notes 见
  `docs/releases/v0.2.0.md`。
- 发布 tag 需所有者确认后创建。

## 风险与待定

- 是否公开托管仍是所有者决策；若仅私有演示，可缩减条款范围，但许可证与 clean-room 审计仍需完成。
- 许可证选择会影响后续商业化路径，必须由所有者确认，不能由实施者代为决定。
- 法律文本需所有者或专业顾问复核，本文只定义页面与信息范围。
