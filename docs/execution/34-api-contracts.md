# 34 — 平台 API 契约 v1（25–32）

> 状态：待评审（2026-11-06）  
> 范围：只定义接口、权限、错误和事件，不写迁移、不写 handler；页面到位后按契约实现。  
> 依赖：25–32 方案、现有 `/api` 约定、OpenAPI `packages/contracts/openapi.yaml`。

## 0. 总原则

- 所有 workspace 资源统一走 `/api/workspaces/{ws}/...`，`ws` 为 slug 或 UUID。
- 浏览器使用 session cookie + CSRF；CLI/mobile 使用 PAT；daemon 使用 Runtime token。三者互不混用。
- 响应统一为 `{ data, error }`；成功 `error: null`，失败 `data: null`。
- 时间统一 RFC3339；ID 统一 UUID；游标分页，不使用 offset（既有列表除外）。
- 所有写接口支持 `Idempotency-Key`（可选）；外部触发的幂等另见 25。
- viewer 默认对工作流只读，但可以评论；评论是全站唯一允许 viewer 写的工作区内容。
- 本文的迁移编号（0018–0024）沿用方案文档，实际实施时按当时最新号顺延。

## 1. 通用约定

### 1.1 权限矩阵

| 操作 | owner | admin | member | viewer | PAT scope |
|---|---|---|---|---|---|
| 查看工作区资源 | ✓ | ✓ | ✓ | ✓ | `workspace:read` |
| 创建/评论 Issue | ✓ | ✓ | ✓ | 仅评论 | `issue:write` |
| 交棒/审批/改派/跳过 | ✓ | ✓ | 按持有者/创建者 | ✗ | `issue:write` |
| 触发 invocation | ✓ | ✓ | ✓ | ✓（仅评论触发） | `run:trigger` |
| 创建触发端点/渠道 | ✓ | ✓ | ✗ | ✗ | `admin` |
| 管理项目/仓库/VCS | ✓ | ✓ | ✗ | ✗ | `admin` |
| 创建 Chat/发消息 | ✓ | ✓ | ✓ | 默认只读，后续策略开关 | `chat:write` |
| 创建/撤销 PAT | 本人 | 本人 | 本人 | 本人 | — |
| 组织/SSO/计费 | org owner/admin | org billing | ✗ | ✗ | — |

### 1.2 稳定错误码（新增）

| code | HTTP | 场景 |
|---|---|---|
| `mention_limit_exceeded` | 429 | 单条评论提及超过 3 个 Agent |
| `invocation_rate_limited` | 429 | 同一 Agent/Issue 5 分钟内超过 3 次 |
| `trigger_signature_invalid` | 401 | Webhook 签名错误 |
| `trigger_timestamp_expired` | 401 | 签名时间窗超过 5 分钟 |
| `trigger_replayed` | 409 | 幂等键已使用 |
| `invocation_not_cancellable` | 409 | 已结束或正在结束 |
| `adapter_unavailable` | —（等待原因） | Runtime 未声明 Agent 的 adapter |
| `adapter_not_configured` | —（run error） | daemon 本地没有该 adapter |
| `project_archived` | 409 | 归档项目内创建任务 |
| `vcs_not_connected` | 409 | 未连接 GitHub 但执行 VCS 操作 |
| `vcs_unreachable` | —（等待原因） | clone/fetch 网络失败 |
| `pull_request_conflict` | 409 | 同一分支已有 open PR 且无法更新 |
| `chat_archived` | 409 | 归档会话内发送 |
| `chat_rate_limited` | 429 | 会话每分钟超过 20 条 |
| `pat_scope_denied` | 403 | PAT scope 不足 |
| `entitlement_exceeded` | 402 | SaaS 限额超限 |
| `saas_disabled` | 404 | 自部署未启用 SaaS 路由 |

### 1.3 SSE 事件

统一 `{type, payload, at}`，沿用现有 Issue SSE。新增：

- `invocation.created` / `invocation.updated`
- `project.updated` / `project.archived`
- `vcs.pr.updated`
- `chat.message.created` / `chat.invocation.updated`
- `channel.updated`
- `storage.migration.updated`
- `org.entitlements.updated`

### 1.4 Feature flags

`GET /api/public-config` 扩展：

```json
{
  "features": {
    "triggers": true,
    "channels": ["slack"],
    "adapters": ["claude", "codex"],
    "projects": true,
    "vcs": ["github"],
    "chat": true,
    "pat": true,
    "semantic_memory": true,
    "storage": "local",
    "saas": false
  }
}
```

页面按 flags 隐藏入口；服务端仍要独立校验，不能只靠前端。

## 2. 25 — Agent Invocation、触发端点与入站渠道

### 2.1 AgentInvocation

```json
{
  "id": "uuid",
  "workspace_id": "uuid",
  "issue_id": "uuid",
  "agent_id": "uuid",
  "agent_name": "拿铁",
  "source": "comment|webhook|slack|telegram|lark",
  "source_ref": "comment_id|delivery_id|message_id",
  "prompt": "最多 20000 字符",
  "status": "queued|running|done|failed|cancelled",
  "run_id": "uuid|null",
  "result_comment_id": "uuid|null",
  "error_code": "string|null",
  "error_message": "string|null",
  "created_by": "uuid|null",
  "created_at": "time",
  "finished_at": "time|null"
}
```

接口：

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/workspaces/{ws}/invocations` | 成员 | `issue_id`、`agent_id`、`status`、`cursor`、`limit` |
| GET | `/api/workspaces/{ws}/invocations/{id}` | 成员 | 单条状态 |
| POST | `/api/workspaces/{ws}/invocations/{id}/cancel` | 创建者或 manager | 幂等；结束后 409 |

invocation 不计入 Issue 的每日任务配额，但计入 workspace 每日运行配额与 Agent 并发。它不创建 handoff、不推进 turn。

### 2.2 评论 @Agent

不新增路径；复用 `POST /api/workspaces/{ws}/issues/{id}/comments`。

请求保持 `{ body }`。响应在 Comment 上增加可选字段：

```json
{
  "comment": { "...": "..." },
  "invocations": [
    { "id": "uuid", "agent_id": "uuid", "agent_name": "拿铁", "status": "queued" }
  ],
  "mention_warnings": [
    { "agent_name": "不存在", "code": "agent_not_found" }
  ]
}
```

规则（服务端执行）：

- 精确匹配当前 workspace 启用、未删除的 Agent 名称；
- 单条评论最多 3 个 Agent，按出现顺序；
- 同一 Agent + Issue 5 分钟最多 3 次；
- 评论创建成功即返回，触发失败不导致评论失败；
- Agent 回复是普通评论，不再自动解析 @，防止链式风暴；
- viewer 可以触发，但受同一限频。

### 2.3 触发端点

`TriggerEndpoint`：

```json
{
  "id": "uuid",
  "workspace_id": "uuid",
  "issue_id": "uuid",
  "agent_id": "uuid",
  "agent_name": "拿铁",
  "name": "外部告警",
  "token_prefix": "hp_tr_ab12",
  "prompt_template": "可选，最多 4000 字符",
  "enabled": true,
  "created_by": "uuid|null",
  "created_at": "time",
  "revoked_at": "time|null"
}
```

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/workspaces/{ws}/trigger-endpoints` | manager | 不返回 token |
| POST | `/api/workspaces/{ws}/trigger-endpoints` | manager | 返回 `{endpoint, token}`，token 只此一次 |
| GET | `/api/workspaces/{ws}/trigger-endpoints/{id}` | manager | 单条 |
| PATCH | `/api/workspaces/{ws}/trigger-endpoints/{id}` | manager | name/prompt_template/enabled |
| DELETE | `/api/workspaces/{ws}/trigger-endpoints/{id}` | manager | 软撤销 |

外部触发：

```http
POST /api/triggers/{endpointID}
X-HotPotato-Timestamp: 1762480000
X-HotPotato-Signature: v1=<hex hmac-sha256(timestamp + "." + rawBody)>
Content-Type: application/json

{ "text": "告警内容", "idempotency_key": "optional" }
```

- 成功 `202 {invocation_id, status}`；
- 签名、时间窗、重放、幂等错误按 1.2；
- 不返回 Issue 内容或 Agent 输出；结果通过评论/通知查看。

### 2.4 入站渠道

`ChannelConnection`：

```json
{
  "id": "uuid",
  "workspace_id": "uuid",
  "provider": "slack|telegram|lark",
  "external_team_id": "string",
  "external_channel_id": "string",
  "default_issue_id": "uuid|null",
  "default_agent_id": "uuid|null",
  "enabled": true,
  "status": "connected|invalid|disabled",
  "last_error": "string|null",
  "created_at": "time"
}
```

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/workspaces/{ws}/channels` | manager | 不返回 bot token |
| POST | `/api/workspaces/{ws}/channels` | manager | 保存凭据，服务端加密 |
| PATCH | `/api/workspaces/{ws}/channels/{id}` | manager | 映射/启停 |
| DELETE | `/api/workspaces/{ws}/channels/{id}` | manager | 断开 |
| POST | `/api/workspaces/{ws}/channels/{id}/test` | manager | 发送测试消息 |

公共回调：

- `POST /api/channels/slack/events`
- `POST /api/channels/telegram/webhook`
- `POST /api/channels/lark/events`

各自校验签名/时间窗；Slack `url_verification` 只回 challenge；忽略 bot 自身消息；线程回复固定回原消息。v1 只启用 Slack。

## 3. 26 — 多 Agent 适配器

### 3.1 契约变更

- Agent 增加 `adapter_id`（默认 `claude`）。
- Runtime 增加 `adapters`：

```json
{
  "id": "claude",
  "available": true,
  "version": "1.2.0",
  "detail": "logged-in"
}
```

- Agent 创建/更新接受 `adapter_id`；未知 ID 返回字段错误。
- 派发时 Runtime 未声明对应 adapter → turn `waiting(adapter_unavailable)`。
- 旧 daemon 未上报 adapters 时按 `["claude"]` 兼容，但响应中 `legacy: true`。

### 3.2 接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/adapters` | 认证用户 | 静态目录：id、name、capabilities |
| GET | `/api/workspaces/{ws}/adapters` | 成员 | 当前在线 Runtime 声明的 adapter 汇总 |
| GET | `/api/workspaces/{ws}/runtimes/{id}` | 成员 | Runtime 详情 + adapter 诊断摘要 |

`runtimes/{id}` 是新增只读端点；列表端点保持不变，避免页面改接口。

### 3.3 daemon claim

claim 响应增加：

```json
{
  "mode": "turn|invocation",
  "adapter_id": "claude",
  "invocation_id": "uuid|null",
  "agent": { "name": "...", "instructions": "..." }
}
```

服务器只传 adapter ID，不传 CLI 路径/参数。

## 4. 27 — Projects

### 4.1 Project

```json
{
  "id": "uuid",
  "workspace_id": "uuid",
  "name": "发布项目",
  "description": "",
  "status": "active|archived",
  "default_playbook_id": "uuid|null",
  "default_playbook_name": "发布接力",
  "default_repository_id": "uuid|null",
  "default_repository_name": "hot-potato",
  "issue_counts": {
    "active": 3,
    "review": 2,
    "done": 12
  },
  "created_at": "time",
  "updated_at": "time",
  "archived_at": "time|null"
}
```

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/workspaces/{ws}/projects?status=&cursor=&limit=` | 成员 | 列表 |
| POST | `/api/workspaces/{ws}/projects` | manager | name、description、default_playbook_id |
| GET | `/api/workspaces/{ws}/projects/{id}` | 成员 | 详情 |
| PATCH | `/api/workspaces/{ws}/projects/{id}` | manager | 基本信息/默认模板 |
| POST | `/api/workspaces/{ws}/projects/{id}/archive` | manager | 归档，不删任务 |
| PUT | `/api/workspaces/{ws}/projects/{id}/repositories` | manager | `{repository_ids, default_repository_id}` 整体替换 |
| GET | `/api/workspaces/{ws}/projects/{id}/issues?status=&cursor=` | 成员 | 项目内任务 |

Issue 创建/更新支持 `project_id`；`repository_id` 缺省时使用项目默认仓库。归档项目拒绝新任务：`project_archived`。

## 5. 28 — VCS（GitHub）

### 5.1 Connection 与导入

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/workspaces/{ws}/vcs/github` | 成员 | 连接状态/账号/scopes，不返回 token |
| GET | `/api/workspaces/{ws}/vcs/github/start` | manager | `{authorize_url, state_expires_at}` |
| GET | `/api/vcs/github/callback?code=&state=` | 公共 | 校验 state，302 回设置页 |
| DELETE | `/api/workspaces/{ws}/vcs/github` | manager | 断开 |
| GET | `/api/workspaces/{ws}/vcs/github/repositories?query=&cursor=` | manager | 可导入仓库 |
| POST | `/api/workspaces/{ws}/vcs/github/repositories/import` | manager | `{external_ids: []}`，返回逻辑仓库 |

### 5.2 Pull Request

```json
{
  "id": "uuid",
  "issue_id": "uuid",
  "repository_id": "uuid",
  "external_id": "string",
  "number": 42,
  "url": "https://github.com/.../pull/42",
  "title": "Issue 标题",
  "state": "open|closed|merged",
  "head_branch": "hotpotato/abc123",
  "base_branch": "main",
  "checks_state": "unknown|pending|success|failure",
  "merged_at": "time|null",
  "created_at": "time",
  "updated_at": "time"
}
```

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/workspaces/{ws}/issues/{id}/pull-requests` | 成员 | 列表 |
| POST | `/api/workspaces/{ws}/issues/{id}/pull-requests` | 成员 | 创建/复用 open PR；已有则更新 |
| GET | `/api/workspaces/{ws}/pull-requests/{id}` | 成员 | 详情 |
| POST | `/api/vcs/github/webhook` | 公共 | `X-Hub-Signature-256`，delivery 去重 |

触发 PR 需要分支已 push；没有运行结果时返回 `409 run_not_finished`。token/安装 token 永不出现在响应、日志、交接包中。

## 6. 29 — Chat、PAT 与 CLI

### 6.1 Chat

`ChatSession`：`id, workspace_id, title, issue_id, archived_at, created_by, created_at, updated_at, unread_count`。  
`ChatMessage`：`id, session_id, author_kind(user|agent|system), author_id, author_label, body, invocation_id, created_at`。

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/workspaces/{ws}/chats?cursor=&include_archived=` | 成员 | 列表 |
| POST | `/api/workspaces/{ws}/chats` | 成员 | `{title, issue_id?}` |
| GET | `/api/workspaces/{ws}/chats/{id}` | 成员 | 会话详情 |
| PATCH | `/api/workspaces/{ws}/chats/{id}` | 创建者/manager | 标题/归档 |
| GET | `/api/workspaces/{ws}/chats/{id}/messages?before=&limit=` | 成员 | 倒序游标 |
| POST | `/api/workspaces/{ws}/chats/{id}/messages` | 成员 | `{body, agent_id?}`；返回 `{message, invocation}` |
| GET | `/api/workspaces/{ws}/chats/{id}/events` | 成员 | SSE |

限制：8000 字符/条、20 条/分钟；同一会话同一 Agent 串行；Chat 不改变 Issue/turn；viewer 默认只读。

### 6.2 PAT

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/me/tokens` | 本人 | 前缀/scope/过期/最后使用，不含明文 |
| POST | `/api/me/tokens` | 本人 | `{name, scopes, expires_in_days?}`；返回 token 一次 |
| DELETE | `/api/me/tokens/{id}` | 本人 | 立即撤销 |

Scope：`workspace:read`、`issue:read`、`issue:write`、`run:trigger`、`chat:write`、`admin`。认证 `Authorization: Bearer hp_pat_...`；不走 CSRF。

### 6.3 CLI 设备授权

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/cli/device` | 公共 | `{client_name}` → `{device_code, user_code, verification_uri, expires_in, interval}` |
| POST | `/api/cli/token` | 公共 | `{device_code}` → `{access_token, token_type}` 或 `authorization_pending/slow_down/expired` |
| POST | `/api/cli/authorize` | 登录用户 | `{user_code, workspace_id}` 确认 |
| POST | `/api/cli/deny` | 登录用户 | 拒绝设备码 |

CLI 只走公开 API；token 只存 `~/.config/hotpotato/config.json`（0600）。

## 7. 30 — 语义记忆与 S3

### 7.1 语义检索

扩展现有 `GET /api/workspaces/{ws}/knowledge`：

- 新增 `mode=keyword|semantic|hybrid`（默认 `hybrid`，未启用 embedding 时自动回退 keyword）；
- 响应增加 `retrieval_mode`、`embedding_status`。

新增：

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/workspaces/{ws}/knowledge/index-status` | 成员 | 已索引/待处理/失败数量、模型、维度 |
| POST | `/api/workspaces/{ws}/knowledge/reindex` | manager | `{entry_ids?}`；202 job；全量重建需确认 |
| GET | `/api/workspaces/{ws}/knowledge/reindex/{jobID}` | manager | 进度/失败条目 |

embedding 失败不阻塞 run；检索回退 keyword；模型/维度变更必须全量重建。

### 7.2 Storage

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/workspaces/{ws}/storage` | manager | backend、health、对象数/字节数、保留策略 |
| POST | `/api/workspaces/{ws}/storage/verify` | manager | 健康检查（写/读/删测试对象） |

`POST /storage/migrate` 首版不作为 HTTP 接口；由 `scripts/migrate-storage.sh` 执行，页面只展示状态。S3 配置错误时服务启动失败，不静默回退 local。

## 8. 31 — 桌面端与移动端

不新增业务资源；补充设备与推送：

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/me/devices` | 本人 | 设备名/平台/最后活跃/当前设备 |
| DELETE | `/api/me/devices/{id}` | 本人 | 撤销设备会话 |
| POST | `/api/me/push-tokens` | 本人 | `{provider: expo|apns|fcm, token, platform, app_version}` |
| DELETE | `/api/me/push-tokens/{id}` | 本人 | 注销推送 token |

认证：

- 桌面端使用 session cookie 或 PAT，Runtime token 只存系统钥匙串；
- 移动端首版使用 session cookie + 刷新策略（实现时确定 refresh token 存储），不保存明文密码；
- 推送 token 与 user + workspace 绑定，退出登录时注销；
- 所有业务仍走 workspace membership 校验。

桌面 daemon 启停、doctor、自动更新属于本地能力，不进入服务端 API。

## 9. 32 — SaaS Organization、SSO 与计费

SaaS 路由仅在 `features.saas=true` 时挂载；自部署返回 `404 saas_disabled`。

### 9.1 Organization

`Organization`：`id, name, slug, created_by, created_at, deleted_at`。  
成员角色：`owner|admin|billing|member`，与 workspace 角色分离。

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/orgs` | 组织成员 | 当前用户的组织 |
| POST | `/api/orgs` | 认证用户 | 创建组织，创建者 owner |
| GET | `/api/orgs/{org}` | 组织成员 | 详情 |
| PATCH | `/api/orgs/{org}` | org owner/admin | 名称 |
| DELETE | `/api/orgs/{org}` | org owner | 软删除；校验无活跃订阅/workspace |
| GET | `/api/orgs/{org}/members` | 组织成员 | 列表 |
| POST | `/api/orgs/{org}/members` | org owner/admin | 邀请/添加 |
| PATCH | `/api/orgs/{org}/members/{userID}` | org owner/admin | 角色 |
| DELETE | `/api/orgs/{org}/members/{userID}` | org owner/admin | 移除；最后一个 owner 保护 |
| POST | `/api/orgs/{org}/workspaces` | org owner/admin | 创建/绑定 workspace |
| DELETE | `/api/orgs/{org}/workspaces/{ws}` | org owner/admin | 解绑，workspace 保持独立 |

### 9.2 SSO

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/orgs/{org}/sso/oidc` | org owner/admin | 配置摘要，不返回 secret |
| PUT | `/api/orgs/{org}/sso/oidc` | org owner | issuer、client_id、client_secret、enabled、enforce |
| DELETE | `/api/orgs/{org}/sso/oidc` | org owner | 关闭；校验至少一个 break-glass owner |
| GET | `/api/orgs/{org}/domains` | org owner/admin | 域名与验证状态 |
| POST | `/api/orgs/{org}/domains` | org owner/admin | 添加域名，返回 DNS TXT 验证值 |
| POST | `/api/orgs/{org}/domains/{id}/verify` | org owner/admin | 验证 |
| DELETE | `/api/orgs/{org}/domains/{id}` | org owner/admin | 删除 |
| GET | `/api/auth/sso/{org}/start?email=` | 公共 | 返回 OIDC 授权 URL |
| GET | `/api/auth/sso/callback?code=&state=` | 公共 | 校验 state/nonce，JIT 加入，建 session |

域名未验证不能启用 SSO；强制 SSO 必须保留 break-glass owner。

### 9.3 计费与 entitlements

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/orgs/{org}/subscription` | org owner/billing | plan/status/current_period_end |
| GET | `/api/orgs/{org}/entitlements` | org 成员 | 限额摘要 |
| GET | `/api/orgs/{org}/usage?period=current` | org owner/billing | 用量事件聚合 |
| GET | `/api/orgs/{org}/usage/export?period=` | org owner/billing | CSV |
| POST | `/api/orgs/{org}/billing/portal` | org owner/billing | provider 托管链接 |
| POST | `/api/billing/webhook` | 公共 | 签名校验、幂等去重、更新订阅/entitlements |

`past_due` 宽限 7 天，之后只读；超限返回 `402 entitlement_exceeded`，不删除数据。

## 10. daemon claim 扩展汇总

```json
{
  "mode": "turn|invocation",
  "adapter_id": "claude",
  "invocation_id": "uuid|null",
  "repository": {
    "id": "uuid",
    "mode": "direct|worktree",
    "clone_url": "https://github.com/...",
    "base_branch": "main",
    "branch": "hotpotato/...",
    "baseline": "sha",
    "credential": "short-lived-token"
  }
}
```

- `credential` 只在 claim 响应内，不写 run_events；
- daemon 本地 adapter 映射决定 CLI 路径/参数；
- invocation 模式不产生 handoff，不推进 turn。

## 11. 实施批次建议

| 批次 | 内容 | 验收 |
|---|---|---|
| 1 | 26 adapter + 27 projects | 迁移、OpenAPI、集成测试 |
| 2 | 25 invocation + trigger endpoints + Slack | 触发、幂等、限频、评论回写 |
| 3 | 28 GitHub + 29 Chat/PAT/CLI | OAuth、PR、PAT scope、CLI fake API |
| 4 | 30 semantic memory + S3 | 降级检索、迁移校验、健康检查 |
| 5 | 31 devices/push；32 org/SSO/billing | 按产品决策启动 |

每批顺序固定：迁移 → OpenAPI → service/store → handler → 集成测试 → Web 类型生成 → 页面接入。

### 实现状态（2026-11-06）

- 批次 1–4 的服务端 API、迁移、OpenAPI 与集成测试已落地。
- 默认语义索引使用本地 `local-lexical-v1`（256 维）哈希向量，不依赖外部 embedding 服务；`mode=hybrid` 在无索引时自动回退 keyword。
- S3 通过 AWS SDK v2 接入；`HP_STORAGE=s3` 时启动阶段做 HeadBucket，失败即退出，不回退 local。
- Slack 入站、线程回复、GitHub OAuth/导入/PR/webhook、PAT scope、CLI 设备授权均已实现。
- 批次 5 的设备/推送与 Organization/SSO/计费已实现；SaaS 路由仅在 `HP_SAAS=true` 时挂载。SSO 使用 go-oidc 校验 id_token 与 nonce；账单门户和 webhook 依赖外部 provider 配置。

## 12. 待产品确认

1. 观察者能否在 Chat 发言？本文默认只读，评论可写。
2. Slack 是否为首个必做渠道，Telegram/Lark 延后。
3. PR 自动创建默认关闭，是否保留仓库级开关。
4. PAT 是否允许永久 token；本文允许但 UI 必须强警告。
5. SaaS 是否现在启动；自部署必须保持零依赖。
