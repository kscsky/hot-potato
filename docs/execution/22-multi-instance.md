# 22 — 多 API 实例

> 状态：已完成（2026-11-05）；本地双实例 + nginx 浏览器 SSE 已验收
> 前置：13 的部署与指标、17 的用户级 SSE、20 的 Autopilot/集成  
> 目标：两个及以上 API 实例共享同一数据库时，事件、限流、维护任务和调度保持一致，不产生重复交接。

## 任务目标

- nginx 后面可以挂多个 API 实例，SSE 连接到任意实例都能收到事件；
- 全局限流跨实例生效；
- 维护、清理、Autopilot、集成扇出同一时刻只有一个实例执行；
- 单实例部署行为与现在完全一致，不强制引入 Redis；
- 每个实例有可识别的 ID，便于日志和指标定位。

## 前置依赖

- 现有 outbox、SSE Hub、ratelimit、Execution 维护任务。
- 17 的 `user:<id>` 事件通道。
- 20 的 Autopilot `SKIP LOCKED` 与集成游标。
- 单实例部署已通过 13 的验收。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\SELF_HOSTING.md` 多副本章节
  - 观察点：哪些组件多副本安全、哪些必须单实例、失败窗口如何计数。
- `D:\IdeaProjects\quickwork\server\internal\auth\membership_cache.go`
- `D:\IdeaProjects\quickwork\server\internal\auth\pat_cache.go`
- `D:\IdeaProjects\quickwork\server\internal\middleware\ratelimit.go`
  - 观察点：Redis 缓存与限流如何跨副本共享；Redis 不可用时的 fail-open/fail-closed 选择。
- `D:\IdeaProjects\quickwork\server\internal\daemonws\`
  - 观察点：WebSocket/长连接在多副本下的路由问题。
- `D:\IdeaProjects\quickwork\server\cmd\server\notification_listeners.go`
  - 观察点：领域事件扇出与多副本消费。

**重要差异**：QuickWork 默认使用 Redis relay、缓存和限流；Hot Potato 首版坚持 Postgres-first，不引入 Redis 作为自部署必需依赖。Redis 只作为后续可选实现，不复制其 key 设计、relay 协议和代码。

## Hot Potato 设计

### 1. 现状与问题

| 组件 | 现状 | 多实例问题 |
|---|---|---|
| `realtime.Publisher` | 轮询 `dispatched_at IS NULL`，发布到本进程 Hub，然后全局标记 | 一个实例标记后，其他实例不会再读到，SSE 收不到 |
| `realtime.Hub` | 进程内 map | 只覆盖本实例连接 |
| `ratelimit.Limiter` | 进程内固定窗口 | 限流被实例数放大 |
| `Execution.RunMaintenance` | 每个实例都跑 | 重复清理/回收 |
| Autopilot | `FOR UPDATE SKIP LOCKED` | 已多实例安全 |
| 集成扇出 | 数据库游标 + `FOR UPDATE` | 已多实例安全 |
| Outbox 清理 | `CleanupOutbox` | 多实例重复执行，影响可控但应单写 |

### 2. 事件扇出（Postgres-first）

不用 Redis，也不依赖 `LISTEN/NOTIFY` 的投递保证：

1. 每个 API 实例启动时记录 `cursor = MAX(outbox_events.id)`（`HP_REALTIME_BACKEND=postgres`）。
2. 每 500ms 查询 `EventsAfterGlobalID(cursor, 100)`，按 ID 升序发布到本地 Hub：
   - `issue:<issue_id>` 给 Issue SSE；
   - `user:<user_id>` 给用户 SSE（有 user_id 时）。
3. 更新本地 cursor；查询失败保留 cursor，下个 tick 重试。
4. SSE 断线重连仍走现有 `Last-Event-ID` 回放，不依赖 Hub 是否收到过。
5. `dispatched_at` 不再作为实时投递依据；保留给集成/审计，或后续删除。Outbox 清理按时间保留，而不是按 dispatched。

优点：不新增基础设施、每实例独立、丢一次轮询不会丢客户端数据。
代价：N 个实例重复查询；2–5 个实例可接受，更大规模再考虑 `LISTEN/NOTIFY` 或 Redis。

新增 store 方法：

```sql
SELECT ... FROM outbox_events
WHERE id > $1
ORDER BY id ASC
LIMIT $2;
```

保留现有 `EventsAfter(issueID, afterID)` 用于 SSE 回放。

### 3. 限流

抽出 `ratelimit.Limiter` 接口：

```go
type Limiter interface {
    Allow(ctx context.Context, key string) (bool, error)
}
```

- `memory`：现有实现，单实例默认。
- `postgres`：固定窗口表：

```sql
CREATE TABLE rate_limits (
    key          text NOT NULL,
    window_start timestamptz NOT NULL,
    count        integer NOT NULL,
    PRIMARY KEY (key, window_start)
);
```

`INSERT ... ON CONFLICT DO UPDATE SET count = count + 1 RETURNING count`，超过阈值返回 false。
定期清理过期窗口（维护任务）。

配置：`HP_RATE_LIMIT_BACKEND=memory|postgres`；多实例部署时必须是 `postgres`，否则启动校验失败（或至少启动日志强警告）。

### 4. 单写任务

以下任务在 tick 外层包 `pg_try_advisory_lock`：

- `Execution.RunMaintenance`（租约回收、日志清理）；
- `Publisher` 的 outbox 清理（如果保留全局清理）；
- 通知/评论等后续清理任务。

规则：

- 锁 key 用固定字符串 hash；
- 拿不到锁直接跳过本 tick，不排队；
- 锁在连接上持有，任务结束释放；连接断开自动释放；
- 任务必须幂等，防止锁过期后的重入。

Autopilot 继续用 `SKIP LOCKED`；集成扇出继续用数据库游标，两者不需要额外锁。

### 5. 实例标识与可观测性

- `HP_INSTANCE_ID`：默认 `hostname-pid`；
- 日志字段：`instance`；
- `/statusz` 返回 `instance`；
- 指标 `hotpotato_build_info{release,instance}`，便于确认 LB 后实例数；
- 运行日志不记录实例地址等敏感信息。

### 6. 部署

- `compose.prod.yml` 的 `api` 使用 `deploy.replicas: ${HP_API_REPLICAS:-1}`；
- nginx upstream 使用 Docker DNS `resolver 127.0.0.11` + `server api:8080 resolve`，扩容后重新解析全部副本；
- Issue SSE 与 `/api/me/events` 都保持 `proxy_buffering off`、读超时 1 小时；
- 上传体积上限已提升到 26m，覆盖 25 MiB 产物；
- 不要求 sticky session；
- 迁移仍由单独 job 执行一次；
- prod compose 默认 `HP_REALTIME_BACKEND=postgres`、`HP_RATE_LIMIT_BACKEND=postgres`；
- 多副本同宿主共享 `hot-potato-prod-storage` 卷；跨宿主需要 S3（当前版本未实现，会拒绝启动）；
- 多实例上线前先验证数据库连接数与 outbox 轮询负载。

### 7. 测试与验收

- [x] 两个 API 实例共享测试库：A 创建事件，B 上的 Issue SSE 在 2 秒内收到。
- [x] 用户级通知在另一个实例的 SSE 上收到。
- [x] 跨实例限流：A、B 合计超过阈值后拒绝。
- [x] 维护任务两个实例同时启动，只有一个执行（用 advisory lock 计数验证）。
- [x] Autopilot 两个实例只派发一次。
- [x] 取消/超时/daemon 重试在双实例下仍只产生一个 handoff。
- [x] 单实例 `memory` 模式行为与当前完全一致。
- [x] `deploy/nginx.conf` 通过 `nginx -t`，覆盖 Issue 与用户 SSE、26m 上传和动态 upstream 解析。
- [x] nginx 双实例 + 真实浏览器 SSE 验收（2026-11-05）：
  - 两个 API 进程 `nginx-a` / `nginx-b` 共享开发库，`HP_REALTIME_BACKEND=postgres`、`HP_RATE_LIMIT_BACKEND=postgres`；
  - nginx 1.27-alpine 在 18088 上轮询两个 upstream，SSE 路径关闭 buffering；
  - Chromium 通过 nginx 建立 Issue `EventSource`，先收到 snapshot；再分别向两台 API 直接写评论，浏览器在同一个连接上收到两条 `comment.created`，证明跨实例 outbox 扇出生效；
  - 页面无 console/page error。TLS 证书与多宿主部署仍需在生产环境完成。

## 明确不复用

- QuickWork 的 Redis relay、key 命名、缓存失效策略和限流脚本。
- QuickWork 的 `sys_cron_executions`、调度表结构和多副本调度实现。
- QuickWork 的 WebSocket 路由与连接归属方案。
- QuickWork 的 SELF_HOSTING 文案和故障窗口指标命名。

## 完成定义（DoD）

- 事件、限流、维护、调度四类共享状态在多实例下行为正确。
- 不引入 Redis 作为默认依赖；单实例部署零变化。
- 双实例 E2E/集成测试通过。
- 文档明确多实例前提、配置和已知窗口。

## 风险与待定

- 轮询扇出在实例数多时会放大数据库读压力；超过 5 个实例再评估 `LISTEN/NOTIFY` 或 Redis。
- `advisory lock` 在任务超过锁生命周期时需要心跳续期；首版任务短，先不做，但必须监控执行时长。
- 多实例下长连接仍由单实例持有，实例重启会导致该批客户端重连；SSE 回放已覆盖。
- 公共托管还涉及备份、计费、滥用防护等，不能只靠本方案上线。
