# 06 — Web 壳与落地页

> 状态：已实现并验收（界面文案已中文化）
> 依赖：[00](./00-clean-room-rules.md)、[01](./01-foundation.md)
> 用户可见结果：产品有一个让人记住的身份，并用一屏说清核心机制。

## 目标

建立 Hot Potato 自己的视觉语言和首个公开页面。页面必须让名字好记、承诺直白、产品像认真做过的，而不是模板生成。

## 参考行为

- `QW:apps/web/app/(landing)/page.tsx`
  - 观察：落地页必须先讲清产品是什么，再要求注册。
- `QW:apps/web/features/landing/components/landing-hero.tsx`
  - 观察：一个页面只允许一个主承诺和一个主动作。
- `QW:apps/web/features/landing/components/landing-demo.tsx`
  - 观察：真实产品动画/演示比功能列表更能解释流程。
- `QW:apps/web/app/(auth)/login/page.tsx`
  - 观察：登录页与营销页视觉分离，不争抢注意力。

只参考信息目标。不复制布局、文案、图片、动画、字体或组件。

## Hot Potato 实现

### 品牌

- 产品名：**Hot Potato**
- Slogan：**Pass it before it drops.**
- 副标题：**A relay workspace for people and agents.**
- 中文演示副标题：**烫手山芋，也得有人接得住。**
- 语气：职场黑色幽默 + 温暖纸面，不做企业图库感。
- 禁止：泛 AI 紫色渐变、发光球体、居中大卡片矩阵。

### 视觉 tokens

```text
paper          #F3E6CC
paper-raised   #FFF8EA
ink            #24170F
ink-muted      #6B5545
line           #D8C4A3
potato         #8A5A2B
ember          #D94B2B
butter         #F0B843
leaf           #4A6A45
danger         #A82828
```

- 标题：Fraunces；正文与控件：DM Sans；编号/状态：IBM Plex Mono。
- 质地：轻微纸纹或半调点，少量使用；不能照搬旧项目插画。
- 形状：品牌标用有机土豆形；工作区卡片保持清晰直角/小圆角，形成对比。
- SVG 源图：原创“带蒸汽的土豆 + 传棒箭头”，不得使用 QuickWork 猫标。

### 落地页

一屏，不做长营销站：

1. **Header**：wordmark、“How it works”、“Open demo”、“Sign in”。
2. **Hero**：
   - H1：“Pass the work. Keep the context.”
   - 副文案：解释人和 Agent 按路线接力，停住的棒会说原因。
   - 主 CTA：“Start a relay”；次 CTA：“See a live route”。
3. **Live route demo**：
   - 三张回合卡：Agent / Human / Agent。
   - 当前回合高亮，点击后原地推进。
   - 一个“没绑 Agent”的等待变体，明确显示原因。
   - 真实状态变化，不是循环视频。
4. **Proof strip**：One active turn / Handoff required / Stopped is visible。不放假客户 Logo。
5. **Footer**：docs、GitHub、“Built in public”。

### 登录页

- 聚焦式单列或左右分栏，不用图库背景。
- 标题：“Pick up the potato.”
- 邮箱/密码、一个主按钮；开发环境提供 demo 账号。
- 服务端错误在表单内展示，失败不清空输入。
- 可以返回落地页。

### 路由

```text
/                     landing
/login                sign in
/register             可选注册
/w/[workspace]        应用主壳
```

落地页不要求登录；已登录用户看到“Open workspace”。

## 明确不复用

- QuickWork 猫标、青绿配色、深色舞台、字体、截图、视频、营销文案。
- 它的落地页分区、feature card 结构和下载模块。

## 测试与验收

- 1440px 与 390px 下无横向滚动。
- 主 CTA 正确跳转 `/login` 或当前 workspace。
- Live demo 能推进回合并切到 waiting。
- 键盘焦点可见，skip link 可到主内容。
- 正文和控件对比度达到 WCAG AA。
- DOM 和网络请求中没有任何 QuickWork 资产或文案。

## 完成定义

- [ ] 原创 wordmark 和 SVG 标存在，有源文件。
- [ ] 设计 tokens 已提交，页面不写散落颜色。
- [ ] 落地页和登录页响应式且可键盘操作。
- [ ] Live demo 可交互，有真实状态。
- [ ] 截图看起来像 Hot Potato，不像 QuickWork 或模板。
- [ ] 不引用任何旧项目视觉资产。

## 风险与待定

- 土豆梗不能削弱专业感：笑点集中在名字和少量细节，工作界面保持精确。
- Live demo 需要 reduced-motion 版本，从设计开始考虑。
