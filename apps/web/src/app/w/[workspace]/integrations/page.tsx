"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { IntegrationEndpoint } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useIntegrations } from "@/lib/hooks/platform";
import { formatDateTime } from "@/lib/issues";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

const eventLabels: Record<string, string> = {
  "issue.completed": "任务完成",
  "run.failed": "运行失败",
  "turn.waiting": "回合停住",
  "comment.created": "新评论",
};

const allEvents = Object.keys(eventLabels);

type CreateResponse = {
  endpoint: IntegrationEndpoint;
  secret: string;
};

export default function IntegrationsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const integrations = useIntegrations(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [editorOpen, setEditorOpen] = useState(false);
  const [kind, setKind] = useState<"webhook" | "slack">("webhook");
  const [url, setUrl] = useState("");
  const [events, setEvents] = useState<string[]>(["issue.completed"]);
  const [secret, setSecret] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  function openCreate() {
    setKind("webhook");
    setUrl("");
    setEvents(["issue.completed"]);
    setSecret(null);
    setError(null);
    setEditorOpen(true);
  }

  function toggleEvent(event: string, checked: boolean) {
    setEvents((current) =>
      checked
        ? [...current.filter((item) => item !== event), event]
        : current.filter((item) => item !== event),
    );
  }

  async function create() {
    setBusy(true);
    setError(null);
    try {
      const created = await apiFetch<CreateResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/integrations`,
        { method: "POST", body: { kind, url, events, enabled: true } },
      );
      setSecret(created.secret);
      await queryClient.invalidateQueries({ queryKey: ["integrations", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function toggleEnabled(endpoint: IntegrationEndpoint) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/integrations/${encodeURIComponent(endpoint.id)}`,
        { method: "PATCH", body: { enabled: !endpoint.enabled } },
      );
      await queryClient.invalidateQueries({ queryKey: ["integrations", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "操作失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function remove(endpoint: IntegrationEndpoint) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/integrations/${encodeURIComponent(endpoint.id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["integrations", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "删除失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">出站通知。</span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            Slack Incoming Webhook 或通用
            Webhook。载荷只包含任务标题、链接、状态和等待原因，不含正文、日志或令牌。
          </p>
        </div>
        {canManage ? (
          <button
            type="button"
            className={buttonPrimaryClass}
            onClick={openCreate}
          >
            新建端点
          </button>
        ) : null}
      </div>

      {error && !editorOpen ? <FormError>{error}</FormError> : null}

      {editorOpen ? (
        <section className="mt-6 rounded-[24px] bg-paper-raised p-6">
          <h2 className="font-display text-xl font-semibold">新建端点</h2>
          <div className="mt-4 grid gap-3 sm:grid-cols-2">
            <div>
              <label
                htmlFor="integration-kind"
                className="block text-sm font-medium"
              >
                类型
              </label>
              <select
                id="integration-kind"
                value={kind}
                onChange={(event) =>
                  setKind(event.target.value === "slack" ? "slack" : "webhook")
                }
                className={inputClass}
              >
                <option value="webhook">通用 Webhook（HMAC 签名）</option>
                <option value="slack">Slack Incoming Webhook</option>
              </select>
            </div>
            <div>
              <label
                htmlFor="integration-url"
                className="block text-sm font-medium"
              >
                URL
              </label>
              <input
                id="integration-url"
                value={url}
                onChange={(event) => setUrl(event.target.value)}
                placeholder="https://hooks.slack.com/services/…"
                className={inputClass}
              />
            </div>
          </div>
          <fieldset className="mt-4">
            <legend className="text-sm font-medium">订阅事件</legend>
            <div className="mt-2 flex flex-wrap gap-4 text-sm">
              {allEvents.map((event) => (
                <label key={event} className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={events.includes(event)}
                    onChange={(changeEvent) =>
                      toggleEvent(event, changeEvent.target.checked)
                    }
                  />
                  {eventLabels[event]}
                </label>
              ))}
            </div>
          </fieldset>
          {secret ? (
            <div className="mt-4 rounded-md border border-leaf/40 bg-leaf/10 p-3">
              <p className="text-sm font-medium">
                端点已保存。签名密钥只展示这一次：
              </p>
              <code className="mt-1 block break-all font-mono text-xs">
                {secret}
              </code>
            </div>
          ) : null}
          {error ? <FormError>{error}</FormError> : null}
          <div className="mt-4 flex gap-2">
            {secret ? (
              <button
                type="button"
                className={buttonPrimaryClass}
                onClick={() => {
                  setEditorOpen(false);
                  setSecret(null);
                }}
              >
                完成
              </button>
            ) : (
              <button
                type="button"
                className={buttonPrimaryClass}
                disabled={busy || url.trim() === "" || events.length === 0}
                onClick={create}
              >
                保存端点
              </button>
            )}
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

      <section className="mt-7">
        {integrations.isPending ? (
          <div className="grid gap-4 md:grid-cols-2" aria-busy="true">
            <div className="h-32 animate-pulse rounded-lg bg-line/40" />
            <div className="h-32 animate-pulse rounded-lg bg-line/40" />
          </div>
        ) : integrations.isError ? (
          <div className="rounded-lg border border-line bg-paper-raised p-6">
            <p className="text-ink-muted">集成加载失败。</p>
            <button
              type="button"
              onClick={() => integrations.refetch()}
              className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
            >
              重试
            </button>
          </div>
        ) : integrations.data.endpoints.length === 0 ? (
          <div className="rounded-lg border border-dashed border-line p-8 text-center">
            <h2 className="font-display text-xl font-semibold">
              还没有出站端点。
            </h2>
            <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-ink-muted">
              配置一个 Slack 或 Webhook
              地址，任务完成、运行失败等事件会推送到那里。
            </p>
          </div>
        ) : (
          <ul className="space-y-2.5">
            {integrations.data.endpoints.map((endpoint) => (
              <li
                key={endpoint.id}
                className="rounded-[18px] bg-paper-raised p-5"
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <h2 className="text-[16px] font-semibold tracking-[-0.01em]">
                      {endpoint.kind === "slack"
                        ? "Slack 机器人"
                        : "通用 Webhook"}
                    </h2>
                    <p className="mt-1 break-all font-mono text-[12px] text-ink-muted">
                      {endpoint.url}
                    </p>
                  </div>
                  <span
                    className={
                      endpoint.enabled
                        ? "rounded-full bg-success-soft px-2.5 py-1 text-[11px] font-semibold text-leaf"
                        : "rounded-full bg-paper-deep px-2.5 py-1 text-[11px] font-semibold text-ink-muted"
                    }
                  >
                    {endpoint.enabled ? "已启用" : "已停用"}
                  </span>
                </div>
                <div className="mt-3 flex flex-wrap gap-1.5">
                  {endpoint.events.map((event) => (
                    <span
                      key={event}
                      className="rounded-full bg-teal-soft px-2.5 py-1 text-[11px] font-medium text-ember-strong"
                    >
                      {eventLabels[event] ?? event}
                    </span>
                  ))}
                </div>
                <p
                  className={`mt-2 text-[12px] ${
                    endpoint.last_delivery_state === "failed"
                      ? "text-danger"
                      : "text-ink-muted"
                  }`}
                >
                  {endpoint.last_delivery_at
                    ? `最近投递 ${formatDateTime(endpoint.last_delivery_at)} · ${
                        endpoint.last_delivery_state === "sent"
                          ? "成功"
                          : endpoint.last_delivery_state === "failed"
                            ? `失败${endpoint.last_delivery_error ? `（${endpoint.last_delivery_error}）` : ""}`
                            : "待重试"
                      }`
                    : "还没有投递记录"}
                </p>
                {canManage ? (
                  <div className="mt-3 flex gap-3 text-[12px]">
                    <button
                      type="button"
                      className="font-semibold text-ink hover:text-ember-strong disabled:opacity-60"
                      disabled={busy}
                      onClick={() => toggleEnabled(endpoint)}
                    >
                      {endpoint.enabled ? "停用" : "启用"}
                    </button>
                    <button
                      type="button"
                      className="font-semibold text-danger hover:underline disabled:opacity-60"
                      disabled={busy}
                      onClick={() => remove(endpoint)}
                    >
                      删除
                    </button>
                  </div>
                ) : null}
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
