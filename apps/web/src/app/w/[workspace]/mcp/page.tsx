"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { MCPAgentBinding, MCPServer } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useMCPServers } from "@/lib/hooks/platform";
import { useAgents } from "@/lib/hooks/workspace-data";
import { DangerConfirmDialog } from "@/components/ui/danger-confirm-dialog";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

function parseKeyValueLines(text: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const rawLine of text.split("\n")) {
    const line = rawLine.trim();
    if (!line) continue;
    const eq = line.indexOf("=");
    if (eq <= 0) continue;
    out[line.slice(0, eq).trim()] = line.slice(eq + 1).trim();
  }
  return out;
}

function formatKeyValueLines(values: Record<string, string>): string {
  return Object.entries(values)
    .map(([key, value]) => `${key}=${value}`)
    .join("\n");
}

// 与 daemon 注入的 .hotpotato-mcp.json 格式保持一致（Claude mcpServers）。
function buildConfigPreview(
  name: string,
  transport: "stdio" | "sse",
  command: string,
  url: string,
  envText: string,
  headersText: string,
): string {
  const serverName = name.trim() || "server-name";
  let entry: Record<string, unknown>;
  if (transport === "stdio") {
    const parts = command.trim().split(/\s+/).filter(Boolean);
    entry = { command: parts[0] ?? "" };
    if (parts.length > 1) entry.args = parts.slice(1);
    const env = parseKeyValueLines(envText);
    if (Object.keys(env).length > 0) entry.env = env;
  } else {
    entry = { type: "sse", url: url.trim() };
    const headers = parseKeyValueLines(headersText);
    if (Object.keys(headers).length > 0) entry.headers = headers;
  }
  return JSON.stringify({ mcpServers: { [serverName]: entry } }, null, 2);
}

function statusBadge(server: MCPServer) {
  if (!server.enabled) {
    return { label: "已停用", className: "bg-paper-deep text-ink-muted" };
  }
  switch (server.status) {
    case "ok":
      return { label: "正常", className: "bg-teal-soft text-ember-strong" };
    case "error":
      return { label: "异常", className: "bg-danger-soft text-danger" };
    default:
      return { label: "未验证", className: "bg-paper-deep text-ink-muted" };
  }
}

export default function MCPPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const servers = useMCPServers(slug);
  const agents = useAgents(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<MCPServer | null>(null);
  const [name, setName] = useState("");
  const [transport, setTransport] = useState<"stdio" | "sse">("stdio");
  const [command, setCommand] = useState("");
  const [url, setUrl] = useState("");
  const [envText, setEnvText] = useState("");
  const [headersText, setHeadersText] = useState("");
  const [bindingFor, setBindingFor] = useState<MCPServer | null>(null);
  const [bindingIds, setBindingIds] = useState<string[]>([]);
  const [toolsFor, setToolsFor] = useState<MCPServer | null>(null);
  const [toolsSelected, setToolsSelected] = useState<string[]>([]);
  const [toolsFilter, setToolsFilter] = useState("");
  const [deleteFor, setDeleteFor] = useState<MCPServer | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  function workspaceApi(suffix: string) {
    return `/api/workspaces/${encodeURIComponent(slug)}${suffix}`;
  }

  async function refresh() {
    await queryClient.invalidateQueries({ queryKey: ["mcp-servers", slug] });
  }

  function openCreate() {
    setEditing(null);
    setName("");
    setTransport("stdio");
    setCommand("");
    setUrl("");
    setEnvText("");
    setHeadersText("");
    setError(null);
    setEditorOpen(true);
  }

  async function openEdit(server: MCPServer) {
    setEditing(server);
    setName(server.name);
    setTransport(server.transport);
    setCommand(server.command);
    setUrl(server.url);
    setEnvText("");
    setHeadersText("");
    setError(null);
    setEditorOpen(true);
    try {
      const data = await apiFetch<{
        env: Record<string, string>;
        headers: Record<string, string>;
      }>(workspaceApi(`/mcp-servers/${encodeURIComponent(server.id)}/secrets`));
      setEnvText(formatKeyValueLines(data.env ?? {}));
      setHeadersText(formatKeyValueLines(data.headers ?? {}));
    } catch {
      // 密钥拉取失败不阻塞编辑；留空保存时将清空已保存密钥。
    }
  }

  async function save() {
    setBusy(true);
    setError(null);
    try {
      const body: Record<string, unknown> = { name, transport };
      if (transport === "stdio") {
        body.command = command;
      } else {
        body.url = url;
      }
      body.env = parseKeyValueLines(envText);
      if (transport === "sse") {
        body.headers = parseKeyValueLines(headersText);
      }
      const path = editing
        ? workspaceApi(`/mcp-servers/${encodeURIComponent(editing.id)}`)
        : workspaceApi("/mcp-servers");
      await apiFetch(path, {
        method: editing ? "PATCH" : "POST",
        body,
      });
      await refresh();
      setEditorOpen(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function runAction(action: () => Promise<unknown>, fallback: string) {
    setBusy(true);
    setError(null);
    try {
      await action();
      await refresh();
      return true;
    } catch (err) {
      setError(err instanceof ApiError ? err.message : fallback);
      return false;
    } finally {
      setBusy(false);
    }
  }

  function probe(server: MCPServer) {
    return runAction(
      () =>
        apiFetch(
          workspaceApi(`/mcp-servers/${encodeURIComponent(server.id)}/probe`),
          { method: "POST" },
        ),
      "探测请求失败，请重试。",
    );
  }

  function toggleEnabled(server: MCPServer) {
    return runAction(
      () =>
        apiFetch(
          workspaceApi(`/mcp-servers/${encodeURIComponent(server.id)}/enabled`),
          { method: "POST", body: { enabled: !server.enabled } },
        ),
      "操作失败，请重试。",
    );
  }

  function archive(server: MCPServer) {
    return runAction(
      () =>
        apiFetch(
          workspaceApi(`/mcp-servers/${encodeURIComponent(server.id)}`),
          {
            method: "DELETE",
          },
        ),
      "删除失败，请重试。",
    );
  }

  async function confirmArchive() {
    if (!deleteFor) return;
    if (await archive(deleteFor)) setDeleteFor(null);
  }

  function openBinding(server: MCPServer) {
    setBindingFor(server);
    setBindingIds((server.agents ?? []).map((agent) => agent.agent_id));
    setError(null);
  }

  async function saveBinding() {
    if (!bindingFor) return;
    await runAction(
      () =>
        apiFetch(
          workspaceApi(
            `/mcp-servers/${encodeURIComponent(bindingFor.id)}/agents`,
          ),
          { method: "PUT", body: { agent_ids: bindingIds } },
        ),
      "保存绑定失败，请重试。",
    );
    setBindingFor(null);
  }

  function openTools(server: MCPServer) {
    setToolsFor(server);
    setToolsSelected(server.clarify_tools ?? []);
    setToolsFilter("");
    setError(null);
  }

  async function saveTools() {
    if (!toolsFor) return;
    await runAction(
      () =>
        apiFetch(
          workspaceApi(
            `/mcp-servers/${encodeURIComponent(toolsFor.id)}/clarify-tools`,
          ),
          { method: "PUT", body: { tools: toolsSelected } },
        ),
      "保存工具权限失败，请重试。",
    );
    setToolsFor(null);
  }

  const list = servers.data?.servers ?? [];
  const agentList = agents.data?.agents ?? [];

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">MCP 服务器。</span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            登记工作区可用的 MCP 工具服务器，探测成功后按智能体下发。配置由
            daemon 在运行时注入；密钥加密保存，所有者和管理员可在编辑时查看。
          </p>
        </div>
        {canManage ? (
          <button
            type="button"
            className={buttonPrimaryClass}
            onClick={openCreate}
          >
            添加服务器
          </button>
        ) : null}
      </div>

      <div className="mt-5 rounded-[14px] bg-paper-raised px-4 py-3 text-[13px] leading-relaxed text-ink-muted">
        探测由绑定了这些智能体的运行时在线执行：daemon 上报
        <span className="mx-1 font-mono text-[12px]">mcp</span>
        能力后才会收到探测任务；没有在线运行时时，状态会保持「未验证」。正常执行注入全部工具；预检
        / 澄清只注入你在「工具权限」里显式放行的工具，一个都没放行就整个不注入。
      </div>

      {error && !editorOpen && !deleteFor ? (
        <FormError>{error}</FormError>
      ) : null}

      {editorOpen ? (
        <section className="mt-6 rounded-[24px] bg-paper-raised p-6">
          <h2 className="font-display text-xl font-semibold">
            {editing ? "编辑 MCP 服务器" : "添加 MCP 服务器"}
          </h2>
          <div className="mt-4 grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="mcp-name" className="block text-sm font-medium">
                名称
              </label>
              <input
                id="mcp-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                maxLength={120}
                className={inputClass}
                placeholder="例如 company-search"
              />
            </div>
            <div>
              <span className="block text-sm font-medium">传输方式</span>
              <div className="mt-1 flex gap-1.5">
                {(["stdio", "sse"] as const).map((value) => (
                  <button
                    key={value}
                    type="button"
                    aria-pressed={transport === value}
                    onClick={() => setTransport(value)}
                    className={`rounded-full px-3.5 py-2 text-[13px] font-semibold transition-colors ${
                      transport === value
                        ? "bg-slate text-white"
                        : "bg-paper text-ink-muted hover:bg-teal-soft hover:text-ink"
                    }`}
                  >
                    {value === "stdio"
                      ? "stdio（本地命令）"
                      : "SSE（远程 URL）"}
                  </button>
                ))}
              </div>
            </div>
          </div>
          <div className="mt-3">
            {transport === "stdio" ? (
              <>
                <label
                  htmlFor="mcp-command"
                  className="block text-sm font-medium"
                >
                  启动命令
                </label>
                <input
                  id="mcp-command"
                  value={command}
                  onChange={(event) => setCommand(event.target.value)}
                  className={`${inputClass} font-mono`}
                  placeholder="npx -y @modelcontextprotocol/server-filesystem /data"
                />
              </>
            ) : (
              <>
                <label htmlFor="mcp-url" className="block text-sm font-medium">
                  服务器 URL
                </label>
                <input
                  id="mcp-url"
                  value={url}
                  onChange={(event) => setUrl(event.target.value)}
                  className={`${inputClass} font-mono`}
                  placeholder="https://mcp.example.com/sse"
                />
              </>
            )}
          </div>
          <div className="mt-3 grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="mcp-env" className="block text-sm font-medium">
                环境变量（每行 KEY=VALUE）
              </label>
              <textarea
                id="mcp-env"
                value={envText}
                onChange={(event) => setEnvText(event.target.value)}
                rows={4}
                className={`${inputClass} font-mono`}
                placeholder="API_KEY=sk-..."
              />
            </div>
            {transport === "sse" ? (
              <div>
                <label
                  htmlFor="mcp-headers"
                  className="block text-sm font-medium"
                >
                  请求头（每行 KEY=VALUE）
                </label>
                <textarea
                  id="mcp-headers"
                  value={headersText}
                  onChange={(event) => setHeadersText(event.target.value)}
                  rows={4}
                  className={`${inputClass} font-mono`}
                  placeholder="Authorization=Bearer ..."
                />
              </div>
            ) : null}
          </div>
          <div className="mt-3">
            <span className="block text-sm font-medium">
              生效配置预览（注入到运行时的 JSON）
            </span>
            <pre className="mt-1 max-h-64 overflow-auto rounded-[12px] bg-slate px-4 py-3 font-mono text-[12px] leading-relaxed text-white/90">
              {buildConfigPreview(
                name,
                transport,
                command,
                url,
                envText,
                headersText,
              )}
            </pre>
          </div>
          {error ? <FormError>{error}</FormError> : null}
          <div className="mt-4 flex gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={
                busy ||
                name.trim() === "" ||
                (transport === "stdio"
                  ? command.trim() === ""
                  : url.trim() === "")
              }
              onClick={save}
            >
              保存
            </button>
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setEditorOpen(false)}
            >
              取消
            </button>
          </div>
        </section>
      ) : null}

      {bindingFor ? (
        <section className="mt-6 rounded-[24px] bg-paper-raised p-6">
          <h2 className="font-display text-xl font-semibold">
            绑定智能体：{bindingFor.name}
          </h2>
          <p className="mt-1 text-[13px] text-ink-muted">
            被选中的智能体在每次运行/调用时会拿到这个服务器的配置。
          </p>
          <div className="mt-3 flex flex-wrap gap-1.5">
            {agentList.length === 0 ? (
              <p className="text-[13px] text-ink-muted">工作区还没有智能体。</p>
            ) : (
              agentList.map((agent) => {
                const selected = bindingIds.includes(agent.id);
                return (
                  <button
                    key={agent.id}
                    type="button"
                    aria-pressed={selected}
                    onClick={() =>
                      setBindingIds((current) =>
                        selected
                          ? current.filter((id) => id !== agent.id)
                          : [...current, agent.id],
                      )
                    }
                    className={`rounded-full px-3.5 py-2 text-[13px] font-semibold transition-colors ${
                      selected
                        ? "bg-slate text-white"
                        : "bg-paper text-ink-muted hover:bg-teal-soft hover:text-ink"
                    }`}
                  >
                    {agent.name}
                  </button>
                );
              })
            )}
          </div>
          <div className="mt-4 flex gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={busy}
              onClick={saveBinding}
            >
              保存绑定
            </button>
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setBindingFor(null)}
            >
              取消
            </button>
          </div>
        </section>
      ) : null}

      {toolsFor ? (
        <section className="mt-6 rounded-[24px] bg-paper-raised p-6">
          <h2 className="font-display text-xl font-semibold">
            工具权限：{toolsFor.name}
          </h2>
          <p className="mt-1 max-w-[720px] text-[13px] leading-relaxed text-ink-muted">
            预检 /
            澄清能用这个服务器的哪些工具，由你逐个勾选。平台不替你判断「只读」还是「写入」——你勾的才放行，没勾的一律不注入。
          </p>
          <div className="mt-4 grid gap-3 sm:grid-cols-3">
            <div className="rounded-[14px] bg-paper px-4 py-3">
              <p className="font-display text-2xl font-semibold">
                {(toolsFor.tools ?? []).length}
              </p>
              <p className="mt-1 text-[12px] text-ink-muted">
                执行模式：全部工具可用（正常执行不限制）
              </p>
            </div>
            <div className="rounded-[14px] bg-paper px-4 py-3">
              <p className="font-display text-2xl font-semibold text-ember-strong">
                {toolsSelected.length}
              </p>
              <p className="mt-1 text-[12px] text-ink-muted">
                预检 / 澄清：你放行的工具数（未保存前不影响运行）
              </p>
            </div>
            <div className="rounded-[14px] bg-paper px-4 py-3">
              <p className="font-display text-2xl font-semibold text-ink-muted">
                {(toolsFor.tools ?? []).length - toolsSelected.length}
              </p>
              <p className="mt-1 text-[12px] text-ink-muted">
                预检不可用：模型看不到，调用会被平台拒绝
              </p>
            </div>
          </div>
          <div className="mt-3 rounded-[14px] bg-paper px-4 py-3 text-[13px] leading-relaxed text-ink-muted">
            <span className="font-semibold text-ink">
              放行在通道层强制，不靠提示词。
            </span>
            预检启动时 daemon
            只把你勾选的工具写进配置；即使模型幻觉出未放行的工具名，调用也会被代理拒绝并明确告知「该工具未在预检放行」。每次
            MCP 调用（工具名、放行 / 拦截、次数）都会进入运行日志。
          </div>
          <div className="mt-4 flex flex-wrap items-center gap-2">
            <input
              type="search"
              value={toolsFilter}
              onChange={(event) => setToolsFilter(event.target.value)}
              placeholder={`搜索工具名或描述…（共 ${(toolsFor.tools ?? []).length} 个）`}
              aria-label="搜索工具"
              className={`${inputClass} max-w-sm`}
            />
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() =>
                setToolsSelected(
                  (toolsFor.tools ?? []).map((tool) => tool.name),
                )
              }
            >
              全选
            </button>
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setToolsSelected([])}
            >
              清空
            </button>
          </div>
          <div className="mt-3 max-h-[420px] overflow-auto rounded-[14px] bg-paper p-2">
            {(toolsFor.tools ?? [])
              .filter((tool) => {
                const keyword = toolsFilter.trim().toLowerCase();
                if (!keyword) return true;
                return (
                  tool.name.toLowerCase().includes(keyword) ||
                  (tool.description ?? "").toLowerCase().includes(keyword)
                );
              })
              .map((tool) => {
                const checked = toolsSelected.includes(tool.name);
                return (
                  <label
                    key={tool.name}
                    className={`flex cursor-pointer items-start gap-3 rounded-[10px] px-3 py-2.5 transition-colors ${
                      checked ? "bg-teal-soft/60" : "hover:bg-paper-deep"
                    }`}
                  >
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() =>
                        setToolsSelected((current) =>
                          checked
                            ? current.filter((name) => name !== tool.name)
                            : [...current, tool.name],
                        )
                      }
                      className="mt-1"
                    />
                    <span>
                      <span className="block font-mono text-[13px] font-semibold">
                        {tool.name}
                      </span>
                      {tool.description ? (
                        <span className="mt-0.5 block text-[12px] leading-relaxed text-ink-muted">
                          {tool.description}
                        </span>
                      ) : null}
                    </span>
                  </label>
                );
              })}
          </div>
          <p className="mt-2 text-[12px] text-ink-muted">
            描述来自服务器自报，仅供参考，放行与否完全以你的勾选为准。
          </p>
          {error ? <FormError>{error}</FormError> : null}
          <div className="mt-4 flex flex-wrap items-center gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={busy}
              onClick={saveTools}
            >
              保存（预检放行 {toolsSelected.length} /{" "}
              {(toolsFor.tools ?? []).length}）
            </button>
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setToolsFor(null)}
            >
              取消
            </button>
            <span className="text-[12px] text-ink-muted">
              保存后下一次预检生效；进行中的预检不中断。
            </span>
          </div>
        </section>
      ) : null}

      <section className="mt-7">
        {servers.isPending ? (
          <div className="grid gap-4 md:grid-cols-2" aria-busy="true">
            <div className="h-44 animate-pulse rounded-lg bg-line/40" />
            <div className="h-44 animate-pulse rounded-lg bg-line/40" />
          </div>
        ) : servers.isError ? (
          <div className="rounded-lg border border-line bg-paper-raised p-6">
            <p className="text-ink-muted">MCP 服务器加载失败。</p>
            <button
              type="button"
              onClick={() => servers.refetch()}
              className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
            >
              重试
            </button>
          </div>
        ) : list.length === 0 ? (
          <div className="rounded-lg border border-dashed border-line p-8 text-center">
            <h2 className="font-display text-xl font-semibold">
              还没有 MCP 服务器。
            </h2>
            <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-ink-muted">
              添加一个 MCP 服务器并探测可用性，然后把工具下发给需要的智能体。
            </p>
          </div>
        ) : (
          <ul className="grid gap-3 lg:grid-cols-2">
            {list.map((server) => {
              const badge = statusBadge(server);
              return (
                <li
                  key={server.id}
                  className="rounded-[18px] bg-paper-raised p-5"
                >
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div>
                      <h2 className="text-[16px] font-semibold tracking-[-0.01em]">
                        {server.name}
                      </h2>
                      <p className="mt-1 font-mono text-[12px] text-ink-muted">
                        {server.transport === "stdio"
                          ? server.command
                          : server.url}
                      </p>
                    </div>
                    <span
                      className={`rounded-full px-2.5 py-1 text-[11px] font-semibold ${badge.className}`}
                    >
                      {badge.label}
                    </span>
                  </div>
                  {server.status === "error" && server.status_detail ? (
                    <p className="mt-2 rounded-[10px] bg-danger-soft px-3 py-2 text-[12px] leading-relaxed text-danger">
                      {server.status_detail}
                    </p>
                  ) : null}
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {(server.tools ?? []).length === 0 ? (
                      <span className="rounded-full bg-paper-deep px-2.5 py-1 text-[11px] font-medium text-ink-muted">
                        {server.status === "ok" ? "没有工具" : "工具待探测"}
                      </span>
                    ) : (
                      (server.tools ?? []).map((tool) => (
                        <span
                          key={tool.name}
                          title={tool.description || undefined}
                          className="rounded-full bg-teal-soft px-2.5 py-1 font-mono text-[11px] font-medium text-ember-strong"
                        >
                          {tool.name}
                        </span>
                      ))
                    )}
                  </div>
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {(server.agents ?? []).length === 0 ? (
                      <span className="rounded-full bg-paper-deep px-2.5 py-1 text-[11px] font-medium text-ink-muted">
                        未绑定智能体
                      </span>
                    ) : (
                      (server.agents ?? []).map((agent: MCPAgentBinding) => (
                        <span
                          key={agent.agent_id}
                          className="rounded-full bg-paper-deep px-2.5 py-1 text-[11px] font-medium text-ink"
                        >
                          {agent.agent_name}
                          {agent.runtime_mcp ? "" : "（运行时未上报 mcp 能力）"}
                        </span>
                      ))
                    )}
                  </div>
                  {(server.tools ?? []).length > 0 ? (
                    <p className="mt-2 text-[12px] text-ink-muted">
                      预检放行{" "}
                      <span className="font-semibold text-ink">
                        {(server.clarify_tools ?? []).length} /{" "}
                        {(server.tools ?? []).length}
                      </span>
                      {server.transport === "sse"
                        ? "（远程服务器暂不支持预检放行，预检时整体跳过）"
                        : (server.clarify_tools ?? []).length === 0
                          ? "（未配置，预检时不会注入）"
                          : ""}
                    </p>
                  ) : null}
                  {(server.env_keys ?? []).length > 0 ||
                  (server.header_keys ?? []).length > 0 ? (
                    <p className="mt-2 text-[12px] text-ink-muted">
                      密钥：
                      {[
                        ...(server.env_keys ?? []),
                        ...(server.header_keys ?? []),
                      ].join("、")}
                      （已加密保存，编辑时可见）
                    </p>
                  ) : null}
                  <p className="mt-1 text-[12px] text-ink-muted">
                    {server.last_probe_at
                      ? `最近探测 ${new Date(server.last_probe_at).toLocaleString()}`
                      : "还没有探测过"}
                  </p>
                  {canManage ? (
                    <div className="mt-3 flex flex-wrap gap-3 text-[12px]">
                      <button
                        type="button"
                        className="font-semibold text-ink-muted hover:text-ink"
                        onClick={() => openEdit(server)}
                      >
                        编辑
                      </button>
                      <button
                        type="button"
                        className="font-semibold text-ink-muted hover:text-ink"
                        disabled={busy || !server.enabled}
                        onClick={() => probe(server)}
                      >
                        重新探测
                      </button>
                      <button
                        type="button"
                        className="font-semibold text-ink-muted hover:text-ink"
                        onClick={() => openBinding(server)}
                      >
                        绑定智能体
                      </button>
                      <button
                        type="button"
                        className="font-semibold text-ink-muted hover:text-ink"
                        disabled={(server.tools ?? []).length === 0}
                        onClick={() => openTools(server)}
                      >
                        工具权限
                      </button>
                      <button
                        type="button"
                        className="font-semibold text-ink-muted hover:text-ink"
                        disabled={busy}
                        onClick={() => toggleEnabled(server)}
                      >
                        {server.enabled ? "停用" : "启用"}
                      </button>
                      <button
                        type="button"
                        className="font-semibold text-danger hover:underline"
                        disabled={busy}
                        onClick={() => {
                          setError(null);
                          setDeleteFor(server);
                        }}
                      >
                        删除
                      </button>
                    </div>
                  ) : null}
                </li>
              );
            })}
          </ul>
        )}
      </section>

      {deleteFor ? (
        <DangerConfirmDialog
          open
          icon="delete"
          title="删除服务器配置？"
          description="此操作会改变后续智能体运行，不能通过「停用」恢复。"
          targetTitle={deleteFor.name}
          targetMeta={`${deleteFor.transport === "stdio" ? "本地 stdio" : "SSE 远程连接"} · ${(deleteFor.tools ?? []).length} 个工具 · 已绑定 ${(deleteFor.agents ?? []).length} 个智能体`}
          impacts={[
            "从工作区的 MCP 服务器列表移除。",
            `${(deleteFor.agents ?? []).length} 个已绑定智能体的后续运行不再注入此配置。`,
            "再次使用时，需要重新添加并配置连接信息。",
          ]}
          retained={[
            "历史运行日志与工具调用记录。",
            "智能体本身及其其他 MCP 配置。",
          ]}
          alternative={
            <>
              <strong className="font-semibold text-ink">
                只是想暂停使用？
              </strong>
              取消后选择「停用」，保留配置和绑定关系。
            </>
          }
          footnote="单击取消不会发送请求"
          confirmLabel="删除服务器配置"
          pending={busy}
          error={error}
          onCancel={() => {
            setDeleteFor(null);
            setError(null);
          }}
          onConfirm={() => void confirmArchive()}
        />
      ) : null}
    </div>
  );
}
