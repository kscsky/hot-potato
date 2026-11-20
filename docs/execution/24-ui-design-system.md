# 24 — UI 设计系统与成品 HTML 验收流程

> 状态：批次 A/B 已验收并实现（2026-11-05），后续页面继续按 HTML 验收流程推进  
> 前置：21/23 已完成；后端 API、OpenAPI、错误码稳定  
> 目标：先把 Hot Potato 从“功能页面集合”变成一套有信息层级的平台界面，并且**每个界面先出成品 HTML，确认后再写实现**。

## 当前进度

- 批次 A 成品 HTML 已验收，并已落到生产 UI：工作区壳、总览、Issue 详情。
- 批次 B 已落地：Inbox 四分区、Squad 列表与编辑、Playbook 列表/编辑/派发。
- 新设计方向为 Frost and slate：冷板岩 + 深青、Work Sans / Noto Sans SC；通过 `.product-theme` 限定在工作区内，营销页和登录页保留原暖色品牌。
- 生产实现保留真实数据流与全部操作：审批、退回、改派、跳过、交棒、评论、运行日志、Diff 产物、仓库绑定、团队记忆引用与沉淀、Squad 借出、Playbook 派发。
- 剩余页面（团队记忆、技能、自动派发、仓库、运行时、出站通知等能力页）继续按“先 HTML、后实现”的流程推进。

## 设计可直接依赖的契约（2026-11-05 已落地）

- 角色新增 `viewer`（观察者）：工作流只读；创建/交棒/审批/派发/配置等写入返回 `403 viewer_read_only`。观察者仍可评论，通知标记已读等个人操作也不受影响。
- `WaitingReason` 已包含 `repository_missing`、`repository_busy`、`repository_unsupported`，与 daemon 的仓库失败分类一致。
- `Agent.owner_user_id` 是真实归属；Squad 只能借出成员自己的 Agent，跨成员借出会被拒绝。
- `GET /api/workspaces/{ws}/artifacts/{id}/diff` 返回结构化 diff 行：`meta/hunk/context/add/del`，带新旧行号与 `truncated`，设计可直接画行级 Diff 查看器。
- 以上字段已写入 OpenAPI 并生成到 `apps/web/src/lib/api/schema.d.ts`；页面实现尚未接入，等设计确认。

## 第 0 条规则（硬性）

**没有经过确认的成品 HTML，不写任何生产 UI 代码。**

流程固定为：

```text
1. 写成品 HTML（高保真、真实中文文案、真实数据、所有状态）
2. 人在浏览器里看，提出修改
3. 修改只改 HTML，直到明确说“可以”
4. 才进入 Next.js + Tailwind 实现
5. 实现后用 1440 / 390 截图对比，视觉不一致就回到 HTML 修正
```

约束：

- 成品 HTML 不是线框图，不是设计稿截图，是可直接打开、可点击、可切换状态的单文件页面；
- 每个页面必须包含空态、加载态、错误态、移动端 390px；
- 不允许用 Lorem ipsum、占位色块或“待定”文案；
- 未经确认不得改 React 组件；实现阶段发现 HTML 有问题，先改 HTML 再改代码；
- 每批只做一组页面，验收通过再做下一批。

## 任务目标

- 建立统一的信息架构、导航分组和视觉 token；
- 用高保真 HTML 定义五个核心界面和关键状态；
- 确认后按批次实现，保证“设计稿 = 实现”；
- 让用户在任何页面都能回答三个问题：现在轮到谁、为什么停、交接包里有什么。

## 前置依赖

- 工作区品牌：Frost and slate（冷板岩 + 深青）、Work Sans；营销与登录页暂时保留暖色品牌；
- 现有导航有 14 个 workspace 条目，已按 4 组落地；
- 现有页面：总览、我的回合、任务、小队、路线模板、团队记忆、技能、自动派发、出站通知、智能体、仓库、运行时、成员、设置。

## 信息架构

### 导航分组

```text
工作台
  ├── 总览
  ├── 我的回合
  └── 任务

团队
  ├── 小队
  ├── 路线模板
  ├── 智能体
  └── 成员

能力
  ├── 团队记忆
  ├── 技能
  ├── 自动派发
  ├── 仓库
  ├── 运行时
  └── 出站通知

设置
  └── 工作区设置
```

规则：

- 侧边栏只显示分组标题 + 条目，不做二级折叠；
- “我的回合”带未读数；运行时离线/失败用状态点；
- 移动端用抽屉，不挤成图标条；
- 当前页高亮必须在 hover 时仍然可辨认（字重或颜色，不只靠背景）。

## 视觉 token

批次 A 已确认 Frost and slate。token 写在 `globals.css`，通过 `.product-theme` 作用域生效：

```css
--paper: #f7f9fa;
--paper-raised: #ffffff;
--paper-deep: #ecf0f2;
--ink: #1f3038;
--ink-muted: #5d6b72;
--line: #dfe6e8;
--potato: #0d7480;
--potato-light: #4f9aa2;
--ember: #0d7480;
--ember-strong: #075c66;
--butter: #e8aa45;
--leaf: #28765d;
--danger: #b64843;
--slate: #172b33;
--slate-raised: #223b44;
--slate-muted: #9fb1b7;
--teal-soft: #e2f0ef;
--success-soft: #e4f1eb;
--warning-soft: #fff1d8;
--danger-soft: #fbe9e7;
```

补充语义色：

| 状态 | 颜色 | 用途 |
|---|---|---|
| running | ember | Agent 正在执行 |
| waiting | butter | 停住、等待审核、等待绑定 |
| success | leaf | 完成、在线 |
| failed | danger | 失败、撤销 |
| offline | slate-muted / danger-soft | Runtime 离线、归档 |

字体：

- 标题/正文：Work Sans + Noto Sans SC；
- 代码/ID/日志：Work Sans，数字使用 tabular-nums；日志与 Diff 保持深色底；
- 中文正文最小 13px；辅助标签用 12–13px；
- **禁止 7.5–9.5px 等小数 px**，1x Windows 会发虚。

间距：4 / 8 / 12 / 16 / 24 / 32 / 48；圆角：6 / 10 / 16 / 20；边框优先于阴影。

## 页面批次

### 批次 A — 壳与 Issue 详情（先做）

页面：

1. `shell.html`：侧边栏分组、顶栏、通知铃铛、移动端抽屉。
2. `issue-detail.html`：核心页面，包含：
   - 左栏：路线 rail（每一棒、持有者、状态、等待原因）；
   - 中栏：当前回合卡（谁、brief、交接包、审核按钮）+ 讨论/评论；
   - 右栏：运行状态、sandbox、仓库/分支、产物、引用记忆；
   - 底部/页签：运行日志、diff、历史交接。
3. 状态变体：Agent 运行中、待审核、`no_agent`、`agent_failed`、`runtime_offline`、完成。

信息层级要求：

- 第一眼看到“现在轮到谁”和“为什么停”；
- 交接包是主要内容，不是折叠在日志里；
- 分支、diff、产物有清晰入口，不与日志混在一起；
- 审核动作（通过/退回/改派/跳过）固定在当前回合卡，不漂移。

### 批次 B — Inbox 与总览

1. `inbox.html`：
   - 分区：待我审核 / 轮到我 / 需要处理（失败、离线）；
   - 每行：Issue 编号、标题、为什么在这里、已等待时长、负责人、主操作；
   - 空态明确“现在没有轮到你的事情”。
2. `overview.html`：
   - 顶部四个数字：我的回合、待审核、失败、在线 Runtime；
   - 最近活动与快捷入口；
   - 没有数据时不能显示空白网格。

### 批次 C — Squad 与 Playbook

1. `squads.html`：小队列表 + 成员/借出 Agent 名册；
2. `squad-edit.html`：成员选择、Agent 绑定、无 Agent 状态提示；
3. `playbooks.html`：模板列表；
4. `playbook-edit.html`：步骤排序、每步负责人、仓库绑定、知识开关、派发按钮。

要求：编辑态与只读态分开画；拖拽排序要有静态示意，不只写“支持拖拽”。

### 批次 D — 仓库、运行时与能力页

1. `repositories.html`：仓库列表、分支策略、能力/路径映射状态；
2. `runtimes.html`：机器账本、在线/离线、sandbox 模式、token 前缀；
3. `knowledge.html`：搜索、条目、引用/沉淀入口；
4. `skills.html` / `autopilots.html` / `integrations.html`：列表与编辑弹窗。

## 成品 HTML 规范

目录：

```text
docs/ui/mockups/
  index.html          # 全部页面入口
  styles/tokens.css   # 设计 token
  styles/app.css      # 布局与组件样式
  screens/*.html      # 每个页面一个成品文件
  fixtures/data.js    # 真实中文样例数据
```

要求：

- 纯 HTML/CSS + 少量原生 JS；不引入 React、Tailwind CDN 或构建步骤；
- 打开 `index.html` 即可浏览全部页面；
- 页面之间可点击跳转，状态页签可切换；
- 使用真实样例：Issue ID、中文标题、Agent 名、等待原因、分支名、diff 片段；
- 1440×900 为主视图，390×844 单独截图检查；
- 所有交互态（hover/focus/selected/disabled）在 HTML 中可见；
- 对比度符合 WCAG AA；键盘 focus 可见。

## 状态矩阵

每个核心页面至少覆盖：

| 状态 | 表现 |
|---|---|
| 正常 | 有数据、可操作 |
| 空 | 无 Issue / 无小队 / 无产物，有明确下一步 |
| 加载 | 骨架或进度，不闪烁 |
| 错误 | 可重试，不泄露技术细节 |
| 权限不足 | 说明原因与可执行动作 |
| 移动端 | 390px 无横向滚动，主操作可见 |

Issue 详情额外覆盖：`no_agent`、`agent_failed`、`runtime_offline`、`repository_busy`、`repository_missing`、`repository_unsupported`。

## 失败分类与故障治理（v3 失败卡）

执行失败按「是谁的问题」分四类，决定平台行为与 UI 呈现：

| 分类 | 含义 | 平台行为 | 出路 |
|---|---|---|---|
| infra 基础设施故障 | 网关 5xx、网络断开、CLI 环境缺失 | daemon 自动指数退避重试（30s→120s，最多 2 次），运行日志出现 retry 事件与「自动重试中」横幅 | 从断点继续 / 改派智能体 |
| parse 结果解析失败 | 进程正常退出但输出缺交接契约 | 不自动重试，原始输出留档（failure artifact + 8KB 内联摘要） | 原样重跑 / 换智能体改提示词 |
| exit 进程退出码非零 | stderr 无网关特征的非零退出 | 不自动重试，stderr 尾部留档 | 基于现状重跑 / 全新重试 |
| timeout 超时 | 进程活着但没收敛 | 不自动重试，已产出文件保留 | 基于现状继续 / 拆小这一棒 |

实现要点：

- 分类在 daemon 侧完成（`adapter.ClassifyFailure`），随 fail 上报存入 `runs.failure_class/subtype/excerpt`；
- 澄清会话失败同样带分类（存在 session JSON），分轮存档、断点续答——只重跑失败的当前轮；
- 失败卡组件 `apps/web/src/components/issues/failure-card.tsx`，mock 见 `docs/ui/mockups/screens/issue-failure-v3.html`；
- daemon_shutdown / 用户取消不产生分类。

## 实现与验收

确认后的实现规则：

- token 写入 `apps/web/src/app/globals.css` 的 `@theme`；
- 组件放 `apps/web/src/components/`，页面放 `apps/web/src/app/`；
- 不引入新的 UI 框架；沿用现有 Tailwind；
- 每批实现后运行构建、lint、组件测试；
- Playwright 截图对比 1440 与 390；关键页面加视觉回归；
- 与 HTML 不一致时，先确认是 HTML 错了还是实现错了，再改。

验收：

- [ ] 每个批次先提交 HTML，未确认前没有生产 UI diff。
- [ ] 确认后的页面在 1440/390 下与 HTML 一致。
- [ ] 所有等待原因在 UI 上有清晰中文解释。
- [ ] 导航分组后不超过 4 组、14 条。
- [ ] 空态/加载/错误/权限态齐全。
- [ ] 中文在 1x Windows 清晰，无小数 px。
- [ ] 键盘可完成审核、评论、派发主流程。

## 明确不做

- 不在本阶段重做营销页品牌 logo；工作区已按验收稿切换 Work Sans；
- 不做整站暗色主题；当前仅工作区壳使用深板岩侧边栏；
- 不做桌面/移动客户端专用布局，只做 Web 响应式；
- 不用设计工具导出图片代替成品 HTML。

## 风险与待定

- 当前页面数量多，批次 A 必须先解决导航和信息层级，否则后续页面会继续膨胀。
- Issue 详情信息密度高，HTML 阶段需要至少两版布局对比（三栏 vs 两栏+抽屉），由人选择。
- 仓库/diff 的展示依赖真实 git 数据；HTML 用真实格式样例，避免实现时才发现放不下。
- 视觉确认以人为主，任何“看起来差不多”都不算通过。
