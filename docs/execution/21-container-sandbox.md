# 21 — 容器沙箱执行

> 状态：已完成（2026-11-05）；真实 Claude 沙箱 run 已验收
> 前置：[12-agent-failure-matrix.md](./12-agent-failure-matrix.md)、[16-next-phase-refactor.md](./16-next-phase-refactor.md) R1/R2  
> 目标：Agent CLI 不再直接跑在宿主机，每次 run 在一次性容器里执行，取消/超时/崩溃都不留容器和进程。

## 任务目标

- daemon 默认行为不变（本机执行），但可显式开启容器沙箱；
- 每个 run 一个容器，结束后销毁；
- 只暴露本次 run 的工作目录，宿主 home、环境变量、凭据不可见；
- CPU/内存/进程数/时间有上限；
- 网络可配置：默认允许模型 API 出站，可关闭；
- 沙箱不可用时明确失败，不静默回退到宿主机；
- 运行面板显示本次 run 的执行环境。

## 前置依赖

- 12 的错误分类、取消与进程树清理。
- 现有 daemon 的 workdir、adapter、process 分层。
- 宿主已安装 Docker 或 Podman；没有时 sandbox 模式启动即失败。

## 参考实现（仅行为）

QuickWork（只读，不复制）：

- `D:\IdeaProjects\quickwork\server\internal\daemon\sandbox\shim.go`
  - 观察点：沙箱以“进程 shim”接入，adapter 不需要知道执行位置；stdout/stderr 必须流式转发。
- `D:\IdeaProjects\quickwork\server\internal\daemon\sandbox\session.go`
  - 观察点：一次 run 一个沙箱，shim 拥有完整生命周期，所有退出路径都销毁。
- `D:\IdeaProjects\quickwork\server\internal\daemon\sandbox\env.go`
  - 观察点：只转发 allowlist 环境变量，绝不把 daemon 全量环境送进沙箱。
- `D:\IdeaProjects\quickwork\server\internal\daemon\execenv\codex_sandbox.go`
  - 观察点：不同 CLI 对沙箱策略的差异；只理解边界，不复制实现。

**重要差异**：QuickWork 使用 E2B 远程沙箱服务；Hot Potato 首版使用本机 Docker/Podman，不引入第三方沙箱账号，也不复制其 E2B 客户端、环境打包协议和 shim 参数。

不复制其 shim 名称、环境变量名、sandbox API、镜像模板和 teardown 代码。

## Hot Potato 设计

### 1. 执行路径

保持 adapter 不变：adapter 仍只负责“构建 argv、解析输出、分类错误”。在 daemon 的进程启动层增加 launcher：

```text
adapter.ClaudeCodeAdapter
        │ argv: claude -p <prompt>
        ▼
process.Launcher
        ├── local:    exec.Command(claude, argv...)
        └── container: docker run ... <image> claude <argv...>
```

新增：

- `services/daemon/internal/sandbox/`：
  - `launcher.go`：构建容器命令、启动、流式转发、退出码；
  - `runtime.go`：检测 docker/podman、版本、镜像存在；
  - `cleanup.go`：按 run 标签清理孤儿容器；
  - `sandbox_test.go`：用 fake docker 可执行文件做默认测试。

### 2. 配置

daemon 新增：

```text
--sandbox=none|container        # 默认 none
--sandbox-runtime=docker|podman # 默认 docker
--sandbox-image=<image>         # 必填；镜像内必须已安装 claude CLI
--sandbox-network=bridge|none   # 默认 bridge（CLI 需要访问模型 API）
--sandbox-memory=2g
--sandbox-cpus=2
--sandbox-pids=512
--sandbox-timeout=30m
```

规则：

- `--sandbox=container` 时启动阶段校验 runtime、镜像、CLI 可执行；任一缺失直接退出；
- 不在运行中回退到 local；
- 生产演示环境强制 `HP_AGENT_SANDBOX=container`（由部署配置约束，daemon 自身只认本地参数）；
- 镜像 digest 可配置，建议固定版本而不是 `latest`。

### 3. 容器参数

```bash
docker run --rm \
  --name hp-run-<run_id> \
  --label hotpotato.run_id=<run_id> \
  --label hotpotato.workspace_id=<ws_id> \
  --read-only \
  --tmpfs /tmp:rw,noexec,nosuid,size=256m \
  --user 1000:1000 \
  --cap-drop=ALL \
  --security-opt=no-new-privileges \
  --pids-limit 512 \
  --memory 2g --cpus 2 \
  --network bridge \
  -v <run_workdir>:/workspace:rw \
  -w /workspace \
  -e <allowlisted env> \
  <image> claude ...
```

约束：

- 不挂载 Docker socket；
- 不挂载宿主 home、SSH、云凭据、项目仓库根目录；
- 根文件系统只读，只有 `/workspace` 和 `/tmp` 可写；
- 非 root 用户，丢弃全部 capabilities；
- 环境变量只传 `ANTHROPIC_*`、`OPENAI_*` 等模型凭据，禁止 `HP_*`、数据库 URL、session secret；
- prompt 通过 argv 传入时有长度上限；超过上限改用 stdin 或临时文件（仍限制在 `/workspace`）。

### 4. 生命周期与取消

- 启动前记录容器名与 run 标签；启动失败归 `agent_failed`，不重试。
- 取消：
  - 先 `docker stop --time=10`，超时 `docker kill`；
  - 删除容器（`--rm` 之外再显式清理，防止异常退出残留）；
  - 确认没有同名容器和子进程。
- 超时：daemon 计时到点后走同一取消路径，run 标记 `cancelled`，turn 进入 `agent_failed`。
- daemon 启动时扫描 `hotpotato.run_id` 标签的残留容器并清理；只清理本 daemon 实例/工作区的标签，避免误删其他实例。
- Windows Docker Desktop 与 Linux 分别测试；WSL 路径转换需显式处理。

### 5. 输出与审计

- stdout/stderr 流式转发，保持现有日志实时性；不缓冲到结束。
- 运行记录增加 `sandbox_kind`（`none` / `container`）与 `sandbox_ref`（镜像 digest 或容器 ID 前缀），迁移 `0013_run_sandbox.sql`。
- Issue 运行面板显示“容器沙箱 · <image>”；不显示完整 digest 以外的宿主路径。
- 容器退出码与现有错误分类复用：非零退出、启动失败、超时、取消。

### 6. 网络策略

- `bridge`：允许出站访问模型 API，禁止入站；
- `none`：完全离线，适合只做本地文件处理的 run；
- 域名级 allowlist 首版不做，需要时用 egress proxy；
- 文档明确：`bridge` 不是网络隔离，只保证没有宿主网络命名空间。

### 7. 测试

默认测试（无 Docker 也可跑）：

- fake docker 可执行文件验证 argv、环境过滤、退出码、流式输出；
- 取消时先 stop 后 kill；
- runtime/镜像缺失时启动失败；
- 残留容器清理只匹配本实例标签。

容器集成测试（`containerintegration` build tag，需要 Docker）：

- 真实镜像运行一次 fake CLI，完成一次交接；
- 取消后容器消失；
- 宿主环境变量不可见；
- 只挂载工作目录，读不到宿主 home；
- 资源限制生效（可选）。

验收：

- [x] `--sandbox=container` 下真实 Claude 完成一次 run（2026-11-05，本地镜像 + 代理端点）。
- [x] 取消/超时后无残留容器与进程。
- [x] 容器内看不到宿主 home、`HP_*`、数据库 URL、session secret。
- [x] 沙箱不可用时启动失败，不静默回退。
- [x] 运行记录与 UI 显示沙箱类型和镜像。
- [x] 默认 `none` 行为与 12 完全一致。

## 真实验收记录（2026-11-05）

- 本地镜像 `hotpotato-sandbox:claude`：`node:22-alpine` + `@anthropic-ai/claude-code@2.1.116`，`ENV HOME=/tmp` 配合只读根文件系统与 `/tmp` tmpfs。
- 先以相同约束（只读根、非 root、cap-drop、no-new-privileges、pids/内存/CPU 上限）运行 `claude -p`，确认模型可通过 `ANTHROPIC_BASE_URL` + `ANTHROPIC_AUTH_TOKEN` 代理调用。
- 再启动真实 daemon：`--sandbox=container --sandbox-image hotpotato-sandbox:claude`，运行时领取真实 Issue，run 成功进入 review；接口记录 `sandbox_kind=container`、`sandbox_ref=hotpotato-sandbox:claude`，交接摘要包含约定口令 `HP-SANDBOX-OK`。
- 运行结束后按实例标签检查无残留容器；容器内不可见 `HP_*`、数据库 URL、session secret 和宿主 home。
- 生产镜像仍需固定 digest 并补齐 CLI/工具链；本次镜像只用于环境验收，不作为发布镜像。

## 明确不复用

- QuickWork 的 E2B 客户端、沙箱 API、环境打包协议、shim 参数和镜像模板。
- QuickWork 的 sandbox 环境变量名、目录布局和 teardown 实现。
- QuickWork 的 Codex 沙箱策略与 provider 差异处理。
- 不引入 E2B 或任何第三方沙箱账号作为自部署依赖。

## 完成定义（DoD）

- 容器 launcher 接入 daemon，adapter 零改动。
- 默认路径行为不变，容器路径可独立开关。
- 取消/超时/崩溃清理有测试和人工验收。
- 文档补充宿主依赖、镜像构建、网络边界和已知风险。

## 风险与待定

- 镜像需要自带 Agent CLI 和运行时依赖；镜像供应链需要固定 digest 并定期更新。
- Docker/Podman 在 Windows 上的路径、权限和性能差异必须单独验收。
- `bridge` 网络仍可访问任意出站地址；域名级限制留到 egress proxy 阶段。
- 沙箱会降低文件与进程可见性，某些 Agent 工作流可能依赖宿主工具链，需要镜像内补齐。
