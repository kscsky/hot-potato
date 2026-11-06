# 27 — Projects 与项目资源

> 状态：待实施（2026-11-06）  
> 前置：04 的 Issue、23 的仓库与产物  
> 目标：在 workspace 与 Issue 之间补一层“项目”，让仓库、路线模板和任务有稳定归属，而不是所有东西平铺在一个工作区。

## 任务目标

- 一个 workspace 可以建多个 Project；
- Issue 可以归属 Project，也可以在项目内创建；
- Project 可以绑定一个或多个仓库，作为新建任务的默认资源；
- Project 可以设置默认 Playbook / Squad；
- 删除/归档 Project 不删除其 Issue，只解除归属；
- 权限清晰：成员可创建任务，owner/admin 管理项目。

## 前置依赖

- Issue 创建、路线与派发。
- 仓库逻辑模型与 daemon repo-map（23）。
- Squad/Playbook（18）。
- UI 页面另行设计，不在本方案范围。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\handler\project.go`
  - 观察点：项目 CRUD、成员访问、归档语义。
- `D:\IdeaProjects\quickwork\server\internal\handler\project_resource.go`
  - 观察点：项目与本地目录/仓库资源的绑定方式，以及运行时能力校验。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\projects.mdx`
  - 观察点：用户如何理解项目与任务的关系。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\project-resources.mdx`
  - 观察点：项目资源（目录/仓库）对执行模式的影响。

不复制其表结构、资源类型、API 字段和页面。

## Hot Potato 设计

### 1. 数据模型

迁移 `0020_projects.sql`：

```sql
CREATE TABLE projects (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    description  text NOT NULL DEFAULT '',
    status       text NOT NULL DEFAULT 'active'
                 CHECK (status IN ('active','archived')),
    default_playbook_id uuid REFERENCES playbooks(id) ON DELETE SET NULL,
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    archived_at  timestamptz,
    UNIQUE (workspace_id, name)
);

CREATE TABLE project_repositories (
    project_id    uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    repository_id uuid NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
    is_default    boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, repository_id)
);

ALTER TABLE issues ADD COLUMN project_id uuid REFERENCES projects(id) ON DELETE SET NULL;
CREATE INDEX issues_project_idx ON issues (project_id, created_at DESC);
```

约束：

- 同一项目只能有一个默认仓库（应用层事务保证）；
- 归档项目不能再创建新 Issue；
- 删除项目只解绑 Issue，不级联删除任务与产物。

### 2. API

- `GET /api/workspaces/{ws}/projects`
- `POST /api/workspaces/{ws}/projects`
- `GET /api/workspaces/{ws}/projects/{id}`
- `PATCH /api/workspaces/{ws}/projects/{id}`
- `POST /api/workspaces/{ws}/projects/{id}/archive`
- `PUT /api/workspaces/{ws}/projects/{id}/repositories`：整体替换绑定
- `GET /api/workspaces/{ws}/projects/{id}/issues?status=&cursor=`
- `PATCH /api/workspaces/{ws}/issues/{id}`：允许修改 `project_id`

Issue 创建扩展：

```json
{
  "title": "...",
  "project_id": "...",
  "repository_id": "...",
  "turns": []
}
```

- 未显式给 `repository_id` 时，使用项目默认仓库；
- 未显式给 Playbook 时，项目默认 Playbook 可作为派发入口；
- 项目与仓库必须属于同一 workspace。

权限：

- 所有成员可查看项目、在项目内创建任务；
- owner/admin 可创建、修改、归档项目和资源绑定；
- viewer 只读。

### 3. 项目内任务

- Issue 列表可按项目过滤；
- 项目详情返回：任务计数（进行中/待审核/完成）、默认仓库、默认模板、最近活动；
- 从项目创建任务时，自动带入 `project_id`；Issue 详情显示所属项目并可跳转。

### 4. 与路线/仓库的关系

- Project 不拥有 Turn 或 Run，只做归属与默认值；
- 项目默认仓库只影响“新建任务时预填”，不改变已派发 Issue 的仓库快照；
- 项目归档不停止正在运行的 run；
- 项目删除/归档后，Issue 仍可从全局任务列表访问。

### 5. 测试与验收

- [ ] 创建项目、绑定仓库、设为默认，新建任务自动带入默认仓库。
- [ ] 项目内创建任务后，全局列表和项目列表都能看到。
- [ ] 归档项目后不能新建任务，已有任务可继续。
- [ ] 非 owner/admin 不能修改项目或资源绑定。
- [ ] 跨 workspace 的仓库不能绑定到项目。
- [ ] 删除项目不影响 Issue、Run、产物和分支。
- [ ] 默认 Playbook 派发时写入项目归属。

## 明确不复用

- QuickWork 的 project/project_resource 表结构、资源类型、API 字段。
- QuickWork 的项目页面、资源绑定 UI 和文案。
- QuickWork 的 `local_directory` / `github_repo` 资源模型；Hot Potato 复用自有 repositories。

## 完成定义（DoD）

- Project 可创建、修改、归档，Issue 可归属。
- 项目默认仓库/模板在新建任务时生效，且有快照语义。
- 权限与 workspace 隔离有测试。
- 文档补充架构中的数据归属图。

## 风险与待定

- 项目是否支持成员子集权限暂不做；先按 workspace 成员统一访问。
- 项目级团队记忆是否隔离暂不做；记忆仍按 workspace 检索。
- 删除项目采用归档而非硬删除，避免误删长期历史。
