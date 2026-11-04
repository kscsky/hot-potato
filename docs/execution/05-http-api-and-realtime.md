# 05 — HTTP API 与实时事件

> 状态：已实现并验收
> 依赖：[00](./00-clean-room-rules.md)、[02](./02-auth-and-workspaces.md)、[04](./04-issues-and-relay.md)
> 用户可见结果：写命令结束后数据一致；Agent 完成时打开着的 Issue 自动更新。

## 目标

先定义 API 契约、鉴权顺序、错误模型、并发策略和实时通道，再开始写 UI。

## 参考行为

- `QW:server/cmd/server/router.go`
  - 观察：公开路由、认证路由、workspace 路由分组明确；workspace 成员检查先于资源处理。
- `QW:server/internal/handler/issue.go`、`issue_chain.go`、`comment.go`
  - 观察：写操作返回权威更新后的聚合数据，而不是只有成功标志。
- `QW:server/internal/realtime/`
  - 观察：实时事件与写事务分离；事件用于刷新客户端状态。
- `QW:packages/core/api/schema.ts` 和 `client.ts`
  - 观察：客户端对 API 响应做防御式解析，不盲目信任网络 JSON。

不复制路由名、字段名、payload、事件名、错误文案或中间件实现。

## Hot Potato 实现

### 契约先行

- `packages/contracts/openapi.yaml` 是唯一契约源。
- 从它生成 Go 请求/响应类型和 TS 类型。
- 契约改动必须同时更新生成代码和契约测试。
- 服务端不允许返回 OpenAPI 之外的临时 JSON。

### 错误模型

```json
{
  "data": null,
  "error": {
    "code": "turn_not_ready",
    "message": "This turn is not ready to pass.",
    "fields": { "summary": "Required" },
    "request_id": "req_..."
  }
}
```

`code` 是稳定产品标识；HTTP 状态码只是传输层信息。

### 鉴权顺序

每个 workspace 请求按以下顺序：

1. 解析路径和 body。
2. 加载 session/user。
3. 加载 workspace 和 membership。
4. 带 `workspace_id` 查询资源。
5. 检查角色和命令权限。
6. 在事务中执行领域命令。
7. 同一事务写 outbox event。
8. 提交并返回完整聚合。

其他 workspace 的资源统一返回 `404`，即使调用者在自己 workspace 是 owner。

### 并发与幂等

- 所有命令支持 `Idempotency-Key`；24 小时内同 key 返回原响应。
- 修改回合时锁 issue 行和当前 turn 行，使用 `FOR UPDATE`。
- 状态检查和状态转换必须在同一个事务里完成；过期命令返回 `turn_state_changed`。
- handoff 插入、turn 状态、issue 状态、activity、outbox 同一事务提交。
- 进程内存不能作为权威状态。

### SSE

```text
GET /api/workspaces/{ws}/issues/{id}/events
Content-Type: text/event-stream
```

事件包：

```json
{
  "id": "event_cursor",
  "type": "turn.review_requested",
  "issue_id": "...",
  "occurred_at": "2026-...",
  "payload": {}
}
```

规则：

- 连接后先发送 `snapshot` 全量事件。
- 之后发送单调递增 ID 的事件。
- 重连带 `Last-Event-ID`；服务端补偿事件，超出保留窗口则重发 snapshot。
- 每个可见 Issue 只保持一个 SSE 连接，导航离开即关闭。
- SSE 只负责通知；客户端收到后可重新拉取聚合，避免半状态。

Outbox：

- 写事务内插入 `outbox_events`。
- 发布器读取后推给已连接 SSE，再标记 dispatched。
- 没有客户端时事件保留到重连窗口结束。
- 事件有保留上限，过期清理。

### OpenAPI 范围

```text
POST /api/auth/register
POST /api/auth/login
POST /api/auth/logout
GET  /api/me

GET  /api/workspaces
POST /api/workspaces
GET  /api/workspaces/{ws}/members

GET  /api/workspaces/{ws}/agents
POST /api/workspaces/{ws}/agents
PATCH /api/workspaces/{ws}/agents/{id}

GET  /api/workspaces/{ws}/issues
POST /api/workspaces/{ws}/issues
GET  /api/workspaces/{ws}/issues/{id}
POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/pass
POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/approve
POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/assign
POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/skip
GET  /api/workspaces/{ws}/issues/{id}/events
```

### 聚合响应

- `IssueDetail` 一次返回：issue、完整路线 turns、当前 turn、最新 handoff、成员/Agent 展示快照和最近活动。
- UI 渲染一个详情页不应该发三个独立请求。
- 列表接口只返回有限摘要，使用 cursor 分页，禁止无界加载。

## 明确不复用

- QuickWork 的 API 路径、字段、响应 envelope、SSE 事件名和实时实现。
- 它的生成 DB 类型或客户端 schema。

## 测试与验收

- CI 校验 OpenAPI 合法。
- 契约测试：每个 Go 响应符合 schema。
- 权鉴：未登录、跨 workspace 请求均失败且不泄漏资源存在性。
- 幂等：重复 pass 命令只创建一个 handoff 和一个事件。
- 并发：两个同时 pass 请求，一个成功，一个返回 `turn_state_changed`。
- SSE：初始 snapshot、Agent 审核事件、带 `Last-Event-ID` 重连、正常关闭。
- Outbox：提交后进程崩溃，事件不丢失。

## 完成定义

- [ ] OpenAPI 提交，Go 和 TS 都使用生成类型。
- [ ] 所有写操作通过 service 命令和事务。
- [ ] SSE 能更新 Issue，不需要轮询。
- [ ] 幂等和 turn 行锁有测试。
- [ ] 没有未定义或临时接口。
- [ ] 没有复制的 API/实时实现。

## 风险与待定

- SSE 足够单进程演示；多节点需要 broker 或 Postgres LISTEN/NOTIFY。
- 事件保留时长先定 1 小时，按真实使用调整。
- 幂等记录先保留 24 小时，并有清理任务。
