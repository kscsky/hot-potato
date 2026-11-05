# 19 — 团队记忆：检索、注入、引用与沉淀

> 状态：待实施（2026-11-05）  
> 前置：[18-squads-and-playbooks.md](./18-squads-and-playbooks.md) 完成，`knowledge_disabled` 已有落点  
> 目标：让每个 Agent 回合都自动带上团队记忆，且能追溯引用了哪一条；任务完成后可把结论沉淀回记忆。

## 任务目标

- workspace 内维护可检索的团队记忆条目；
- 创建、派发、接力、重跑、重试等所有 enqueue 路径统一注入记忆，不重复拼接；
- 每条注入有字符预算，超长截断而不是撑爆 prompt；
- 运行记录显示引用了哪些记忆；
- 任务完成后可人工确认沉淀为新记忆；
- `knowledge_disabled` 作为 Issue/Playbook 的总开关。

## 前置依赖

- 18 的 Playbook 与派发快照。
- 现有 `services/api/internal/service/issues.go` 的 enqueue 路径与 `execution.go` 的重试路径。
- 现有 `runner` 的 prompt 构建。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\service\knowledge.go`
  - 观察点：记忆条目的生命周期、检索入口、workspace 隔离。
- `D:\IdeaProjects\quickwork\server\internal\service\knowledge_brief.go`
  - 观察点：记忆如何合并进任务 brief；Hot Potato 用自己的字段和预算重写。
- `D:\IdeaProjects\quickwork\server\internal\service\knowledge_retrieval.go`
  - 观察点：检索范围、排序信号和命中上限。
- `D:\IdeaProjects\quickwork\server\internal\handler\knowledge.go`
  - 观察点：CRUD 与开关的接口边界。
- `D:\IdeaProjects\quickwork\server\internal\knowledge\`
  - 观察点：检索实现的分层方式；不复制代码。

不复制其表结构、embedding 调用、prompt 文案、字段名和排序权重。

## Hot Potato 设计

### 1. 数据模型

迁移 `0009_team_memory.sql`：

```sql
CREATE TABLE knowledge_entries (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    title        text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 160),
    body         text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 20000),
    source_kind  text NOT NULL CHECK (source_kind IN ('manual', 'issue', 'run')),
    source_issue_id uuid REFERENCES issues(id) ON DELETE SET NULL,
    source_run_id   uuid REFERENCES runs(id) ON DELETE SET NULL,
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    archived_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX knowledge_entries_workspace_idx ON knowledge_entries (workspace_id, created_at DESC);

CREATE TABLE knowledge_chunks (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    entry_id     uuid NOT NULL REFERENCES knowledge_entries(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    position     integer NOT NULL,
    content      text NOT NULL,
    search       tsvector NOT NULL,
    UNIQUE (entry_id, position)
);
CREATE INDEX knowledge_chunks_search_idx ON knowledge_chunks USING GIN (search);
CREATE INDEX knowledge_chunks_workspace_idx ON knowledge_chunks (workspace_id);

CREATE TABLE run_citations (
    run_id     uuid NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    entry_id   uuid NOT NULL REFERENCES knowledge_entries(id) ON DELETE CASCADE,
    chunk_id   uuid REFERENCES knowledge_chunks(id) ON DELETE SET NULL,
    score      real NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, entry_id)
);

ALTER TABLE issues ADD COLUMN knowledge_disabled boolean NOT NULL DEFAULT false;
ALTER TABLE issues ADD COLUMN knowledge_injected_at timestamptz;
```

分块规则：

- 按段落/标题切分，单块 500–1200 字符，重叠不超过 100 字符；
- `search` 用 `to_tsvector('simple', title || ' ' || content)`，中英文混合走 `simple`，不依赖分词扩展；
- 归档条目不参与检索，但仍可被历史引用查看。

### 2. 检索

首版使用 PostgreSQL 全文检索，不引入 embedding 依赖：

```sql
SELECT ... FROM knowledge_chunks
WHERE workspace_id = $1
  AND search @@ websearch_to_tsquery('simple', $2)
ORDER BY ts_rank(search, query) DESC, entry.created_at DESC
LIMIT 5;
```

输入：

- 查询词由 Issue 标题 + 当前 turn 标题 + 最近一条 handoff summary 组成；
- 最多 5 条、总注入预算 4000 字符；
- 无命中时不注入，不写空块。

后续增强（不在首版）：

- 可选 pgvector + embedding，需更换 Postgres 镜像；
- 使用频率/最近使用作为排序信号；
- 人工置顶/排除。

### 3. 统一注入

新增唯一入口：

```go
func (s *Issues) withKnowledgeNote(ctx context.Context, issue domain.Issue, turn *domain.Turn, base string) string
```

规则：

- 所有创建 run 的路径必须经过它：创建 Issue、交接/派发、改派、跳过恢复、重跑、daemon 重试；
- `knowledge_disabled=true` 时直接返回 base；
- 返回格式固定：

```text
<base>

## 团队记忆（引用时请标注 [M1]、[M2]）
[M1] <title>
<chunk content>

[M2] ...
```

- `base` 为空时只返回记忆块；两者都为空返回空串；
- 注入发生在 run 入队事务之前，检索失败只记录日志，不阻塞任务。

禁止：

- 在 handler、runner、daemon 里各自拼记忆；
- 把整篇记忆正文塞进 prompt；
- 在没有引用的情况下声称“依据团队记忆”。

### 4. 引用与展示

- Adapter 的交接 JSON 增加可选 `citations: ["M1", "M2"]`；
- complete 时解析引用，映射回 `run_citations`；
- 无法识别的引用忽略并记录事件，不让整个交接失败；
- Issue 详情运行面板显示“引用了 N 条团队记忆”，可展开查看标题；
- 注入过但未引用的记忆也记录在 run 上（`knowledge_injected_at` + 事件），便于排查。

### 5. 沉淀

- 任务完成后，在 Issue 详情提供“沉淀为团队记忆”：
  - 预填标题 = Issue 标题；
  - 正文 = 最终 handoff summary + 人工补充；
  - 来源记录 issue/run；
- Agent 可在 handoff 里提交 `memory_candidates`，只作为建议展示，必须人工确认后才入库；
- 去重：同 workspace 下正文 hash 相同则提示“已存在”，不重复入库；
- 长记忆自动分块；敏感内容先脱敏再入库（复用 14 的 redactor）。

### 6. API

- `GET /api/workspaces/{ws}/knowledge?query=&limit=`
- `POST /api/workspaces/{ws}/knowledge`
- `GET /api/workspaces/{ws}/knowledge/{id}`
- `PATCH /api/workspaces/{ws}/knowledge/{id}`
- `POST /api/workspaces/{ws}/knowledge/{id}/archive`
- `POST /api/workspaces/{ws}/knowledge/deposit`：`{issue_id, run_id?, title, body}`
- `PATCH /api/workspaces/{ws}/issues/{id}`：允许切换 `knowledge_disabled`
- `GET /api/workspaces/{ws}/runs/{runID}/citations`

权限：成员可读；创建/编辑/归档需 owner/admin 或记忆创建者；Issue 的开关由 owner/admin 控制。

### 7. UI

- `apps/web/src/app/w/[workspace]/knowledge/page.tsx`：列表、搜索、归档；
- Issue 详情：知识开关、运行面板引用列表、“沉淀为记忆”按钮；
- 创建任务/模板配置：显示“带入团队记忆”开关；
- 沉淀对话框：标题、正文、来源与去重提示。

## 明确不复用

- QuickWork 的 knowledge 表、chunk 表、embedding 服务和检索权重。
- QuickWork 的 `knowledgeNoteForTask` / `withKnowledgeNote` 实现与 prompt 文案。
- QuickWork 的知识页面、开关命名和错误文案。
- QuickWork 的种子记忆和演示数据。

## 测试与验收

- [ ] 创建、交接、改派、重跑、daemon 重试五条路径都注入记忆（表驱动测试）。
- [ ] `knowledge_disabled=true` 时任何路径都不注入。
- [ ] base 与记忆同时存在时顺序固定，且不超过 4000 字符。
- [ ] 检索无命中不产生空记忆块。
- [ ] 引用 [M1] 能写入 `run_citations`，未知引用被忽略。
- [ ] 沉淀后立即可检索；重复正文被拒绝。
- [ ] 归档后不再被检索，但历史引用仍可查看。
- [ ] 脱敏后的内容才允许入库。
- [ ] E2E：创建记忆 → 新建任务自动带入 → 运行面板显示引用 → 完成后沉淀。

## 完成定义（DoD）

- 所有 enqueue 路径统一经过一个注入函数，并有覆盖测试。
- 检索、引用、沉淀、归档可用。
- 记忆不进入日志 secret、不超预算、不跨 workspace。
- 文档更新 `docs/architecture.md` 的记忆数据流。

## 风险与待定

- PostgreSQL 全文检索对中文召回有限；首版接受，后续用 pgvector 或外部检索增强。
- 4000 字符预算可能挤压 brief；若冲突，优先保留 brief，截断记忆。
- Agent 引用解析依赖 adapter 输出字段；旧 adapter 不返回 citations 时按“未引用”处理。
- 记忆质量依赖人工沉淀；自动沉淀只做建议，避免错误结论扩散。
