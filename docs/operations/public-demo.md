# 公开演示隔离

公开演示必须与生产数据物理分离，并使用独立的数据库、compose project 和域名。

## 配置

```bash
# .env.demo（不要使用生产 .env.prod）
HP_ENV=production
HP_DEMO_MODE=true
HP_DEMO_PASSWORD=<非默认、随机密码>
HP_ALLOW_DEMO_SEED=1
HP_SUPPORT_EMAIL=support@example.com
HP_WEB_ORIGIN=https://demo.example.com
HP_PUBLIC_URL=https://demo.example.com
# 其余配置与生产相同；demo 模式下邮件发送器为 no-op
```

`HP_DEMO_MODE=true` 时 API 会阻止：

- 注册新账号
- 创建工作区
- 邀请/撤销成员
- 删除账号
- 创建/轮换/撤销运行时

邮件不会真正发送；演示账号由种子命令生成。生产配置会拒绝默认的
`hot-potato-demo` 密码。

## 初始化演示数据

先在独立 compose 环境执行迁移，然后用生产镜像内的 seed：

```bash
docker compose -f compose.prod.yml --env-file .env.demo run --rm \
  --entrypoint /usr/local/bin/seed api
```

seed 会创建 `demo@hotpotato.local`、`spud-lab` 工作区和演示路线。演示数据只进入
独立数据库，不允许导入生产数据。

## 定期重置

```bash
docker compose -f compose.prod.yml --env-file .env.demo run --rm \
  --entrypoint /usr/local/bin/seed api --reset
docker compose -f compose.prod.yml --env-file .env.demo run --rm \
  --entrypoint /usr/local/bin/seed api
```

或直接从干净的备份/卷重建。重置后确认 `/statusz`、登录和演示路线。

## 检查清单

- [ ] 演示数据库与生产数据库不是同一个卷/实例。
- [ ] `HP_DEMO_MODE=true`，演示账号不是默认密码。
- [ ] `/api/public-config` 返回 `demo_mode: true`，注册页显示“不开放注册”。
- [ ] 邀请、删除账号、创建运行时的 API 返回 `demo_mode`。
- [ ] 演示 workspace 中没有真实用户内容；每次演示后按需重置。
- [ ] 若开放真实 Agent 执行，只使用受控 workspace，并保留取消、配额和日志限制。
