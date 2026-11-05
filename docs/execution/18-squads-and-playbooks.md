# 18 — Squad 与 Playbook：平台配置层

> 状态：已完成（2026-11-05）
> 前置：[17-collaboration-layer.md](./17-collaboration-layer.md) 至少完成评论与 Inbox  
> 目标：把 QuickWork 主旨里的“组装小队、保存路线、复用路线”补成 Hot Potato 的平台配置层。

## 任务目标

- 一个 workspace 可以建立多个 **Squad**：成员 + 每个人借出的 Agent；
- 路线可以保存为 **Playbook**，下个任务直接复用，不用重新配置；
- 派发时把 Playbook 快照成 Issue 的 turn 路线；
- 成员没有绑定 Agent 时，回合按现有规则停在 `waiting(no_agent)`，而不是被跳过；
- Playbook 改动不影响已经派发的 Issue。

## 前置依赖

- 04 的 turn/relay 状态机与指派逻辑。
- 17 的评论/Inbox 至少完成，避免配置层没有协作入口。
- 现有 `issues`, `turns`, `memberships`, `agents` 表。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\handler\squad.go`
  - 观察点：Squad 的成员、角色与 Agent 绑定边界。
- `D:\IdeaProjects\quickwork\server\internal\service\squad_no_action.go`
  - 观察点：成员没有可执行 Agent 时的停棒语义。
- `D:\IdeaProjects\quickwork\server\migrations\458_squad_playbook.up.sql`
  - 观察点：Squad 与 Playbook 的关系建模；只取结构类别，不复制字段。
- `D:\IdeaProjects\quickwork\packages\views\squads\components\`
  - 观察点：小队名册与路线配置的信息层级。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\squads.mdx`
  - 观察点：用户如何理解“人借出 Agent”和小队成员。

不复制其表名、字段、接口、组件、文案和种子数据。

## Hot Potato 设计

### 1. 领域模型

```text
Squad
  └── SquadMember (user, borrowed agent?)
        └── Playbook
              └── PlaybookStep (position, title, brief, assignee)
                    └── Issue dispatch → Turns (snapshot)
```

关键语义：

- **人借出 Agent**：`squad_members.agent_id` 可空；空表示这个人暂时没有可执行 Agent。
- **Agent 有真实归属**：`agents.owner_user_id` 指向工作区成员；Squad 只能借出该成员自己的 Agent。
- **Playbook 是模板，不是活对象**：派发时把步骤复制成 Issue 的 turns；之后改模板不影响已派发 Issue。
- **快照保留来源**：Issue 记录 `playbook_id`、`squad_id`、`playbook_version`，便于追溯。
- **没有 Agent 的成员仍是合法成员**：停在他们的回合，等待绑定或改派。

### 2. 数据模型

迁移 `0008_squads_and_playbooks.sql`：

```sql
CREATE TABLE squads (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    description  text NOT NULL DEFAULT '',
    created_by   uuid NOT NULL REFERENCES users(id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    deleted_at   timestamptz
);
CREATE INDEX squads_workspace_idx ON squads (workspace_id, created_at DESC);

CREATE TABLE squad_members (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    squad_id   uuid NOT NULL REFERENCES squads(id) ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    agent_id   uuid REFERENCES agents(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (squad_id, user_id)
);

CREATE TABLE playbooks (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    squad_id     uuid REFERENCES squads(id) ON DELETE SET NULL,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    description  text NOT NULL DEFAULT '',
    knowledge_disabled boolean NOT NULL DEFAULT false,
    created_by   uuid NOT NULL REFERENCES users(id),
    version      integer NOT NULL DEFAULT 1,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    deleted_at   timestamptz
);
CREATE INDEX playbooks_workspace_idx ON playbooks (workspace_id, created_at DESC);

CREATE TABLE playbook_steps (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    playbook_id uuid NOT NULL REFERENCES playbooks(id) ON DELETE CASCADE,
    position    integer NOT NULL CHECK (position > 0),
    title       text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    brief       text NOT NULL DEFAULT '',
    assignee_kind text NOT NULL CHECK (assignee_kind IN ('squad_member', 'agent', 'user')),
    assignee_id   uuid NOT NULL,
    UNIQUE (playbook_id, position)
);

ALTER TABLE issues ADD COLUMN squad_id uuid REFERENCES squads(id) ON DELETE SET NULL;
ALTER TABLE issues ADD COLUMN playbook_id uuid REFERENCES playbooks(id) ON DELETE SET NULL;
ALTER TABLE issues ADD COLUMN playbook_version integer;
```

`assignee_id` 按 `assignee_kind` 指向 users 或 agents；派发时解析成 turn 的 `holder_kind/holder_id`。

### 3. API

Squad：

- `GET /api/workspaces/{ws}/squads`
- `POST /api/workspaces/{ws}/squads`
- `GET /api/workspaces/{ws}/squads/{id}`
- `PATCH /api/workspaces/{ws}/squads/{id}`
- `DELETE /api/workspaces/{ws}/squads/{id}`（软删除）
- `PUT /api/workspaces/{ws}/squads/{id}/members`：整体替换，`[{user_id, agent_id?}]`
  - 校验所有 user 是 workspace 成员；
  - agent 属于同一 workspace 且未删除；
  - 不允许重复 user。

Playbook：

- `GET /api/workspaces/{ws}/playbooks`
- `POST /api/workspaces/{ws}/playbooks`
- `GET /api/workspaces/{ws}/playbooks/{id}`
- `PUT /api/workspaces/{ws}/playbooks/{id}`：整体替换基本信息与步骤，`version + 1`
- `DELETE /api/workspaces/{ws}/playbooks/{id}`（软删除）

派发：

- `POST /api/workspaces/{ws}/playbooks/{id}/dispatch`
  - 请求：`{title, description?, squad_id?}`；
  - 在一个事务里创建 Issue + turns，写入快照；
  - 若某个 step 指向没有 agent 的 squad member，对应 turn 进入 `waiting(no_agent)`；
  - 返回 Issue 详情（与现有创建接口一致）。

权限：

- 所有成员可查看 squad/playbook 并派发；
- owner/admin 可创建、修改、删除；
- 删除 squad 不删除已派发 Issue。

### 4. UI

- 侧边栏新增“小队”“路线模板”；
- `apps/web/src/app/w/[workspace]/squads/page.tsx`
  - 小队列表、成员与借出 Agent、创建/编辑弹窗；
- `apps/web/src/app/w/[workspace]/playbooks/page.tsx`
  - 模板列表；
  - 编辑器：名称、说明、步骤排序、每步负责人（成员或 Agent）、知识开关；
- 创建任务弹窗增加“从模板创建”入口：选 Squad + Playbook，填标题即可派发；
- Issue 详情显示来源 Squad/Playbook 与版本号。

### 5. 测试与验收

- [x] Squad 成员替换后，派发使用最新绑定。
- [x] 成员没有 agent 时，派发后的 turn 为 `waiting(no_agent)`，绑定 Agent 后可继续。
- [x] Playbook 修改后，已派发 Issue 的 turn 标题、负责人、brief 不变。
- [x] Playbook 版本号递增，Issue 记录派发时的版本。
- [x] 非 owner/admin 不能修改 Squad/Playbook，但成员可以派发；观察者只读。
- [x] 跨 workspace 的 user/agent 不能加入 Squad。
- [x] Squad 只能借出成员自己拥有的 Agent；跨成员借出返回字段错误。
- [x] E2E：建小队 → 存模板 → 派发 → 停棒 → 改派 → 完成。

## 明确不复用

- QuickWork 的 squad/playbook 表结构、迁移、API 字段和错误码。
- QuickWork 的 squad 页面、路线编辑器、弹窗和文案。
- QuickWork 的“角色/座位”模型；Hot Potato 用显式的 member/agent/user 三种 assignee。
- QuickWork 的种子小队和演示数据。

## 完成定义（DoD）

- Squad 与 Playbook 可创建、编辑、派发，行为有集成测试。
- 派发快照不可变，停棒语义与现有 relay 一致。
- E2E 覆盖完整配置与复用流程。
- 文档更新 `docs/architecture.md` 的配置层模型。

## 风险与待定

- Playbook 的“角色/职责”首版不做，直接用成员或 Agent；出现跨轮换需求再加。
- Squad 是否允许一个人绑定多个 Agent 首版不支持；保持“一人借一个”的 QuickWork 语义。
- 模板版本只递增不提供历史回看；需要审计时再加快照表。
