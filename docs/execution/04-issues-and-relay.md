# 04 — Issue 与接力状态机

> 状态：已实现并验收
> 依赖：[00](./00-clean-room-rules.md)、[02](./02-auth-and-workspaces.md)、[03](./03-agents.md)
> 用户可见结果：Issue 沿配置好的路线前进，始终只有一个明确的当前回合，交接必须留下上下文。

## 目标

实现 Hot Potato 的领域核心：

- 一个 Issue 有一条有序的回合路线。
- 任意时刻只能有一个 active 回合。
- 一棒属于人类成员或 Agent。
- 人类交棒必须写摘要；非最后一棒还必须写下一棒 brief。
- Agent 产出先进入 review，人工审核后路线才前进。
- 找不到可用持有者时，回合明确进入 waiting，而不是被跳过。

## 参考行为

- `QW:server/internal/service/issue_chain.go`
  - 观察：路线有序；同时只有一个 active 棒；推进时携带交接；缺少持有者会让路线停住。
  - 不复制字段名、状态转换代码或查询结构。
- `QW:server/internal/service/issue.go`
  - 观察：Issue 创建、指派和执行是不同职责。
- `QW:server/internal/handler/issue_chain.go`
  - 观察：读路线、推进、改派、跳过都是显式命令。
- `QW:apps/docs/content/docs/tasks.mdx`
  - 观察：交棒必须带交接包；等待不是失败；路线能在停住后继续。
- `QW:apps/docs/content/docs/squads.mdx`
  - 观察：路线在工作开始前配置，并可以复用。
- `QW:packages/views/issues/components/relay-leg-rail.tsx`
  - 观察：不展开详情也能看出路线位置和当前持有者。
- `QW:packages/views/issues/components/relay-chapters.tsx`
  - 观察：已完成的棒仍然可阅读。
- `QW:packages/views/issues/components/squad-room.tsx`
  - 观察：停住的棒说明原因，并提供合法动作。

## Hot Potato 实现

### 术语

使用 Hot Potato 自己的产品语言：

- **Route**：Issue 上挂的有序计划。
- **Turn**：路线中的一棒，由一个持有者完成。
- **Pass**：人类完成一棒并交棒。
- **Handoff**：完成的一棒留下的摘要、下一步说明和未决问题。
- **Cooling**：当前回合无法运行时的等待状态。界面可以玩土豆梗，API 原因必须精确。
- **Review**：Agent 已交付，但人类尚未接受。

### Issue

状态：

- `draft`：已创建但未启动。
- `active`：路线正在移动或等待。
- `done`：所有棒已 done 或 skipped。
- `cancelled`：预留，后续支持显式取消。

字段：

- id、workspace_id、title、description、status、created_by、created_at、updated_at。
- 当前回合从 turns 推导，不额外存第二份真相。

### Turn

字段：

- id、issue_id、position、title、brief。
- holder_kind：`member` | `agent`。
- holder_id。
- holder_label_snapshot、holder_color_snapshot：成员/Agent 后续变化时保留历史展示。
- state：`pending` | `ready` | `running` | `review` | `waiting` | `done` | `skipped`。
- waiting_reason：`no_agent` | `agent_disabled` | `agent_deleted` | `agent_failed` | 空。
- started_at、completed_at。

### 状态机

```text
pending ──激活──> ready ──pass────────> done
                  │
                  └─Agent 持有──> running ──成功──> review ──approve──> done
                                    │                  │
                                    └──失败────────────┴──> waiting（或进入重试）

pending/ready/review ──skip──> skipped
```

规则：

- 创建带路线的 Issue 时，只能有一个 turn 变成 `ready` 或 `waiting`。
- 人类回合直接进入 `ready`。
- Agent 回合只有创建 run 后才进入 `running`；无法创建 run 则进入 `waiting`。
- 未来回合始终是 `pending`。
- 当前回合完成或被跳过后，激活下一个 pending 回合。
- 没有剩余回合时，Issue 进入 `done`。
- waiting 永不自动跳过。
- 完成的人类回合必须有 handoff。
- Agent 的 handoff 只有人类 Approve 后才算接受。

### 命令

#### Pass

输入：turn id、summary、next_brief（非最后一棒必填）、open_questions（可选）。

允许条件：turn 为 `ready`，操作者是当前 holder 或 workspace owner。

效果：创建 handoff、turn → done、激活下一棒、写 activity 和 outbox。

#### Approve

允许条件：turn 为 `review`，操作者是 owner/admin 或 Issue 创建者。

效果：接受 Agent 交接、turn → done、激活下一棒、写事件。

#### Assign

输入：holder kind/id。

允许条件：turn 为 `waiting`/`ready` 且操作者是 owner/admin；或当前 Agent 已 disabled。

效果：更新 holder 快照；指向 Agent 时创建 run 并进入 `running`，指向人时进入 `ready`。

#### Skip

允许条件：turn 为 `ready`、`waiting` 或 `review`，操作者是 owner/admin。

效果：标记 skipped，保留原因和审计，激活下一棒，写事件。

不提供通用“改 turn 状态”接口。所有动作都是显式命令。

### Handoff

字段：

- id、turn_id、author_kind、author_id。
- summary：必填，最多 4,000 字。
- next_brief：非最后一棒必填，最多 2,000 字。
- open_questions：字符串数组，每条最多 500 字。
- Agent review 时记录 accepted_at、accepted_by。
- created_at。

### Activity

动词示例：

- `issue.created`
- `turn.started`
- `turn.review_requested`
- `turn.passed`
- `turn.approved`
- `turn.reassigned`
- `turn.skipped`
- `issue.completed`

payload 只保存 ID 和安全展示快照，不能出现 secret。

### API 形态

```text
POST /api/workspaces/{ws}/issues
GET  /api/workspaces/{ws}/issues
GET  /api/workspaces/{ws}/issues/{id}
POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/pass
POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/approve
POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/assign
POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/skip
```

创建输入包含 title、description 和 route turns。每个回合指定 holder、可选 title/brief。插入前校验所有 holder 都属于当前 workspace。

## 明确不复用

- QuickWork 的 chain、leg、handoff、task 字段。
- 它的状态名、路线 UI、文案、图标和状态转换代码。
- 它的数据表或 migration 顺序。

## 测试与验收

状态机单元测试：

- 任意时刻只有一个 active turn。
- 人类 pass 缺 summary 被拒绝。
- 非最后一棒缺 next brief 被拒绝。
- Agent 完成进入 review，不直接 done。
- Approve 前进；Skip 前进；waiting 永不自动前进。
- Agent disabled/deleted 让当前回合停住。
- 最后一棒完成后 Issue 进入 done。
- 跨 workspace 修改 turn 返回 404。

集成验收：

1. 创建 `Agent → Human → Agent` 路线。
2. 第一棒收到 mock run 并进入 review。
3. 人类 Approve，第二棒进入 ready。
4. 人类填写 summary 和 next brief，交棒后第三棒启动。
5. 最终 Approve 后 Issue 完成。

## 完成定义

- [ ] 状态机是独立 Go 包，有表驱动测试。
- [ ] API 只暴露命令，不暴露任意状态编辑。
- [ ] waiting reason 持久化并在 Issue 输出中可见。
- [ ] handoff 规则由 service 强制，必要时加数据库约束。
- [ ] 完整路线可以通过 mock 执行完成。
- [ ] 没有复制上游领域名称或状态转换代码。

## 风险与待定

- Review 权限后续可以做成 workspace 配置；第一阶段使用 owner/admin 或 Issue 创建者。
- 并发命令可能竞争；使用行锁和幂等键，详见 [05](./05-http-api-and-realtime.md)。
- `Cooling` 是第一阶段的等待隐喻，最终 UI 文案要经过视觉原型验证。
