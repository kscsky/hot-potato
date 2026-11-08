# 26 — 多 Agent 适配器

> 状态：待实施（2026-11-06）  
> 前置：10/12 的 Claude 适配器与失败矩阵、21 的容器沙箱  
> 目标：从“只能跑 Claude”变成“一个 Runtime 可以安全地跑多种本地 CLI”，不追求数量堆砌。

## 任务目标

- Agent 可以指定逻辑适配器（如 `claude`、`codex`、`gemini`）；
- daemon 本地配置决定每个适配器对应哪个可执行文件和参数；
- 服务器不能下发任意可执行文件或参数；
- 每个适配器有统一契约：prompt、结构化交接、取消、超时、错误分类；
- 先接 2–3 个真实适配器，再按需求扩展，不以“26 个”为目标。

## 前置依赖

- 现有 `adapter.Adapter` 接口与 `claude.go`。
- 12 的失败矩阵、21 的 sandbox launcher。
- Runtime heartbeat 能力上报（14/21）。
- 新的 invocation 触发（25）复用同一适配器层。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\pkg\agent\agent.go`
  - 观察点：Backend 接口如何抽象不同 CLI 的启动、输出和取消。
- `D:\IdeaProjects\quickwork\server\pkg\agent\claude.go`
- `D:\IdeaProjects\quickwork\server\pkg\agent\codex.go`
  - 观察点：两个 CLI 在参数、输出流、sandbox 策略上的差异；只为理解接口是否足够。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\providers.mdx`
  - 观察点：用户如何选择 provider、安装和验证 CLI。
- `D:\IdeaProjects\quickwork\apps\docs\content\docs\daemon-runtimes.mdx`
  - 观察点：Runtime 上“已安装哪些 CLI”的用户语义。

不复制其 26 个适配器代码、参数组合、provider 列表和安装脚本。

## Hot Potato 设计

### 1. 逻辑适配器

新增适配器目录（server 与 daemon 共用逻辑 ID，不共用实现）：

| ID | CLI | 首版 |
|---|---|---|
| `claude` | Claude Code | 已有 |
| `codex` | Codex CLI | v1 |
| `gemini` | Gemini CLI | v1（可选） |

Agent 增加 `adapter_id`，默认 `claude`；Runtime 心跳上报 `adapters: ["claude","codex"]`。

迁移 `0017_agent_adapters.sql`：

```sql
ALTER TABLE agents ADD COLUMN adapter_id text NOT NULL DEFAULT 'claude';
ALTER TABLE runtimes ADD COLUMN adapters text[] NOT NULL DEFAULT '{}';
```

校验：

- Agent 保存时 `adapter_id` 必须在已知目录内；
- 派发时 Runtime 必须声明该 adapter，否则 `waiting(adapter_unavailable)`；
- 旧 daemon 未上报 adapters 时按 `["claude"]` 兼容，但不要长期保留该假设。

### 2. daemon 本地映射

daemon 已支持 `--adapters` 参数、`HP_ADAPTERS` 环境变量或 daemon.json 的 `adapters` 字段：

```text
--adapters='{
  "claude": {"cli": "claude", "args": ["-p"]},
  "codex":  {"cli": "codex",  "args": ["exec", "--json"]}
}'
```

未配置映射时回退到旧的 `--adapter` / `--cli` / `--cli-args` 单适配器配置。

规则：

- 服务器 claim 只发送 `adapter_id`，不发送路径/参数；
- daemon 查本地映射，缺失 → 返回 `adapter_not_configured`，run 失败；
- 危险参数检查对每个 adapter 都生效；
- sandbox 模式下，每个 adapter 使用自己的镜像或同一镜像内的对应 CLI。

### 3. Adapter 契约

```go
type Adapter interface {
    ID() string
    Build(prompt Prompt) (Command, error)
    Parse(exit Exit, stdout, stderr []byte) (Result, error)
    Classify(err error) ErrorKind
}
```

`Result` 统一包含：

```text
summary, next_brief, open_questions, citations, memory_candidates
```

差异处理：

- CLI 支持 structured output 时优先使用；否则只接受“单个 JSON 对象”，不做正则拆人类文本；
- stdout/stderr 流式写 run_events；
- 取消走同一进程树/容器清理逻辑；
- 错误分类沿用 12：`executable_not_found`、`start_failed`、`nonzero_exit`、`invalid_output`、`timeout`、`cancelled`。

### 4. 提示词与交接

- 每个 adapter 共用同一套 Hot Potato prompt 契约，不按 CLI 分裂产品语义；
- adapter 只负责把统一 prompt 转成该 CLI 的输入方式（argv/stdin/文件）；
- 交接 JSON 解析失败时保留原始输出尾部，进入 `agent_failed`；
- 模型/温度等参数属于 daemon 本地配置，不进入 Agent 产品字段。

### 5. 安装与诊断

- `hotpotato-daemon doctor --adapter codex`：检查 CLI、版本、参数、登录状态；
- Runtime 详情返回每个 adapter 的可用性（由 heartbeat 上报）；
- Agent 创建/编辑时只显示该 workspace 在线 Runtime 声明可用的 adapter；
- 不可用时明确显示原因，不静默切回 Claude。

### 6. 测试矩阵

每个 adapter 必须有：

- fake 可执行文件：成功、非零退出、非法 JSON、超时、取消；
- 参数构建快照测试；
- 真实 smoke（显式授权，不进 CI）：成功 + 取消；
- sandbox 下运行一次（若支持容器）；
- 两个 adapter 交替执行同一 Issue 路线，验证交接格式一致。

跨 adapter 验收：

- [ ] Agent A 使用 claude，Agent B 使用 codex，在同一条路线中交接。
- [ ] Runtime 未声明 codex 时，派发停在 `adapter_unavailable`。
- [ ] daemon 未配置 codex 时，run 失败但不崩溃。
- [ ] 服务器无法通过 claim 注入任意命令/参数。
- [ ] 任意 adapter 失败都不推进路线。

## 明确不复用

- QuickWork 的 Backend 抽象、26 个适配器实现与参数表。
- QuickWork 的 provider 安装/登录流程和模型配置。
- QuickWork 的 stream-json 解析器与 sandbox 策略。
- 不复制其 CLI 版本兼容逻辑。

## 完成定义（DoD）

- 至少 3 个 adapter 可被 Runtime 声明并在 Agent 上选择。
- 统一契约、错误分类、取消、sandbox 行为一致。
- 本地配置是唯一的命令来源，服务器无命令下发能力。
- 跨 adapter 接力有一条真实或 fake 端到端测试。

## 风险与待定

- 不同 CLI 的登录、额度、输出格式差异大，真实 smoke 需要各自账号。
- 26 个适配器是维护负担；按真实用户需求逐个接入，不追求数量。
- 统一 prompt 可能损失某些 CLI 的特有能力；优先保证交接契约一致。
- `adapter_unavailable` 需要新增 waiting_reason 与中文解释。
