# 08 — Mock Runner

> 状态：已实现并验收
> 依赖：[00](./00-clean-room-rules.md)、[04](./04-issues-and-relay.md)、[05](./05-http-api-and-realtime.md)
> 用户可见结果：Agent 回合会从 ready 进入运行，再自动到达 review，并带回一份可审核的交接。

## 目标

用确定性本地执行闭环验证队列、状态机、审核门、SSE 和活动日志，不接任何真实 Agent CLI。

Runner 必须是一个可替换边界，不能把 mock 藏在 UI 里。

## 参考行为

- `QW:server/internal/service/task.go`
  - 观察：执行任务是 queued → running → terminal，UI 不能假设立即完成。
- `QW:server/pkg/agent/`
  - 观察：server 调度工作，执行器稍后回报结果。
  - 只复用“职责分离”的概念。
- `QW:apps/docs/content/docs/tasks.mdx`
  - 观察：running、failure、retry、stopped 都是用户可见状态。
- `QW:server/internal/realtime/`
  - 观察：执行状态变化独立于启动它的 HTTP 请求，能主动到达客户端。

不复制队列查询、worker loop、状态枚举、prompt 构造或 Agent adapter。

## Hot Potato 实现

### Run 数据

- id、workspace_id、issue_id、turn_id、agent_id。
- status：`queued` | `running` | `succeeded` | `failed` | `cancelled`。
- attempt，从 1 开始；max_attempts 第一阶段为 2。
- output：结构化 JSON。
- error_code、error_message（只存安全文案）。
- available_at、claimed_at、heartbeat_at、finished_at。
- 创建这次 run 的命令 ID / 幂等键。

### 领取

第一阶段用 PostgreSQL 当队列：

```sql
SELECT ...
FROM runs
WHERE status = 'queued'
  AND available_at <= now()
ORDER BY created_at
FOR UPDATE SKIP LOCKED
LIMIT 1;
```

同一事务内改为 `running`，写 `claimed_at`，并把对应 turn 改为 `running`。

### 模拟执行

- 等待 1–3 秒；测试使用确定性 seed，开发环境用小范围随机。
- 根据 turn 标题和 brief 生成输出：

```json
{
  "delivered": "这一棒产出了什么",
  "summary": "这一回合发生了什么",
  "next_brief": "下一棒应该做什么",
  "open_questions": []
}
```

- 不调用模型，不调用网络。
- 成功后 run=`succeeded`，创建未接受的 handoff，turn=`review`，写 activity 和 outbox。
- 在人工 Approve 之前，Issue 不前进。

### 失败

- 模拟失败时 run=`failed`。
- 还有重试次数：创建新的 queued run，`available_at = now()+30s`，turn 保持 `running` 并显示重试。
- 次数耗尽：turn=`waiting`，reason=`agent_failed`，界面提供 Retry / Assign / Skip。
- 不允许通过悄悄推进路线来隐藏失败。

### 进程模型

- 开发环境一个 worker goroutine：
  - 500ms 轮询；
  - running 时每 5s 心跳；
  - SIGINT/SIGTERM 优雅退出；
  - 开发环境 30s 无心跳的 running run 可回收。
- 配置：
  - `HP_MOCK_RUNNER=1` 开发启用；
  - 生产启动时拒绝启用；
  - `HP_MOCK_RUNNER_SEED` 让测试可复现。
- 事务写事件；提交后 SSE 尽力推送。

### 可替换边界

定义：

```go
type Runner interface {
    Run(ctx context.Context, req RunRequest) (RunResult, error)
}
```

第一阶段实现 `MockRunner`；后续实现 daemon transport。API 和 UI 只能依赖 run 状态与 handoff，不得依赖 mock 类型。

## 明确不复用

- QuickWork 的队列 schema、领取查询、Agent adapter、CLI prompt、失败原因和后台 worker。
- 它的测试 fixture 或模拟输出文案。

## 测试与验收

集成测试：

- 一个 queued run 只会被一个 worker 领取。
- 两个 worker 不会领取同一 run。
- 成功时 turn → review，Issue 不前进。
- Approve 后路线前进并启动下一棒。
- 失败重试一次，耗尽后进入可见 waiting。
- worker 崩溃后超过心跳窗口会回收。
- 成功触发 `turn.review_requested` SSE。

手工：

- 打开 Agent 开局路线。
- 立即看到 `running`。
- 1–3 秒内不刷新就看到交接和审核按钮。
- Approve 后下一棒激活。

## 完成定义

- [ ] Run 持久化，不是内存假动画。
- [ ] turn 转换与事件原子提交。
- [ ] 审核门由领域层强制，UI 不能绕过。
- [ ] Runner 可替换为真实 daemon 而 API 不变。
- [ ] 没有复用旧项目队列或 adapter 代码。

## 风险与待定

- 单进程轮询足够演示；多节点需要 leader election 或 broker。
- 失败重试策略后续可能变成 workspace 可配置。
