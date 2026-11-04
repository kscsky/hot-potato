# 03 — Agent

> 状态：已实现并验收
> 依赖：[00](./00-clean-room-rules.md)、[02](./02-auth-and-workspaces.md)
> 用户可见结果：workspace 里有可命名、可识别、可被指派到路线的 Agent。

## 目标

让 Agent 成为 workspace 内的一等实体，能够占住接力中的一棒。第一阶段 Agent 只是身份和未来执行目标；不运行真实 CLI。

## 参考行为

- `QW:server/internal/handler/agent.go`
  - 观察：Agent 属于 workspace，不是全局实体；创建和列表都有 workspace 边界。
- `QW:packages/views/agents/components/create-agent-dialog.tsx`
  - 观察：名称、视觉身份、说明是最小可用创建字段。
- `QW:packages/views/agents/components/agent-profile-card.tsx`
  - 观察：Agent 在列表、选择器和路线中必须一眼可识别。
- `QW:apps/docs/content/docs/agents.mdx`
  - 观察：Agent 是有职责范围的队友，而不是模型端点。

## Hot Potato 实现

### 字段

- `id`
- `workspace_id`
- `name`：必填，同一 workspace 内唯一。
- `color`：从 Hot Potato palette 中选择。
- `initials`：可选，默认从名称推导。
- `instructions`：可选，为未来真实运行时保留。
- `enabled`：布尔。
- `created_by`
- timestamps

第一阶段不引入 runtime、model、API key、MCP、skill、sandbox 等字段。这些只有等真实 Runner 设计时才加，不沿用旧项目结构。

### 在接力中的行为

- enabled Agent 可以占一棒。
- disabled Agent 让当前回合进入 `waiting`，原因是 `agent_disabled`。
- 创建路线时只能选择当前 workspace 内的 enabled Agent。
- Mock Runner 只领取 enabled Agent 的 queued run。

### API

```text
GET    /api/workspaces/{ws}/agents
POST   /api/workspaces/{ws}/agents       name, color, instructions
GET    /api/workspaces/{ws}/agents/{id}
PATCH  /api/workspaces/{ws}/agents/{id}  name, color, instructions, enabled
DELETE /api/workspaces/{ws}/agents/{id}
```

删除规则：

- 优先软删除，保留历史回合。
- 已删除 Agent 不能占未来回合。
- 当前回合的 Agent 被删时，回合转为 `waiting`，原因是 `agent_deleted`。

### UI

- `/w/[workspace]/agents`：简洁名册，显示名称、颜色、启用状态、被多少路线使用。
- 创建弹窗只要求名称；颜色使用自有命名的 palette。
- 路线里的 Agent 选择器只显示 enabled Agent。
- Agent 与人类成员不能只靠颜色区分；必须有角色标签或形状差异。

## 明确不复用

- QuickWork Agent 卡片、头像、角色图标、配置 tabs。
- runtime、model、permission、MCP、skill、sandbox 字段。
- 旧项目的 Agent 术语和视觉呈现。

## 测试与验收

- 同一 workspace 内名称唯一；不同 workspace 可重名。
- 跨 workspace 访问返回 404。
- 删除 Agent 不抹掉历史回合。
- disabled Agent 让当前回合进入 waiting，而不是跳过。
- Agent 选择器不显示 disabled/deleted Agent。

## 完成定义

- [ ] Agent CRUD 带 workspace 隔离和角色检查。
- [ ] 路线 round 保存 Agent ID 和名称/颜色快照。
- [ ] disabled/deleted 有明确 waiting reason。
- [ ] Agent 名册与创建流程使用 Hot Potato 视觉。
- [ ] 第一阶段没有 runtime 字段泄漏。

## 风险与待定

- Agent 是 workspace 共享还是成员私有？第一阶段先 workspace 共享。
- 头像上传暂缓，先用首字母和颜色。
