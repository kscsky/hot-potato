# Hot Potato — 任务执行方案

> 阶段：核心闭环已实现并验收（2026-11-04）；公开发布尚未执行。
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
| 10 | [真实 Agent Runtime](./10-real-agent-runtime.md) | 09 + 基线提交 | 已实施，验收中 | daemon + 首个真实 Agent CLI + 执行日志 |

## 当前验收结果

2026-11-04，在当前 Windows 开发环境完成：

```text
Go 单元测试：通过
Go + PostgreSQL 集成测试：通过
Web 组件测试：5/5 通过
TypeScript：通过
ESLint：通过
Prettier：通过
Playwright：8/8 通过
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

当前运行：

```text
API: http://127.0.0.1:18080
Web: http://localhost:3000
演示工作区: /w/spud-lab
演示账号: demo@hotpotato.local
```

仍未完成：真实 Agent 执行、桌面/移动客户端、公开发布、生产级认证与运维。

## 下一步

1. 基线已提交并打 `v0.1.0-mvp`。
2. M4 已实施：运行时、独立 daemon、租约/心跳/取消/日志和 Claude Code 适配器完成；默认测试使用 FakeAdapter，不执行真实 CLI。
3. 下一步是让真实 Claude Code smoke 稳定，并补生产认证、部署与发布门禁。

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
- **M4**：10 真实 Agent Runtime（下一阶段）

## 已定决策

- 产品名：**Hot Potato**
- Slogan：**接住再走，别让它掉。**（英文原文：Pass it before it drops.）
- 技术栈：Go API、PostgreSQL、Next.js Web
- 界面语言：中文（品牌名保留 Hot Potato）
- 第一阶段不做：真实 Agent daemon、桌面端、移动端、Autopilot、知识库、GitHub 集成、计费
- Agent 执行先用确定性 Mock，不接真实 CLI
- 新仓库不带旧项目 License；后续由所有者另行选择新许可证
