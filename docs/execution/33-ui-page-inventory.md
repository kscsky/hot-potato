# 33 — 后续功能对应的 UI 页面清单

> 状态：清单（2026-11-06）  
> 用途：给 UI 设计排期；只定义页面、职责、状态和依赖，不做视觉设计。  
> 设计流程仍按 [24-ui-design-system.md](./24-ui-design-system.md)：成品 HTML 确认后再实现。

## 现有页面（已上线，后续只做增强）

工作区已有：总览、我的回合、任务列表、Issue 详情、新建任务、小队、路线模板、智能体、成员、仓库、运行时、团队记忆、技能、自动派发、出站通知、设置。  
后续功能大多是在这些页面里加区块或选择器，不重复造页面。

## 第 1 批：补齐当前管理面（无新功能依赖）

| 页面 | 路由 | 职责 | 关键状态 |
|---|---|---|---|
| Agent 编辑 | `/w/[workspace]/agents/[id]` 或现有弹窗 | 改名称、说明、颜色、归属成员、运行时、适配器 | 只读、保存失败、运行时离线 |
| 成员角色管理 | `/w/[workspace]/members` 增强 | 修改角色、移除成员、待接受邀请 | 权限不足、最后一个 owner 保护 |
| 工作区设置编辑 | `/w/[workspace]/settings` 增强 | 改名、归档/删除、危险区确认 | 只读、归档中、失败 |
| 仓库占用态 | `/w/[workspace]/repositories` 增强 | 显示占用中的 Issue、队列数、占用时长 | 空闲、占用、未映射 |

## 第 2 批：25 接入与触发

| 页面 | 路由 | 职责 | 关键状态 |
|---|---|---|---|
| 触发端点列表 | `/w/[workspace]/triggers` | Webhook 端点、token 前缀、绑定 Issue/Agent、启停、撤销 | 空、创建后一次性 token、撤销确认 |
| 触发端点创建/编辑 | 同页抽屉或 `/triggers/new` | 选择 Issue/Agent、prompt 模板、生成 token | 权限不足、Agent 不可用 |
| 渠道连接 | `/w/[workspace]/channels` | Slack/Telegram/Lark 连接、频道映射、默认 Issue/Agent、启停 | 未连接、连接中、签名失败、停用 |
| 渠道连接编辑 | 同页抽屉 | 选择 workspace、频道 ID、默认归属、测试消息 | token 失效、测试失败 |
| 评论 @Agent | Issue 详情增强 | 输入框 @ 选择器、触发中状态、Agent 回复 | 无可用 Agent、限频、失败重试 |
| Invocation 状态 | Issue 详情增强 | 显示触发来源、执行状态、结果评论入口 | queued/running/failed/cancelled |

## 第 3 批：26 多适配器

| 页面 | 路由 | 职责 | 关键状态 |
|---|---|---|---|
| Agent 适配器选择 | Agent 创建/编辑增强 | 只显示在线 Runtime 声明可用的 adapter | 无可用 adapter、未安装、版本不兼容 |
| Runtime 适配器列表 | `/w/[workspace]/runtimes` 增强 | 每个 adapter 的可用性、版本、诊断结果 | 在线/离线、未配置、doctor 失败 |
| 适配器诊断 | Runtime 详情抽屉 | `doctor` 输出摘要、修复指引 | 成功、缺 CLI、未登录 |

## 第 4 批：27 Projects

| 页面 | 路由 | 职责 | 关键状态 |
|---|---|---|---|
| 项目列表 | `/w/[workspace]/projects` | 项目卡片、任务计数、默认仓库、归档 | 空、加载、错误、只读 |
| 项目详情 | `/w/[workspace]/projects/[id]` | 项目任务、默认路线、仓库、最近活动 | 归档项目、无任务 |
| 项目创建/编辑 | `/projects/new`、`/projects/[id]/edit` | 名称、说明、默认 Playbook、仓库绑定 | 重名、跨 workspace 仓库 |
| 项目选择器 | 新建任务/Issue 详情增强 | 归属项目、默认值带入 | 无项目、归档项目不可选 |

## 第 5 批：28 VCS（GitHub）

| 页面 | 路由 | 职责 | 关键状态 |
|---|---|---|---|
| GitHub 连接 | `/w/[workspace]/settings/vcs` | 连接状态、账号、授权范围、断开 | 未连接、授权中、token 失效 |
| 仓库导入 | `/w/[workspace]/repositories/import` | 列出 GitHub 仓库、搜索、导入、绑定项目 | 无权限、私库、重复导入 |
| 仓库详情 | `/w/[workspace]/repositories/[id]` | 克隆状态、默认分支、最近 PR、缓存 | 未同步、clone 失败 |
| PR 面板 | Issue 详情增强 | PR 状态、检查结果、创建/更新入口 | 无 PR、open/merged/closed、检查失败 |

## 第 6 批：29 Chat / PAT / CLI

| 页面 | 路由 | 职责 | 关键状态 |
|---|---|---|---|
| Chat 列表 | `/w/[workspace]/chats` | 会话列表、未读、关联 Issue、归档 | 空、加载、错误 |
| Chat 会话 | `/w/[workspace]/chats/[id]` | 消息流、选择 Agent、发送、失败重试 | Agent 不可用、限频、归档只读 |
| PAT 列表 | `/account/tokens` | token 前缀、scope、过期、最后使用、撤销 | 空、过期、撤销确认 |
| PAT 创建 | `/account/tokens/new` | 名称、scope、过期、一次性明文 | 权限不足、复制确认 |
| CLI 设备授权 | `/cli/authorize` | 显示设备码、确认/拒绝、选择 workspace | 过期、已拒绝 |
| CLI 文档 | 产品文档站 | 安装、登录、常用命令 | — |

## 第 7 批：30 语义记忆与 S3

| 页面 | 路由 | 职责 | 关键状态 |
|---|---|---|---|
| 记忆索引状态 | `/w/[workspace]/knowledge` 增强 | embedding 状态、失败条目、重建入口 | 未启用、索引中、失败 |
| 存储状态 | `/w/[workspace]/settings/storage`（owner） | local/S3、健康检查、迁移进度 | 正常、只读、迁移失败 |
| 用量与清理 | 同页 | 对象数量、保留期限、清理任务 | 清理中、失败 |

## 第 8 批：31 桌面端 / 移动端

桌面端页面（可复用 Web，新增平台页）：

| 页面 | 职责 |
|---|---|
| 登录/工作区选择 | session、切换 workspace |
| Inbox / Issue 详情 / 审核 | 与 Web 同语义 |
| Runtime / daemon 管理 | 启停 daemon、版本、sandbox、日志 |
| 设置 | 通知、更新、账号、设备 |
| 更新/崩溃提示 | 下载进度、重启、错误上报 |

移动端页面：

| 页面 | 职责 |
|---|---|
| 登录 / 工作区选择 | session、推送权限 |
| Inbox | 待审核、轮到我、失败、离线 |
| Issue 详情 | 当前回合、交接包、评论 |
| 审核 | 批准、退回、评论 |
| 通知中心 / 设置 | 推送、设备、退出 |
| 只读产物 | diff 摘要、跳转 Web |

## 第 9 批：32 SaaS

| 页面 | 路由 | 职责 | 关键状态 |
|---|---|---|---|
| 创建组织 | `/org/new` | 名称、slug、所有者 | 重名、创建失败 |
| 组织成员 | `/org/[org]/members` | 角色、邀请、移除 | 权限不足、最后一个 owner |
| 组织 Workspace | `/org/[org]/workspaces` | 列表、创建、归档 | 配额、订阅状态 |
| SSO 配置 | `/org/[org]/sso` | OIDC/SAML、域名验证、强制 SSO | 未验证、锁定保护 |
| 计费与订阅 | `/org/[org]/billing` | 计划、用量、发票链接、状态 | trialing/active/past_due |
| 用量报表 | `/org/[org]/usage` | 周期用量、限额、导出 | 空、超限、导出中 |
| SSO 登录 | `/login/sso` 或域名路由 | 企业登录、JIT 加入 | 域名未验证、SSO 失败 |

## 设计批次建议

1. **先行**：Agent 编辑、成员角色、工作区设置、仓库占用——补完当前管理面。
2. **随后**：25 触发（triggers/channels/@Agent）与 27 Projects。
3. **再后**：28 VCS、29 Chat/PAT/CLI。
4. **按需**：30 索引/存储管理、31 客户端、32 SaaS。

## 页面验收共性

- 空态、加载、错误、权限不足、390px 移动端。
- 危险操作二次确认，token 只显示一次。
- 所有等待/失败原因有中文解释。
- 不做未定义的占位页；每个页面必须能对应一个已在后端方案中的 API。
