# 17 — 协作层：评论、我的回合与通知

> 状态：待实施（2026-11-05）  
> 前置：[15-public-launch.md](./15-public-launch.md) 已完成；建议先做 [16](./16-next-phase-refactor.md) 的 R1/R2 结构准备  
> 目标：把“一个人跑接力”升级为“人和 Agent 在同一个工作台里协作”的平台层。

## 任务目标

- Issue 内可评论：人类、Agent、系统都能留下上下文；
- Agent 在运行中可以发表评论，而不是只在结束时交一次 handoff；
- 有一个跨 Issue 的“我的回合”Inbox，告诉用户现在该处理什么；
- 站内通知：被指派、待审核、运行失败、收到评论；
- 评论、回合、通知通过现有 SSE 实时到达，不轮询。

## 前置依赖

- 04 的 turn/relay 状态机与 05 的 outbox + SSE。
- 10 的 daemon run/lease 协议（Agent 评论需要 run 身份）。
- 16 的 R1（拆分 `execution.go`）建议先做，避免协作逻辑继续堆进 905 行文件。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\handler\comment.go`
  - 观察点：评论的增删改查边界、作者身份、权限校验。
- `D:\IdeaProjects\quickwork\packages\views\issues\components\comment-card.tsx`
  - 观察点：人类/Agent 评论在时间线中的信息层级与操作。
- `D:\IdeaProjects\quickwork\packages\views\inbox\components\inbox-console.tsx`
  - 观察点：Inbox 要回答“现在该处理什么”，而不是展示所有活动。
- `D:\IdeaProjects\quickwork\server\cmd\server\notification_listeners.go`
  - 观察点：哪些领域事件会产生通知、如何去重。
- `D:\IdeaProjects\quickwork\packages\core\notification-preferences\`
  - 观察点：通知偏好属于用户设置，不阻塞首版。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\comments.mdx`
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\inbox.mdx`

只参考信息结构与用户语义；数据表、接口、页面、文案、权限实现全部重写。

## Hot Potato 设计

### 1. 数据模型

新增迁移 `0007_collaboration.sql`：

```sql
CREATE TABLE issue_comments (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id     uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    author_kind  text NOT NULL CHECK (author_kind IN ('user', 'agent', 'system')),
    author_id    uuid,
    body         text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 8000),
    created_at   timestamptz NOT NULL DEFAULT now(),
    edited_at    timestamptz,
    deleted_at   timestamptz
);
CREATE INDEX issue_comments_issue_idx ON issue_comments (issue_id, created_at);
CREATE INDEX issue_comments_workspace_idx ON issue_comments (workspace_id, created_at);

CREATE TABLE notifications (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN
        ('turn_assigned', 'review_ready', 'run_failed', 'comment_created')),
    issue_id     uuid REFERENCES issues(id) ON DELETE CASCADE,
    comment_id   uuid REFERENCES issue_comments(id) ON DELETE CASCADE,
    actor_kind   text NOT NULL CHECK (actor_kind IN ('user', 'agent', 'system')),
    actor_id     uuid,
    read_at      timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_user_idx ON notifications (user_id, read_at, created_at DESC);
```

约定：

- `author_id` / `actor_id` 按 `author_kind` 指向 users 或 agents；不建多态外键，写入时校验。
- 软删除评论保留行；列表默认过滤 `deleted_at IS NULL`。
- 通知先不做偏好表；后续再加 `notification_preferences`。

### 2. API

评论：

- `GET /api/workspaces/{ws}/issues/{id}/comments?before=&limit=`
- `POST /api/workspaces/{ws}/issues/{id}/comments`：`{body}`。
- `PATCH /api/workspaces/{ws}/issues/{id}/comments/{commentID}`：仅作者本人。
- `DELETE /api/workspaces/{ws}/issues/{id}/comments/{commentID}`：作者本人或 owner/admin，软删除。

Inbox：

- `GET /api/workspaces/{ws}/inbox`
  - 返回当前用户可执行项，按优先级：
    1. `review`：Agent 回合 `waiting(reason=null)` 且等待审核（当前 holder 是 agent）；
    2. `mine`：当前 holder 是当前用户的 active turn；
    3. `failed`：`waiting(agent_failed)` 的 turn；
    4. `offline`：`waiting(runtime_offline)` / `no_runtime`。
  - 每项包含 issue 标题、turn 标题、状态、等待原因、更新时间、跳转链接。
  - 首版直接从 turns/runs 聚合，不新增 Inbox 表。

通知：

- `GET /api/me/notifications?workspace_id=&unread=true&before=&limit=`
- `POST /api/me/notifications/{id}/read`
- `POST /api/me/notifications/read-all?workspace_id=`
- `GET /api/me/events`：用户级 SSE，推送 `notification.created` 与未读数。

Agent 评论：

- `POST /api/daemon/runs/{runID}/comments`：`{body}`。
- 必须持有有效 lease；作者固定为本次 run 的 agent；经 API 脱敏与长度校验后入库。
- 限流：每 run 每分钟最多 10 条，超出返回 `rate_limited`。
- 不提供 Agent 编辑/删除评论；需要修正时再发一条。

### 3. 通知触发

首版只在服务端领域动作后写入：

| 事件 | 接收者 | kind |
|---|---|---|
| turn 分配给用户 | 该用户 | `turn_assigned` |
| Agent 回合进入待审核 | 当前用户（或 workspace owner，若无人类 holder） | `review_ready` |
| run 失败进入 `waiting(agent_failed)` | issue 创建者 + 当前人类 holder | `run_failed` |
| 新增评论 | issue 创建者 + 当前人类 holder（作者本人除外） | `comment_created` |

去重：同一用户、同一 kind、同一 issue，在 5 分钟内只产生一条未读通知。

### 4. 实时事件

沿用 outbox，但 SSE 需要两个通道：

- Issue 事件：`comment.created` / `comment.updated` / `comment.deleted` 继续发到 `issue:<id>`。
- 用户事件：`notification.created`、`inbox.updated` 发到 `user:<id>`。
- `realtime.Hub` 的订阅键从 issueID 扩展为 `issue:<id>` / `user:<id>`；现有 issue SSE 路径不变。
- `GET /api/me/events` 订阅用户通道；断线重连按 `Last-Event-ID` 补发（复用 outbox 的 ID）。

### 5. 页面

- Issue 详情：
  - `context-tabs.tsx` 增加“讨论”页签，评论时间线与交接、运行日志并列；
  - 新增 `components/issues/comment-thread.tsx`、`comment-composer.tsx`；
  - Agent 评论显示 Agent 名称与颜色，人类显示成员名；系统事件用弱化样式；
  - 发送使用 pending 气泡，失败可重试，不静默丢失。
- Inbox：
  - 新路由 `apps/web/src/app/w/[workspace]/inbox/page.tsx`；
  - 侧边栏增加“我的回合”入口与未读数；
  - 分区展示“待我审核 / 轮到我 / 需要处理”，空态明确。
- 通知：
  - `app-shell.tsx` 增加铃铛与未读角标；
  - 下拉列表展示最近通知，支持单条已读与全部已读；
  - 点击通知跳转到对应 Issue。

### 6. 权限与边界

- 所有评论/Inbox/通知查询必须校验 workspace membership。
- 评论正文长度 1–8000；拒绝空评论。
- Agent 评论必须绑定有效 lease 和 run；run 结束后不能再发。
- 软删除后不物理删除，导出账号数据时包含自己的评论。
- 通知不发送邮件；邮件摘要留到后续阶段。

## 明确不复用

- QuickWork 的评论表、通知表、Inbox 查询与 SSE 实现。
- QuickWork 的评论组件、Inbox 布局、通知下拉和文案。
- QuickWork 的 `@mention` 解析、通知偏好模型和事件监听器。
- QuickWork 的 API 字段名与错误码。

## 测试与验收

- [ ] 人类可发表、编辑、删除自己的评论；他人不能编辑。
- [ ] owner/admin 可删除任意评论；删除后列表不再显示正文。
- [ ] Agent 在 run 有效期内可评论；lease 失效或 run 结束后返回 401/409。
- [ ] Agent 评论经过脱敏，超长被拒绝，频率受限。
- [ ] Issue 详情通过 SSE 实时收到新评论，刷新后顺序一致。
- [ ] Inbox 正确列出待审核、轮到我、失败、离线四类，并排除其他用户不相关项。
- [ ] 分配回合、Agent 完成、run 失败、新评论都会产生通知；5 分钟内不重复。
- [ ] 未读数与已读操作正确，用户级 SSE 实时更新。
- [ ] 组件测试覆盖评论 composer、时间线、Inbox 分区、通知下拉。
- [ ] Playwright：人类评论 → Agent 执行中评论 → 待审核出现在 Inbox → 通知角标更新。

## 完成定义（DoD）

- 评论、Inbox、通知三条链路可用，且有 API/组件/E2E 覆盖。
- Agent 评论受 lease、脱敏和限流约束。
- 现有接力状态机、执行协议和配额行为不变。
- 文档补充 `docs/architecture.md` 的协作层事件流。

## 风险与待定

- Inbox 首版从 turns/runs 聚合，数据量上来后需要物化或索引优化；先加查询索引，不提前建表。
- `@mention` 首版不做；等评论量真实出现后再设计解析与通知规则。
- 通知聚合可能产生噪音；首版用 5 分钟去重，后续再做偏好与摘要。
- Agent 评论依赖 daemon 升级；旧 daemon 仍可只交 handoff，不阻塞主流程。
