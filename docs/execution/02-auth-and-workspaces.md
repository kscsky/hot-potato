# 02 — 认证与工作区

> 状态：已实现并验收
> 依赖：[00](./00-clean-room-rules.md)、[01](./01-foundation.md)
> 用户可见结果：用户能登录、创建工作区，并且只能看到自己所属的 workspace 数据。

## 目标

建立身份与租户基础：

- 第一阶段使用邮箱 + 密码登录。
- 服务端 session，HTTP-only cookie。
- 创建工作区并自动成为 owner。
- 所有数据查询和写入都必须带 workspace 权限校验。
- 先实现 owner/member，admin 只保留字段预留。

## 参考行为

- `QW:server/internal/handler/auth.go`
  - 观察：登录、登出、当前用户接口；session 由服务端控制。
- `QW:server/internal/handler/workspace.go`
  - 观察：workspace 是一等容器，创建者自动成为成员。
- `QW:server/internal/middleware/workspace.go`
  - 观察：workspace 路由必须先验证成员关系，有 ID 不等于有权限。
- `QW:apps/web/app/(auth)/login/page.tsx`
  - 观察：登录页是独立、聚焦的流程。
- `QW:apps/web/app/(auth)/workspaces/new/page.tsx`
  - 观察：新用户创建第一个 workspace 的体验。
- `QW:apps/docs/content/docs/workspaces.mdx`
  - 观察：workspace 的隔离、命名与成员语义。
- `QW:apps/docs/content/docs/members-roles.mdx`
  - 观察：角色是按职责划分，不是 UI 装饰。
- `QW:apps/docs/content/docs/security-model.mdx`
  - 观察：默认拒绝，必须用成员关系证明访问。

## Hot Potato 实现

### 身份

- 邮箱统一 lowercase + trim。
- 使用 Argon2id 哈希密码；禁止记录明文或哈希。
- session 是 32 字节随机 token，数据库只保存 SHA-256 哈希。
- Cookie 名 `hp_session`；`HttpOnly`、`SameSite=Lax`、生产环境 `Secure`，空闲 30 天过期。
- 登录成功轮换 session；登出删除服务端行并清 cookie。
- 写操作需要 double-submit CSRF token。

### Workspace 权限

- 创建 workspace 和 owner membership 在一个事务内完成。
- 所有 workspace 路由统一经过一个成员关系 gate。
- 资源存在但不属于当前 workspace 时返回 `404`，不返回 `403`，避免泄漏存在性。
- 第一阶段角色：
  - `owner`：管理 workspace、成员、路线和所有 Issue。
  - `member`：创建和处理 Issue。
  - `admin`：字段预留，暂不提供 UI。

### 数据模型

- `users`：id、email、password_hash、display_name、created_at。
- `sessions`：id、user_id、token_hash、expires_at、created_at、last_seen_at。
- `workspaces`：id、name、slug、created_by、created_at。
- `memberships`：workspace_id、user_id、role、created_at；唯一约束 (workspace_id, user_id)。

字段命名全部使用 Hot Potato 自己的命名，不照搬旧项目 schema。

### API

```text
POST /api/auth/register        email, password, display_name
POST /api/auth/login           email, password
POST /api/auth/logout
GET  /api/me                   user + memberships

GET  /api/workspaces
POST /api/workspaces           name, slug
GET  /api/workspaces/{ws}
GET  /api/workspaces/{ws}/members
```

统一响应：

```json
{ "data": {}, "error": null }
```

错误：

```json
{
  "data": null,
  "error": {
    "code": "workspace_not_found",
    "message": "Workspace not found"
  }
}
```

### UI

- `/login`：邮箱/密码表单，字段级错误，提交中禁用。
- `/register`：第一阶段保留。
- `/w/new`：名称与 slug 预览，创建后跳 dashboard。
- 登出入口放在账号菜单，不占主导航。
- session 过期返回 `/login?next=...`，保留原目标路径。

## 明确不复用

- QuickWork 的认证页面、session 实现、cookie 名、接口名、错误文案、角色文案和布局。
- 它的迁移结构和表字段。

## 测试与验收

- 单元：密码 hash/verify、token 生成、session 过期、slug 规范化。
- 集成：注册 → 登录 → 创建 workspace → owner membership 存在。
- 越权：A workspace 成员不能读取 B workspace；返回 404。
- CSRF：有 session 但缺少 token 的写请求被拒绝。
- 手工：登录、创建工作区、刷新后仍停留在同一工作区。

## 完成定义

- [ ] session 存在服务端，cookie 为 HTTP-only。
- [ ] workspace 查询不能跨租户。
- [ ] owner membership 与 workspace 原子创建。
- [ ] 登录、登出、当前用户、workspace 列表/创建、成员列表均通过测试。
- [ ] 登录页和创建页使用 Hot Potato 自有视觉系统。
- [ ] 新 schema 不包含旧项目专有命名。

## 风险与待定

- 密码重置、邮箱验证暂缓；必须在文档中明确这是演示级认证。
- 邀请成员和 admin 能力等核心接力闭环跑通后再做。
