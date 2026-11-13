# 23 — 仓库与产物层：worktree、diff、附件

> 状态：已完成（2026-11-05）
> 前置：[21-container-sandbox.md](./21-container-sandbox.md)（产物需要可隔离的工作目录）  
> 目标：让 Agent 的产出真正留在 Issue 上——代码分支、diff、文件产物和人工附件，而不是只交一段 JSON。

## 任务目标

- workspace 可以登记仓库，Issue 可绑定仓库；
- 每次 Agent run 在独立 worktree 中执行，产出落到每个 Issue 自己的分支；
- 下一个 run 继续同一分支，不从头开始；
- Issue 详情可查看分支名、baseline、diff 和文件产物；
- 人工可上传附件，Agent 可上传产物；
- 直接模式串行、worktree 模式并发，能力不满足时明确停棒；
- 不自动合并、不复制宿主机路径、不把仓库凭据写进数据库。

## 前置依赖

- 10/12 的 run、lease、取消和失败分类。
- 21 的容器沙箱（worktree 作为唯一挂载目录）。
- 现有 Issue/turn 状态机与 `waiting_reason`。
- 现有 daemon workdir 管理。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\apps\docs\content\docs\project-resources.mdx`
  - 观察点：`local_directory` 与 `worktree` 的执行差异、并发语义、未提交改动处理、分支归属。
- `D:\IdeaProjects\quickwork\server\internal\daemon\execenv\local_worktree.go`
  - 观察点：每任务 worktree 的创建、复用与清理边界。
- `D:\IdeaProjects\quickwork\server\internal\daemon\repocache\`
  - 观察点：远端仓库缓存与并发安全。
- `D:\IdeaProjects\quickwork\server\internal\storage\`
  - 观察点：local/S3 存储抽象、对象键与授权。
- `D:\IdeaProjects\quickwork\server\internal\handler\project_resource.go`
  - 观察点：资源登记、运行时能力声明与派发前校验。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\vcs-integration.mdx`
  - 观察点：PR 状态与 diff 的用户语义。

不复制其表结构、`refs/quickwork/*` 命名、分支命名、worktree 重放实现、存储键格式和接口。

## Hot Potato 设计

### 1. 领域模型

```text
Repository (workspace)
   │  logical: name, provider, url, default branch
   │  local path 由 daemon 本地配置解析，不存服务端
   ▼
Issue ── repository_id
   │
   └── Run ── branch: hotpotato/<issue-short-id>
             ├── baseline commit
             ├── worktree (daemon-local)
             └── artifacts: diff / files / links
```

关键语义：

- **服务端只存逻辑仓库**，不存宿主机绝对路径；路径由 daemon 的 `repo-map` 解析。
- **一个 Issue 一个分支**，多个 run 依次提交到同一分支；并发 run 从最新提交分叉。
- **不自动合并**；人工审查后自行 merge/cherry-pick。
- **直接模式串行**：同一仓库同时只允许一个 run，其余进入 `waiting(repository_busy)`。
- **worktree 模式并发**：每个 run 独立目录，互不影响。

### 2. 数据模型

迁移 `0015_repositories_and_artifacts.sql`（21/22 已占用 0013/0014）：

```sql
CREATE TABLE repositories (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id   uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name           text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    provider       text NOT NULL CHECK (provider IN ('local', 'git')),
    remote_url     text NOT NULL DEFAULT '',
    default_branch text NOT NULL DEFAULT 'main',
    execution_mode text NOT NULL DEFAULT 'worktree'
                   CHECK (execution_mode IN ('direct', 'worktree')),
    created_by     uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    archived_at    timestamptz,
    UNIQUE (workspace_id, name)
);

ALTER TABLE issues ADD COLUMN repository_id uuid REFERENCES repositories(id) ON DELETE SET NULL;
ALTER TABLE issues ADD COLUMN repository_branch text;

ALTER TABLE playbooks ADD COLUMN repository_id uuid REFERENCES repositories(id) ON DELETE SET NULL;

CREATE TABLE run_artifacts (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id       uuid NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    issue_id     uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN ('diff', 'file')),
    name         text NOT NULL,
    mime_type    text NOT NULL DEFAULT 'application/octet-stream',
    size_bytes   bigint NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    sha256       text NOT NULL DEFAULT '',
    storage_key  text NOT NULL DEFAULT '',
    external_url text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX run_artifacts_issue_idx ON run_artifacts (issue_id, created_at);
CREATE INDEX run_artifacts_run_idx ON run_artifacts (run_id);

CREATE TABLE issue_attachments (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id     uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    comment_id   uuid REFERENCES issue_comments(id) ON DELETE SET NULL,
    uploaded_by  uuid NOT NULL REFERENCES users(id),
    name         text NOT NULL,
    mime_type    text NOT NULL,
    size_bytes   bigint NOT NULL CHECK (size_bytes > 0),
    sha256       text NOT NULL,
    storage_key  text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
```

`waiting_reason` 约束增加：

- `repository_missing`：daemon 本地没有配置该仓库路径；
- `repository_busy`：直接模式下已有 run 占用；
- `repository_unsupported`：daemon 未声明 worktree 能力。

### 3. Daemon 配置与能力

daemon 新增：

```text
--repo-map=<json|file>      # {"<repository_id>": "/abs/path"}
--repo-cache-dir=<path>     # 可选：远端仓库缓存
--worktree-root=<path>      # 默认系统临时目录下的 hotpotato-worktrees
--execution-mode=worktree|direct
```

规则：

- 服务端 claim 响应只包含 `repository_id`、`branch`、`base_branch`，不包含路径；
- daemon 查 `repo-map`，缺失 → 失败 `repository_missing`，不猜路径；
- daemon 启动/心跳声明能力：`{"worktree": true, "git": true}`；
- 服务端保存 repository 或派发时校验 runtime 能力；不满足 → `repository_unsupported`，不静默降级；
- 旧 daemon 不声明能力时，worktree 仓库直接停棒。

### 4. Worktree 生命周期

worktree 模式：

1. 解析仓库路径，验证是 git 仓库且至少有一个 commit；
2. `git worktree add <root>/<issue-id>-<run-id> -b hotpotato/<issue-short-id> <base>`；
   - 分支已存在时：从该分支最新提交创建 worktree，继续写入；
   - 不存在时：从 `default_branch` 创建 baseline 提交，记录 baseline SHA；
3. Agent 在 worktree 内执行；
4. run 结束（成功或失败）：
   - 只要产生了改动，就 `git add -A && git commit` 到分支；
   - 计算 `git diff <baseline>..<branch>`，作为 `diff` 产物上传；
   - 记录 branch、baseline、head 到 run 结果；
   - 成功/失败都尝试移除 worktree；提交失败时保留目录并报告路径，下一次运行前由人工或清理任务处理。
5. 下一个 run 继续同一 Issue 分支；人工已 merge 时从 `default_branch` 重新开始。

直接模式：

- 不使用 worktree，直接在 daemon 配置的目录执行；
- 通过数据库锁或 daemon 本地锁保证同一仓库同时只有一个 run；
- 其余 run 进入 `waiting(repository_busy)`，而不是失败；
- 不自动 commit；产物只有 diff 与显式上传，避免污染用户工作区。

首版不重放未提交改动；文档明确“worktree 从提交开始，不包含你未提交的编辑”。需要重放时作为后续增强。

### 5. 产物与附件

存储抽象：

- `HP_STORAGE=local|s3`；
- local：`HP_STORAGE_DIR`，按 `workspace/<id>/run/<run>/...` 存放；
- s3：endpoint、bucket、region、access key 走环境变量；密钥不进日志；
- 单文件默认上限 25 MiB，diff 默认上限 5 MiB；超限拒绝并记录。

上传：

- `POST /api/daemon/runs/{runID}/artifacts`：multipart，lease 校验，类型限 diff/file；
- `GET /api/workspaces/{ws}/artifacts/{id}/diff`：结构化 diff 行（meta/hunk/context/add/del，带新旧行号，最多 2000 行，超出标记 truncated）；
- `POST /api/workspaces/{ws}/issues/{id}/attachments`：成员上传，绑定可选 comment；
- 服务端计算 SHA-256、校验 MIME、拒绝路径穿越；
- 所有产物入库前经过 14 的脱敏（文本类）。

读取：

- `GET /api/workspaces/{ws}/issues/{id}/artifacts`
- `GET /api/workspaces/{ws}/artifacts/{artifactID}/download`：流式返回，校验 workspace membership；
- 不向前端暴露 storage key 或签名 URL。

保留：

- 附件默认随 Issue 保留；run 产物默认 90 天，可配置；
- 删除 Issue 时异步清理对象存储；数据库行由外键级联，对象清理由后台任务完成。

### 6. UI

- Issue 详情：
  - “仓库”区块：仓库名、分支、baseline、复制分支命令；
  - “产物”页签：diff 查看器、文件下载、外部链接；
  - 上传附件按钮，评论可带附件。
- 设置/仓库页：
  - 登记仓库（名称、provider、默认分支、execution mode）；
  - 显示 daemon 路径映射状态（不显示绝对路径，只显示“已配置/未配置”）。
- 运行面板：显示 worktree 分支、baseline、产物数量。

### 7. API

- `GET/POST/PATCH/DELETE /api/workspaces/{ws}/repositories`
- `GET /api/workspaces/{ws}/repositories/{id}/status`：daemon 能力与路径映射状态
- `PATCH /api/workspaces/{ws}/issues/{id}`：绑定/解绑 repository
- 产物与附件接口见上。

权限：

- 成员可读仓库/产物、上传附件；
- owner/admin 可登记/修改/归档仓库；
- 删除仓库不删除已产生的分支和产物。

### 8. 测试与验收

- [x] worktree 模式：两个并发 run 各自独立目录，互不覆盖（`manager_test.go`）。
- [x] 同一 Issue 的第二个 run 继续同一分支，diff 从 baseline 起算（`manager_test.go`）。
- [x] 直接模式：第二个 run 进入 `waiting(repository_busy)`，第一个结束后继续（`TestDirectRepositoryBusyQueuesNextRun`）。
- [x] daemon 未配置仓库路径 → `repository_missing`，不执行（`TestPrepareFailures` + run 失败映射）。
- [x] daemon 未声明 worktree → `repository_unsupported`，不静默降级（`TestRepositoryCapabilityGate`）。
- [x] 提交失败时保留 worktree 并报告，不丢改动（`TestCommitFailurePreservesWorktree`）。
- [x] diff 作为产物上传，Issue 详情可查看；超限被拒绝（`TestRunArtifactsAttachmentsAndCapabilities`）。
- [x] 附件上传/下载有 workspace 权限校验，storage key 不泄露（同上）。
- [x] 删除 Issue 后对象存储清理任务可验证（`storage_test.go` + 每小时孤儿清理）。
- [x] 容器沙箱开启时只挂载 worktree，仓库根目录不可见（21 的 sandbox 命令测试）。

## 实施记录

- 服务端能力门禁放在 claim：运行时未声明 `git`（或 worktree 仓库缺少 `worktree`）时，运行立即失败并把回合置为 `repository_unsupported`，避免旧 daemon 静默宿主执行。
- 直接模式的 diff 使用临时 `GIT_INDEX_FILE` 快照，能包含未跟踪文件，同时不改动用户真实 index；直接模式不自动 commit。
- 仓库状态接口只返回运行时能力，不返回本地路径映射，因为路径只存在于 daemon。→ 2026-11-13 起变更：daemon 本地绑定页（`--bind-addr`，默认 `127.0.0.1:18765`）把绑定写入 `~/.hotpotato/repo-bindings.json` 并即时生效，映射随心跳上报到 `runtime_repositories` 表；仓库状态接口现在按映射过滤运行时并展示 daemon 上报的路径。`--repo-map` 仍可用作静态初始映射，持久化绑定优先于它。
- 对象存储首版只实现 local；`HP_STORAGE=s3` 会启动失败，避免把对象写到宿主机却声称用了 S3。
- 已知边界：同一 Issue 的两个并发运行不能同时 checkout 同一分支；当前回合状态机本身保证同一 Issue 只有一个活动运行。

## 明确不复用

- QuickWork 的 project resource 表、worktree 重放实现、`refs/quickwork/*` 与分支命名。
- QuickWork 的 repocache、E2B 文件往返和沙箱打包协议。
- QuickWork 的 storage 键格式、S3 配置和上传接口。
- QuickWork 的 diff/PR UI 与文案。

## 完成定义（DoD）

- 仓库登记、worktree 执行、分支延续、diff 产物、附件五条链路可用。
- 直接模式与 worktree 模式的并发语义有测试。
- 能力缺失时明确停棒，不静默降级。
- 存储抽象支持 local，S3 作为可选实现。
- 文档补充 `docs/architecture.md` 的仓库与产物数据流。

## 风险与待定

- Git 凭据、远端 clone、GitHub OAuth 首版不做；只支持 daemon 本地已有仓库和手动配置路径。
- 未提交改动重放、冲突自动解决属于高风险特性，首版明确不做。
- 分支清理需要人工或保留策略；自动删分支可能误删用户工作。
- 对象存储清理必须幂等，数据库级联删除不会自动删除对象。
