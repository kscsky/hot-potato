# 38 — 真语义记忆：从词频哈希到 embedding

> 状态：待实施（2026-11-08）  
> 前置：19 的团队记忆、30 的向量索引骨架、38 之前的本地检索  
> 目标：让“团队记忆”真正按语义召回，而不是只按词频哈希相似；同时保留关键词降级和可重建能力。

## 任务目标

- 接入真实 embedding provider，写入可配置维度的向量；
- 检索使用向量 + 关键词混合排序；
- embedding 不可用/超时时回退关键词检索，不阻塞 run；
- 支持全量重建、按条目重建、失败重试；
- 有可重复的召回评测集，能证明“语义相近但词不同”能被召回；
- 成本、延迟、维度变更可控。

## 现状核对

- `memory_index.go` 使用 `local-lexical-v1`，256 维 FNV 词频哈希；
- 能证明索引/重建链路存在，但不是语义模型；
- 目前没有 provider 配置、真实向量调用、维度迁移和召回评测；
- 已有 `ReindexJob`、索引状态、pgvector 表结构可复用。

## 前置依赖

- 19 的记忆分块、注入预算、引用记录。
- 30 的 pgvector 迁移与 S3 无关。
- 运行配额与脱敏。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\knowledge\embeddings.go`
  - 观察点：provider 调用、批处理、失败重试、维度处理。
- `D:\IdeaProjects\quickwork\server\internal\knowledge\chunker.go`
  - 观察点：分块长度与重叠对召回的影响。
- `D:\IdeaProjects\quickwork\server\internal\knowledge\providers.go`
  - 观察点：provider 配置与降级边界。

不复制其 provider、模型、维度、重试参数和检索 SQL。

## Hot Potato 设计

### 1. Provider 抽象

```go
type Embedder interface {
    Model() string
    Dimensions() int
    Embed(ctx context.Context, texts []string) ([][]float32, error)
    Health(ctx context.Context) error
}
```

首版支持一个 OpenAI-compatible embeddings endpoint：

```text
HP_EMBEDDING_ENABLED=true
HP_EMBEDDING_BASE_URL=
HP_EMBEDDING_API_KEY=
HP_EMBEDDING_MODEL=
HP_EMBEDDING_DIMENSIONS=1536
HP_EMBEDDING_BATCH_SIZE=32
HP_EMBEDDING_TIMEOUT=10s
```

- 未启用时继续使用关键词检索；
- provider 不可用时回退关键词，并把 `embedding_status` 标记为 degraded；
- 不在日志输出 API key 或原文。

### 2. 维度与模型变更

- `knowledge_chunks` 的向量列维度必须与模型一致；
- 维度/模型变更视为新索引代次：
  - 新增 `embedding_generation` / `embedding_model` 字段；
  - 查询只使用当前代次；
  - 重建完成前旧代次仍可用于降级关键词检索；
- 不混用不同模型的向量。

### 3. 索引流程

- 记忆创建/更新/沉淀：
  - 事务提交后异步生成 embedding；
  - 失败进入重试队列，最多 3 次；
  - 仍失败标记 failed，可由重建任务修复。
- 批量：每批 32 块，带超时；单批失败不影响其他批。
- 重建：
  - 全量：`confirm=true`；
  - 指定条目：`entry_ids`；
  - 进度、失败数、模型、维度写入 `reindex_jobs`。

### 4. 检索与排序

1. 关键词检索候选（现有 tsvector）；
2. 向量检索候选（`embedding <=> query`）；
3. 混合排序：RRF 或加权归一化；
4. 应用条目级去重、归档过滤、workspace 隔离；
5. 取前 5，沿用 4000 字符预算与 `[M1]` 引用标签；
6. 结果写 `run_citations`。

降级：

- embedding 关闭 → 只用关键词；
- 查询 embedding 失败 → 只用关键词，并记录指标；
- 索引未完成 → 跳过未索引块，不返回空结果。

### 5. 评测

建立固定评测集（不入生产库）：

- 20 条查询，每条标注期望命中的记忆条目；
- 覆盖：同义表达、中英混合、专有名词、否定/条件；
- 指标：Recall@5、MRR；
- 每次模型/分块/排序变更跑一次，记录结果；
- 评测通过才允许替换默认模型。

### 6. 成本与安全

- embedding 调用计数与延迟进入指标；
- workspace 级每日 embedding 预算（可配置），超限暂停索引但不影响检索关键词；
- 记忆正文在发送 provider 前脱敏；
- 不把 run 日志、token、数据库 URL 发送给 embedding provider；
- 支持关闭外部 provider，仅本地关键词。

### 7. 测试与验收

- [ ] 开启 provider 后，记忆条目生成真实向量，状态显示 indexed。
- [ ] 语义查询（词不同、意思相近）能召回目标条目。
- [ ] provider 超时/500 时回退关键词，run 正常完成。
- [ ] 全量重建后旧代次不再参与新查询。
- [ ] 维度不匹配时启动/重建明确失败，不产生混合向量。
- [ ] 评测集 Recall@5 达到设定阈值（例如 ≥0.8）。
- [ ] 预算超限停止索引，检索仍可用。
- [ ] 日志和 provider 请求不含 secret。

## 明确不复用

- QuickWork 的 embedding provider、模型、维度、批大小和重试策略。
- QuickWork 的 pgvector schema 与混合排序实现。
- QuickWork 的知识库 UI 和评测数据。

## 完成定义（DoD）

- 真实 embedding provider 可启用、可关闭、可重建。
- 混合检索与关键词降级都有测试。
- 有召回评测集和记录。
- 维度/模型变更安全，不混用向量。

## 风险与待定

- 外部 embedding 带来成本、延迟和数据外发；必须默认可关闭。
- 中文分块与 token 估算需要针对模型调整。
- 评测集规模小可能过拟合；后续扩展到真实记忆样本。
