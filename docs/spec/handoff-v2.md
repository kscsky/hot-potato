# Hot Potato Handoff 协议 v2

`hotpotato.handoff/2` 是一份**带机器证据的责任交接契约**：当一棒（agent 或人）完成工作时，
它不只留下一段自然语言总结，而是交出一份可校验、可验收、可追溯的交接单。

## 定位

| 协议 | 管什么 |
| --- | --- |
| MCP | agent 与工具的连接 |
| A2A | agent 与 agent 的通信 |
| **hotpotato.handoff** | **带责任的交付：谁承诺了什么、机器验证了什么、谁签收的** |

三者不在同一层，互不替代。Handoff 协议假设任务以「接力」方式推进：一条路线（route）
由若干棒（turn）组成，每棒结束产生一张交接单（handoff），下一张交接单通过 `parents`
指向上一张已验收的交接单，形成血缘链。

## 设计原则

1. **提交 ≠ 验收**。模型提交交接单，人（或下游系统）验收，两者分别记录。
2. **自报 ≠ 事实**。模型声明的交付物由执行环境（daemon）实测存在性、大小与哈希；
   检查项区分「模型自检」与「平台机检」，平台不为自报内容背书。
3. **信封与正文分离**。身份、血缘、时间戳是平台元数据（envelope），由平台写入；
   模型只创作正文（body）。模型伪造的信封字段会在归一化时被剥掉。
4. **宽容解析**。字段写错不拒收整棒：坏条目丢弃、枚举收敛、缺省推导（lenient），
   严格校验（strict）留给规范工具与审计场景。

## 文档结构

```json
{
  "schema": "hotpotato.handoff/2",

  "handoff_id": "9c2f...",
  "issue_id": "506e...",
  "turn_id": "77ab...",
  "parents": ["51cd..."],
  "from": { "kind": "agent", "id": "b47e...", "name": "小序" },
  "created_at": "2026-11-20T10:12:14Z",

  "status": "done",
  "effective_status": "partial",
  "confidence": "medium",
  "delivered": "简历 PDF 已基于真实源简历生成……",
  "artifacts": [
    {
      "path": "resume/刘冠甫_Agent工程师_简历.pdf",
      "kind": "document",
      "description": "三页成品简历",
      "sha256": "9f2c…",
      "size": 48211,
      "verified": true,
      "hash_status": "hashed"
    }
  ],
  "checks": [
    {
      "name": "_qa_pdf.py 坐标级版式校验",
      "status": "pass",
      "evidence": "17 项关键数字齐全，无越界",
      "authority": "self",
      "rerunnable": false
    }
  ],
  "review": {
    "decision": "approved",
    "reviewer": "kscsky",
    "decided_at": "2026-11-20T10:40:02Z",
    "note": ""
  }
}
```

## Envelope（平台注入）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `schema` | string | 固定 `hotpotato.handoff/2`，规范标识与版本 |
| `handoff_id` | string | 交接单 id，全局唯一 |
| `issue_id` | string | 所属任务 id |
| `turn_id` | string | 所属棒 id |
| `parents` | string[] | 上一张**已验收**交接单的 `handoff_id`；首棒为空数组。多父（fan-in）预留 |
| `from` | object | 发出方：`kind`（agent / member / system）、`id`、`name` |
| `created_at` | date-time | 交接单创建时间 |

信封只由平台在读取/导出时注入，存储层不保存；模型提交时携带的信封字段必须被剥掉。
`to`（下一棒承接方）由路由决定，不进契约。

## Body（模型创作 + 机器核验）

| 字段 | 作者 | 说明 |
| --- | --- | --- |
| `status` | 模型自报 | `done` / `partial` / `blocked`；`blocked` 必须带 `blocked_by`，否则降级 `partial` |
| `effective_status` | 平台推导 | 机器结论：自报 `done` 但存在未通过校验的交付物或失败检查时降级 `partial`。路由与下游只认它 |
| `blocked_by` | 模型自报 | 阻塞原因（≤500 字符） |
| `confidence` | 模型自报 | `high` / `medium` / `low` |
| `delivered` | 模型自报 | 一句话交付结论，给审核人看 |
| `artifacts` | 模型声明，**daemon 实测** | 交付物清单，见下 |
| `process_files` | 模型声明，**daemon 实测** | 过程文件清单，见下 |
| `checks` | 模型声明 | 检查记录，`authority` 区分自检/机检/人检，见下 |
| `review` | 平台写入 | 人工验收记录，见下 |

### artifacts[]

交付物是**面向人的最终结果**：结论、报告、文档、最终数据、构建产物。脚本、中间 JSON、
日志、缓存不是交付物——它们是得出结论的过程，必须放进 `process_files`；误报进
`artifacts` 的过程文件会被 daemon 按规则自动归入 `process_files` 并打
`reclassified=true`，UI 必须把自动归类明示出来，不静默。

归类规则（kind 命中过程类词表、扩展名是脚本/日志、路径在过程目录下，满足其一即归入）：

- 过程类 kind：`script` / `log` / `intermediate` / `temp` / `cache` / `tool` / `asset` / `raw`
  （`code` 不在其中：编码任务的交付物常以 `kind=code` 声明源码文件）
- 过程扩展名：`.py` `.sh` `.ps1` `.bat` `.cmd` `.mjs` `.log` `.tmp` `.lock`
- 过程路径前缀：`logs/` `tmp/` `.cache/` `node_modules/`

| 字段 | 说明 |
| --- | --- |
| `path` | 运行目录内的相对路径（≤300 字符），越界与绝对路径拒绝 |
| `kind` | 自由短标签，如 `document` / `code` / `data`（≤30 字符） |
| `description` | 给人看的一句话（≤220 字符） |
| `sha256` | **daemon 实测**，模型自报值一律忽略 |
| `size` | **daemon 实测**（字节） |
| `verified` | **daemon 实测**：文件在运行目录真实存在才为 `true`；`false` 即「说了但没产出」 |
| `hash_status` | `hashed`=已算哈希；`skipped`=>256MB 跳过哈希（≠完整性已验证） |

数量上限 50；路径去重，空路径丢弃。

### process_files[]

结构与 `artifacts[]` 相同，多一个字段：

| 字段 | 说明 |
| --- | --- |
| `reclassified` | `true` = 模型把它申报成交付物，daemon 按规则自动归入过程文件 |

过程文件同样由 daemon 实测存在性与哈希（供预览溯源），但**不参与验收**：不计入机器
核验统计，不影响 `effective_status`，不阻断批准。归类有误时由审核人通过
`POST …/turns/{turn}/promote-artifact` 人工提为交付物（仅限待审核状态，提升后沿用
机器校验结果并重新推导 `effective_status`）。数量上限 100。

### checks[]

| 字段 | 说明 |
| --- | --- |
| `name` | 检查名（≤100 字符），空名丢弃 |
| `status` | `pass` / `fail` / `skip`；非法值归一为 `skip` |
| `evidence` | 证据摘要（≤500 字符） |
| `authority` | `self`=模型自报（平台不背书，默认）；`daemon`=平台实测；`reviewer`=人工复核 |
| `rerunnable` | 仅 `authority=daemon` 时可重跑；其余强制 `false` |

数量上限 20。

### review

| 字段 | 说明 |
| --- | --- |
| `decision` | `approved` / `returned` |
| `reviewer` | 验收人 |
| `decided_at` | 验收时间 |
| `note` | 退回原因等备注 |

`review` 由验收动作写入，从权威存储列推导；模型提交时携带的 `review` 必须被剥掉。

## 归一化规则（lenient）

接收方（服务端）必须按以下规则收敛提交内容，不得因单个字段非法拒收整棒：

1. 剥掉全部信封字段与 `review`；
2. `status` 非法 → 置空，由完成语义推导为 `done`；`blocked` 缺 `blocked_by` → 降级 `partial`；
3. `confidence` 非法 → 置空；
4. artifacts：空路径/重复路径丢弃，超长字段截断（尾部加 `…`）；
5. checks：空名丢弃，非法状态归一 `skip`，非法 authority 归一 `self`，非 daemon 的 `rerunnable` 置 `false`；
6. 之后由平台推导 `effective_status`。

## 兼容性

- v1 交接（只有 `summary` / `next_brief` / `open_questions`）没有 contract 字段，视为合法；
  读取时不补充信封。
- v2 读取方必须容忍未知字段（扩展命名空间建议 `x-*`）。
- 规范版本通过 `schema` 字段演进；不兼容变更递增主版本号（如 `hotpotato.handoff/3`）。

## 机器可读 Schema

JSON Schema（draft 2020-12）：[`packages/contracts/handoff-v2.schema.json`](../../packages/contracts/handoff-v2.schema.json)。

## 参考实现

- 归一化与推导：`services/api/internal/service/handoff_contract.go`
- 信封注入：`services/api/internal/httpapi/issue_handlers.go`（`toIssueDetailDTO`）
- 机器校验（artifacts 实测）：`services/daemon`（执行环境侧）
