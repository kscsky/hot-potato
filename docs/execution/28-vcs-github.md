# 28 — VCS 完整链路：GitHub OAuth、Clone、PR 与状态同步

> 状态：待实施（2026-11-06）  
> 前置：23 的仓库/worktree/分支、21 的容器沙箱  
> 目标：把“本地仓库 + 只读链接”升级为可授权、可 clone、可提 PR、可回写状态的完整代码协作链路。

## 任务目标

- workspace 可以连接 GitHub（OAuth App 或 GitHub App）；
- 从 GitHub 导入仓库并绑定到 Project / Repository；
- daemon 使用短时凭据 clone/fetch 仓库，不把长期 token 写入运行日志；
- Agent 完成后可以创建/更新 PR，Issue 显示 PR 状态；
- 合并/关闭/检查失败通过 Webhook 回写到 Issue；
- 首版只做 GitHub，GitLab 等后续按同一接口扩展。

## 前置依赖

- 23 的 worktree、分支、diff 与产物。
- 25 的触发/评论回写（PR 事件可在 Issue 时间线呈现）。
- daemon 的 repo-map 与 sandbox 隔离。
- 生产有公网 HTTPS 地址用于 OAuth 回调与 Webhook。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\apps\docs\content\docs\github-integration.mdx`
  - 观察点：连接、授权范围、仓库导入和用户可见状态。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\vcs-integration.mdx`
  - 观察点：PR 状态、检查、diff 与 Issue 的关联方式。
- `D:\IdeaProjects\quickwork\server\internal\integrations\vcs\`
  - 观察点：provider 抽象、OAuth 回调、Webhook 校验与同步边界。
- `D:\IdeaProjects\quickwork\server\internal\integrations\ghsnapshot\`
  - 观察点：PR 快照与缓存刷新时机。

不复制其 OAuth 客户端、token 存储、Webhook 路由、PR 字段和 UI。

## Hot Potato 设计

### 1. 数据模型

迁移 `0021_vcs.sql`：

```sql
CREATE TABLE vcs_connections (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id       uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    provider           text NOT NULL CHECK (provider IN ('github')),
    external_account   text NOT NULL DEFAULT '',
    encrypted_token    text NOT NULL,
    scopes             text[] NOT NULL DEFAULT '{}',
    created_by         uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    revoked_at         timestamptz,
    UNIQUE (workspace_id, provider)
);

CREATE TABLE vcs_repositories (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id     uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    connection_id    uuid NOT NULL REFERENCES vcs_connections(id) ON DELETE CASCADE,
    repository_id    uuid NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
    external_id      text NOT NULL,
    full_name        text NOT NULL,
    clone_url        text NOT NULL,
    default_branch   text NOT NULL DEFAULT 'main',
    private          boolean NOT NULL DEFAULT false,
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, external_id)
);

CREATE TABLE pull_requests (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id   uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id       uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    repository_id  uuid NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
    external_id    text NOT NULL,
    number         integer NOT NULL,
    url            text NOT NULL,
    title          text NOT NULL DEFAULT '',
    state          text NOT NULL DEFAULT 'open'
                   CHECK (state IN ('open','closed','merged')),
    head_branch    text NOT NULL DEFAULT '',
    base_branch    text NOT NULL DEFAULT '',
    checks_state   text NOT NULL DEFAULT 'unknown'
                   CHECK (checks_state IN ('unknown','pending','success','failure')),
    merged_at      timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, external_id)
);
CREATE INDEX pull_requests_issue_idx ON pull_requests (issue_id, created_at DESC);
```

`repositories` 的 `provider` 扩展为 `local | git | github`；GitHub 仓库自动带 `vcs_repositories` 映射。

### 2. OAuth / App 连接

首版使用 GitHub OAuth App：

- `GET /api/workspaces/{ws}/vcs/github/start` → 返回授权 URL（state 存服务端，5 分钟）；
- `GET /api/vcs/github/callback` → 校验 state，交换 token，加密存储；
- 只申请最小 scope：`repo`（私有仓库）或 `public_repo`（公开仓库）；
- workspace 只能有一个 GitHub 连接；重新授权覆盖旧连接并触发缓存失效；
- 连接后 `GET /api/workspaces/{ws}/vcs/github/repositories` 列出可导入仓库（分页）。

### 3. Clone 与凭据

- 导入仓库时创建逻辑 `repositories` 记录与 `vcs_repositories` 映射；
- daemon 不再依赖 `--repo-map` 才能运行 GitHub 仓库：
  - claim 响应给出 `clone_url` 与短时凭据（安装 token 或 OAuth token，按最小权限生成）；
  - 凭据只存在于本次 run 的内存/临时 git credential helper，写入即脱敏；
  - clone 到 daemon 的 `--repo-cache-dir`，按 external repo id 缓存；
  - 每次 run 从缓存 fetch，再创建 worktree；
- 沙箱模式只挂载 worktree；clone 缓存不进入容器；
- 网络受限时不静默失败，run 进入 `vcs_unreachable`。

### 4. 分支、Push 与 PR

- 分支命名沿用 23：`hotpotato/<issue-short-id>`；
- run 完成后 daemon 使用短时凭据 push 分支；
- 创建 PR：
  - 可以由用户在 Issue 详情手动触发 `POST /api/workspaces/{ws}/issues/{id}/pull-requests`；
  - 也可配置为 Agent 完成后自动创建（项目/仓库级开关，默认关闭）；
  - PR 标题 = Issue 标题；body 包含 Issue 链接、交接摘要、diff 统计；
  - base 分支 = 仓库默认分支；head = Issue 分支；
- 同一 Issue/分支已存在 open PR 时更新而不是重复创建；
- 不自动合并。

### 5. Webhook 状态同步

`POST /api/vcs/github/webhook`：

- 校验 `X-Hub-Signature-256` 与事件类型；
- 处理 `pull_request`（opened/closed/reopened/synchronize）、`check_suite`/`check_run`（可选）；
- 按 `external_id` 找 PR，更新 state/checks/merged_at；
- 写 Issue 活动与通知；
- 多次投递幂等，按 delivery id 去重。

### 6. 权限与安全

- OAuth token、安装 token 一律 AES-GCM 加密；日志只显示连接账号；
- 只有 owner/admin 可以连接/断开 GitHub；
- 成员可以查看 PR 和触发创建（若开启）；
- Webhook 校验签名、时间窗、delivery 去重；
- Claim 中下发的短时 token 不写入 run_events；
- 断开连接后，已存在的本地仓库仍可继续使用，但不能再 clone/push/PR。

### 7. 测试与验收

- [ ] 连接 GitHub → 导入仓库 → 新建 Issue → clone → push 分支 → 创建 PR。
- [ ] 重复创建 PR 时复用已有 open PR。
- [ ] Webhook 更新 merged/closed/checks 状态，Issue 时间线可见。
- [ ] 错误签名/重放 Webhook 被拒绝。
- [ ] 断开连接后 push/PR 返回明确错误，本地仓库仍可运行。
- [ ] token 不出现在日志、交接包和 API 响应中。
- [ ] 容器内只看到 worktree，看不到 clone 缓存和 token。

## 明确不复用

- QuickWork 的 GitHub App/OAuth 实现、token 存储、Webhook 路由。
- QuickWork 的 PR 字段、检查状态模型和 UI。
- QuickWork 的 provider 抽象与 gh 快照缓存。
- 不复制其仓库导入页面和错误文案。

## 完成定义（DoD）

- GitHub 连接、导入、clone、push、PR、状态回写全链路可用。
- 凭据最小化、加密、脱敏，断开连接语义明确。
- 有 fake GitHub 集成测试与一次真实仓库验收。

## 风险与待定

- GitHub OAuth App 与 GitHub App 的权限模型不同；首版 OAuth App，后续可迁移。
- 短时 token 下发增加泄露面，必须限制在 claim 响应内存与 git credential helper。
- PR 自动创建默认关闭，避免 Agent 每次运行都制造噪音。
- GitLab/Bitbucket 后续按同一 `vcs` 接口扩展，不在首版。
