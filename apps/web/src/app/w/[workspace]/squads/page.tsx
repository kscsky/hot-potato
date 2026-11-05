"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Agent, Squad } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useSquads } from "@/lib/hooks/platform";
import { useAgents } from "@/lib/hooks/workspace-data";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
} from "@/components/ui/form";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import { roleLabel } from "@/lib/issues";

export default function SquadsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const squads = useSquads(slug);
  const agents = useAgents(slug);
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  async function remove(squad: Squad) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/squads/${encodeURIComponent(squad.id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["squads", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "删除失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  const agentMap = new Map<string, Agent>(
    (agents.data?.agents ?? []).map((agent) => [agent.id, agent]),
  );
  const list = squads.data?.squads ?? [];

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">谁和谁一起跑。</span>
          </h1>
          <p className="mt-3.5 max-w-[680px] text-base leading-[1.65] text-ink-muted">
            小队把成员和成员借出的智能体放在一起。派发路线时，「小队成员」步骤会交给这位成员借出的智能体。
          </p>
        </div>
        {canManage ? (
          <Link href={`/w/${slug}/squads/new`} className={buttonPrimaryClass}>
            新建小队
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
              你是「{roleLabel(membership.role)}」，不能修改小队。
            </strong>{" "}
            可以查看成员和借出关系；新建、编辑和删除需要所有者或管理员。
          </span>
        </div>
      ) : null}

      {error ? <FormError>{error}</FormError> : null}

      {squads.isError ? (
        <div className="mt-6 rounded-[18px] bg-paper-raised p-6">
          <h2 className="text-lg font-semibold">小队加载失败。</h2>
          <p className="mt-1 text-sm text-ink-muted">
            小队列表暂时没有取回来。已派发路线里的绑定关系不受影响。
          </p>
          <button
            type="button"
            className={`${buttonPrimaryClass} mt-4`}
            onClick={() => squads.refetch()}
          >
            重新加载
          </button>
        </div>
      ) : squads.isPending ? (
        <div className="mt-6 grid gap-4 lg:grid-cols-2" aria-busy="true">
          <div className="h-[260px] animate-pulse rounded-[18px] bg-paper-raised" />
          <div className="h-[260px] animate-pulse rounded-[18px] bg-paper-raised" />
          <p className="text-[13px] text-ink-muted">
            正在读取小队与成员，不会闪烁或显示半截内容。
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
              <circle cx="9" cy="8" r="3" />
              <path d="M3.5 20a5.5 5.5 0 0 1 11 0" />
              <path d="M16 4.5a3 3 0 0 1 0 7" />
              <path d="M17.5 14.8a5.5 5.5 0 0 1 3 5.2" />
            </svg>
          </span>
          <h2 className="mt-5 font-display text-2xl font-medium tracking-[-0.03em]">
            还没有小队。
          </h2>
          <p className="mt-2 max-w-[470px] text-base leading-[1.65] text-ink-muted">
            先建一个小队，把成员和借出的智能体绑在一起，路线模板里的「小队成员」步骤才有可派发的人。
          </p>
          <div className="mt-6 flex flex-wrap justify-center gap-2">
            {canManage ? (
              <Link
                href={`/w/${slug}/squads/new`}
                className={buttonPrimaryClass}
              >
                新建小队
              </Link>
            ) : null}
            <Link
              href={`/w/${slug}/playbooks`}
              className={buttonSecondaryClass}
            >
              先看看路线模板
            </Link>
          </div>
        </div>
      ) : (
        <ul className="mt-6 grid gap-4 lg:grid-cols-2">
          {list.map((squad) => (
            <SquadCard
              key={squad.id}
              squad={squad}
              agentMap={agentMap}
              slug={slug}
              canManage={canManage}
              busy={busy}
              onDelete={() => void remove(squad)}
            />
          ))}
          <li className="flex flex-col rounded-[18px] bg-paper-raised p-5">
            <h2 className="text-base font-semibold">还有别的协作组合？</h2>
            <p className="mt-1.5 text-[13px] leading-relaxed text-ink-muted">
              按事情分组，不按部门。一个成员可以出现在多个小队里，借出的智能体也可以不同。
            </p>
            <div className="mt-auto pt-4">
              <Link
                href={
                  canManage ? `/w/${slug}/squads/new` : `/w/${slug}/members`
                }
                className={buttonSecondaryClass}
              >
                {canManage ? "新建小队" : "查看成员"}
              </Link>
            </div>
          </li>
        </ul>
      )}
    </div>
  );
}

function SquadCard({
  squad,
  agentMap,
  slug,
  canManage,
  busy,
  onDelete,
}: {
  squad: Squad;
  agentMap: Map<string, Agent>;
  slug: string;
  canManage: boolean;
  busy: boolean;
  onDelete: () => void;
}) {
  const [confirming, setConfirming] = useState(false);

  return (
    <li className="rounded-[18px] bg-paper-raised p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="text-base font-semibold">{squad.name}</h2>
          <p className="mt-1 text-[13px] leading-relaxed text-ink-muted">
            {squad.description || "没有写说明。"}
          </p>
        </div>
        <span className="rounded-full bg-paper-deep px-2.5 py-1 text-[13px] text-ink-muted">
          {squad.members.length} 位成员
        </span>
      </div>

      <ul className="mt-4 grid gap-2">
        {squad.members.length === 0 ? (
          <li className="py-2 text-[13px] text-ink-muted">
            还没有成员。编辑成员后，模板里的「小队成员」步骤才能派发。
          </li>
        ) : (
          squad.members.map((member) => {
            const agent = member.agent_id
              ? agentMap.get(member.agent_id)
              : undefined;
            const warn =
              !member.agent_id ||
              !agent ||
              !agent.enabled ||
              !agent.runtime_online;
            const agentLabel = !member.agent_id
              ? "未借出智能体"
              : !agent
                ? "智能体已删除"
                : !agent.enabled
                  ? `${agent.name} · 已停用`
                  : !agent.runtime_online
                    ? `${agent.name} · ${agent.runtime_name || "运行时"} 离线`
                    : `${agent.name}${agent.runtime_name ? ` · ${agent.runtime_name}` : ""}`;
            return (
              <li
                key={member.user_id}
                className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] bg-paper-deep px-3.5 py-2.5"
              >
                <span className="flex min-w-0 items-center gap-2.5 text-[13px] font-semibold">
                  <HolderAvatar
                    kind="member"
                    label={member.display_name}
                    size="sm"
                  />
                  {member.display_name}
                </span>
                <span
                  className={`flex items-center gap-1.5 text-right text-[13px] ${
                    warn ? "text-danger" : "text-ember-strong"
                  }`}
                >
                  <span
                    className={`h-[7px] w-[7px] rounded-full ${
                      warn ? "bg-[#e47a71]" : "bg-[#55ad88]"
                    }`}
                  />
                  {agentLabel}
                </span>
              </li>
            );
          })
        )}
      </ul>

      {canManage ? (
        <div className="mt-4 flex flex-wrap items-center gap-4 text-[13px]">
          <Link
            href={`/w/${slug}/squads/${squad.id}`}
            className="font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
          >
            编辑成员
          </Link>
          <Link
            href={`/w/${slug}/squads/${squad.id}`}
            className="font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
          >
            编辑信息
          </Link>
          {confirming ? (
            <span className="flex items-center gap-2">
              <button
                type="button"
                className="font-semibold text-danger hover:underline"
                disabled={busy}
                onClick={onDelete}
              >
                确认删除
              </button>
              <button
                type="button"
                className="text-ink-muted hover:text-ink"
                onClick={() => setConfirming(false)}
              >
                取消
              </button>
            </span>
          ) : (
            <button
              type="button"
              className="font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-danger"
              disabled={busy}
              onClick={() => setConfirming(true)}
            >
              删除
            </button>
          )}
        </div>
      ) : null}
    </li>
  );
}
