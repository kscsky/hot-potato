# 32 — SaaS 层：组织、SSO 与计费

> 状态：待实施（2026-11-06）；仅在决定公共托管时启动  
> 前置：22 多实例、21 沙箱、30 S3、完整配额与审计  
> 目标：在现有 workspace 之上补组织、企业登录和计费，不破坏自部署版本。

## 任务目标

- Organization 聚合多个 workspace，统一成员、账单和 SSO；
- 企业可通过 OIDC/SAML 登录，支持 JIT provisioning 和域名校验；
- 订阅计划控制功能与配额（运行数、并发、存储、成员数）；
- 用量可计量、可查看、可导出；
- 自部署版本不依赖 Organization/SSO/计费仍可运行。

## 前置依赖

- 多实例与共享存储可用（22、30）。
- 沙箱、配额、脱敏、审计已稳定。
- 法务与隐私页面覆盖组织数据、计费数据。

## 参考实现（仅行为）

QuickWork 没有完整的 SaaS 组织/计费可参考；本方案只参考通用 SaaS 语义，不复制任何第三方代码。可观察：

- QuickWork 的 workspace/member 语义，作为 Organization 下的复用单位；
- 其 `auth` 与 `security-model` 文档，只用于理解权限边界。

## Hot Potato 设计

### 1. 层级

```text
Organization
  ├── members (owner/admin/billing/member)
  ├── workspaces (existing)
  ├── SSO connection
  └── subscription / entitlements
```

规则：

- 一个 workspace 只能属于一个 Organization，或保持独立（个人 workspace）；
- Organization owner 可以创建/归档 workspace；
- workspace 角色与 Organization 角色分开：组织 owner 不自动拥有每个 workspace 的内容权限，除非显式提升；
- 退出组织时 workspace 归属需先转移，不允许悬空。

### 2. 数据模型

迁移 `0024_organizations.sql`：

```sql
CREATE TABLE organizations (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    slug       text NOT NULL UNIQUE,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);

CREATE TABLE organization_members (
    organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id         uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role            text NOT NULL CHECK (role IN ('owner','admin','billing','member')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, user_id)
);

ALTER TABLE workspaces ADD COLUMN organization_id uuid REFERENCES organizations(id) ON DELETE SET NULL;

CREATE TABLE organization_domains (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    domain          text NOT NULL,
    verified_at     timestamptz,
    UNIQUE (domain)
);
```

### 3. SSO

首版 OIDC，SAML 作为后续：

- `POST /api/orgs/{org}/sso/oidc` 保存 issuer、client_id、加密 client_secret；
- 登录页按邮箱域名路由到组织 SSO；
- 回调校验 state/nonce，创建或关联用户；
- JIT provisioning：首次登录自动加入组织，默认 role=member；
- 域名必须验证（DNS TXT 或 meta tag）后才能启用 SSO；
- 关闭 SSO 前必须保证至少一个 owner 可用密码登录，避免锁死。

安全：

- client_secret 加密存储；
- 不在日志中输出 id_token；
- 支持强制 SSO 开关，但保留 break-glass owner；
- 审计登录、加入、角色变更。

### 4. 计费与 entitlements

不存储银行卡；使用外部计费 provider（如 Stripe）：

```sql
CREATE TABLE billing_customers (
    organization_id uuid PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    provider        text NOT NULL,
    external_id     text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE subscriptions (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    provider        text NOT NULL,
    external_id     text NOT NULL UNIQUE,
    plan            text NOT NULL,
    status          text NOT NULL CHECK (status IN
                    ('trialing','active','past_due','canceled','incomplete')),
    current_period_end timestamptz,
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE entitlements (
    organization_id uuid PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    max_workspaces  integer NOT NULL DEFAULT 1,
    max_members     integer NOT NULL DEFAULT 5,
    max_active_runs integer NOT NULL DEFAULT 3,
    max_storage_bytes bigint NOT NULL DEFAULT 1073741824,
    sso_enabled     boolean NOT NULL DEFAULT false,
    audit_export    boolean NOT NULL DEFAULT false,
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE usage_events (
    id              bigserial PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    workspace_id    uuid REFERENCES workspaces(id) ON DELETE SET NULL,
    kind            text NOT NULL CHECK (kind IN
                    ('run','chat_message','storage_bytes','member')),
    quantity        bigint NOT NULL,
    occurred_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX usage_events_org_time_idx ON usage_events (organization_id, occurred_at);
```

执行点：

- 创建 workspace、邀请成员、创建 run、上传对象、创建 Chat 时检查 entitlements；
- 超限返回稳定 `entitlement_exceeded`（与 `quota_exceeded` 区分）；
- 订阅状态 `past_due` 宽限 7 天，之后只读；
- Webhook（provider → `/api/billing/webhook`）校验签名后更新订阅与 entitlements；
- 不自动删除数据；降级只限制写入。

### 5. 用量与账单

- 每日聚合 `usage_events` 到组织用量报表；
- 页面/API：当前周期用量、限额、发票链接（provider 托管）；
- 支持导出 CSV；
- 计费失败通知组织 owner 与 billing 角色；
- 不实现优惠券、税费自定义；交给 provider。

### 6. 多实例与权限

- 计费/SSO 配置读取必须跨实例一致（数据库为源）；
- Webhook 处理使用 `SKIP LOCKED` 或幂等表去重；
- 组织删除采用软删除 + 异步清理，先校验无活跃订阅与 workspace；
- 所有组织级操作写审计日志（actor、action、target、IP、request_id）。

### 7. 测试与验收

- [ ] 创建组织、绑定 workspace、邀请组织成员。
- [ ] OIDC 登录 JIT 加入；未验证域名不能启用 SSO。
- [ ] 订阅 webhook 更新 entitlements；超额返回 `entitlement_exceeded`。
- [ ] 降级后写入被限制，数据不删除；恢复订阅后恢复。
- [ ] 组织 owner 不能越权读取未加入的 workspace 内容。
- [ ] 删除组织前校验订阅与 workspace，异步清理可验证。
- [ ] 自部署模式不配置组织/计费仍完整可用。

## 明确不复用

- 不复制任何第三方计费/SSO 实现或 QuickWork 的认证代码。
- 不复制其 workspace 权限模型到组织层；本文显式区分组织角色与 workspace 角色。
- 不实现自建支付表单；银行卡数据永不进入 Hot Potato。

## 完成定义（DoD）

- Organization、OIDC SSO、订阅 entitlements、用量报表可用。
- 计费失败与降级语义明确，且有测试。
- 自部署版本零依赖。
- 隐私/条款覆盖组织与计费数据。

## 风险与待定

- 公共托管需要合规、税务、退款与数据处理协议，超出工程范围。
- SSO 锁定风险高，必须保留 break-glass owner 和关闭前校验。
- 计费 provider 锁定需要抽象，但首版只接一家。
- 组织与 workspace 权限容易混淆，产品上必须用两套清晰的措辞。
