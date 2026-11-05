# 16 — 下一阶段重构与扩展计划

> 状态：R1/R2 已完成（2026-11-05），R3–R9 待实施
> 前置：00–15 已实施；`v0.2.0` 自部署门禁通过  
> 目标：在不改变产品行为的前提下拆开已变大的模块，并为多实例、沙箱和新客户端预留清晰边界。

## 地基结论

可以认为**单实例、自部署版本的地基已经打好**：

- 领域闭环稳定：Issue → 路线 → turn → handoff → 审核 → 完成，状态机与等待原因有测试。
- 执行协议稳定：Runtime token、claim/lease/heartbeat/complete/fail/cancel、重试上限、幂等上报。
- 账号生命周期完整：验证、重置、邀请、删除、导出。
- 运维面可用：生产镜像、compose、显式迁移、备份恢复、指标、状态端点、错误上报。
- 安全基线可用：token 轮换/撤销、双层脱敏、日志上限与保留、workspace 配额、CLI 白名单。
- 发布门禁完成：Apache-2.0、法律页面、演示隔离、clean-room 审计。

**还不具备**的能力：容器沙箱、多 API 实例、桌面/移动客户端、SaaS 计费与组织/SSO。这些不是当前代码的 bug，而是下一阶段的产品决策。

## 重构原则

1. 先拆结构，不改行为；每一步都必须用现有测试证明行为未变。
2. 只在出现第二个真实消费者时抽接口，不为“以后可能”造抽象。
3. 每个重构单独提交，能独立回滚。
4. 不引入新框架、不重写状态机、不迁移数据库，除非该步骤明确要求。
5. 性能优化以指标为准，不做未测量的提前优化。

## R1（P0）— 拆分 `execution.go`

现状：`services/api/internal/service/execution.go` 905 行，同时承担：

- daemon 连接与心跳；
- claim 与租约；
- 事件入库、脱敏、日志上限；
- complete/fail/cancel；
- 租约回收、重试、保留清理、Runtime 离线标记；
- turn 等待事件与 agent 名称查询。

拆分方案（保持 `Execution` 作为对外的 facade，HTTP 层不改）：

```text
service/execution.go             // 结构体、依赖、对外方法转发
service/run_claim.go             // Heartbeat / Claim / RunHeartbeat
service/run_events.go            // AppendEvents / ListEvents / 日志上限
service/run_finish.go            // Complete / Fail / Cancel / retry
service/run_maintenance.go       // 租约回收 / 清理 / Runtime 离线
```

约束：

- 不改变任何 HTTP 路径、错误码、状态迁移。
- 不合并事务边界；现有事务和 `FOR UPDATE` 原样保留。
- 私有 helper 按使用方移动，不复制。
- 拆分后单文件目标 ≤ 300 行。

验收：

- 现有 `runtime_*_integration_test.go`、`run_log_integration_test.go`、`quota_integration_test.go` 不改断言即通过。
- `go test -p 1 ./...`、daemon 测试、E2E 通过。
- `git diff` 中不出现 SQL 语义变化。

## R2（P0）— 测试数据库隔离

现状：`internal/testutil.OpenTestStore` 对共享 `TEST_DATABASE_URL` 执行 `TRUNCATE`，因此所有包必须 `-p 1` 串行；并行包会互相清库。CI 已按 `-p 1` 运行。

方案（二选一，优先 A）：

- A. 模板库：首次迁移后创建 `hotpotato_test_template`，每个测试二进制从模板 `CREATE DATABASE ... TEMPLATE` 建独立库，结束时删除。
- B. 每包独立 schema：连接串带 `search_path`，迁移在 schema 内执行。

约束：

- 不改变生产迁移文件。
- 保留 `TEST_DATABASE_URL` 未设置时 skip 的行为。
- 清理失败不能掩盖测试失败。

验收：

- `go test ./...` 默认并发运行不再互相 truncate。
- CI 可去掉 `-p 1`，或保留但本地默认并行。
- 测试总时长下降，且连续运行 3 次无 flake。

## R3（P1）— 多实例边界

> 执行细节见 [22-multi-instance.md](./22-multi-instance.md)。只在决定公共托管或水平扩容时启动。

现状：`realtime.Hub`、`ratelimit.Limiter` 和 `Execution.RunMaintenance` 都是进程内单实例实现；代码注释已明确这一前提。

只有在需要多副本时执行，步骤：

1. 抽出接口：
   - `EventBus`：发布/订阅 workspace 或 issue 事件；
   - `Limiter`：`Allow(key) bool`；
   - `MaintenanceCoordinator`：同一时刻只允许一个实例清理/回收。
2. 提供 Postgres 实现：
   - 事件：`LISTEN/NOTIFY` 或 outbox 轮询，SSE 端不依赖本进程 hub；
   - 限流：数据库固定窗口或 Redis；
   - 维护：`pg_try_advisory_lock`。
3. 保留内存实现用于测试和单实例。
4. nginx 上游改为多 API 实例。

验收：

- 两个 API 实例下，任一实例创建的事件能在另一实例的 SSE 连接收到。
- 全局限流生效；维护任务每小时只执行一次。
- 取消/超时/daemon 重启在双实例下不产生双重 handoff。
- 单实例模式行为与当前完全一致。

风险：这是本计划中唯一会引入新基础设施的步骤；没有多副本需求时不要做。

## R4（P1）— 容器沙箱执行

> 执行细节见 [21-container-sandbox.md](./21-container-sandbox.md)。

现状：daemon 直接在本机启动 CLI，工作目录隔离但无资源与网络边界。

方案：

- daemon 增加 `--sandbox=container`（默认 `none`，保持现有行为）。
- 使用 Docker/Podman：
  - 只挂载本次 run 的工作目录；
  - 只读根文件系统、非 root、丢弃 capabilities；
  - CPU/内存/进程数/执行时间上限；
  - 默认禁网，按需显式开放；
  - 容器内不注入宿主环境变量，只传必要 token（且脱敏）。
- 失败分类复用 12 的错误模型；容器启动失败归 `agent_failed`。
- UI 在 Runtime 详情显示沙箱模式与限制。

验收：

- 沙箱内 CLI 能完成一次真实交接。
- 超时/取消后容器与进程树均被清理。
- 容器无法读取宿主 home、无法访问未授权网络。
- 沙箱不可用时明确失败，不静默回退到宿主执行。

> R4 之后的产品地基是仓库与产物层，见 [23-repository-and-artifacts.md](./23-repository-and-artifacts.md)：worktree、分支、diff、附件和对象存储。没有这一层，Agent 的代码产出无法留在 Issue 上。

## R5（P1）— 前端拆分

现状：

- `apps/web/src/components/issues/current-turn-panel.tsx` 674 行；
- `apps/web/src/app/w/[workspace]/issues/new/page.tsx` 449 行。

方案：

- `current-turn-panel` 拆为：
  - `handoff-form`（提交交接）；
  - `review-panel`（审核通过/退回）；
  - `run-log`（日志与取消）；
  - `turn-actions`（跳过/改派）。
- `issues/new` 拆为路由壳 + 路线编辑区 + 提交区。
- 组件间通过现有 props/查询传递，不新增全局状态。

验收：

- 组件测试与 E2E 不变。
- 无视觉变化（截图对比）。
- 单文件目标 ≤ 300 行。

## R6（P2）— Store 与策略解耦

现状：`store.CreateQueuedRun` 内部调用配额检查，持久化层承担了产品策略；未来多入口容易绕过或重复。

方案：

- 将配额检查上移到 `service.Issues` / `service.Execution` 的 run 创建入口；
- `store` 只负责插入与锁；
- 保留一个内部 helper 保证所有调用方走同一策略；
- 错误码与 UI 提示不变。

验收：

- 配额测试原样通过。
- 新增 run 创建入口时无法绕过配额（有测试）。

## R7（P2）— 第二个 Agent 适配器

`adapter.Adapter` 接口已存在。仅在出现真实需求时接第二个 CLI：

- 先写契约测试（prompt、输出、错误分类、取消）；
- 复用 12 的 fake 可执行文件测试矩阵；
- 不为“26 个适配器”提前抽象。

## R8（P2）— 客户端

桌面端/移动端属于新产品面，不是本轮重构：

- 先决定是否复用 Web API 与 daemon；
- 桌面端需要进程管理、自动更新、签名与发布通道；
- 移动端只能做查看/审核，不适合本地跑 Agent。

在 R1–R6 完成、API 稳定后再评估。

## R9（P3）— SaaS

公共托管需要：

- 组织/团队、SSO、计费；
- 多实例 + 沙箱 + 合规备份；
- 滥用防护与配额计费。

在“仅自部署”策略改变前不启动。

## 建议顺序与工作量

| 顺序 | 项 | 优先级 | 预估 | 可独立提交 |
|---|---|---|---|---|
| 1 | R1 拆分 execution.go | P0 | 1–2 天 | 是 |
| 2 | R2 测试库隔离 | P0 | 1 天 | 是 |
| 3 | R5 前端拆分 | P1 | 1–2 天 | 是 |
| 4 | R6 Store/策略解耦 | P2 | 0.5 天 | 是 |
| 5 | R4 容器沙箱 | P1 | 3–5 天 | 是 |
| 6 | R3 多实例边界 | P1（有需求才做） | 3–5 天 | 是 |
| 7 | R7 第二个适配器 | P2 | 按需 | 是 |
| 8 | R8/R9 客户端与 SaaS | P2/P3 | 另立项目 | — |

## 完成定义

- R1、R2 完成后，代码结构与测试基础设施不再阻塞后续功能。
- 每个重构提交都有“行为未变”的证据（原测试不改断言通过）。
- 多实例与沙箱只有在真实需求出现时启动，不做无消费者的抽象。

## 风险与待定

- R3 会引入共享基础设施，运维复杂度上升；单实例足够时不做。
- R4 的容器方案依赖宿主已安装 Docker/Podman；daemon 必须明确报告不可用，而不是静默降级。
- 前端拆分容易顺手改样式；必须用截图或 E2E 约束“纯结构重构”。
- 是否做桌面/移动与 SaaS 仍由所有者决策，本计划只定义边界，不代替产品决策。
