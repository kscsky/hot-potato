# 40 — SaaS 上线：真实 SSO、计费与组织运营

> 状态：待实施（2026-11-08）；仅在决定公共托管时启动  
> 前置：22 多实例、21 沙箱、30 S3、32 的组织/SSO/计费骨架  
> 目标：把 `HP_SAAS=true` 下的服务端骨架变成可真实收费、可企业登录、可运营的托管服务。

## 任务目标

- 真实 OIDC/SAML 身份提供商登录，支持域名校验与 JIT provisioning；
- 真实计费 provider 订阅、webhook、entitlements 与用量；
- 组织/workspace 权限隔离经过审计；
- 退款、降级、欠费、取消的语义明确；
- 合规、隐私、数据处理协议覆盖组织与账单数据；
- 自部署版本仍不依赖 SaaS 能力。

## 现状核对

- 组织、SSO、订阅、entitlements 表和 API 已在 `HP_SAAS` 后挂载；
- 但缺少真实 IdP、真实计费 provider、账单门户和运营流程；
- 计费状态变化主要依赖手工/测试 webhook，未验证真实签名与幂等；
- 没有税务、发票、退款、数据处理协议和滥用处理流程。

## 前置依赖

- 22 的多实例共享状态通过验收。
- 21 的沙箱与 30 的 S3 可承接公共租户。
- 隐私/条款/数据删除页面覆盖组织数据。
- 所有计费与 SSO secret 加密存储、脱敏。

## 参考实现（仅行为）

QuickWork 没有完整 SaaS 计费实现可参考；本方案只参考通用 SaaS 语义：

- QuickWork 的 workspace/member 权限文档，用于区分组织角色与内容角色。
- 不复制任何第三方或 QuickWork 的认证/计费代码。

## Hot Potato 设计

### 1. 真实 SSO

OIDC 首版：

- 支持至少两个 IdP 做验收（如 Entra ID、Okta 或 Auth0）；
- 域名验证（DNS TXT）后才能启用；
- JIT provisioning：首次登录加入组织；角色映射可配置；
- 强制 SSO 开关保留 break-glass owner；
- 登出、会话过期、IdP 不可用有明确错误；
- SAML 第二阶段，不阻塞 OIDC 上线。

安全：

- 校验 issuer、audience、nonce、签名；
- client_secret 加密；
- 不记录 id_token；
- 登录审计包含 IdP、subject、组织、request_id。

### 2. 真实计费

Provider：Stripe 或等价服务（首版只接一家）。

- 创建 customer、checkout session、billing portal；
- 订阅 webhook：`invoice.paid`、`invoice.payment_failed`、`customer.subscription.updated/deleted`；
- 校验签名、按 event id 幂等；
- 更新 `subscriptions` 与 `entitlements`；
- 欠费宽限 7 天，之后只读；不自动删除数据；
- 用量计量：run、chat、storage、member；每日聚合；
- 账单页面只链接 provider 门户，不存银行卡。

Entitlements 执行点：

- 创建 workspace、邀请成员、创建 run、上传对象、创建 chat；
- 超限返回 `entitlement_exceeded`，与普通配额区分；
- 降级/取消后限制写入，保留读取和导出。

### 3. 组织运营

- 组织创建、成员角色（owner/admin/billing/member）、workspace 归属；
- owner 可转移、可删除组织（先校验订阅与 workspace）；
- 审计导出：成员、角色、登录、计费事件；
- 支持邮箱域名自动加入（需验证域名 + 管理员开启）；
- 支持组织级管理员查看用量，但不能越权读 workspace 内容。

### 4. 合规与支持

- 数据处理协议（DPA）、子处理者清单；
- 数据保留与删除流程覆盖账单/审计；
- 滥用处理：配额、速率、内容举报入口；
- 状态页与支持邮箱；
- 隐私政策明确：账单由第三方处理、SSO 元数据、审计日志。

### 5. 测试与验收

- [ ] OIDC 两个 IdP 真实登录；域名未验证不能启用 SSO。
- [ ] JIT 加入角色正确；强制 SSO 后 break-glass owner 仍可登录。
- [ ] Stripe checkout → webhook → entitlements 生效。
- [ ] 欠费宽限 → 只读 → 恢复订阅；数据不删除。
- [ ] 超额创建 run/成员/对象返回 `entitlement_exceeded`。
- [ ] 组织 owner 不能读取未加入 workspace 的内容。
- [ ] 删除组织前校验订阅与 workspace，异步清理可验证。
- [ ] 自部署 `HP_SAAS=false` 零依赖、零行为变化。

## 明确不复用

- 不复制任何第三方 SSO/计费实现或 QuickWork 的认证代码。
- 不实现自建银行卡表单；支付数据永不进入 Hot Potato。
- 不复制 QuickWork 的组织/权限 UI 和文案。

## 完成定义（DoD）

- 真实 IdP 登录、真实订阅、entitlements 执行和账单门户可用。
- 欠费/降级/取消/退款语义有测试。
- 合规文档与支持入口齐备。
- 自部署版本完全不受影响。

## 风险与待定

- 公共托管涉及税务、退款、DPA 和地区合规，超出工程范围。
- 计费 provider 锁定需要抽象，但首版只接一家。
- SSO 锁定风险高，强制 SSO 必须有 break-glass 和关闭前校验。
- 组织与 workspace 权限容易混淆，产品文案必须明确区分。
