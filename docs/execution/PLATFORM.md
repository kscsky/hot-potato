# Hot Potato 平台地基蓝图

> 2026-11-05  
> 定位：把 QuickWork 的“工作和 Agent 像接力一样流动”落到 Hot Potato 的重构版本。

## 一句话主旨

**任务是路线，不是提示词；每一棒由人或 Agent 持有，每次交接有包，每个停顿有原因。**

Hot Potato 不复制 QuickWork 的代码和品牌，只保留这条产品逻辑，并用独立实现重建。

## 平台分层

```text
┌─────────────────────────────────────────────┐
│ 客户端 / 发布        Web（已） · 桌面 · 移动   │
├─────────────────────────────────────────────┤
│ 自动化与集成         Skills · Autopilot · 通知 │  20
├─────────────────────────────────────────────┤
│ 团队记忆             检索 · 注入 · 引用 · 沉淀 │  19
├─────────────────────────────────────────────┤
│ 配置层               Squad · Playbook         │  18
├─────────────────────────────────────────────┤
│ 协作层               评论 · Inbox · 通知       │  17
├─────────────────────────────────────────────┤
│ 接力核心             Issue · Turn · Handoff    │  04–08 已验收
├─────────────────────────────────────────────┤
│ 执行底座             Runtime · Daemon · Run    │  10 / 12 已验收
├─────────────────────────────────────────────┤
│ 账号与运维           认证 · 部署 · 安全 · 配额 │  02 / 11–15 已验收
└─────────────────────────────────────────────┘
```

## 当前地基（已完成）

| 层 | 能力 | 状态 |
|---|---|---|
| 账号 | 注册、登录、验证、重置、邀请、删除、导出 | 已验收 |
| 工作区 | 多租户隔离、成员角色 | 已验收 |
| 接力 | 路线、回合、交接、审核、等待、跳过、改派 | 已验收 |
| 执行 | Runtime、daemon、claim/lease/心跳/取消、Claude 适配器 | 已验收 |
| 实时 | outbox + SSE | 已验收 |
| 运维 | 生产镜像、compose、迁移、备份恢复、指标、状态端点 | 已验收 |
| 安全 | token 轮换、双层脱敏、日志保留、配额、CLI 白名单 | 已验收 |
| 发布 | Apache-2.0、法律页、演示隔离、clean-room 审计 | 已验收 |
| 协作 | 评论、我的回合、站内通知、用户级 SSE | 已验收 |
| 配置 | Squad、借出 Agent、Playbook 快照派发 | 已验收 |
| 记忆 | 分块检索、统一注入、引用、沉淀、知识开关 | 已验收 |
| 自动化 | Skills、cron Autopilot、Slack/Webhook、GitHub 链接 | 已验收 |
| 沙箱 | 一次性容器、只挂载工作目录、资源上限、取消清理 | 已验收（真实 Claude 沙箱 run 已通过） |
| 多实例 | Postgres 事件扇出、共享限流、单写维护、实例标识 | 已验收（本地双实例 + nginx 浏览器 SSE） |
| 仓库与产物 | worktree/direct、分支延续、diff、附件、local 对象存储 | 已验收（S3 待实现） |

## 平台地基 v1（已完成，2026-11-05）

完成 17–20 后，Hot Potato 具备：

1. **人和 Agent 在同一工作台**：评论、Inbox、通知。
2. **可配置的团队**：Squad 定义谁和哪个 Agent 参与。
3. **可复用的路线**：Playbook 保存并派发路线。
4. **有记忆的团队**：每个回合自动带入团队记忆，且能追溯引用。
5. **可自动化的平台**：Skills、定时 Autopilot、出站通知。

这五条完成后，才称得上“QuickWork 式平台”，而不只是“一个能跑的接力执行器”。

## 里程碑

| 里程碑 | 内容 | 文档 | 用户可见结果 |
|---|---|---|---|
| M6 | 协作层 | [17](./17-collaboration-layer.md) | 评论、我的回合、通知 |
| M7 | 配置层 | [18](./18-squads-and-playbooks.md) | 建小队、存路线、复用派发 |
| M8 | 记忆层 | [19](./19-knowledge-memory.md) | Agent 自动带团队记忆并可引用 |
| M9 | 自动化层 | [20](./20-skills-autopilot-integrations.md) | 技能、定时任务、Slack/Webhook |
| M10 | 执行隔离 | [21](./21-container-sandbox.md) | Agent 在一次性容器内运行 |
| M11 | 仓库与产物 | [23](./23-repository-and-artifacts.md) | 分支、diff、附件与对象存储 |
| M12 | 水平扩容 | [22](./22-multi-instance.md) | 多 API 实例共享事件与限流（按需） |
| M6.0 | 结构准备 | [16](./16-next-phase-refactor.md) R1/R2 | `execution.go` 拆分、测试库隔离 |
| M13 | 接入与触发 | [25](./25-access-and-triggers.md) | @Agent、Webhook、Slack（API 已实现，Slack 入站/回复） |
| M14 | 多适配器 | [26](./26-multi-adapter.md) | Claude/Codex/Gemini（API 与 daemon 已实现） |
| M15 | Projects | [27](./27-projects-and-resources.md) | 项目分组与默认资源（API 已实现） |
| M16 | VCS | [28](./28-vcs-github.md) | GitHub OAuth、导入、PR、webhook（已实现） |
| M17 | Chat/PAT/CLI | [29](./29-chat-pat-cli.md) | 对话、PAT、CLI 设备授权（已实现） |
| M18 | 语义记忆与 S3 | [30](./30-semantic-memory-and-s3.md) | 本地向量索引 + S3（已实现） |
| M19 | 客户端 | [31](./31-desktop-and-mobile.md) | 设备会话与推送 token（服务端已实现） |
| M20 | SaaS | [32](./32-saas-org-sso-billing.md) | 组织、SSO、计费（`HP_SAAS=true` 时挂载） |

建议顺序：**16 R1/R2 → 17 → 18 → 19 → 20 → 21 → 23 → 25 → 26 → 27 → 28 → 29 → 30**；22 只在决定公共托管或需要多副本时启动，31/32 在其后。

真实闭环（已实现骨架之后）：

| 里程碑 | 内容 | 文档 |
|---|---|---|
| M21 | 触发升级规则 | [35](./35-trigger-promotion-rules.md) |
| M22 | 真实接入验收 | [36](./36-live-integrations.md) |
| M23 | 真适配器与沙箱 | [37](./37-real-adapters-and-sandbox.md) |
| M24 | 真语义记忆 | [38](./38-real-semantic-memory.md) |
| M25 | 原生客户端 | [39](./39-native-clients.md) |
| M26 | SaaS 上线 | [40](./40-saas-live.md) |

建议顺序：**35 → 37 → 38 → 36 → 39 → 40**；36 需要真实第三方环境，可与 37/38 并行准备。

## 与 QuickWork 主旨的对应

| QuickWork 主旨 | Hot Potato 实现 |
|---|---|
| 任务是一条接力路线 | Issue + Turn + Handoff（已） |
| 人借出自己的 Agent | Squad member + `agent_id`（18） |
| 每一步有交接包 | Handoff + 运行日志（已） |
| 停住不是失败，要说明原因 | `waiting_reason`（已） |
| 路线可以保存复用 | Playbook（18） |
| 人和 Agent 在同一工作台 | 评论 + Inbox + 通知（17） |
| 不用反复重建上下文 | 团队记忆注入 + 引用（19） |
| 能力可扩展 | Skills + Autopilot + 集成（20） |

## 明确不做（平台地基阶段）

- 一次性接 26 个 Agent 适配器；按 [26](./26-multi-adapter.md) 分阶段接入。
- VCS 首版只做 GitHub OAuth/clone/PR，不做多 provider 双向同步（[28](./28-vcs-github.md)）。
- 桌面端、移动端在 [31](./31-desktop-and-mobile.md) 单独立项。
- SaaS 组织、SSO、计费在 [32](./32-saas-org-sso-billing.md) 单独立项；仅自部署发布。
- 多 API 实例：方案见 [22](./22-multi-instance.md)，SaaS 前必须完成。
- 容器沙箱：方案见 [21](./21-container-sandbox.md)，已完成并验收。

## 平台地基验收

- 一个新 workspace 可以：邀请成员 → 建 Squad → 存 Playbook → 派发任务 → Agent 执行 → 评论/审核 → 沉淀记忆 → 下个任务复用模板。
- 全过程有实时更新、通知、可追溯引用，且不泄露 secret。
- 生产部署、备份、配额、token 轮换仍通过既有验收。
- E2E 覆盖上述主线，真实 Claude smoke 仍可运行。

## 方向检查

每次新增功能前问三个问题：

1. 它是否让“路线、交接、停顿”更清晰？
2. 它是否让人和 Agent 更容易协作？
3. 它是否复用了现有 turn/run 通道，而不是另起执行体系？

三个都为“是”，才进入平台地基；否则留到后续阶段。
