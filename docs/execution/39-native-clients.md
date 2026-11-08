# 39 — 原生客户端：桌面端与移动端

> 状态：待实施（2026-11-08）  
> 前置：29 的 PAT/设备会话、17 的通知、21 的 daemon  
> 目标：把当前 `/desktop`、`/mobile` 的 Web 伴生页面升级为真正可安装、可更新、可推送的客户端。

## 任务目标

- 桌面端可安装、登录、管理本地 daemon、接收系统通知；
- 移动端可安装、登录、查看 Inbox、审核、接收推送；
- 两端使用设备会话与撤销机制；
- 发布物有签名、自动更新和崩溃上报；
- 不在首版做离线写操作或本地数据库同步。

## 现状核对

- `/desktop`、`/mobile` 是 Web 伴生路由，不是原生应用；
- 已有设备会话表与推送 token（服务端）；
- 没有 Electron/Expo 工程、签名、更新通道；
- 桌面端没有 daemon 进程管理；
- 因此当前只能算“移动/桌面形态预览”，不能交付安装包。

## 前置依赖

- 设备会话与推送 token 服务端已实现。
- 桌面端依赖 daemon CLI 与本地 token 存储。
- 移动端依赖 Expo 或原生工程与推送凭证。
- 发布签名证书由所有者提供。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\apps\desktop\`
  - 观察点：主进程/渲染进程边界、窗口与深链、更新流程。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\desktop-app.mdx`
  - 观察点：桌面端与 Web 的分工和安装理由。
- QuickWork 若无移动端，则只参考其推送/通知语义。

不复制 Electron 配置、窗口实现、签名配置、更新脚本和 UI。

## Hot Potato 设计

### 1. 桌面端（Electron）

结构：

```text
apps/desktop/
  src/main/       # 窗口、通知、深链、daemon 管理
  src/preload/    # 最小 IPC
  src/renderer/   # 复用 Web 页面或独立壳
```

功能：

- 登录/登出，session 存在系统安全存储；
- 工作区切换、Inbox、Issue 详情、评论、审核；
- 本地 daemon：
  - 显示安装路径、版本、运行状态、最后心跳；
  - 启动/停止/重启；
  - 配置 Runtime token（系统凭据管理器）；
  - 日志查看与导出（脱敏）；
- 系统通知：待审核、失败、runtime 离线；
- 深链：`hotpotato://w/<slug>/issues/<id>`；
- 更新提示与重启。

安全：

- renderer 不直接访问 Node API；
- `contextIsolation`、`sandbox`、严格 CSP；
- 外部链接走系统浏览器；
- daemon token 不进入 renderer；
- 自动更新源 HTTPS + 签名校验。

### 2. 移动端（Expo / React Native）

功能：

- 登录、设备注册、推送权限；
- Inbox：待审核、轮到我、失败、离线；
- Issue 详情：当前回合、交接包、评论；
- 审核：批准、退回、评论；
- 推送：审核到达、运行失败、runtime 离线；
- 设置：设备、通知、退出登录。

明确不做：

- 本地 Agent 执行；
- 完整路线编辑/派发；
- 离线写与冲突合并；
- 桌面端专属能力。

### 3. 设备会话与推送

- 登录后创建 device session（设备名、平台、最后活跃、可撤销）；
- 推送 token 与 device session 绑定；
- 退出登录/撤销设备时注销推送 token；
- 推送 payload 只含 Issue 标题、状态、深链，不含交接正文；
- 失败推送不影响站内通知。

### 4. 更新与发布

桌面：

- Windows NSIS、macOS dmg/zip、Linux AppImage；
- 签名/公证按平台要求；自动更新灰度发布；
- 崩溃上报只含堆栈、版本、平台。

移动：

- iOS TestFlight / Android internal track 先行；
- 商店元数据、隐私说明、推送权限说明；
- 版本兼容策略：旧客户端至少可读，写操作失败要可解释。

### 5. 测试与验收

桌面：

- [ ] Windows/macOS 真机安装、登录、打开 Issue、审核。
- [ ] daemon 启动/停止/重启，token 不进入 renderer。
- [ ] 系统通知在最小化时到达。
- [ ] 深链打开正确 Issue。
- [ ] 自动更新从上一版成功。
- [ ] 卸载不删除用户数据（明确提示）。

移动：

- [ ] iOS/Android 真机登录、Inbox、详情、评论、审核。
- [ ] 推送到达并跳转正确 Issue。
- [ ] 撤销设备后推送与 API 都失效。
- [ ] 弱网重试有提示，不静默旧数据。

### 6. 发布门禁

- 签名证书、更新源、崩溃上报配置完成；
- 隐私政策覆盖设备标识与推送；
- 至少一次从旧版升级演练；
- 版本兼容性测试矩阵记录。

## 明确不复用

- QuickWork 的 Electron 工程、主进程/preload、更新脚本和签名配置。
- QuickWork 的桌面 UI 与导航。
- 不复制其安装包、证书和发布流水线。

## 完成定义（DoD）

- 桌面端可安装、更新、管理 daemon、接收通知。
- 移动端可安装、登录、审核、接收推送。
- 设备撤销与推送注销生效。
- 签名、更新、崩溃上报有文档和演练。

## 风险与待定

- 签名证书与商店审核周期不可控。
- daemon 管理涉及本机权限，失败提示必须清楚。
- 推送依赖第三方服务，需要隐私评估。
- 两端维护成本高；先桌面端，移动端按真实需求启动。
