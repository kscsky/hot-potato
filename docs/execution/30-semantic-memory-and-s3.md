# 30 — 语义记忆与 S3 对象存储

> 状态：待实施（2026-11-06）  
> 前置：19 的团队记忆、23 的产物存储抽象  
> 目标：把记忆检索从关键词升级为语义召回，并把对象存储从本地卷升级为可跨宿主的生产存储。

## 任务目标

- 记忆条目生成向量，检索支持语义相似度；
- 保留关键词检索作为降级路径，embedding 不可用时不阻塞任务；
- 支持全量重建与增量索引；
- S3 兼容对象存储可配置，多宿主部署不再依赖共享本地卷；
- 存储后端可切换，迁移和清理可验证。

## 前置依赖

- 19 的 `knowledge_entries` / `knowledge_chunks` / `run_citations`。
- 23 的 `run_artifacts` / `issue_attachments`。
- 检索注入预算和引用记录已稳定。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\knowledge\embeddings.go`
  - 观察点：embedding 调用、失败处理、批量与限流。
- `D:\IdeaProjects\quickwork\server\internal\knowledge\chunker.go`
  - 观察点：分块策略与检索粒度。
- `D:\IdeaProjects\quickwork\server\internal\knowledge\providers.go`
  - 观察点：provider 配置与降级边界。
- `D:\IdeaProjects\quickwork\server\internal\storage\s3.go`
  - 观察点：S3 兼容客户端、对象键、错误和清理。

不复制其 embedding provider、维度、表结构、对象键和 S3 配置字段。

## Hot Potato 设计

### 1. 语义记忆

数据库：

- 生产镜像从 `postgres:17-alpine` 切换为 `pgvector/pgvector:pg17`；
- 迁移 `0023_semantic_memory.sql`：

```sql
CREATE EXTENSION IF NOT EXISTS vector;

ALTER TABLE knowledge_chunks
    ADD COLUMN IF NOT EXISTS embedding vector(1536);
ALTER TABLE knowledge_chunks
    ADD COLUMN IF NOT EXISTS embedding_model text NOT NULL DEFAULT '';
ALTER TABLE knowledge_chunks
    ADD COLUMN IF NOT EXISTS embedded_at timestamptz;
CREATE INDEX knowledge_chunks_embedding_idx
    ON knowledge_chunks USING hnsw (embedding vector_cosine_ops);
```

配置：

```text
HP_EMBEDDING_ENABLED=true|false
HP_EMBEDDING_BASE_URL=
HP_EMBEDDING_API_KEY=
HP_EMBEDDING_MODEL=
HP_EMBEDDING_DIMENSIONS=1536
HP_EMBEDDING_BATCH_SIZE=32
```

检索：

1. 如果 embedding 可用：查询向量，`ORDER BY embedding <=> $query LIMIT 20`；
2. 与关键词检索结果做混合（RRF 或简单加权），取前 5；
3. 如果 embedding 超时/失败：回退到现有 `tsvector` 检索，不阻塞 run；
4. 命中结果写 `run_citations`，沿用 19 的引用展示。

索引：

- 记忆创建/更新/沉淀时异步生成 embedding；
- 失败进入重试队列，最多 3 次；仍失败标记 `embedding_status=failed`，仍可关键词检索；
- `hotpotato knowledge reindex` 或后台任务可全量重建；
- 模型/维度变更必须重建，旧向量不混合使用。

预算与成本：

- 单次检索 embedding 调用计一次外部请求；
- 批量分块 embedding 有上限，超限先截断再索引；
- embedding 失败不消耗任务配额，但记录指标。

### 2. S3 对象存储

现有 `storage` 接口补全 S3 实现：

```go
type Storage interface {
    Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
    Open(ctx context.Context, key string) (io.ReadCloser, error)
    Delete(ctx context.Context, key string) error
    Health(ctx context.Context) error
}
```

配置：

```text
HP_STORAGE=local|s3
HP_S3_ENDPOINT=
HP_S3_REGION=
HP_S3_BUCKET=
HP_S3_ACCESS_KEY=
HP_S3_SECRET_KEY=
HP_S3_USE_PATH_STYLE=true|false
```

规则：

- 对象键沿用 `workspace/<id>/run/<run>/<artifact>` 和 `workspace/<id>/issue/<issue>/<attachment>`；
- 上传仍经 API，不把 S3 凭据下发前端；
- 下载仍经 API 流式代理，做 workspace 权限校验；
- 删除 Issue/清理 retention 时同时删除对象；
- 启动时 `Health` 检查桶可写；失败则拒绝启动（不静默回退 local）；
- 迁移工具：`scripts/migrate-storage.sh` 从 local 复制到 S3，校验 SHA-256 后再切换配置。

### 3. 部署与备份

- compose.prod.yml 增加 S3 环境变量；多宿主不再挂载共享卷；
- 备份仍需覆盖数据库；对象存储由 provider 生命周期/版本控制负责；
- 文档写明：数据库与对象存储的恢复顺序，先恢复对象再恢复数据库引用。

### 4. 测试与验收

- [ ] 语义检索能召回关键词不匹配但语义相近的记忆。
- [ ] embedding 超时/失败时回退关键词检索，run 正常完成。
- [ ] 重建索引后旧向量被替换，查询维度一致。
- [ ] S3 配置错误时启动失败，不回退 local。
- [ ] local → S3 迁移脚本校验 SHA-256，下载内容一致。
- [ ] 删除 Issue 后对象和数据库行都被清理（异步任务可验证）。
- [ ] 多宿主部署下两个 API/daemon 访问同一对象。

## 明确不复用

- QuickWork 的 embedding provider、维度、分块参数和重试策略。
- QuickWork 的 pgvector 表结构与检索 SQL。
- QuickWork 的 S3 客户端、对象键和生命周期规则。
- 不复制其知识库 UI。

## 完成定义（DoD）

- 语义检索与关键词降级都可用，引用可追溯。
- S3 后端可切换、可迁移、可验证，启动时不静默降级。
- 记忆与对象存储的清理任务有测试。

## 风险与待定

- pgvector 镜像替换影响所有部署，需要升级说明与回滚策略。
- embedding 外部依赖带来成本、延迟和数据外发；必须可关闭。
- 维度变更需要重建，不能在线混用。
- S3 provider 差异（MinIO/R2/AWS）需要至少两家验收。
