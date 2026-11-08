# 37 — 真多适配器与每适配器 sandbox

> 状态：待实施（2026-11-08）  
> 前置：26 的适配器目录与 daemon 映射、21 的容器沙箱  
> 目标：让 Codex/Gemini 不只是“配置里能写”，而是有专用适配器、真实 smoke 和对应沙箱镜像。

## 任务目标

- 实现 Codex 专用 adapter（首个非 Claude 适配器）；
- 可选实现 Gemini adapter，验证接口抽象足够；
- 每个 adapter 有独立的命令构建、输出解析、错误分类和取消测试；
- 容器沙箱支持至少 Claude + Codex 两套镜像；
- Agent、Runtime、run 记录能准确显示实际使用的 adapter 与镜像；
- 不让服务器下发命令、参数或镜像路径。

## 现状核对

- daemon 的 `--adapters` 能映射多个 CLI，但 `adapter` 包只有 `claude` 和 `fake`。
- `selectAdapter` 仍以 Claude 的构建/解析路径处理其他 ID，Codex 的输出版本差异无法正确处理。
- 配置校验里 `sandbox=container` 只允许 `claude`。
- Runtime 已能上报 `adapters`，Agent 已有 `adapter_id`，服务端链路已具备。
- 因此缺的是“专用适配器实现 + 沙箱矩阵 + 真实验收”，不是再改调度协议。

## 前置依赖

- 12 的失败矩阵。
- 21 的 sandbox launcher 与清理。
- 25 的 invocation 执行路径（同样使用 adapter）。
- 26 的本地 adapter 映射与 `adapter_unavailable`。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\pkg\agent\codex.go`
  - 观察点：Codex 的参数、输出流、取消和 JSON 事件差异。
- `D:\IdeaProjects\quickwork\server\pkg\agent\claude.go`
  - 观察点：作为对照，哪些逻辑应保持共享、哪些必须分开。
- `D:\IdeaProjects\quickwork\server\internal\daemon\execenv\codex_sandbox.go`
  - 观察点：Codex 在沙箱内的路径与权限差异。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\providers.mdx`
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\install-agent-runtime.mdx`
  - 观察点：用户如何安装/验证不同 CLI。

不复制其 Codex 适配器、参数表、sandbox 策略和 prompt 文案。

## Hot Potato 设计

### 1. Adapter 包重构

```text
internal/adapter/
  adapter.go        # 接口、Result、ErrorKind、注册表
  claude.go         # 现有
  codex.go          # 新增
  gemini.go         # 可选
  fake.go           # 测试
  prompt.go         # 共用 prompt 契约
```

注册表：

```go
var registry = map[string]func(Spec) Adapter{
    "claude": NewClaude,
    "codex":  NewCodex,
    "gemini": NewGemini,
}
```

- daemon 启动时按本地 spec 构造；
- 未注册的 ID 直接失败，不允许回退到 Claude；
- 每个 adapter 的 `Build`、`Parse`、`Classify` 独立实现。

### 2. Codex 适配器

- 命令：由 daemon 本地 `--adapters` 指定，不硬编码模型或权限绕过参数；
- 输出：优先使用 Codex 的 JSON/事件流；如果只能输出文本，只接受最终单个 JSON 对象；
- 交接：映射为统一 `Result`，缺少字段时进入 `agent_failed`；
- 取消：复用进程树/容器清理；
- 超时：由 daemon 统一控制，adapter 不自行重试。

### 3. 每适配器沙箱

配置从单一镜像改为矩阵：

```text
--sandbox-images='{
  "claude": "hotpotato-sandbox:claude",
  "codex":  "hotpotato-sandbox:codex"
}'
```

规则：

- Agent 的 `adapter_id` 决定使用的镜像；
- claim 不发送镜像，daemon 本地解析；
- 镜像缺失 → 启动失败/`adapter_not_configured`，不静默换镜像；
- 每个镜像固定 digest，记录到 run 的 `sandbox_ref`；
- 沙箱约束不变：只读根、非 root、仅挂载 worktree、环境白名单。

### 4. 能力矩阵

Runtime 心跳上报：

```json
{
  "adapters": ["claude", "codex"],
  "adapter_details": {
    "claude": {"version": "2.x", "sandbox": "container"},
    "codex": {"version": "0.x", "sandbox": "container"}
  }
}
```

- 服务端派发前校验 adapter 可用与 sandbox 支持；
- 不满足时 `waiting(adapter_unavailable)`，不降级；
- UI 只展示当前在线 Runtime 实际可用的 adapter。

### 5. 验收与测试

每个 adapter：

- fake 可执行文件：成功、非零退出、非法 JSON、超时、取消、子进程残留；
- 参数快照：确认没有服务器可注入的命令/参数；
- 流式输出：run_events 顺序与内容正确；
- sandbox：真实容器内完成一次交接，取消后无残留；
- 真实 smoke（显式授权）：成功 + 取消；
- 失败路径：CLI 未安装、未登录、版本不兼容。

跨 adapter：

- [ ] 同一 Issue 先由 Claude、再由 Codex 接力，handoff 格式一致。
- [ ] Agent 选择 Codex，但 Runtime 未声明 → 停在 `adapter_unavailable`。
- [ ] 镜像缺失 → run 失败且不换 Claude。
- [ ] 两个 adapter 的 run 都记录正确的 `sandbox_ref`。
- [ ] 容器内都看不到宿主 home 与 `HP_*` 环境变量。

## 明确不复用

- QuickWork 的 Codex/Gemini 实现、参数、sandbox 路径和模型配置。
- QuickWork 的 provider 安装器与登录流程。
- 不复制其 stream-json 解析和 prompt 文案。

## 完成定义（DoD）

- Codex 专用 adapter 可用，并有真实 smoke。
- 沙箱矩阵支持至少 Claude + Codex。
- 服务器无命令/镜像下发能力。
- 跨 adapter 接力有端到端测试。

## 风险与待定

- Codex CLI 版本和输出格式变化快，需要版本探测与明确失败。
- 每适配器镜像增加构建与更新成本；先固定两个，按需求扩展。
- Gemini 是否实现取决于真实用户需求，不为了“数量”而接。
