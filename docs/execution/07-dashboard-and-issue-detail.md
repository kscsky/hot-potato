# 07 — Dashboard 与 Issue 详情

> 状态：已实现并验收
> 依赖：[04](./04-issues-and-relay.md)、[05](./05-http-api-and-realtime.md)、[06](./06-web-shell-and-landing.md)
> 用户可见结果：用户能看见轮到谁、读懂交接、交棒、审核 Agent、理解等待中的路线。

## 目标

在 API 之上完成核心闭环 UI：

- Dashboard 回答“现在什么需要我？”
- Issue 详情同时展示路线、当前回合、交接和决策历史。
- 交棒、审核、指派和跳过都无需离开当前页。
- Mock Runner 完成时页面实时变化。

## 参考行为

- `QW:packages/views/layout/dashboard-layout.tsx`
  - 观察：固定导航与内容区，不要让导航和工作面互相抢空间。
- `QW:packages/views/layout/app-sidebar.tsx`
  - 观察：主导航只暴露主要工作面，不变成设置堆栈。
- `QW:apps/web/app/[workspaceSlug]/(dashboard)/page.tsx`
  - 观察：工作区首页先回答眼前问题，不做第二个完整任务列表。
- `QW:apps/web/app/[workspaceSlug]/(dashboard)/issues/[id]/page.tsx`
  - 观察：Issue 详情承载一个事项的完整上下文。
- `QW:packages/views/issues/components/issue-detail.tsx`
  - 观察：路线、当前工作和历史需要明确的视觉分区。
- `QW:packages/views/issues/components/relay-leg-rail.tsx`
  - 观察：位置和持有者一眼可见。
- `QW:packages/views/issues/components/relay-chapters.tsx`
  - 观察：已完成的工作仍可阅读。
- `QW:packages/views/issues/components/squad-room.tsx`
  - 观察：等待和审核状态给出明确动作，而不是通用编辑表单。

只参考信息优先级；布局、组件、字体和交互全部新设计。

## Hot Potato 实现

### 路由

```text
/w/[workspace]                         dashboard
/w/[workspace]/issues                  全部 Issue
/w/[workspace]/issues/new              创建 Issue + 路线
/w/[workspace]/issues/[id]             Issue 详情
/w/[workspace]/agents                  Agent 名册
/w/[workspace]/members                 成员名册
/w/[workspace]/settings                workspace 设置
```

### Dashboard

三个先给答案的分区：

1. **Your turn**：当前用户是 holder 且状态为 `ready` 的人类回合。
2. **Moving**：状态为 `running` 或 `review` 的 Agent 回合，显示负责人和时间。
3. **Cooling**：状态为 `waiting` 的当前回合，显示准确原因和可执行动作。

Dashboard 不列所有 Issue，只列“现在需要决策”的内容，再加一条紧凑的“最近完成”。完整列表在 `/issues`。

卡片信息顺序固定：

- 这是什么工作？
- 轮到谁？
- 为什么停在这里？
- 下一步能做什么？

### Issue 详情

三栏结构：

#### 左：路线轨道

- 纵向有序回合。
- 每项显示序号、holder、状态、完成时间。
- 当前回合更大、更显眼。
- 已完成回合可展开阅读交接。
- waiting 回合显示原因标签，如 `No agent attached`。

#### 中：当前回合

- 标题、brief、holder、状态。
- 人类 `ready`：显示 “Your turn” 和交棒表单。
- Agent `running`：显示进度和“Mock Runner 正在执行”。
- Agent `review`：显示交接内容和 “Approve” / “Send back”。
- `waiting`：显示原因和动作：指派 holder 或跳过。
- 交棒表单：
  - Summary：必填，占主位置。
  - Next brief：除最后一棒外必填。
  - Open questions：可选列表。
  - 主按钮：“Pass the potato”。
- 第一阶段不提供独立 “Send back” 命令；把回合重新 assign 给 Agent 并写活动日志。后续再加专用 return 命令。

#### 右：上下文

Tabs：

- **Handoff**：最近已接受或待审核的交接，按小节展示。
- **Activity**：按时间排序的 actor / verb / time。
- **Details**：ID、创建时间、路线长度。

窄屏时右侧内容变成当前回合下方的 sheet/accordion。

### 交互规则

- 交棒 mutation 期间禁用表单并显示 pending；禁止乐观推进路线。
- 成功后用 API 返回的完整聚合替换缓存，再让 SSE 刷新。
- 冲突 `turn_state_changed`：重新拉取并提示“其他人先处理了这一棒”。
- Approve 会推进路线，必须二次确认。
- Skip 必须填写原因并确认；按钮为次级/危险操作。
- Assign 打开 holder picker，不展示 disabled Agent。
- 空状态用产品语言，例如 “Nothing is burning.”
- 键盘：`p` 聚焦交棒表单，`Escape` 关闭弹窗；不做单键破坏性快捷键。

### 数据与状态

- TanStack Query 管理 issue 聚合、列表、成员、Agent。
- 本地 React state 管理 tabs、弹窗和表单草稿。
- 没有明确的跨路由客户端状态前，不引入 Zustand。
- 客户端边界解析所有 API 响应，缺失可选字段必须有安全默认。

## 明确不复用

- QuickWork Issue 详情布局、路线轨道组件、room/chat 面、活动流、文案或 CSS。
- 它的组件名、测试 fixture 和示例工作项。

## 测试与验收

组件测试：

- Dashboard 按用户/动作/状态正确分区。
- 交棒表单在正确条件下要求 summary 和 next brief。
- waiting 回合显示原因和动作。
- Approve 确认可取消，取消后状态不变。
- 冲突响应保留表单并展示刷新路径。

手工 E2E：

1. 创建 `Agent → Human → Agent` 路线。
2. 不刷新页面，看第一棒从 `running` 变 `review`。
3. 人类 Approve。
4. 完成人类回合并交棒。
5. 最后一棒完成并 Approve。
6. 刷新后路线和交接仍一致。

无障碍：

- 路由切换时当前回合可被屏幕阅读器感知。
- 状态不只靠颜色。
- 表单错误与字段绑定并被公告。

## 完成定义

- [ ] Dashboard、Issue 列表、创建 Issue、详情、Agent、成员路由存在。
- [ ] pass/review/waiting 完整闭环可在浏览器操作。
- [ ] SSE 更新正确，离开页面会清理连接。
- [ ] loading、空、错误、冲突状态齐全。
- [ ] 手机与 1440px 均检查过。
- [ ] 没有 QuickWork 组件、布局或文案。

## 风险与待定

- Dashboard 容易变成第二个任务列表；必须坚持“现在需要我”。
- 独立“退回修改”命令暂缓，第一阶段用重新指派兜底。
