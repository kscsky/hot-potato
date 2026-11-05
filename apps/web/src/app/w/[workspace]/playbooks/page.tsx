"use client";

import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Playbook } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { usePlaybooks, useSquads } from "@/lib/hooks/platform";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
} from "@/components/ui/form";
import { roleLabel } from "@/lib/issues";

const darkInputClass =
  "mt-1.5 min-h-[44px] w-full rounded-[10px] border-0 bg-slate-raised px-3.5 py-2.5 text-[15px] text-white placeholder:text-[#8ea3a9] focus:outline-none";

export default function PlaybooksPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const router = useRouter();
  const searchParams = useSearchParams();
  const me = useMe();
  const playbooks = usePlaybooks(slug);
  const squads = useSquads(slug);
  const queryClient = useQueryClient();

  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const list = playbooks.data?.playbooks ?? [];
  const initialDispatchId = searchParams.get("dispatch");
  const [dispatchId, setDispatchId] = useState<string | null>(
    initialDispatchId,
  );
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [squadId, setSquadId] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [confirmingDelete, setConfirmingDelete] = useState<string | null>(null);

  const dispatchTarget =
    list.find((playbook) => playbook.id === dispatchId) ?? null;

  function openDispatch(playbook: Playbook) {
    setDispatchId(playbook.id);
    setTitle(playbook.name);
    setDescription("");
    setSquadId("");
    setError(null);
  }

  function closeDispatch() {
    setDispatchId(null);
    setError(null);
    router.replace(`/w/${slug}/playbooks`);
  }

  async function dispatch() {
    if (!dispatchTarget) return;
    const issueTitle = title.trim() || dispatchTarget.name;
    setBusy(true);
    setError(null);
    try {
      const detail = await apiFetch<{ issue: { id: string } }>(
        `/api/workspaces/${encodeURIComponent(slug)}/playbooks/${encodeURIComponent(dispatchTarget.id)}/dispatch`,
        {
          method: "POST",
          body: {
            title: issueTitle,
            description,
            squad_id: squadId || null,
          },
        },
      );
      await queryClient.invalidateQueries({ queryKey: ["issues", slug] });
      router.push(`/w/${slug}/issues/${detail.issue.id}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "派发失败，请重试。");
      setBusy(false);
    }
  }

  async function remove(playbook: Playbook) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/playbooks/${encodeURIComponent(playbook.id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["playbooks", slug] });
      setConfirmingDelete(null);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "删除失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">跑过的路，存成模板。</span>
          </h1>
          <p className="mt-3.5 max-w-[680px] text-base leading-[1.65] text-ink-muted">
            派发时把模板复制成任务的回合；之后改模板不会影响已经派发的任务。
          </p>
        </div>
        {canManage ? (
          <Link
            href={`/w/${slug}/playbooks/new`}
            className={buttonPrimaryClass}
          >
            新建模板
          </Link>
        ) : null}
      </div>

      {!canManage && membership ? (
        <div className="mt-5 flex items-start gap-2.5 rounded-[12px] bg-warning-soft px-4 py-3 text-sm leading-relaxed text-[#664c25]">
          <span aria-hidden="true" className="font-semibold">
            !
          </span>
          <span>
            <strong>
              你是「{roleLabel(membership.role)}」，不能修改模板。
            </strong>{" "}
            可以查看步骤和绑定关系；新建、编辑、删除和派发需要所有者或管理员。
          </span>
        </div>
      ) : null}

      {error && !dispatchTarget ? <FormError>{error}</FormError> : null}

      {dispatchTarget ? (
        <section className="mt-6 rounded-[20px] bg-slate p-6 text-white">
          <h2 className="font-display text-2xl font-medium tracking-[-0.03em]">
            派发「{dispatchTarget.name}」。
          </h2>
          <p className="mt-2 max-w-2xl text-sm leading-relaxed text-[#b7c8cd]">
            模板会复制成一条新任务；标题和说明写进任务，之后改模板不影响它。
          </p>
          <div className="mt-5 grid gap-4 sm:grid-cols-2">
            <div>
              <label
                htmlFor="dispatch-title"
                className="block text-[13px] font-semibold text-[#b4c6cb]"
              >
                任务标题
              </label>
              <input
                id="dispatch-title"
                value={title}
                placeholder={dispatchTarget.name}
                onChange={(event) => setTitle(event.target.value)}
                maxLength={80}
                className={darkInputClass}
              />
            </div>
            <div>
              <label
                htmlFor="dispatch-squad"
                className="block text-[13px] font-semibold text-[#b4c6cb]"
              >
                小队（可选）
              </label>
              <select
                id="dispatch-squad"
                value={squadId}
                onChange={(event) => setSquadId(event.target.value)}
                className={darkInputClass}
              >
                <option value="">
                  使用模板默认
                  {dispatchTarget.squad_name
                    ? `：${dispatchTarget.squad_name}`
                    : ""}
                </option>
                {(squads.data?.squads ?? []).map((squad) => (
                  <option key={squad.id} value={squad.id}>
                    {squad.name}
                  </option>
                ))}
              </select>
            </div>
            <div className="sm:col-span-2">
              <label
                htmlFor="dispatch-description"
                className="block text-[13px] font-semibold text-[#b4c6cb]"
              >
                任务说明
              </label>
              <input
                id="dispatch-description"
                value={description}
                onChange={(event) => setDescription(event.target.value)}
                className={darkInputClass}
              />
              <p className="mt-1.5 text-[13px] text-[#9fb1b7]">
                派发后跳到新任务；第 1 棒会立即激活并通知负责人。
              </p>
            </div>
          </div>
          {error ? <FormError>{error}</FormError> : null}
          <div className="mt-5 flex flex-wrap gap-2">
            <button
              type="button"
              className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-[#b8e0d9] px-4 py-2.5 text-sm font-semibold text-[#153d43] transition-colors hover:bg-[#d2ece7] disabled:opacity-45"
              disabled={busy}
              onClick={() => void dispatch()}
            >
              {busy ? "正在派发…" : "派发任务"}
            </button>
            <button
              type="button"
              className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] px-4 py-2.5 text-sm font-semibold text-[#c2d0d4] hover:bg-slate-raised hover:text-white"
              onClick={closeDispatch}
            >
              取消
            </button>
          </div>
        </section>
      ) : null}

      {playbooks.isError ? (
        <div className="mt-6 rounded-[18px] bg-paper-raised p-6">
          <h2 className="text-lg font-semibold">路线模板加载失败。</h2>
          <p className="mt-1 text-sm text-ink-muted">
            模板列表暂时没有取回来。已派发的任务不受影响，继续按原路线推进。
          </p>
          <button
            type="button"
            className={`${buttonPrimaryClass} mt-4`}
            onClick={() => playbooks.refetch()}
          >
            重新加载
          </button>
        </div>
      ) : playbooks.isPending ? (
        <div className="mt-6 grid gap-4 lg:grid-cols-2" aria-busy="true">
          <div className="h-[280px] animate-pulse rounded-[18px] bg-paper-raised" />
          <div className="h-[280px] animate-pulse rounded-[18px] bg-paper-raised" />
          <p className="text-[13px] text-ink-muted">
            正在读取路线模板，不会闪烁或显示半截内容。
          </p>
        </div>
      ) : list.length === 0 ? (
        <div className="mt-7 flex flex-col items-center rounded-[24px] bg-paper-raised px-6 py-16 text-center">
          <span className="inline-flex h-16 w-16 items-center justify-center rounded-[20px] bg-teal-soft text-ember-strong">
            <svg
              aria-hidden="true"
              viewBox="0 0 24 24"
              className="h-6 w-6"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.7"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d="M4 5h16M4 12h10M4 19h13" />
              <path d="m17 12 3 3-3 3" />
            </svg>
          </span>
          <h2 className="mt-5 font-display text-2xl font-medium tracking-[-0.03em]">
            还没有路线模板。
          </h2>
          <p className="mt-2 max-w-[470px] text-base leading-[1.65] text-ink-muted">
            建一个模板，下一步就能直接派发，不用每次重新配负责人和步骤。
          </p>
          <div className="mt-6 flex flex-wrap justify-center gap-2">
            {canManage ? (
              <Link
                href={`/w/${slug}/playbooks/new`}
                className={buttonPrimaryClass}
              >
                新建模板
              </Link>
            ) : null}
            <Link href={`/w/${slug}/squads`} className={buttonSecondaryClass}>
              先整理小队
            </Link>
          </div>
        </div>
      ) : (
        <ul className="mt-6 grid gap-4 lg:grid-cols-2">
          {list.map((playbook) => (
            <li
              key={playbook.id}
              className="flex flex-col rounded-[18px] bg-paper-raised p-5"
            >
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0">
                  <h2 className="text-base font-semibold">{playbook.name}</h2>
                  <p className="mt-1 text-[13px] leading-relaxed text-ink-muted">
                    {playbook.description || "没有写说明。"}
                  </p>
                </div>
                <span className="rounded-full bg-slate px-2.5 py-1 text-[13px] font-medium text-[#eff7f6]">
                  v{playbook.version}
                </span>
              </div>

              <p className="mt-2 text-[13px] text-ink-muted">
                {playbook.squad_name || "不绑定小队"} ·{" "}
                {playbook.repository_name || "不绑定仓库"} ·{" "}
                {playbook.knowledge_disabled ? "不带记忆" : "带入团队记忆"}
              </p>

              <ol className="mt-3 grid gap-2">
                {playbook.steps.map((step) => (
                  <li
                    key={step.id}
                    className="flex items-baseline gap-2.5 text-sm"
                  >
                    <span className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-paper-deep text-[12px] font-semibold text-ink-muted">
                      {step.position}
                    </span>
                    <span className="min-w-0 flex-1">{step.title}</span>
                    <span className="shrink-0 text-[12px] text-ink-muted">
                      {step.assignee_name}
                      {step.assignee_kind === "agent" ? " · 智能体" : ""}
                      {step.assignee_kind === "squad_member" ? " · 借出" : ""}
                    </span>
                  </li>
                ))}
              </ol>

              <div className="mt-auto flex flex-wrap items-center gap-4 pt-4 text-[13px]">
                {canManage ? (
                  <button
                    type="button"
                    className="inline-flex min-h-[34px] items-center justify-center rounded-[10px] bg-ember px-3.5 py-1.5 text-[13px] font-semibold text-white hover:bg-ember-strong"
                    onClick={() => openDispatch(playbook)}
                  >
                    派发
                  </button>
                ) : null}
                {canManage ? (
                  <Link
                    href={`/w/${slug}/playbooks/${playbook.id}`}
                    className="font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
                  >
                    编辑
                  </Link>
                ) : null}
                {canManage ? (
                  confirmingDelete === playbook.id ? (
                    <span className="flex items-center gap-2">
                      <button
                        type="button"
                        className="font-semibold text-danger hover:underline"
                        disabled={busy}
                        onClick={() => void remove(playbook)}
                      >
                        确认删除
                      </button>
                      <button
                        type="button"
                        className="text-ink-muted hover:text-ink"
                        onClick={() => setConfirmingDelete(null)}
                      >
                        取消
                      </button>
                    </span>
                  ) : (
                    <button
                      type="button"
                      className="font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-danger"
                      disabled={busy}
                      onClick={() => setConfirmingDelete(playbook.id)}
                    >
                      删除
                    </button>
                  )
                ) : null}
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
