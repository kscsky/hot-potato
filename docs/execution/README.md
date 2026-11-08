# Hot Potato — 任务执行方案

> 阶段：自部署版本 v0.2.0 门禁已完成（2026-11-05）；平台地基方案见 [PLATFORM.md](./PLATFORM.md)。
> Clean-room 基线：本仓库不包含从 QuickWork / Multica 复制的源码、样式、文案、迁移、资产或 Git 历史。

Hot Potato 是一个“人和 Agent 按路线接力完成同一件事”的工作区。第一阶段只证明一个闭环：**创建带路线的 Issue → Agent 跑完一棒 → 人审核交接 → 交给下一棒 → 完成且不丢上下文。**

## 使用方式

1. 先读 [00-clean-room-rules.md](./00-clean-room-rules.md)。
2. 按下面的依赖顺序执行，一次只做一个任务。
3. 每份方案都有自己的验收标准和完成定义。
4. 代码存在不等于完成；必须通过该任务的验收路径后才能标记完成。
5. 行为参考只允许阅读，不允许搬运实现。

## 任务索引

| 序号 | 方案 | 依赖 | 状态 | 用户可见结果 |
|---|---|---|---|---|
| 00 | [Clean-room 规则](./00-clean-room-rules.md) | — | 已生效 | 不会被旧项目代码污染 |
| 01 | [基础工程](./01-foundation.md) | 00 | 已验收 | 一条命令启动数据库、API、Web 壳 |
| 02 | [认证与工作区](./02-auth-and-workspaces.md) | 01 | 已验收 | 用户能登录并进入隔离的 workspace |
| 03 | [Agent](./03-agents.md) | 02 | 已验收 | workspace 可以创建可指派的 Agent |
| 04 | [Issue 与接力状态机](./04-issues-and-relay.md) | 02、03 | 已验收 | 路线、回合、交接、审核、等待、跳过 |
| 05 | [HTTP API 与实时事件](./05-http-api-and-realtime.md) | 02、04 | 已验收 | workspace-scoped 命令与 Issue 实时更新 |
| 06 | [Web 壳与落地页](./06-web-shell-and-landing.md) | 01 | 已验收 | Hot Potato 中文品牌入口 |
| 07 | [Dashboard 与详情页](./07-dashboard-and-issue-detail.md) | 04、05、06 | 已验收 | 完整的中文核心闭环界面 |
| 08 | [Mock Runner](./08-mock-runner.md) | 04、05 | 已验收 | Agent 回合自动推进到审核 |
| 09 | [E2E 与发布](./09-e2e-and-release.md) | 01–08 | E2E 已验收，发布未执行 | 核心闭环自动验收、可复现 |
| 10 | [真实 Agent Runtime](./10-real-agent-runtime.md) | 09 + 基线提交 | 已实施，FakeDaemon E2E 与真实 Claude Code smoke 通过 | daemon + Claude Code 适配器 + 执行日志 |
| 11 | [可交付版本](./11-production-readiness.md) | 10 + 真实 smoke | Gate 0–3 已实施，Gate 4 待实施 | 生产认证、部署运维、安全与发布门禁 |
| 12 | [真实 Agent 失败矩阵](./12-agent-failure-matrix.md) | 10 + 真实 smoke | 已实施并验收 | 取消、超时、失败、重复上报都有确定状态 |
| 13 | [部署、备份与可观测性](./13-deployment-and-observability.md) | 12 | 已实施并完成演练 | 干净机器可部署，删库可恢复，指标可定位 |
| 14 | [安全、运行时与配额](./14-security-and-quotas.md) | 13 | 已实施并验收 | token 可轮换，日志脱敏，配额可控 |
| 15 | [公开发布门禁](./15-public-launch.md) | 12–14 | 已实施（仅自部署） | 许可证、条款、演示隔离与 clean-room 审计 |
| 16 | [下一阶段重构计划](./16-next-phase-refactor.md) | 15 | R1/R2 待实施 | 拆分大模块、测试库隔离、多实例与沙箱边界 |
| 17 | [协作层](./17-collaboration-layer.md) | 15 + 16 R1/R2 | 待实施 | 评论、我的回合 Inbox、站内通知与 Agent 评论 |
| 18 | [Squad 与 Playbook](./18-squads-and-playbooks.md) | 17 | 待实施 | 组队、借出 Agent、保存并复用路线 |
| 19 | [团队记忆](./19-knowledge-memory.md) | 18 | 待实施 | 记忆检索、注入、引用与沉淀 |
| 20 | [Skills、Autopilot 与集成](./20-skills-autopilot-integrations.md) | 18–19 | 待实施 | 技能、定时派发、Slack/Webhook 通知 |
| 21 | [容器沙箱执行](./21-container-sandbox.md) | 12、16 R1/R2 | 待实施 | Agent CLI 在一次性容器内运行，可取消、无残留 |
| 22 | [多 API 实例](./22-multi-instance.md) | 13、17、20 | 待实施（按需） | 多副本下事件、限流、调度不重复 |
| 23 | [仓库与产物层](./23-repository-and-artifacts.md) | 21 | 待实施 | worktree、分支、diff、附件与对象存储 |
| 24 | [UI 设计系统](./24-ui-design-system.md) | 21–23 | 待实施 | 成品 HTML 先验收，再实现平台界面 |
| 25 | [接入与触发](./25-access-and-triggers.md) | 10、17、20 | 服务端已实现 | @Agent、Webhook、Slack 触发 |
| 26 | [多 Agent 适配器](./26-multi-adapter.md) | 10、12、21 | 已实现 | Agent 可选 Claude/Codex/Gemini 等本地 CLI |
| 27 | [Projects 与项目资源](./27-projects-and-resources.md) | 4、18、23 | 服务端已实现 | 项目分组、默认仓库与路线 |
| 28 | [VCS 完整链路](./28-vcs-github.md) | 23、25 | 服务端已实现 | GitHub OAuth、clone、PR、状态回写 |
| 29 | [Chat、PAT 与 CLI](./29-chat-pat-cli.md) | 17、25 | 服务端已实现 | 对话、个人 token、命令行入口 |
| 30 | [语义记忆与 S3](./30-semantic-memory-and-s3.md) | 19、23 | 服务端已实现 | 本地向量检索、S3 对象存储 |
| 31 | [桌面端与移动端](./31-desktop-and-mobile.md) | 29 | 服务端已实现（客户端待建） | 桌面执行管理、移动审核 |
| 32 | [SaaS 组织、SSO 与计费](./32-saas-org-sso-billing.md) | 21、22、30 | 服务端已实现（按需） | 组织、企业登录、订阅与用量 |
| 33 | [UI 页面清单](./33-ui-page-inventory.md) | 25–32 | 清单 | 后续功能对应的页面、路由与状态 |
| 34 | [平台 API 契约](./34-api-contracts.md) | 25–32 | 服务端已实现 | 前后端可并行开发的接口、权限、错误与事件契约 |
| 35 | [触发升级规则](./35-trigger-promotion-rules.md) | 25、04、17 | 待实施 | 评论/外部触发何时升级为 turn 或 handoff |
| 36 | [真实接入闭环](./36-live-integrations.md) | 25、28、30 | 待实施 | Slack/Telegram/Lark/GitHub/S3 真实环境验收 |
| 37 | [真多适配器与沙箱](./37-real-adapters-and-sandbox.md) | 26、21 | 待实施 | Codex 专用 adapter 与每适配器镜像 |
| 38 | [真语义记忆](./38-real-semantic-memory.md) | 19、30 | 待实施 | 真实 embedding、混合检索与评测 |
| 39 | [原生客户端](./39-native-clients.md) | 29、17、21 | 待实施 | 可安装桌面端与移动端 |
| 40 | [SaaS 上线](./40-saas-live.md) | 22、30、32 | 待实施（按需） | 真实 SSO、计费、组织运营 |

## 当前验收结果

2026-11-04，在当前 Windows 开发环境完成：

```text
Go API 单元测试：通过
Go API + PostgreSQL 集成测试：通过
Daemon 单元测试：通过
Web 组件测试：5/5 通过
TypeScript：通过
ESLint：通过
Prettier：通过
Web 生产构建：通过
Daemon 编译：通过
Playwright：12/12 通过
真实 Claude Code smoke：通过（成功 41s，取消约 9.5s，完整 Agent → Human → Agent 路线完成）
Gate 1 账号生命周期：集成测试与 E2E 通过
Gate 0 失败矩阵：adapter/loop/API 自动化测试与真实取消验收通过
Gate 2 部署：生产镜像、compose、迁移、指标、/statusz、备份恢复演练通过
Gate 3 安全：token 轮换/撤销、双层脱敏、日志上限与保留、三类配额测试通过
Gate 4 发布：Apache-2.0、法律/状态/支持页面、演示隔离、clean-room 审计通过
```

Playwright 覆盖：

- 智能体名册创建、停用、删除
- 落地页演示与停住回合
- 登录页中文
- 390px 移动端无横向溢出
- 已完成的演示路线截图
- 智能体 → 成员 → 智能体的完整接力
- 未绑定智能体的等待路线
- 双标签页交棒冲突
- Runtime 创建与 Agent 绑定
- FakeDaemon 执行、实时日志、取消和 Runtime 离线等待
- 注册 → 邮箱验证 → 创建工作区 → 邀请成员 → 接受邀请

当前运行：

```text
API: http://127.0.0.1:18080
Web: http://localhost:3000
演示工作区: /w/spud-lab
演示账号: demo@hotpotato.local
```

仍未完成：接入与触发、多适配器、Projects、VCS 完整链路、Chat/PAT/CLI、语义记忆/S3、桌面/移动端、SaaS。

## 下一步

1. 按 [v0.3.0 发布计划](../releases/v0.3.0.md) 完成验证清单；所有者确认后创建 `v0.3.0` tag。
2. 服务端与页面骨架已实现；下一步按 35 触发升级 → 37 真适配器 → 38 真语义记忆 → 36 真实接入验收推进。
3. 39 原生客户端与 40 SaaS 上线单独立项；22 多实例在 SaaS 前必须完成。
4. UI 页面继续按 [24-ui-design-system.md](./24-ui-design-system.md) 的 HTML-first 流程设计，功能方案不包含页面。

## 参考标记

方案里的 `QW:` 前缀表示“去 `D:\IdeaProjects\quickwork` 阅读该路径，只观察对应产品行为”：

- `QW:` 后面是文件或页面路径。
- 参考只用于理解用户流程、状态和边界。
- 参考不等于可以复制：实现、样式、文案、迁移、测试数据、截图和资产一律重写。
- 每份方案的“Hot Potato 实现”才是唯一实现依据。

## 里程碑

- **M0**：01 基础工程
- **M1**：02 认证与工作区、03 Agent、04 接力状态机
- **M2**：05 API/实时、06 Web 壳、07 Dashboard/详情、08 Mock Runner
- **M3**：09 E2E 与发布
- **M4**：10 真实 Agent Runtime（已实现，FakeDaemon 与真实 smoke 通过）
- **M5**：11 可交付版本（12–15 已完成，仅自部署）

## 已定决策

- 产品名：**Hot Potato**
- Slogan：**接住再走，别让它掉。**（英文原文：Pass it before it drops.）
- 技术栈：Go API、PostgreSQL、Next.js Web
- 界面语言：中文（品牌名保留 Hot Potato）
- M4 已接入真实 daemon 和 Claude Code 适配器；MockRunner 仍作为本地演示与测试实现
- 暂不做：桌面端、移动端、Autopilot、知识库、GitHub 集成、计费
- 新仓库不带旧项目 License；后续由所有者另行选择新许可证
