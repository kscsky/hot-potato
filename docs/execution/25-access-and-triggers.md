# 25 — 接入与触发：@Agent、Webhook、入站渠道

> 状态：待实施（2026-11-06）  
> 前置：10/12 的 run 执行器、17 的评论、20 的配额与出站通知  
> 目标：Agent 不再只能靠回合和 cron 启动；评论、外部系统、聊天渠道都能触发一次有边界的 Agent 执行。

## 任务目标

- 评论里 `@智能体` 可以触发一次 Agent 执行，结果回到 Issue 评论；
- 外部系统可用签名 Webhook 触发 Agent，带幂等与重放保护；
- Slack / Telegram / Lark 消息可以映射成 Issue 评论或新任务，并让指定 Agent 处理；
- 所有触发复用现有 run 通道，不新增第二套执行体系；
- 触发受 workspace 权限、配额、频率和 Agent 状态约束。

## 前置依赖

- `runs` 的 claim/lease/complete/fail/cancel 必须已稳定。
- 评论与通知（17）已上线。
- 配额（14）与出站通知（20）已上线。
- Web 页面不在本方案范围；UI 走 HTML-first 另行设计。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\handler\comment.go`
  - 观察点：评论中提及 Agent 后如何创建执行、如何回写结果。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\mentioning-agents.mdx`
  - 观察点：用户如何理解“@Agent 会开始工作”。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\triggering-agents.mdx`
  - 观察点：手动、定时、外部触发的能力边界。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\channels.mdx`
  - 观察点：渠道绑定、消息归属、失败与重连语义。
- `D:\IdeaProjects\quickwork\server\internal\integrations\slack\`
- `D:\IdeaProjects\quickwork\server\internal\integrations\telegram\`
- `D:\IdeaProjects\quickwork\server\internal\integrations\lark\`
  - 观察点：入站签名校验、消息去重、线程映射和出站回复。

不复制其表结构、Webhook 协议、签名格式、消息解析和回复文案。

## Hot Potato 设计

### 1. 核心模型：Agent Invocation

现有 run 必须挂在 turn 上。触发式执行不是路线的一棒，因此新增独立实体：

```text
AgentInvocation
  id, workspace_id, issue_id, agent_id
  source: comment | webhook | slack | telegram | lark
  source_ref (comment_id / delivery_id / message_id)
  prompt, status: queued|running|done|failed|cancelled
  run_id, created_by, created_at, finished_at
```

迁移 `0018_agent_invocations.sql`：

```sql
CREATE TABLE agent_invocations (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id     uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    agent_id     uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    source       text NOT NULL CHECK (source IN
                 ('comment','webhook','slack','telegram','lark')),
    source_ref   text NOT NULL DEFAULT '',
    prompt       text NOT NULL CHECK (char_length(prompt) BETWEEN 1 AND 20000),
    status       text NOT NULL DEFAULT 'queued'
                 CHECK (status IN ('queued','running','done','failed','cancelled')),
    run_id       uuid REFERENCES runs(id) ON DELETE SET NULL,
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    finished_at  timestamptz
);
CREATE UNIQUE INDEX agent_invocations_source_idx
    ON agent_invocations (workspace_id, source, source_ref)
    WHERE source_ref <> '';

ALTER TABLE runs ALTER COLUMN turn_id DROP NOT NULL;
ALTER TABLE runs ADD COLUMN invocation_id uuid REFERENCES agent_invocations(id) ON DELETE SET NULL;
CREATE UNIQUE INDEX runs_one_active_per_invocation
    ON runs (invocation_id)
    WHERE status IN ('queued','running') AND invocation_id IS NOT NULL;
```

约束：

- run 必须且只能属于一个 turn 或一个 invocation（应用层校验）；
- 现有 `runs_one_active_per_turn` 保持；NULL turn_id 不参与该索引；
- invocation 完成时写回 `status`、`finished_at`。

### 2. 执行与回写

- 触发只创建 invocation + queued run，不直接启动进程。
- daemon 通过现有 claim 接口领取；claim 响应增加：

```json
{
  "mode": "invocation",
  "invocation_id": "...",
  "issue": { "id": "...", "title": "..." },
  "prompt": "...",
  "agent": { "name": "...", "instructions": "..." }
}
```

- 完成时：
  - invocation run 不产生 handoff，不推进路线；
  - 把 Agent 输出作为一条 `author_kind=agent` 的 Issue 评论写入；
  - 同时写一条 invocation 状态事件，供 UI/通知使用。
- 失败/取消：invocation 状态同步，错误进入评论或通知，不改变 turn 状态。
- 幂等：同一 `(workspace, source, source_ref)` 只创建一次 invocation；重复 Webhook 返回原结果。

### 3. 评论 @Agent

规则：

- 评论正文中 `@<agent name>` 识别；名称必须精确匹配当前 workspace 中启用且未删除的 Agent；
- 一条评论最多触发 3 个 Agent，按出现顺序；
- 触发者必须是 workspace 成员，viewer 可以触发（评论是允许的），但受速率限制；
- 同一 Agent 在同一 Issue 5 分钟内最多被评论触发 3 次；
- Agent 回复是一条评论，不再自动 @ 其他 Agent，避免链式风暴；
- 评论提及只读取评论正文，不把整个 Issue 历史拼进 prompt；prompt 包含 Issue 标题、描述、当前回合摘要和评论正文。

API 无新增路径；创建评论时在事务内解析并创建 invocation。

### 4. 通用 Webhook 触发

新表 `trigger_endpoints`：

```sql
CREATE TABLE trigger_endpoints (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id   uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id       uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    agent_id       uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    name           text NOT NULL,
    token_hash     text NOT NULL UNIQUE,
    token_prefix   text NOT NULL DEFAULT '',
    prompt_template text NOT NULL DEFAULT '',
    enabled        boolean NOT NULL DEFAULT true,
    created_by     uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    revoked_at     timestamptz
);
```

接口：

- `POST /api/workspaces/{ws}/trigger-endpoints`：返回 token 一次；
- `GET/DELETE /api/workspaces/{ws}/trigger-endpoints`；
- `POST /api/triggers/{endpointID}`：外部调用，`X-HotPotato-Signature` HMAC-SHA256 + timestamp；
- payload：`{text, idempotency_key?}`；
- 校验签名、时间窗（5 分钟）、幂等键；成功后返回 `202 {invocation_id}`；
- 不返回 Issue 内容或 Agent 输出；结果通过 Issue 评论/出站通知查看。

### 5. 入站渠道（分阶段）

**v1：Slack**

- `channel_connections`：workspace_id、provider、external_team_id、external_channel_id、encrypted_bot_token、default_issue_id、default_agent_id、enabled。
- Slack Events API：`/api/channels/slack/events`。
- 校验 signing secret + timestamp；`url_verification` 只回 challenge。
- 消息含 `HP-<issue short>` 或绑定频道默认 Issue，则创建评论并触发 Agent；
- Agent 输出通过 Slack chat.postMessage 回到原线程；
- 忽略 bot 自身消息，防止回环。

**v2：Telegram**

- Long polling 或 Webhook（二选一，部署配置）；
- 每个连接一个 bot token 加密存储；
- 消息线程映射到 Issue；无映射时创建新 Issue（项目可配置）。

**v3：Lark / 企业微信**

- 按各自签名和 token 校验实现；不共用 Slack 解析器。

统一抽象：

```go
type InboundChannel interface {
    Verify(r *http.Request) error
    Parse(r *http.Request) (InboundMessage, error)
    Reply(ctx context.Context, conn Connection, msg InboundMessage, body string) error
}
```

### 6. 权限、配额与安全

- invocation 计入 workspace 每日运行配额与 Agent 并发；
- Webhook token 只显示一次，支持撤销；
- 入站渠道凭据 AES-GCM 加密，日志只显示连接名；
- 所有外部输入长度受限、经过脱敏后进入 prompt；
- 禁止 Agent 通过评论触发自身，禁止递归触发；
- 失败不重试无限次：invocation 最多 1 次自动重试，之后标记 failed。

### 7. 测试与验收

- [ ] 评论 @Agent 创建且只创建一个 invocation；禁用 Agent 不触发。
- [ ] invocation 完成写回 Agent 评论，不改变 turn 状态、不产生 handoff。
- [ ] viewer 可以 @Agent，但超过频率被拒绝。
- [ ] Webhook 签名错误/过期/重放被拒绝；重复幂等键只执行一次。
- [ ] 配额超限时触发返回稳定错误码，不创建 run。
- [ ] Slack 消息校验、线程回复、bot 自身消息过滤。
- [ ] Agent 触发失败后 Issue 和路线不前进。
- [ ] 双实例下同一 Webhook 只执行一次。

## 明确不复用

- QuickWork 的 mention 解析、task 创建、Webhook 签名、渠道绑定表。
- QuickWork 的 Slack/Telegram/Lark 消息格式与回复文案。
- QuickWork 的 Bot token 存储和重连实现。
- 不复制任何渠道 OAuth 流程。

## 完成定义（DoD）

- 评论、Webhook、Slack 三条触发链路可用且有测试。
- 触发复用 run 执行器，没有第二套进程管理。
- 幂等、配额、签名、频率限制生效。
- invocation 结果可追溯，路线状态不受影响。

## 风险与待定

- 评论触发容易产生噪音，首版限制每 Issue 频率与每次提及数量。
- 渠道入站需要公网 Webhook；Telegram 可先支持 long polling 规避。
- 多触发源同时命中同一 Agent 时，并发仍受 Agent 配额约束，不做额外排队。
- Chat 对话是另一条产品线，见 29；本文只覆盖“触发一次执行”。
