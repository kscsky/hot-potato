# 29 — Chat、Personal Access Token 与 CLI

> 状态：待实施（2026-11-06）  
> 前置：25 的触发/invocation、17 的评论与通知  
> 目标：给人和 Agent 一个不依赖 Issue 路线的对话入口，并让外部工具和个人脚本可以安全地访问平台。

## 任务目标

- workspace 内可以开 Chat 会话，人和 Agent 多轮对话；
- Agent 回复复用 25 的 invocation 执行通道，不新建执行器；
- 用户可以创建、撤销、限制过期的 Personal Access Token（PAT）；
- CLI 用 PAT 登录，支持列任务、看交接、触发运行和检查 daemon；
- 所有能力都有 scope、workspace 隔离和频率限制。

## 前置依赖

- 25 的 `AgentInvocation` 与 run 复用。
- 17 的评论/通知/用户 SSE。
- 20 的配额与脱敏。
- 现有账号会话与 Runtime token。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\handler\chat.go`
  - 观察点：会话、消息、参与者与 Agent 回复的边界。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\chat.mdx`
  - 观察点：Chat 与 Issue 的分工，什么场景用对话、什么场景用任务。
- `D:\IdeaProjects\quickwork\server\internal\auth\pat_cache.go`
  - 观察点：PAT 的哈希、缓存、失效和 scope 校验思路。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\auth-tokens.mdx`
  - 观察点：token 只显示一次、过期和撤销的用户语义。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\cli.mdx`
  - 观察点：CLI 的登录、常用命令和输出边界。

不复制其表结构、token 格式、scope 名称、CLI 命令和文案。

## Hot Potato 设计

### 1. Chat 数据模型

迁移 `0022_chat_and_pat.sql`：

```sql
CREATE TABLE chat_sessions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    title        text NOT NULL DEFAULT '',
    issue_id     uuid REFERENCES issues(id) ON DELETE SET NULL,
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    archived_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE chat_messages (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id   uuid NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    author_kind  text NOT NULL CHECK (author_kind IN ('user','agent','system')),
    author_id    uuid,
    body         text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 8000),
    invocation_id uuid REFERENCES agent_invocations(id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX chat_messages_session_idx ON chat_messages (session_id, created_at);
```

会话规则：

- 一个 Chat 可以由用户发起，也可以从 Issue 打开“围绕此任务的对话”；
- Chat 默认不创建 turn、不改变 Issue 状态；
- Agent 回复通过 invocation 执行，结果写为 `chat_messages`，不写 handoff；
- 同一会话同一 Agent 串行回复，避免并发乱序；
- 会话可以归档，归档后只读。

### 2. Chat API

- `GET/POST /api/workspaces/{ws}/chats`
- `GET /api/workspaces/{ws}/chats/{id}`
- `PATCH /api/workspaces/{ws}/chats/{id}`：标题/归档
- `GET /api/workspaces/{ws}/chats/{id}/messages?before=&limit=`
- `POST /api/workspaces/{ws}/chats/{id}/messages`：用户消息；可带 `agent_id` 触发回复
- SSE：复用 `issue:<id>` 或新增 `chat:<id>` 频道

限制：

- 单条 8000 字符；
- 同一会话每分钟最多 20 条用户消息；
- Agent 回复失败显示为系统消息，可重试一次；
- Chat 不计入 Issue 每日任务配额，但计入 Agent 并发与费用配额（费用字段预留）。

### 3. PAT 数据模型

```sql
CREATE TABLE personal_access_tokens (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        text NOT NULL,
    token_hash  text NOT NULL UNIQUE,
    token_prefix text NOT NULL DEFAULT '',
    scopes      text[] NOT NULL DEFAULT '{}',
    expires_at  timestamptz,
    last_used_at timestamptz,
    revoked_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
```

Scope：

- `workspace:read`
- `issue:read`
- `issue:write`（创建/评论/交棒）
- `run:trigger`
- `chat:write`
- `admin`（仅 owner，用于管理 PAT/集成）

规则：

- token 明文只返回一次，格式 `hp_pat_...`；
- 默认 90 天过期；可创建不过期 token，但 UI 明确警告；
- 撤销立即生效；修改 scope 需要重新创建；
- 认证时校验 token hash、scope、过期、用户仍属于目标 workspace。

### 4. CLI

新增命令（独立二进制或 daemon 子命令）：

```text
hotpotato auth login          # 浏览器授权或粘贴 PAT
hotpotato issue list          # 当前 workspace 任务
hotpotato issue show <id>     # 交接包、当前回合
hotpotato issue comment <id>  # 评论/触发 Agent
hotpotato run trigger <id>    # 触发一次 invocation
hotpotato daemon status       # 本机 daemon 与 runtime
hotpotato doctor              # 配置、网络、凭据、adapter
```

规则：

- 默认从 `~/.config/hotpotato/config.json` 读取 base URL 和 PAT（权限 0600）；
- 所有命令输出支持 `--json`，错误写入 stderr 并带稳定 code；
- 不在日志/终端历史输出 token；
- CLI 只通过公开 API 操作，不直连数据库。

### 5. 权限与安全

- Chat 消息按 workspace membership 校验；viewer 可发言（如果允许）或只读，由 workspace 策略决定；
- PAT 属于个人，不共享；删除账号时一并撤销；
- PAT 不进入浏览器 session cookie，不参与 CSRF；
- API 认证优先级：session cookie > PAT > Runtime token，互不混用；
- 所有 PAT 使用记录写入审计活动（不含明文）。

### 6. 测试与验收

- [ ] 创建 Chat → 用户发消息 → 指定 Agent → invocation 执行 → 回复写入会话。
- [ ] 同一会话同一 Agent 并发消息只按顺序回复。
- [ ] Chat 不改变 Issue/turn 状态。
- [ ] PAT 创建只显示一次；过期/撤销后 401；scope 不足 403。
- [ ] PAT 不能访问其他 workspace。
- [ ] CLI login/list/show/comment/trigger 在 fake API 下通过。
- [ ] token 不出现在日志与终端历史。

## 明确不复用

- QuickWork 的 chat/chat_message 表、PAT 表、scope 命名和 CLI 命令。
- QuickWork 的会话 UI、消息布局、token 页面和错误文案。
- QuickWork 的 PAT 缓存与认证中间件。

## 完成定义（DoD）

- Chat 会话与 Agent 回复可用，复用 invocation 通道。
- PAT 有 scope、过期、撤销和审计。
- CLI 能完成登录、查询、评论和触发的最小闭环。
- 安全测试覆盖跨 workspace、过期、scope 不足和 token 泄露。

## 风险与待定

- Chat 与 Issue 的边界容易模糊；首版明确“Chat 不推进路线”。
- CLI 的浏览器授权需要本地回调端口；无浏览器环境支持粘贴 PAT。
- PAT 长期存在会扩大攻击面；默认过期 + 明确 scope 是硬要求。
