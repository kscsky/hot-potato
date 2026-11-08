# 36 — 真实接入闭环：Slack / Telegram / Lark / GitHub / S3

> 状态：待实施（2026-11-08）  
> 前置：25 的渠道与触发、28 的 VCS、30 的 S3、29 的 PAT  
> 目标：把“代码存在、mock 通过”升级为“真实工作区、真实仓库、真实对象存储可用”。

## 任务目标

- Slack 入站与回复在真实 workspace 验收；
- 补 Telegram 与 Lark 入站适配器；
- GitHub OAuth、导入、clone、PR、webhook 在真实测试仓库验收；
- S3 在真实/MinIO 环境验收并完成 local → S3 迁移；
- 所有 provider 有统一的连接状态、失败分类和可观测性；
- 验收矩阵和凭据管理可重复执行，不靠口头确认。

## 现状核对

- `channels.go` 只允许 `provider=slack`，Telegram/Lark 未实现。
- Slack 有签名校验和 `chat.postMessage` 回复，但没有真实 workspace 验收记录。
- GitHub 代码使用真实 HTTP 客户端，但测试主要依赖 fake；OAuth 回调和 PR 状态同步未在真实仓库验证。
- S3 使用 AWS SDK 实现，但没有真实/MinIO 迁移与重启验收。
- 现有测试能证明协议，不证明第三方配置、权限和边界行为。

## 前置依赖

- 公网 HTTPS 入口（反向代理、合法证书）用于 OAuth 回调与 Webhook。
- 测试用 Slack workspace、Telegram bot、Lark 应用、GitHub 测试仓库、MinIO 或 S3 bucket。
- 生产 `HP_*` 配置校验与脱敏已就绪。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\integrations\slack\`
- `D:\IdeaProjects\quickwork\server\internal\integrations\telegram\`
- `D:\IdeaProjects\quickwork\server\internal\integrations\lark\`
  - 观察点：连接状态、签名校验、线程映射、重启后重连和失败提示。
- `D:\IdeaProjects\quickwork\server\internal\integrations\vcs\`
  - 观察点：OAuth、仓库同步、Webhook 去重。
- `D:\IdeaProjects\quickwork\server\internal\storage\s3.go`
  - 观察点：对象键、错误处理和清理。

不复制其 provider 客户端、字段、路由和凭据存储。

## Hot Potato 设计

### 1. 统一渠道接口

```go
type ChannelAdapter interface {
    Provider() string
    Verify(r *http.Request) error
    Parse(r *http.Request) (Message, error)
    Reply(ctx context.Context, conn Connection, msg Message, text string) error
    Health(ctx context.Context, conn Connection) error
}
```

- 注册表 `slack | telegram | lark`；
- `channel_connections` 的 provider 约束扩展；
- 每个连接记录：external account、channel、默认 Issue/Project/Agent、加密凭据、最后错误、最后成功时间。

### 2. Slack

- Events API + signing secret；保留现有实现并补真实验收；
- 线程回复必须写入原 thread；忽略 bot 消息；
- 断线/重试：Slack 重投事件按 `event_id` 去重；
- 验收：真实 workspace 发消息 → 创建/关联 Issue → Agent 回复回到线程。

### 3. Telegram

- 首版用 long polling，避免要求公网 Webhook；
- 每个连接一个 bot token（加密）；启动时校验 `getMe`；
- 消息映射：群组/话题 → Issue；无映射时按配置创建 Issue；
- 回复使用 `sendMessage` 并在原消息下回复；
- 长轮询需要单实例 ownership；多实例用数据库租约，避免同一 bot 双消费。

### 4. Lark

- 事件订阅 + verification token/签名；
- 支持文本消息与线程回复；
- 需要 tenant access token 缓存与刷新；
- 无公网回调时不做 long polling（Lark 不支持等价模式）。

### 5. GitHub / VCS 真实验收

- 创建测试 GitHub 账号与仓库，配置 OAuth App；
- 完整链路：连接 → 导入 → 新 Issue → clone → push 分支 → 创建 PR；
- 合并/关闭 PR，验证 webhook 更新 Issue；
- 错误路径：撤销授权、仓库删除、权限不足、webhook 签名错误；
- OAuth token 与短时凭据不出现在日志。

### 6. S3 真实验收

- 至少两家：MinIO（本地）与 AWS S3 或 Cloudflare R2；
- 验证：上传、下载、删除、重启后读取、权限拒绝、桶不存在；
- local → S3 迁移脚本：复制、SHA-256 校验、切换配置、回滚；
- 多宿主 API 访问同一 bucket。

### 7. 可观测性与运维

- 每个 provider 指标：连接数、入站消息、投递成功/失败、最后错误；
- 失败分类：`auth_failed`、`signature_invalid`、`rate_limited`、`upstream_unavailable`、`misconfigured`；
- 所有外部凭据加密；日志只显示连接名/账号；
- 提供 `doctor` 命令或管理端点，检查 provider 配置与连通性。

### 8. 验收矩阵

| Provider | 入站 | 出站 | 断线/重试 | 真实环境 |
|---|---|---|---|---|
| Slack | 消息事件 | 线程回复 | 事件去重 | 必做 |
| Telegram | long polling | 回复 | 重启恢复 | 必做 |
| Lark | 事件订阅 | 线程回复 | 签名/重投 | 必做 |
| GitHub | webhook | PR/评论 | 去重/重放 | 必做 |
| S3 | — | 读写删 | 重启/迁移 | 必做（两家） |

- [ ] 每个 provider 有一次真实环境成功与一次失败验收。
- [ ] 凭据错误、签名错误有稳定错误码和中文提示。
- [ ] 重启后连接恢复，不重复消费消息。
- [ ] 迁移后对象内容 SHA-256 一致。
- [ ] 监控能看到每个 provider 的成功/失败。

## 明确不复用

- QuickWork 的 Slack/Telegram/Lark 客户端、事件字段、绑定表和重连逻辑。
- QuickWork 的 GitHub OAuth 与 Webhook 实现。
- QuickWork 的 S3 客户端配置和对象键。
- 不复制其错误文案和运维文档。

## 完成定义（DoD）

- 三类渠道 + GitHub + S3 都有真实环境验收记录。
- 统一 provider 接口、错误分类和指标。
- 凭据加密、去重、重试和断线恢复有测试。
- 验收矩阵可作为发布门禁重复执行。

## 风险与待定

- 第三方应用审核、权限范围和速率限制不可控，需要测试账号与备用方案。
- Telegram long polling 与多实例冲突，必须做连接租约。
- Lark 租户配置复杂，可能需要企业账号。
- 真实凭据不能进入 CI；用受控手工验收 + 记录证据。
