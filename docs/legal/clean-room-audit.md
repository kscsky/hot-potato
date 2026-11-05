# Clean-room 审计记录

- 日期：2026-11-04
- 执行：Claude Code（自动化检查），待仓库所有者复核
- 范围：当前工作树与 `git log --all`

## 文本审计

```bash
git grep -in "quickwork\|multica" -- . ':!docs/execution'
```

结果：0 处。旧项目名称只出现在 `docs/execution/*` 的行为参考说明中（93 行），
没有出现在源码、样式、文案、测试、迁移或部署文件中。

README 的 clean-room 声明不包含旧项目名称。

## 资产审计

`git ls-files` 中的图片/字体文件只有：

- `apps/web/public/brand/hot-potato.svg`（本项目自有土豆标记）
- `docs/screenshots/{landing,issue-done,mobile-issues}.png`（本项目 E2E 截图）

字体通过 `@fontsource-variable/*` 包引入（Fraunces、DM Sans、IBM Plex Mono，
SIL OFL 1.1），仓库不包含旧项目资产。

## 迁移审计

逐份检查 `services/api/migrations/0001`–`0006`：

- 表、列、索引、约束和注释均按 Hot Potato 的领域模型重新设计；
- 没有沿用旧项目的表名、字段名、错误码或迁移顺序；
- 0005/0006 的 token 前缀、日志上限和 workspace_quotas 为本项目新增。

## Git 历史审计

```bash
git log --all --oneline
```

当前历史只包含本仓库基线、M4、Gate 1 和文档拆分提交，没有从外部仓库
cherry-pick 的提交、二进制或合并历史。

## 依赖许可证

- JavaScript 生产依赖：MIT 50、Apache-2.0 7、ISC 5、OFL-1.1 3、BSD-3-Clause 1、
  CC-BY-4.0 1、0BSD 1；`@img/sharp-win32-x64` 为 Apache-2.0 AND LGPL-3.0-or-later
  （Next.js 的可选图像二进制，不修改不内联）。
- Go：pgx（MIT）、kin-openapi（MIT）、go-openapi（Apache-2.0/MIT）、
  x/crypto（BSD-3-Clause）、prometheus/client_golang 及其依赖（Apache-2.0/MIT/BSD）。
- 未发现 GPL/AGPL 代码被复制进源码；最终许可证兼容性需结合所有者选择复核。

## 品牌审计

- 名称：Hot Potato；中文界面保留品牌名。
- 视觉：暖纸、烤土豆棕、焦橙、炭黑；土豆标记为项目自有 SVG。
- 文案：中文产品文案为独立撰写，未从参考项目复制。

## 结论与待办

- 无源码/样式/文案/迁移/资产残留。
- 许可证已确定为 Apache-2.0，根目录已加入 `LICENSE` 和 `NOTICE`；决策记录见
  [licensing.md](./licensing.md)。
- 发布范围确定为仅自部署；法律页面已加入“部署者是数据控制者”的说明。
- 法律文本仍建议部署者在对外提供服务前按当地要求复核。
- 公开演示（可选）按 [public-demo.md](../operations/public-demo.md) 使用独立数据库、
  非默认演示密码和 `HP_DEMO_MODE`。
