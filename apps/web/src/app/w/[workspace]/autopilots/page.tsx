"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useParams, useRouter } from "next/navigation";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Autopilot } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useAutopilots, usePlaybooks } from "@/lib/hooks/platform";
import { formatDateTime } from "@/lib/issues";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

const resultLabels: Record<string, string> = {
  skipped_quota: "配额超限，已跳过",
};

export default function AutopilotsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const router = useRouter();
  const me = useMe();
  const autopilots = useAutopilots(slug);
  const playbooks = usePlaybooks(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [editorOpen, setEditorOpen] = useState(false);
  const [name, setName] = useState("");
  const [cron, setCron] = useState("0 9 * * 1-5");
  const [timezone, setTimezone] = useState("UTC");
  const [playbookID, setPlaybookID] = useState("");
  const [enabled, setEnabled] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  function openCreate() {
    setName("");
    setCron("0 9 * * 1-5");
    setTimezone("UTC");
    setPlaybookID("");
    setEnabled(true);
    setError(null);
    setEditorOpen(true);
  }

  async function create() {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(`/api/workspaces/${encodeURIComponent(slug)}/autopilots`, {
        method: "POST",
        body: {
          name,
          cron,
          timezone,
          playbook_id: playbookID,
          enabled,
        },
      });
      await queryClient.invalidateQueries({ queryKey: ["autopilots", slug] });
      setEditorOpen(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function setAutopilotEnabled(autopilot: Autopilot, value: boolean) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/autopilots/${encodeURIComponent(autopilot.id)}`,
        { method: "PATCH", body: { enabled: value } },
      );
      await queryClient.invalidateQueries({ queryKey: ["autopilots", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "操作失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function runNow(autopilot: Autopilot) {
    setBusy(true);
    setError(null);
    try {
      const detail = await apiFetch<{ issue: { id: string } }>(
        `/api/workspaces/${encodeURIComponent(slug)}/autopilots/${encodeURIComponent(autopilot.id)}/run`,
        { method: "POST" },
      );
      await queryClient.invalidateQueries({ queryKey: ["autopilots", slug] });
      router.push(`/w/${slug}/issues/${detail.issue.id}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "运行失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function remove(autopilot: Autopilot) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/autopilots/${encodeURIComponent(autopilot.id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["autopilots", slug] });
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
            <span className="hp-title-reveal">自动派发。</span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            按 cron
            定时把路线模板派发成任务。配额超限时跳过本次，不会重试，也不会产生失败任务。
          </p>
        </div>
        {canManage ? (
          <button
            type="button"
            className={buttonPrimaryClass}
            onClick={openCreate}
          >
            新建自动派发
          </button>
        ) : null}
      </div>

      {error && !editorOpen ? <FormError>{error}</FormError> : null}

      {editorOpen ? (
        <section className="mt-6 rounded-[24px] bg-paper-raised p-6">
          <h2 className="font-display text-xl font-semibold">新建自动派发</h2>
          <div className="mt-4 grid gap-3 sm:grid-cols-2">
            <div>
              <label
                htmlFor="autopilot-name"
                className="block text-sm font-medium"
              >
                名称
              </label>
              <input
                id="autopilot-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                maxLength={120}
                className={inputClass}
              />
            </div>
            <div>
              <label
                htmlFor="autopilot-playbook"
                className="block text-sm font-medium"
              >
                路线模板
              </label>
              <select
                id="autopilot-playbook"
                value={playbookID}
                onChange={(event) => setPlaybookID(event.target.value)}
                className={inputClass}
              >
                <option value="">选择模板</option>
                {(playbooks.data?.playbooks ?? []).map((playbook) => (
                  <option key={playbook.id} value={playbook.id}>
                    {playbook.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label
                htmlFor="autopilot-cron"
                className="block text-sm font-medium"
              >
                Cron（分 时 日 月 周）
              </label>
              <input
                id="autopilot-cron"
                value={cron}
                onChange={(event) => setCron(event.target.value)}
                className={inputClass}
                placeholder="0 9 * * 1-5"
              />
            </div>
            <div>
              <label
                htmlFor="autopilot-timezone"
                className="block text-sm font-medium"
              >
                时区
              </label>
              <input
                id="autopilot-timezone"
                value={timezone}
                onChange={(event) => setTimezone(event.target.value)}
                className={inputClass}
                placeholder="UTC 或 Asia/Shanghai"
              />
            </div>
          </div>
          <label className="mt-3 flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={enabled}
              onChange={(event) => setEnabled(event.target.checked)}
            />
            创建后立即启用
          </label>
          {error ? <FormError>{error}</FormError> : null}
          <div className="mt-4 flex gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={
                busy ||
                name.trim() === "" ||
                playbookID === "" ||
                cron.trim() === ""
              }
              onClick={create}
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

      <section className="mt-7">
        {autopilots.isPending ? (
          <div className="grid gap-4 md:grid-cols-2" aria-busy="true">
            <div className="h-32 animate-pulse rounded-lg bg-line/40" />
            <div className="h-32 animate-pulse rounded-lg bg-line/40" />
          </div>
        ) : autopilots.isError ? (
          <div className="rounded-lg border border-line bg-paper-raised p-6">
            <p className="text-ink-muted">自动派发加载失败。</p>
            <button
              type="button"
              onClick={() => autopilots.refetch()}
              className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
            >
              重试
            </button>
          </div>
        ) : autopilots.data.autopilots.length === 0 ? (
          <div className="rounded-lg border border-dashed border-line p-8 text-center">
            <h2 className="font-display text-xl font-semibold">
              还没有自动派发。
            </h2>
            <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-ink-muted">
              先保存一个路线模板，再用 cron 定时派发。
            </p>
          </div>
        ) : (
          <ul className="space-y-2.5">
            {autopilots.data.autopilots.map((autopilot) => (
              <li
                key={autopilot.id}
                className="rounded-[18px] bg-paper-raised p-5"
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <h2 className="text-[16px] font-semibold tracking-[-0.01em]">
                      {autopilot.name}
                    </h2>
                    <p className="mt-1 text-[13px] text-ink-muted">
                      {autopilot.playbook_name || "模板已删除"} ·{" "}
                      <span className="font-mono">{autopilot.cron}</span> ·{" "}
                      {autopilot.timezone}
                    </p>
                  </div>
                  <span
                    className={
                      autopilot.enabled
                        ? "rounded-full bg-success-soft px-2.5 py-1 text-[11px] font-semibold text-leaf"
                        : "rounded-full bg-paper-deep px-2.5 py-1 text-[11px] font-semibold text-ink-muted"
                    }
                  >
                    {autopilot.enabled ? "已启用" : "已暂停"}
                  </span>
                </div>
                <dl className="mt-3 grid gap-1 text-[13px] text-ink-muted">
                  <div className="flex justify-between gap-2">
                    <dt>下次运行</dt>
                    <dd>{formatDateTime(autopilot.next_run_at)}</dd>
                  </div>
                  <div className="flex justify-between gap-2">
                    <dt>上次运行</dt>
                    <dd>{formatDateTime(autopilot.last_run_at)}</dd>
                  </div>
                  <div className="flex justify-between gap-2">
                    <dt>最近结果</dt>
                    <dd>
                      {resultLabels[autopilot.last_result] ??
                        autopilot.last_result ??
                        "—"}
                    </dd>
                  </div>
                </dl>
                {canManage ? (
                  <div className="mt-3 flex flex-wrap gap-3 text-sm">
                    <button
                      type="button"
                      className={buttonSecondaryClass}
                      disabled={busy}
                      onClick={() =>
                        setAutopilotEnabled(autopilot, !autopilot.enabled)
                      }
                    >
                      {autopilot.enabled ? "暂停" : "启用"}
                    </button>
                    <button
                      type="button"
                      className="font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
                      disabled={busy}
                      onClick={() => runNow(autopilot)}
                    >
                      立即运行
                    </button>
                    <button
                      type="button"
                      className="font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-danger"
                      disabled={busy}
                      onClick={() => remove(autopilot)}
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
