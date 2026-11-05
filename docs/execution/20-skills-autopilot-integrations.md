# 20 — Skills、Autopilot 与集成

> 状态：待实施（2026-11-05）  
> 前置：[18-squads-and-playbooks.md](./18-squads-and-playbooks.md)、[19-knowledge-memory.md](./19-knowledge-memory.md)  
> 目标：让平台从“手动派发”变成“可复用能力 + 可定时触发 + 可对外通知”，但不做全能集成平台。

## 任务目标

- Agent 可以挂载 workspace 级 Skills，运行前自动注入；
- Playbook 可以定时自动派发（Autopilot），有暂停、预览和配额保护；
- 关键事件可以通知到 Slack 或通用 Webhook；
- GitHub 首版只做“关联仓库/PR 链接”，不做双向同步；
- 明确不做 26 个 Agent 适配器和完整 PR 自动化。

## 前置依赖

- 18 的 Playbook 派发与快照。
- 19 的记忆注入入口（Skills 与记忆共用 prompt 预算）。
- 14 的配额与脱敏、13 的指标与错误上报。
- 现有 daemon 工作目录与 adapter。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\packages\views\skills\`
  - 观察点：Skill 的列表、挂载和启用状态。
- `D:\IdeaProjects\quickwork\server\internal\handler\agent_runtime_skills.go`
  - 观察点：Agent 与 Skill 的绑定边界。
- `D:\IdeaProjects\quickwork\server\internal\daemon\local_skills.go`
  - 观察点：Skill 文件如何进入执行环境、如何清理。
- `D:\IdeaProjects\quickwork\server\internal\handler\autopilot.go`
  - 观察点：定时触发、暂停、权限与配额保护。
- `D:\IdeaProjects\quickwork\server\internal\integrations\slack\`
  - 观察点：出站通知的事件选择与失败重试。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\skills.mdx`
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\autopilots.mdx`
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\github-integration.mdx`
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\slack-bot-integration.mdx`

只参考能力边界和用户流程；接口、表结构、文件格式、重试策略和文案全部重写。

## Hot Potato 设计

### 1. Skills

数据模型（迁移 `0010_skills.sql`）：

```sql
CREATE TABLE skills (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    description  text NOT NULL DEFAULT '',
    content      text NOT NULL CHECK (char_length(content) BETWEEN 1 AND 20000),
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    archived_at  timestamptz,
    UNIQUE (workspace_id, name)
);

CREATE TABLE agent_skills (
    agent_id   uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    skill_id   uuid NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (agent_id, skill_id)
);
```

注入规则：

- 运行前把 Agent 挂载的 Skills 按名称排序写入 prompt 的“可用技能”区块；
- 单次运行总预算 4000 字符，与团队记忆共享；超预算先截断技能正文，再截断记忆；
- Skill 内容必须是纯文本/Markdown，不执行其中的命令；
- daemon 只在本次 run 的工作目录创建只读 skill 文件，结束后清理；
- Skill 变更不影响已入队但未开始的 run 吗？——首版在 claim 时读取最新版本，不做快照；需要审计时再加快照。

API / UI：

- `GET/POST/PATCH/DELETE /api/workspaces/{ws}/skills`
- `PUT /api/workspaces/{ws}/agents/{id}/skills`：整体替换绑定
- 页面 `/w/[workspace]/skills`；Agent 编辑弹窗增加“技能”多选。

### 2. Autopilot

数据模型（迁移 `0011_autopilot.sql`）：

```sql
CREATE TABLE autopilots (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    playbook_id  uuid NOT NULL REFERENCES playbooks(id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    cron         text NOT NULL,
    timezone     text NOT NULL DEFAULT 'UTC',
    enabled      boolean NOT NULL DEFAULT false,
    next_run_at  timestamptz,
    last_run_at  timestamptz,
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX autopilots_due_idx ON autopilots (next_run_at) WHERE enabled;
```

运行规则：

- 调度器每分钟查询到期的 enabled Autopilot；
- 用 `FOR UPDATE SKIP LOCKED` 领取，计算下一次运行时间；
- 派发前检查配额；超限时跳过本次并记录 `autopilot_skipped`，不重试；
- 同一 Playbook 的运行仍走现有 Issue/turn 流程，不新增执行通道；
- 暂停立即生效，已经派发的 Issue 不受影响；
- 记录 `last_run_at`、`next_run_at`，UI 显示下次运行时间。

首版只支持：

- 标准 5 段 cron；
- 手动“立即运行一次”；
- 暂停/恢复。

不做：自然语言调度、复杂依赖、跨 Playbook 编排。

API / UI：

- `GET/POST/PATCH/DELETE /api/workspaces/{ws}/autopilots`
- `POST /api/workspaces/{ws}/autopilots/{id}/run`
- `POST /api/workspaces/{ws}/autopilots/{id}/pause`
- 页面 `/w/[workspace]/autopilots`，显示 cron 预览、下次运行、最近结果。

### 3. 集成

首版只做 **出站通知** 和 **只读链接**：

数据模型（迁移 `0012_integrations.sql`）：

```sql
CREATE TABLE integration_endpoints (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN ('slack', 'webhook')),
    url          text NOT NULL,
    events       text[] NOT NULL DEFAULT '{}',
    enabled      boolean NOT NULL DEFAULT true,
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE issue_links (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    issue_id   uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    provider   text NOT NULL CHECK (provider IN ('github')),
    label      text NOT NULL DEFAULT '',
    url        text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
```

事件：

- `issue.completed`、`run.failed`、`turn.waiting`、`comment.created`；
- 出站 payload 只包含 issue 标题、URL、状态、等待原因，不含正文、日志、token；
- 失败重试 3 次，指数退避；仍失败写 `integration_delivery_failed` 事件，不阻塞主流程；
- Slack 使用 Incoming Webhook；通用 Webhook 使用 HMAC 签名。

GitHub 首版：

- Issue 可关联仓库/PR URL，展示链接；
- 不在 run 中自动提 PR，不做双向状态同步；
- 需要完整 PR 自动化时另立任务。

### 4. 配额与安全

- Autopilot 派发计入 workspace 每日任务配额；
- Skills 与记忆共享 prompt 预算，超限截断；
- 集成 URL 加密存储，日志不输出完整 URL；
- 所有出站请求经过脱敏，禁止携带 Runtime token、Session、数据库 URL；
- 集成失败不影响 Issue 状态。

### 5. 测试与验收

- [ ] Skill 绑定/解绑生效，运行 prompt 中出现技能区块且不超预算。
- [ ] 同一 Agent 多次运行使用最新 Skill 内容。
- [ ] Autopilot 到期派发一次且只派发一次；暂停后不再派发。
- [ ] 配额超限时跳过并记录，不产生失败 Issue。
- [ ] 出站通知在成功/失败事件上各发送一次，失败重试有上限。
- [ ] Webhook 签名可校验，payload 不含 secret。
- [ ] GitHub 链接可添加/删除，不影响 Issue 状态。
- [ ] E2E：配置 Skill → 配置 Autopilot → 定时派发 → Slack/Webhook 收到通知（本地假端点）。

## 明确不复用

- QuickWork 的 skills 表、文件布局、skill bundle 机制和注入文案。
- QuickWork 的 autopilot 表、cron 实现、权限模型和配额逻辑。
- QuickWork 的 Slack/GitHub 集成代码、OAuth 流程、payload 结构和重试策略。
- QuickWork 的 26 个 Agent 适配器和 provider 列表。

## 完成定义（DoD）

- Skills、Autopilot、出站通知三条链路可用并有测试。
- 预算、配额、脱敏、失败隔离全部生效。
- GitHub 仅只读链接，明确写入文档。
- 不新增执行通道；所有运行仍走 Issue/turn/run。

## 风险与待定

- Skills 首版不做版本快照，修改会影响下一次 claim；需要审计时再加快照表。
- Autopilot 的 cron 时区处理容易出错，首版固定 UTC 或单个 workspace 时区，必须测试 DST。
- Slack/Webhook 是出站副作用，必须做幂等键，避免重试造成重复通知。
- 完整 GitHub 集成涉及 OAuth、权限和 webhook，本阶段明确不做。
