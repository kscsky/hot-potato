# 35 — 触发升级规则：从评论/外部消息到 turn 或 handoff

> 状态：待实施（2026-11-08）  
> 前置：25 的 AgentInvocation、04 的 turn/handoff、17 的评论  
> 目标：定义“旁路 Agent 回答”和“路线的一棒”之间的边界，避免触发式执行把接力上下文打碎。

## 任务目标

- 明确三种触发结果：只回答、升级为当前/新 turn、创建新 Issue；
- 所有升级必须由人或明确的触发配置决定，Agent 不能自行推进路线；
- 升级后保留原始评论、invocation、Agent 输出的完整链路；
- 同一 Issue 不出现重复 turn、重复 handoff 或悬空 invocation；
- 路线状态仍只由现有 relay 状态机改变。

## 现状核对

- `agent_invocations` 已存在，run 可通过 `invocation_id` 执行，但结果只写评论，不推进路线。
- 评论 @Agent 会创建 invocation，但没有“这条回答是否应该成为下一棒”的规则。
- 外部渠道消息只映射成 invocation，无法把“请接手这个任务”转成正式 turn。
- 因此当前平台有两个并行语义：路线执行与旁路回答，缺少桥接。

## 前置依赖

- 25 的 invocation 执行与评论回写。
- 04 的 turn 状态机、pass/approve/assign/skip。
- 17 的评论、通知与 SSE。
- 18 的 Playbook（可选，用于生成新路线）。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\handler\comment.go`
  - 观察点：评论提及 Agent 后，任务与评论的关系。
- `D:\IdeaProjects\quickwork\server\internal\service\issue_chain.go`
  - 观察点：什么动作会新增/推进一棒，什么只留评论。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\mentioning-agents.mdx`
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\handoff.mdx`
  - 观察点：用户如何理解“Agent 回答”和“Agent 接手”的区别。

不复制其 mention 解析、任务创建逻辑、字段和文案。

## Hot Potato 设计

### 1. 三种升级模式

每个 invocation 在创建时确定 `intent`：

| intent | 触发方式 | 结果 |
|---|---|---|
| `answer` | 评论 @Agent / webhook 默认 | 只写 Agent 评论，不改路线 |
| `promote_turn` | 评论中显式命令、触发端点配置、UI 按钮 | 创建/推进 turn，Agent 输出作为 handoff 候选 |
| `create_issue` | 渠道消息、Webhook 配置 | 用 Playbook 创建新 Issue，原消息作为描述 |

默认必须是 `answer`；升级需要显式动作，避免外部消息意外改路线。

### 2. 数据模型

迁移 `0026_invocation_promotion.sql`：

```sql
ALTER TABLE agent_invocations
    ADD COLUMN intent text NOT NULL DEFAULT 'answer'
        CHECK (intent IN ('answer','promote_turn','create_issue')),
    ADD COLUMN promoted_turn_id uuid REFERENCES turns(id) ON DELETE SET NULL,
    ADD COLUMN promoted_issue_id uuid REFERENCES issues(id) ON DELETE SET NULL,
    ADD COLUMN promotion_status text NOT NULL DEFAULT 'none'
        CHECK (promotion_status IN ('none','pending','applied','rejected'));

CREATE UNIQUE INDEX agent_invocations_turn_idx
    ON agent_invocations (promoted_turn_id)
    WHERE promoted_turn_id IS NOT NULL;
```

### 3. 评论命令

支持显式、可发现的命令（大小写不敏感）：

```text
@拿铁 回答问题          → answer
@拿铁 接手这一棒        → promote_turn（由当前 holder 或 owner/admin 发起）
@拿铁 新建任务          → create_issue（需要项目/Playbook 配置）
```

规则：

- 只有当前人类 holder、issue 创建者或 owner/admin 可以 `promote_turn`；
- 当前 turn 必须是 human holder 且状态允许交接；
- 同一评论只能升级一次；重复命令幂等；
- `promote_turn` 的 invocation 完成后：
  - 如果当前 turn 是 human，创建下一棒（或按 Playbook 下一位置）；
  - Agent 输出进入 `handoff`，状态进入 review，等待人批准；
  - **不自动 approve**。
- 当前没有可推进的 turn 时，命令返回明确错误，不创建 invocation。

### 4. 外部触发配置

`trigger_endpoints` 增加：

```sql
ALTER TABLE trigger_endpoints
    ADD COLUMN intent text NOT NULL DEFAULT 'answer'
        CHECK (intent IN ('answer','promote_turn','create_issue')),
    ADD COLUMN playbook_id uuid REFERENCES playbooks(id) ON DELETE SET NULL,
    ADD COLUMN project_id uuid REFERENCES projects(id) ON DELETE SET NULL;
```

- `answer`：仅评论；
- `promote_turn`：只能绑定到具体 Issue，且该 Issue 当前有可推进的 turn；
- `create_issue`：必须配置 Playbook；消息正文作为 Issue 描述，来源记录在 Issue 活动。

### 5. API

- `POST /api/workspaces/{ws}/invocations/{id}/promote`
  - body：`{intent, turn_id?, playbook_id?, project_id?}`；
  - 幂等：已 applied 返回原结果；
  - 权限：issue 当前 holder、创建者、owner/admin。
- `GET /api/workspaces/{ws}/issues/{id}/invocations`：展示旁路执行与升级状态。
- invocation DTO 增加 `intent`、`promotion_status`、`promoted_turn_id`、`promoted_issue_id`。

### 6. UI 语义（不设计页面）

- Issue 详情：invocation 卡片提供“升级为下一棒/新建任务”动作，但只对有权限者显示；
- 外部触发配置：创建时选择 intent，并解释后果；
- 升级后：原评论保留，新增 turn/handoff 指向原 invocation。

### 7. 测试与验收

- [ ] 评论 @Agent 默认只回答，turn 状态不变。
- [ ] 当前 human holder 发“接手这一棒”后，创建下一棒并进入 review。
- [ ] viewer/非 holder 发起升级被拒绝。
- [ ] 同一 invocation 重复升级只生效一次。
- [ ] 无可用 turn 时升级失败，不创建 run。
- [ ] create_issue 使用 Playbook 创建任务，原消息在 Issue 活动中可追溯。
- [ ] 升级后的 handoff 不会被自动批准。
- [ ] 双实例并发升级只产生一个 turn。

## 明确不复用

- QuickWork 的 mention 命令、任务创建和 handoff 实现。
- QuickWork 的“评论即任务”隐式规则；Hot Potato 必须显式 intent。
- 不复制其升级 UI 和文案。

## 完成定义（DoD）

- 三种 intent 有明确入口、权限和幂等语义。
- 升级只通过 relay 状态机改变路线。
- 评论、invocation、turn、handoff 可追溯。
- 默认行为不会因外部消息改变路线。

## 风险与待定

- “接手这一棒”的自然语言识别容易误触发；首版用固定命令，不做模糊 NLU。
- 渠道消息创建 Issue 可能产生噪音；需要项目默认 Playbook 和频率限制。
- 升级规则与 `skip/assign` 的交互需要一起测试，避免双重推进。
