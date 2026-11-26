# Hot Potato — 架构说明

本文描述仓库中已经实现的系统。`docs/execution/` 下的任务方案仍记录产品意图和执行过程。

## 结构

```text
apps/web/                 Next.js 16 App Router（TypeScript、Tailwind 4）
services/api/             Go API
  cmd/api/                HTTP 服务和模拟执行器装配
  cmd/seed/               显式演示数据种子与清理
  internal/auth/          Argon2id、session token、CSRF token、slug
  internal/relay/         纯回合状态机（无 I/O）
  internal/service/       基于事务的命令与不变量
  internal/store/         SQL 数据访问（pgx）
  internal/httpapi/       路由、中间件、DTO、SSE
  internal/realtime/      进程内事件中心和 outbox 发布器
  internal/runner/        Runner 接口、Postgres 队列 worker、MockRunner
  internal/ratelimit/     公共写路径的固定窗口限流
  internal/storage/       local 对象存储（S3 预留）
  internal/mailer/        SMTP、开发日志与 no-op 发送器
  internal/redact/        API 侧日志脱敏规则
  internal/observability/ Prometheus 指标、Sentinel 兼容错误上报、状态刷新
  migrations/             内嵌、有序的 SQL 迁移
services/daemon/           独立 daemon（不链接进 API 二进制）
  cmd/hotpotato-daemon/    长轮询、租约和 CLI 执行入口
  internal/client/         daemon → API 的 Bearer 协议
  internal/adapter/        Adapter 接口、Claude Code 与 Fake 实现
  internal/process/        进程组清理和 env allowlist
  internal/repository/     repo-map、worktree/direct 执行、diff 与提交
  internal/sandbox/        容器沙箱启动、清理与残留回收
  internal/workdir/        每次运行独立目录
packages/contracts/       openapi.yaml（唯一 HTTP 契约来源）
```

开发环境中 Web 直接访问 API。API 只允许一个浏览器来源 `HP_WEB_ORIGIN`，并允许携带 cookie，从而让两端都运行在 `localhost` 时保持 same-site。生产环境预期把 Web 和 API 放在同一个来源下。

## 领域模型

```text
users ──< sessions
users ──< email_verification_tokens
users ──< password_reset_tokens
users ──< memberships >── workspaces
workspaces ──< workspace_invitations
workspaces ──< agents
workspaces ──< issues ──< turns ──< handoffs
issues ──< activities
issues ──< issue_comments
issues ──< outbox_events
issues ──< issue_attachments
issues ──< run_artifacts >── runs
workspaces ──< repositories ──< issues
users ──< notifications
turns ──< runs >── agents
users ──< idempotency_keys
```

`outbox_events` 既可指向 `issue_id`，也可指向 `user_id`，用于分别驱动 Issue 与用户两条 SSE 通道。

**路线**是 Issue 上按顺序排列的回合集合。每个**回合**只有一个承接人（成员或智能体）和一个状态。**交接**记录完成回合留下的摘要、下一棒说明和未决问题。智能体产出先进入 `review`，人工接受后路线才前进。

`turns_one_active_per_issue` 是覆盖 `ready/running/review/waiting` 的部分唯一索引。即使应用层出现回归，数据库也会拒绝第二个 active 回合。

## 回合状态机

`internal/relay` 是无外部依赖的纯包，使用表驱动测试。守卫和激活判定都在这里完成，service 只负责执行决策。

```text
pending ──激活──> ready|running|waiting
ready ──pass──> done ──> 激活下一棒
running ──执行成功──> review ──approve──> done
running ──执行失败──> retry | waiting(agent_failed)
ready|waiting ──assign──> ready|running
ready|waiting|review ──skip──> skipped
没有下一棒 ──> issue.done
```

由 service 强制执行的规则：

- 只有 `ready` 的人类回合可以交棒；操作者必须是当前持有者或工作区管理者。
- 每次交棒都必须写 handoff；只要后面还有回合，`next_brief` 就必填。
- Approve 只允许工作区管理者或 Issue 创建者执行。
- 等待是显式状态。停用或删除智能体会让当前 `ready/running` 回合进入 `agent_disabled` / `agent_deleted`。
- 已审核的智能体回合可以重新指派，这是第一阶段的“退回修改”路径。
- 跨工作区资源统一返回 `404`，不返回 `403`。

## 事务与并发

每个命令：

1. 用 `FOR UPDATE` 锁住 Issue 行和当前回合行。
2. 在事务内重新检查状态。
3. 在同一事务内写 handoff、turn 状态、Issue 状态、activity 和 outbox 事件。
4. 提交后返回权威 Issue 聚合。

过期命令返回 `409 turn_state_changed`。`Idempotency-Key` 的 reserve/complete 行按用户和键隔离，保留 24 小时；重复请求返回原始状态和响应体，同一个键配不同请求体会被拒绝。

## 实时事件

写操作在命令事务中追加 `outbox_events`。发布器轮询未派发记录并推给进程内 hub；hub 的订阅键是 `issue:<id>` 或 `user:<id>`。连接先收到 `snapshot` 事件，之后收到单调递增的 outbox ID。`Last-Event-ID` 会重放新于游标的事件；如果游标早于一小时保留窗口，服务端发送新的 snapshot。SSE 只负责通知：客户端收到事件后重新拉取聚合。

- `GET /api/workspaces/{ws}/issues/{id}/events` 订阅 `issue:<id>`，继续承载 issue、turn、run 与评论事件。
- `GET /api/me/events` 订阅 `user:<id>`，承载 `notification.created` 与 `inbox.updated`，按用户 outbox ID 重放。

Hub 本身仍是进程内的；`HP_REALTIME_BACKEND=postgres` 时每个 API 实例各自维护 outbox 游标，把新事件发布到本地 Hub，不依赖 `dispatched_at`。`Last-Event-ID` 回放仍以数据库为准，所以实例重启或 SSE 断线不会丢事件。

## 协作层

- 评论：`issue_comments` 支持 `user`、`agent`、`system` 三种作者，正文 1–8000 字。作者可编辑/删除自己的评论，owner/admin 可删除任意评论；删除是软删除，列表与导出都不再返回正文。
- Agent 评论：只能通过 `POST /api/daemon/runs/{runID}/comments`，必须携带当前 run 的有效 lease，run 结束后拒绝。API 侧统一脱敏正文，并按 run 限制每分钟 10 条。
- 我的回合：`GET /api/workspaces/{ws}/inbox` 直接聚合 `turns`/`runs`，分为 review、mine、failed、offline 四类；可见性为当前持有者或工作区管理者/Issue 创建者。首版不维护冗余表。
- 通知：`notifications` 表记录 `turn_assigned`、`review_ready`、`run_failed`、`comment_created`。同一用户、kind、issue 的未读通知在 5 分钟内去重；支持单条与全部已读。通知只走站内 SSE，不发邮件。

## 配置层

- Squad：`squad_members` 把成员和该成员借出的 Agent 绑定在一起；一个成员首版最多借出一个 Agent。
- Playbook：`playbook_steps` 保存步骤与负责人（`squad_member` / `agent` / `user`）。编辑模板时 `version` 递增。
- 派发：`POST /playbooks/{id}/dispatch` 在一个事务里把步骤复制成 Issue 的 turns，并把 `squad_id`、`playbook_id`、`playbook_version` 写入 Issue；之后的模板修改不影响已派发任务。
- 成员没有借出 Agent 时，该步骤解析成没有 holder 的 agent 回合，按现有 relay 规则停在 `waiting(no_agent)`；改派后继续。
- 所有派发仍走现有 Issue/turn/run 通道，不新增执行路径。

## 知识库

- `knowledge_entries` 保存完整条目，`knowledge_chunks` 保存 500–1200 字的检索块；入库前统一脱敏。
- 知识库页面与任务注入共享同一个 `MemoryIndex`，支持 PostgreSQL 关键词检索和可选的 embedding 语义检索；混合模式按倒数排名融合两路结果。中文关键词按单字切分写入 tsvector，查询词转成 OR 表达式，避免 `simple` 分词把整段中文当成一个词。
- 创建、编辑和交接沉淀记忆后自动重建该条目的向量；已有条目可通过全量重建补齐索引。embedding 未配置、索引未就绪或 provider 调用失败时回退关键词检索，不阻塞任务。
- 创建 run 的所有入口统一经过 `Injections.EnqueueRun`：使用任务标题、描述、当前回合 brief 和上一棒摘要做混合检索，最多注入 5 条记忆、4000 字符预算，把注入文本存到 `runs.knowledge_note`，并把标签 M1…Mn 及对应知识块写入 `run_citations`。Issue 的 `knowledge_injected_at` 记录首次注入。`runs.knowledge_retrieval` 保存实际查询来源、候选分数和过滤原因，供页面解释召回结果。
- 任务可关闭 `knowledge_disabled`；关闭后任何 enqueue 路径都不注入。
- Adapter 在交接 JSON 里返回 `citations`；complete 时把对应标签标记为已引用，未知标签忽略并记 `run.citation_unknown` 活动。摘要中的引用标签与结构化 citations 不一致时由人工确认，不改写模型原始声明。
- 沉淀接口把最终交接写回记忆；同一 workspace 下正文 hash 相同会被拒绝。归档条目不再参与检索，但历史引用仍可查看。

## 自动化层

- Skills 是 workspace 级纯文本规程，`agent_skills` 绑定到 Agent；创建 run 时按名称排序注入，与团队记忆共享 4000 字符预算，技能优先、记忆使用剩余预算。daemon 会把技能写入本次工作目录的只读 `SKILLS.md`。
- Autopilot 保存 playbook + 标准 5 段 cron + 时区。进程内调度器每 30 秒用 `FOR UPDATE SKIP LOCKED` 领取到期记录，先推进 `next_run_at` 再派发，因此同一到期点只派发一次；配额超限记录 `skipped_quota` 并跳过，不产生失败 Issue。
- 出站集成：端点 URL 与签名密钥使用 AES-GCM 加密存储。后台每 2 秒从 outbox 游标扇出订阅事件到 `integration_deliveries`，再按指数退避投递；通用 Webhook 附带 `X-HotPotato-Signature` HMAC，载荷只含任务标题、链接、状态与等待原因。
- GitHub 首版只允许在 Issue 上添加/删除只读仓库或 PR 链接，不做 OAuth、双向同步或自动提 PR。

## 运行时与 daemon 协议

运行时可理解为“一台可以执行 Agent 的机器”，属于工作区并持有一枚一次性 token（数据库只存 SHA-256）。Agent 可以绑定运行时；未绑定且 Mock 启用时走进程内 MockRunner，未绑定且 Mock 关闭时回合进入 `no_runtime`。

daemon 使用 Bearer token 走独立的 `/api/daemon/*` 路由组，不读取浏览器 cookie，也不经过 CSRF：

- `heartbeat` 更新在线状态，并把该运行时下等待 `runtime_offline` 的回合自动恢复为 running。
- `runs/claim` 长轮询，用 `FOR UPDATE SKIP LOCKED` 领取属于本运行时、当前由绑定 Agent 持有的 queued run；领取时生成 `lease_id` 与 30 秒租约。
- `runs/{id}/heartbeat` 续租，返回 `cancel_requested`，并上报 `sandbox_kind` / `sandbox_ref`。
- `runs/{id}/events` 按 `(run_id, seq)` 幂等批量写入日志；服务端限制单条 8000 字符、单批 100 条。
- `complete` / `fail` 校验租约，重复调用幂等；完成时在同一事务写 handoff、turn=review、activity 和 outbox。
- API 维护任务每 5 秒扫描过期租约和失联运行时：在线机器的过期租约进入重试，第二次失败后等待 `agent_failed`；离线运行时的回合转 `runtime_offline`，daemon 重新心跳后自动恢复。
- 用户取消只写 `cancel_requested_at`；daemon 在下一次心跳看到后终止进程并上报 `cancelled`。

每次 claim 返回 issue/turn/agent 上下文与上一棒已接受的 handoff；daemon 在独立工作目录写入 `ISSUE.md`、`PREVIOUS_HANDOFF.json`，再调用 Adapter。Claude Code 适配器用 `exec.Command`（不拼 shell），只传递 OS 基础变量与 CLI 自己的模型凭证，危险自动批准参数必须显式确认。执行日志通过 `run_events` 查询接口分页拉取，SSE 只发送 `run.updated` / `run.events` 通知，不承载大段输出。

## 仓库与产物

- 服务端只存逻辑仓库（名称、位置类型、provider、远端地址、默认分支、执行模式），不主动收集宿主机路径。daemon 按仓库 ID 解析本地路径：静态来源是 `--repo-map`，常规路径是 daemon 自带的本地绑定页（只监听回环地址，`--bind-addr` 默认 `127.0.0.1:18765`）写入 `repo-bindings.json` 并即时生效；绑定随心跳上报到 `runtime_repositories` 表，web 端据此展示「哪台 daemon 绑了哪个路径」。缺失即 `repository_missing`，不猜路径。
- 位置分两种类型（`repositories.kind`）：`git` 是完整能力仓库（worktree 隔离、diff、占用排队）；`workdir` 是任意本地目录，只支持直接执行，不做版本管理、不产出 diff、不参与能力门禁与占用排队。daemon 绑定页选到无 `.git` 的目录时可二选一：降级为工作目录绑定（通过 `POST /api/daemon/repositories/{id}/kind` 显式同步服务端），或由 daemon 执行 `git init` 加空提交后按 git 仓库绑定；类型变更不走心跳，避免旧 daemon 静默覆盖。
- Issue 绑定仓库后生成确定性分支 `hotpotato/<issue-short>`；同一 Issue 的后续运行继续该分支，基线记录在 Issue 与 Run 上。
- worktree 模式每次运行创建独立 `git worktree`，结束后 `git add -A` 提交并产出 `baseline..head` diff；第二个运行从分支最新提交继续。直接模式原地执行，用进程内 repo 锁串行，同一仓库的其余回合进入 `waiting(repository_busy)`，首个运行结束后自动激活下一棒。
- 提交失败时保留 worktree 并在错误信息中带上路径，不丢改动。直接模式不自动提交，diff 通过临时 index 快照生成，包含未跟踪文件，且不污染用户真实 index。
- 服务端按运行时声明的 `git`/`worktree` 能力在 claim 时门禁；旧 daemon 不声明能力时仓库运行直接进入 `waiting(repository_unsupported)`，不静默降级。
- `run_artifacts` 保存 diff/file，`issue_attachments` 保存人工附件（可绑定评论）。上传经过 lease/成员校验、大小限制（25 MiB，diff 5 MiB）和文本脱敏；服务端计算 SHA-256。
- 下载按 workspace membership 校验后流式返回，不向前端暴露 storage key 或签名 URL。local 对象存储按 `workspace/<id>/<kind>/<random>-<name>` 落盘；每小时任务清理数据库中不再引用的孤儿文件。S3 backend 在本版本显式拒绝，避免静默降级。

## 容器沙箱

- daemon 默认 `--sandbox=none`，行为与之前一致；`--sandbox=container` 时启动阶段校验 runtime、镜像和参数，任一缺失直接退出，不在运行中回退。
- Adapter 不感知容器：daemon 通过 `CommandFactory` 把宿主机 docker/podman 客户端命令注入 Claude 适配器，argv 仍由适配器构建。
- 每个 run 一个 `--rm` 容器，名称 `hp-run-<run_id>`，标签记录 run/workspace/instance；只挂载本次工作目录到 `/workspace`，根文件系统只读，`/tmp` 为受限 tmpfs，非 root、丢弃 capabilities、限制 pids/memory/cpus。
- 环境只用 `-e <KEY>` 传入 `ANTHROPIC_*`、`OPENAI_*`、`CLAUDE_CODE_*`，不传 `HP_*`、数据库 URL 或 session secret；容器内看不到宿主 home。
- 取消/超时/异常结束后，daemon 对容器执行 stop → kill → rm；启动时按 instance 标签清理上次进程的残留容器。
- run 记录 `sandbox_kind` 与 `sandbox_ref`，运行面板显示“容器沙箱 · 镜像”。

## 多实例边界

- `HP_REALTIME_BACKEND=postgres`：每个实例启动时取 `MAX(outbox.id)`，每 250ms 查询新事件并发布到本地 Hub；不写 `dispatched_at`，Outbox 按时间保留。
- `HP_RATE_LIMIT_BACKEND=postgres`：`rate_limits` 固定窗口表，`INSERT ... ON CONFLICT DO UPDATE` 原子累加，跨实例共享；默认仍是进程内 memory。
- 维护任务和 Outbox 清理用 `pg_try_advisory_lock` 单写；拿不到锁跳过本 tick。Autopilot 继续依赖 `FOR UPDATE SKIP LOCKED`，集成扇出依赖数据库游标。
- `HP_INSTANCE_ID` 默认 `hostname-pid`，进入日志、`/statusz` 和 `hotpotato_build_info{release,instance}`。
- 不引入 Redis；单实例部署保持 memory backend，行为不变。

## 执行器边界

```go
type Runner interface {
    Run(ctx context.Context, req RunRequest) (RunResult, error)
}
```

`MockRunner` 仍用于本进程演示与自动化测试；真实执行由独立 daemon 通过 HTTP 协议领取同一张 runs 表。API 和 UI 只依赖 run 状态与 handoff，不依赖 mock 类型。Mock worker 只领取 `runtime_id IS NULL` 的运行；绑定运行时的 run 只能由对应 runtime 的 daemon 领取。两类执行来源共享同一套 turn/handoff/activity/outbox 语义。

## 认证与租户

- 邮箱统一规范化；密码使用 Argon2id（64 MiB、3 次迭代）。
- session token 为 32 字节随机值，数据库只存 SHA-256 哈希。
- `hp_session` 为 HttpOnly、SameSite=Lax，生产环境 Secure，空闲 30 天过期。
- `hp_csrf` 是签名的 double-submit token；已认证写操作必须携带匹配的 `X-CSRF-Token`。
- 密码重置 token 为 32 字节随机值，只存 SHA-256 哈希，一次性使用并带过期时间；重置密码会在同一事务里删除该用户全部 session。
- 邀请 token 绑定 workspace 和规范化邮箱，7 天有效，可撤销；接受时要求登录邮箱与邀请邮箱一致。
- 注册在创建用户的同一事务里写入 `email_verified_at`，不存在邮箱验证环节，也没有 `403 email_not_verified` 拦截。
- 邮件通过 `internal/mailer` 发送：开发环境用日志发送器并把链接写进 API 日志，生产环境强制 SMTP；demo 模式使用 no-op。
- Runtime token 带可展示前缀，可轮换和撤销；轮换后旧 hash 立即失效。
- 运行日志在 daemon 和 API 双层脱敏，单条 8000 字符、单批 200000 字符、单 run 默认 1 MiB，超过后写 `log_truncated`；默认保留 30 天。
- 每个 workspace 有活跃 run、Agent 并发和 UTC 每日任务配额，超限返回 `429 quota_exceeded`，details 带 kind/limit/current/window。
- `HP_DEMO_MODE` 阻止注册、工作区创建、邀请、删除账号和运行时写入；演示账号必须使用非默认密码。
- workspace 路由按 slug 或 UUID 解析 `{ws}`，并要求 membership。成员关系本身就是资源存在性的证明。

固定窗口限流覆盖登录/注册/验证/重置/重发验证（20 次/分钟/IP）以及工作区、智能体、Issue 创建、接受邀请、注销账号（60 次/分钟/IP）。默认使用进程内 memory backend；多实例部署切换到 Postgres 固定窗口 backend。

## 可观测性与部署

- `internal/observability` 维护独立 Prometheus registry；`HP_METRICS_ADDR` 提供 `/metrics`，不经过 nginx。
- `/statusz` 返回 instance、release、数据库状态、队列和运行时数量；数据库不可用返回 503，不泄露连接串。
- `hotpotato_build_info` 带 release 与 instance 标签，便于确认负载均衡后的实例数。
- 5xx 在请求日志中间件统一上报到 Sentry 兼容 DSN，只带 request_id、路由模板和状态码。
- 生产配置强制 `HP_AUTO_MIGRATE=false`、HTTPS origin、非占位 secret、非默认数据库密码、SMTP 和 `HP_SUPPORT_EMAIL`。
- 迁移是独立 `cmd/migrate`；`compose.prod.yml` 让迁移成功后才启动 API。

## Web

- Next.js App Router；落地页、认证页、法律页、状态页和支持页公开。
- `NEXT_PUBLIC_HP_API_BASE_URL` 由 `HP_API_BASE_URL` 派生，浏览器不会接触服务端密钥。
- TanStack Query 负责服务器数据；本地 state 负责弹窗、tabs 和草稿。
- `/api/public-config` 提供 demo 模式和支持邮箱；注册/登录页据此隐藏不可用入口。
- 每个打开的 Issue 维持一个 `EventSource`，收到 snapshot 时 `setQueryData`，收到增量事件时失效查询。
- 设计 tokens 在 `globals.css`；智能体颜色使用共享的命名 palette。
- 客户端防御式解析响应 envelope，并展示稳定错误码对应的中文信息。

## 刻意的限制

- 容器沙箱是显式开关，需要宿主安装 Docker/Podman 并准备带 Agent CLI 的镜像；默认仍在宿主执行。
- Mock 仍是默认演示；真实执行需要单独运行 daemon。
- SSE Hub 是进程内的，多实例需要 `HP_REALTIME_BACKEND=postgres`；限流同理切换 Postgres backend。
- 配额使用固定默认值，没有管理页面；费用限制未强制执行。
- 运行日志按保留期清理，已完成 run 的空壳记录保留用于审计。
- 账号删除会转交有其他人的工作区所有权；没有软删除或恢复窗口。
- 仓库只支持 daemon 本地已有仓库；不做远端 clone、Git 凭据或 GitHub OAuth。worktree 从提交开始，不重放宿主机未提交改动。
- 对象存储只实现 local；S3 配置会被拒绝而不是静默使用本地盘。
