"use client";

import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type {
  CreateTriggerEndpointResponse,
  TriggerEndpoint,
} from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useDashboardIssues, useAgents } from "@/lib/hooks/workspace-data";
import { useTriggers } from "@/lib/hooks/platform-v2";
import { usePlaybooks } from "@/lib/hooks/platform";
import { formatDateTime } from "@/lib/issues";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import {
  Card,
  CardHead,
  CopyButton,
  EmptyState,
  ErrorState,
  InlineError,
  LoadingBlock,
  PageHeader,
  PermissionNotice,
  Pill,
  SecretOnce,
} from "@/components/ui/platform";

type TriggerDraft = {
  name: string;
  issueId: string;
  agentId: string;
  promptTemplate: string;
  intent: "answer" | "promote_turn" | "create_issue";
  playbookId: string;
};

const emptyDraft: TriggerDraft = {
  name: "",
  issueId: "",
  agentId: "",
  promptTemplate: "",
  intent: "answer",
  playbookId: "",
};

const intentCopy: Record<TriggerDraft["intent"], string> = {
  answer: "只写一条智能体评论，不改路线。",
  promote_turn:
    "当前回合必须由成员待处理；Agent 输出会成为待审核交接。不会自动批准。",
  create_issue: "用路线模板创建新任务，外部消息正文作为任务说明。",
};

export default function TriggersPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const triggers = useTriggers(slug);
  const issues = useDashboardIssues(slug);
  const agents = useAgents(slug);
  const playbooks = usePlaybooks(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [createOpen, setCreateOpen] = useState(false);
  const [draft, setDraft] = useState<TriggerDraft>(emptyDraft);
  const [created, setCreated] = useState<CreateTriggerEndpointResponse | null>(
    null,
  );
  const [editing, setEditing] = useState<TriggerEndpoint | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const issueTitles = new Map(
    (issues.data?.issues ?? []).map((issue) => [issue.id, issue.title]),
  );
  const agentNames = new Map(
    (agents.data?.agents ?? []).map((agent) => [agent.id, agent.name]),
  );

  async function create() {
    setBusy(true);
    setError(null);
    try {
      const response = await apiFetch<CreateTriggerEndpointResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/trigger-endpoints`,
        {
          method: "POST",
          body: {
            name: draft.name,
            issue_id: draft.issueId,
            agent_id: draft.agentId,
            prompt_template: draft.promptTemplate,
            intent: draft.intent,
            playbook_id:
              draft.intent === "create_issue" ? draft.playbookId : undefined,
          },
        },
      );
      setCreated(response);
      setCreateOpen(false);
      setDraft(emptyDraft);
      await queryClient.invalidateQueries({ queryKey: ["triggers", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "创建失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function updateEndpoint(
    endpoint: TriggerEndpoint,
    patch: Record<string, unknown>,
  ) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/trigger-endpoints/${encodeURIComponent(endpoint.id)}`,
        { method: "PATCH", body: patch },
      );
      await queryClient.invalidateQueries({ queryKey: ["triggers", slug] });
      setEditing(null);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "修改失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function revoke(endpoint: TriggerEndpoint) {
    if (!window.confirm(`撤销「${endpoint.name}」？外部系统会立即失效。`))
      return;
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/trigger-endpoints/${encodeURIComponent(endpoint.id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["triggers", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "撤销失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  if (triggers.isPending) {
    return (
      <div>
        <PageHeader title="外部触发。" subtitle="加载完成前不显示半截列表。" />
        <LoadingBlock rows={3} label="正在加载，不会闪烁或显示半截内容。" />
      </div>
    );
  }

  return (
    <div className="hp-rise">
      <PageHeader
        title="外部触发。"
        subtitle="给外部系统一个带签名的地址，POST 一下就发起一次智能体调用。token 只在创建时展示一次。"
        actions={
          canManage ? (
            <button
              type="button"
              className={buttonPrimaryClass}
              onClick={() => {
                setCreateOpen(true);
                setError(null);
              }}
            >
              新建端点
            </button>
          ) : null
        }
      />

      {!canManage ? (
        <PermissionNotice>
          触发端点只对工作区所有者和管理员可见。你可以查看任务和智能体，但创建、启停和撤销需要管理权限。
        </PermissionNotice>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}

      {created ? (
        <Card className="mt-5 max-w-[720px]">
          <CardHead title="端点已创建" meta="ONE-TIME TOKEN" />
          <div className="mt-4">
            <SecretOnce
              token={created.token}
              copy="把 token 抄进外部系统；离开本页后只能看到前缀。"
              onDone={() => setCreated(null)}
            />
          </div>
          <div className="mt-4 flex flex-wrap gap-2">
            <Pill tone="info">{created.endpoint.name}</Pill>
            <Pill>{created.endpoint.agent_name || "智能体"}</Pill>
          </div>
        </Card>
      ) : null}

      {createOpen ? (
        <Card className="mt-5 max-w-[760px]">
          <CardHead title="新建触发端点" meta="NEW" />
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <label className="block text-[13px] font-semibold sm:col-span-2">
              名称
              <input
                value={draft.name}
                onChange={(event) =>
                  setDraft({ ...draft, name: event.target.value })
                }
                placeholder="例如：CI 发布流水线"
                className={inputClass}
              />
            </label>
            <label className="block text-[13px] font-semibold">
              绑定任务
              <select
                value={draft.issueId}
                onChange={(event) =>
                  setDraft({ ...draft, issueId: event.target.value })
                }
                className={inputClass}
              >
                <option value="">选择任务</option>
                {(issues.data?.issues ?? []).map((issue) => (
                  <option key={issue.id} value={issue.id}>
                    {issue.title}
                  </option>
                ))}
              </select>
            </label>
            <label className="block text-[13px] font-semibold">
              绑定智能体
              <select
                value={draft.agentId}
                onChange={(event) =>
                  setDraft({ ...draft, agentId: event.target.value })
                }
                className={inputClass}
              >
                <option value="">选择智能体</option>
                {(agents.data?.agents ?? []).map((agent) => (
                  <option key={agent.id} value={agent.id}>
                    {agent.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="block text-[13px] font-semibold">
              触发之后
              <select
                value={draft.intent}
                onChange={(event) =>
                  setDraft({
                    ...draft,
                    intent: event.target.value as TriggerDraft["intent"],
                  })
                }
                className={inputClass}
              >
                <option value="answer">只回答，不改路线</option>
                <option value="promote_turn">接手当前回合（待审核）</option>
                <option value="create_issue">按模板新建任务</option>
              </select>
            </label>
            {draft.intent === "create_issue" ? (
              <label className="block text-[13px] font-semibold">
                路线模板
                <select
                  value={draft.playbookId}
                  onChange={(event) =>
                    setDraft({ ...draft, playbookId: event.target.value })
                  }
                  className={inputClass}
                >
                  <option value="">选择模板</option>
                  {(playbooks.data?.playbooks ?? []).map((playbook) => (
                    <option key={playbook.id} value={playbook.id}>
                      {playbook.name} · v{playbook.version}
                    </option>
                  ))}
                </select>
              </label>
            ) : (
              <div className="hidden sm:block" aria-hidden="true" />
            )}
            <p className="text-[12px] leading-relaxed text-ink-muted sm:col-span-2">
              {intentCopy[draft.intent]}
            </p>
            <label className="block text-[13px] font-semibold sm:col-span-2">
              指令模板
              <textarea
                value={draft.promptTemplate}
                onChange={(event) =>
                  setDraft({ ...draft, promptTemplate: event.target.value })
                }
                rows={3}
                placeholder="可选。用 {{text}} 插入外部请求的 text。"
                className={inputClass}
              />
            </label>
          </div>
          <div className="mt-4 flex flex-wrap gap-2.5">
            <button
              type="button"
              onClick={create}
              disabled={
                busy ||
                !draft.name.trim() ||
                !draft.issueId ||
                !draft.agentId ||
                (draft.intent === "create_issue" && !draft.playbookId)
              }
              className={buttonPrimaryClass}
            >
              {busy ? "创建中…" : "创建并生成 token"}
            </button>
            <button
              type="button"
              onClick={() => setCreateOpen(false)}
              className={buttonGhostClass}
            >
              取消
            </button>
          </div>
        </Card>
      ) : null}

      <div className="mt-6">
        {triggers.isError ? (
          <ErrorState
            error={triggers.error}
            onRetry={() => triggers.refetch()}
          />
        ) : (triggers.data?.endpoints ?? []).length === 0 ? (
          <EmptyState
            icon="⌁"
            title="还没有触发端点。"
            copy="为外部系统生成一个带签名的地址，它就能按需发起一次智能体调用。"
            action={
              canManage ? (
                <button
                  type="button"
                  className={buttonPrimaryClass}
                  onClick={() => setCreateOpen(true)}
                >
                  新建第一个端点
                </button>
              ) : undefined
            }
          />
        ) : (
          <div className="overflow-hidden rounded-[18px] bg-paper-raised">
            <div className="flex items-center justify-between px-5 pb-2 pt-[18px]">
              <h2 className="text-base font-semibold">触发端点</h2>
              <span className="text-[13px] text-ink-muted">
                {triggers.data?.endpoints.length} 个
              </span>
            </div>
            <ul className="px-2.5 pb-2.5">
              {triggers.data?.endpoints.map((endpoint) => (
                <li
                  key={endpoint.id}
                  className="flex flex-wrap items-center gap-3 rounded-[12px] px-3 py-3.5 hover:bg-paper"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <strong className="text-[15px]">{endpoint.name}</strong>
                      <Pill
                        tone={
                          endpoint.revoked_at
                            ? "muted"
                            : endpoint.enabled
                              ? "ok"
                              : "warn"
                        }
                      >
                        {endpoint.revoked_at
                          ? "已撤销"
                          : endpoint.enabled
                            ? "启用"
                            : "已暂停"}
                      </Pill>
                      <Pill tone="info">
                        {endpoint.intent === "promote_turn"
                          ? "接手回合"
                          : endpoint.intent === "create_issue"
                            ? "新建任务"
                            : "只回答"}
                      </Pill>
                    </div>
                    <p className="mt-1 text-[12px] text-ink-muted">
                      <code className="font-mono">{endpoint.token_prefix}</code>
                      {" · "}
                      {issueTitles.get(endpoint.issue_id) ?? "已解绑任务"}
                      {" · "}
                      {endpoint.agent_name ||
                        agentNames.get(endpoint.agent_id) ||
                        "智能体"}
                    </p>
                    {endpoint.prompt_template ? (
                      <p className="mt-1 line-clamp-1 text-[12px] text-ink-muted">
                        模板：{endpoint.prompt_template}
                      </p>
                    ) : null}
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-[12px] text-ink-muted">
                      创建于 {formatDateTime(endpoint.created_at)}
                    </span>
                    {canManage && !endpoint.revoked_at ? (
                      <>
                        <button
                          type="button"
                          className={buttonSecondaryClass}
                          onClick={() => {
                            setEditing(endpoint);
                            setError(null);
                          }}
                        >
                          编辑
                        </button>
                        <button
                          type="button"
                          className={buttonGhostClass}
                          onClick={() =>
                            updateEndpoint(endpoint, {
                              enabled: !endpoint.enabled,
                            })
                          }
                          disabled={busy}
                        >
                          {endpoint.enabled ? "暂停" : "启用"}
                        </button>
                        <button
                          type="button"
                          className="text-[12px] font-semibold text-danger hover:underline disabled:opacity-50"
                          onClick={() => revoke(endpoint)}
                          disabled={busy}
                        >
                          撤销
                        </button>
                      </>
                    ) : null}
                  </div>

                  {editing?.id === endpoint.id ? (
                    <EditTriggerForm
                      endpoint={endpoint}
                      busy={busy}
                      onCancel={() => setEditing(null)}
                      onSave={(patch) => updateEndpoint(endpoint, patch)}
                    />
                  ) : null}
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>

      <Card className="mt-4">
        <CardHead title="调用方式" meta="SIGNED POST" />
        <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
          用创建时返回的 token 对 <code>timestamp + &quot;.&quot; + body</code>{" "}
          做 HMAC-SHA256，放进 <code>X-HotPotato-Signature</code>。时间戳超过 5
          分钟会被拒绝。
        </p>
        <pre className="mt-3 overflow-x-auto rounded-[12px] bg-slate p-4 text-[12px] leading-relaxed text-[#dce9eb]">
          <code>{`curl -X POST \\
  "$HP_API/api/triggers/<endpoint-id>" \\
  -H "X-HotPotato-Timestamp: $(date +%s)" \\
  -H "X-HotPotato-Signature: v1=<hex hmac>" \\
  -H "Content-Type: application/json" \\
  -d '{"text":"nightly 构建失败","idempotency_key":"ci-123"}'`}</code>
        </pre>
        <div className="mt-3">
          <CopyButton
            value={`curl -X POST "$HP_API/api/triggers/<endpoint-id>" -H "X-HotPotato-Timestamp: <ts>" -H "X-HotPotato-Signature: v1=<hex>" -H "Content-Type: application/json" -d '{"text":"..."}'`}
            label="复制调用模板"
          />
        </div>
      </Card>
    </div>
  );
}

function EditTriggerForm({
  endpoint,
  busy,
  onCancel,
  onSave,
}: {
  endpoint: TriggerEndpoint;
  busy: boolean;
  onCancel: () => void;
  onSave: (patch: Record<string, unknown>) => void;
}) {
  const [name, setName] = useState(endpoint.name);
  const [template, setTemplate] = useState(endpoint.prompt_template);
  return (
    <div className="mt-2 w-full rounded-[12px] bg-paper p-3">
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="block text-[13px] font-semibold">
          名称
          <input
            value={name}
            onChange={(event) => setName(event.target.value)}
            className={inputClass}
          />
        </label>
        <label className="block text-[13px] font-semibold">
          指令模板
          <input
            value={template}
            onChange={(event) => setTemplate(event.target.value)}
            className={inputClass}
          />
        </label>
      </div>
      <div className="mt-3 flex gap-2">
        <button
          type="button"
          onClick={() => onSave({ name, prompt_template: template })}
          disabled={busy || !name.trim()}
          className={buttonPrimaryClass}
        >
          保存
        </button>
        <button type="button" onClick={onCancel} className={buttonGhostClass}>
          取消
        </button>
      </div>
      <InlineError>
        端点绑定的任务和智能体在创建后固定；需要改组合请新建端点。
      </InlineError>
    </div>
  );
}
