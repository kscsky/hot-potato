# 生产部署

本文只描述生产路径。开发使用 `pnpm dev`，它不会启动下列镜像或反向代理。

## 前置条件

- Docker Engine 与 Docker Compose v2
- 一个 HTTPS 域名
- 可用的 SMTP 账号
- `deploy/certs/fullchain.pem` 与 `deploy/certs/privkey.pem`（或先按 `deploy/certs/README.md` 生成自签名证书做演练）

## 最短路径

```bash
cp .env.prod.example .env.prod
# 填写 .env.prod：数据库密码、session secret、HTTPS 域名、SMTP
bash scripts/gen-self-signed-cert.sh hotpotato.example.com deploy/certs  # 仅演练

docker compose -f compose.prod.yml --env-file .env.prod build
docker compose -f compose.prod.yml --env-file .env.prod run --rm migrate
docker compose -f compose.prod.yml --env-file .env.prod up -d
```

启动顺序由 compose 保证：数据库健康 → 迁移一次成功 → API → Web → nginx。
迁移失败时 API 不会启动；上一版镜像和 `HP_IMAGE_TAG` 保留即可回滚。

## 暴露面

- 只有 `nginx` 映射宿主机 80/443。
- `db`、`api`、`web` 没有宿主机端口。
- Prometheus 指标只在 compose 内网的 `api:9090`，nginx 不代理 `/metrics`。
- `/statusz` 经 nginx 公开，只返回版本、数据库状态、队列和运行时数量。

## 生产配置校验

`HP_ENV=production` 时，API 启动会拒绝：

- `HP_AUTO_MIGRATE=true`
- `HP_MOCK_RUNNER=true`
- 非 `https://` 的 `HP_WEB_ORIGIN` 或 `HP_PUBLIC_URL`
- 示例/占位 `HP_SESSION_SECRET`
- 空密码或默认密码的 `HP_DATABASE_URL`
- `HP_EMAIL_SENDER` 不是 `smtp`，或缺少 SMTP 地址/发件人

`HP_TRUST_PROXY=true` 时，API 只信任来自反代的 `X-Forwarded-For` 和
`X-Request-ID`；不要在 API 直接暴露公网时打开。

## 迁移与回滚

- 迁移是独立命令：`/usr/local/bin/migrate`，只读取 `HP_DATABASE_URL`。
- 部署前先运行迁移；失败则保留当前版本，不启动新 API。
- 回滚：把 `HP_IMAGE_TAG` 改回上一版并重新 `up -d`。若迁移不可逆，按备份恢复流程回滚数据库。

## 观测

```bash
curl -fsS https://your-domain/statusz
docker compose -f compose.prod.yml --env-file .env.prod exec api \
  wget -qO- http://127.0.0.1:9090/metrics | head
```

指标包含 HTTP 请求/延迟/5xx、SSE 连接数、队列、成功/失败 run、在线运行时段和
`hotpotato_build_info{release=...}`。5xx 会以 request_id、路由模板和状态码上报到
`HP_SENTRY_DSN`（若配置），不上传请求体、header 或 token。

结构化日志包含 `release`、`env`、`request_id` 和归一化 `route`；请求日志不打印 query 和正文。

## 备份

见 [backup.md](./backup.md)。生产数据库没有宿主机端口，备份/恢复脚本默认通过
compose 的 `db` 服务执行。

## 生产演练记录

2026-11-04，Windows + Docker Desktop，自签名证书，宿主机端口 18081/18443：

- `hot-potato-api:ci` 与 `hot-potato-web:ci` 构建成功；迁移 job 依次应用 0001–0004。
- compose 启动后只有 nginx 映射宿主机端口；`/statusz`、`/healthz`、`/login` 经 HTTPS 正常。
- API 容器内 `:9090/metrics` 可见；公网 `/metrics` 返回 404。
- 用生产镜像和 fake daemon 创建一次成功 run（`succeeded_total=1`），再用缺失 CLI
  创建一次失败 run（`failed_total=1`，turn=`waiting/agent_failed`）。
- 备份/恢复演练见 [backup.md](./backup.md)。

## 已知限制

- 单 API 实例：SSE、限流、租约和 worker 都假设一个进程。
- 容器沙箱尚未实现；真实 Agent 执行仍在 daemon 所在机器的工作目录中进行。
- 反代默认 nginx；更换 Caddy/Traefik 只需替换 `deploy/` 下的配置。
