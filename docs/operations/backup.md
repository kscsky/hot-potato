# 备份与恢复

## 每日备份

默认使用生产 compose：

```bash
HP_COMPOSE_FILE=compose.prod.yml HP_BACKUP_DIR=/var/backups/hot-potato \
  bash scripts/backup-db.sh
```

开发库需要显式指向开发 compose：

```bash
HP_COMPOSE_FILE=docker-compose.yml HP_DB_NAME=hotpotato \
  HP_BACKUP_DIR=./backups bash scripts/backup-db.sh
```

脚本行为：

- `pg_dump -Fc` 到 `hotpotato-<UTC 时间戳>.dump`
- 保留 7 份日备；周日额外复制到 `weekly/`，保留 4 周
- 空文件或命令失败立即非零退出
- 可选加密：
  ```bash
  HP_BACKUP_AGE_RECIPIENT=age1... bash scripts/backup-db.sh
  # 或
  HP_BACKUP_GPG_RECIPIENT=ops@example.com bash scripts/backup-db.sh
  ```

cron 示例：

```cron
17 3 * * * cd /srv/hot-potato && HP_COMPOSE_FILE=compose.prod.yml HP_BACKUP_DIR=/var/backups/hot-potato bash scripts/backup-db.sh >> /var/log/hot-potato-backup.log 2>&1
```

systemd timer 示例：

```ini
# /etc/systemd/system/hot-potato-backup.service
[Service]
Type=oneshot
WorkingDirectory=/srv/hot-potato
Environment=HP_COMPOSE_FILE=compose.prod.yml
Environment=HP_BACKUP_DIR=/var/backups/hot-potato
ExecStart=/bin/bash scripts/backup-db.sh

# /etc/systemd/system/hot-potato-backup.timer
[Timer]
OnCalendar=*-*-* 03:17:00
Persistent=true

[Install]
WantedBy=timers.target
```

## 恢复

恢复是破坏性操作，必须显式给出备份文件和目标库：

```bash
HP_COMPOSE_FILE=compose.prod.yml \
  bash scripts/restore-db.sh --yes /var/backups/hot-potato/hotpotato-20261104T031700Z.dump hotpotato
```

不加 `--yes` 时需要手动输入 `RESTORE`。脚本会：

1. 终止目标库现有连接；
2. 删除并重建目标库；
3. `pg_restore --no-owner --no-privileges`；
4. 执行 `ANALYZE`；
5. 输出 `users/workspaces/issues` 行数。

加密备份需要先提供私钥：

```bash
HP_BACKUP_AGE_IDENTITY=/etc/hot-potato/backup.agekey \
  bash scripts/restore-db.sh --yes backup.dump.age hotpotato
```

## 恢复后需要确认

数据库内保存了用户、session hash、Runtime token hash、Issue 和 handoff，恢复后会回到备份时刻。
以下是环境变量而不是数据库内容，恢复后必须保持或重新配置：

- `HP_SESSION_SECRET`（改变会让所有 session 失效）
- `HP_DATABASE_URL` / `HP_DB_PASSWORD`
- SMTP：`HP_SMTP_*`、`HP_SMTP_FROM`
- 可选错误追踪：`HP_SENTRY_DSN`
- 反向代理证书和域名

本项目当前没有对象存储；若后续加入附件或导出文件，需要一并恢复对应存储桶。

## 演练记录

- 2026-11-04，Windows + Docker Desktop，生产 compose（db/api/web/nginx，自签名证书，
  宿主机端口 18081/18443）：
  - 创建用户、工作区、Issue 后执行 `backup-db.sh`，生成 53 KB `pg_dump -Fc` 备份。
  - 删除工作区后 API 返回 404。
  - `restore-db.sh --yes <backup> hotpotato` 完成；恢复输出 `users=1 workspaces=1 issues=1`。
  - 恢复后 `/statusz` 为 `ok`，原 session 读取工作区 200，重新登录 200。
  - 注意：API 连接池会快速重连，`dropdb` 必须使用 `--force` 终止残留连接；脚本已使用。
