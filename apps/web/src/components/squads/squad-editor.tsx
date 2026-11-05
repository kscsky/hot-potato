"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Agent, Member, Squad } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { usePlaybooks } from "@/lib/hooks/platform";
import { useAgents, useMembers } from "@/lib/hooks/workspace-data";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import { roleLabel } from "@/lib/issues";

type SquadEditorProps = {
  slug: string;
  squad: Squad | null;
};

export function SquadEditor({ slug, squad }: SquadEditorProps) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const me = useMe();
  const members = useMembers(slug);
  const agents = useAgents(slug);
  const playbooks = usePlaybooks(slug);

  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [name, setName] = useState(squad?.name ?? "");
  const [description, setDescription] = useState(squad?.description ?? "");
  const [draft, setDraft] = useState<Record<string, string>>(() =>
    Object.fromEntries(
      (squad?.members ?? []).map((member) => [
        member.user_id,
        member.agent_id ?? "",
      ]),
    ),
  );
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  const savedDraft = useMemo(
    () =>
      Object.fromEntries(
        (squad?.members ?? []).map((member) => [
          member.user_id,
          member.agent_id ?? "",
        ]),
      ),
    [squad],
  );
  const dirty =
    name !== (squad?.name ?? "") ||
    description !== (squad?.description ?? "") ||
    JSON.stringify(draft) !== JSON.stringify(savedDraft);

  const availableAgents = (agents.data?.agents ?? []).filter(
    (agent) => agent.enabled,
  );
  const usedTemplates = (playbooks.data?.playbooks ?? []).filter(
    (playbook) => playbook.squad_id === squad?.id,
  );

  function toggleMember(userId: string, checked: boolean) {
    setDraft((current) => {
      const next = { ...current };
      if (checked) next[userId] = "";
      else delete next[userId];
      return next;
    });
  }

  async function save() {
    setBusy(true);
    setError(null);
    try {
      let squadId = squad?.id;
      if (squad) {
        await apiFetch(
          `/api/workspaces/${encodeURIComponent(slug)}/squads/${encodeURIComponent(squad.id)}`,
          { method: "PATCH", body: { name, description } },
        );
      } else {
        const created = await apiFetch<Squad>(
          `/api/workspaces/${encodeURIComponent(slug)}/squads`,
          { method: "POST", body: { name, description } },
        );
        squadId = created.id;
      }
      if (!squadId) throw new Error("missing squad id");
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/squads/${encodeURIComponent(squadId)}/members`,
        {
          method: "PUT",
          body: {
            members: Object.entries(draft).map(([userId, agentId]) => ({
              user_id: userId,
              agent_id: agentId || null,
            })),
          },
        },
      );
      await queryClient.invalidateQueries({ queryKey: ["squads", slug] });
      router.push(`/w/${slug}/squads`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
      setBusy(false);
    }
  }

  async function remove() {
    if (!squad) return;
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/squads/${encodeURIComponent(squad.id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["squads", slug] });
      router.push(`/w/${slug}/squads`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "删除失败，请重试。");
      setBusy(false);
    }
  }

  const readonly = !canManage;

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <div className="flex flex-wrap items-center gap-2 text-[13px] text-ink-muted">
            <Link
              href={`/w/${slug}/squads`}
              className="hover:text-ember-strong"
            >
              小队
            </Link>
            <span className="text-[#a0afb4]">/</span>
            <span>{squad ? "编辑" : "新建"}</span>
          </div>
          <h1 className="mt-3 max-w-[900px] overflow-hidden font-display text-[clamp(32px,3.6vw,44px)] font-medium leading-[1.12] tracking-[-0.04em]">
            <span className="hp-title-reveal">
              {squad ? squad.name : "新建小队"}
            </span>
          </h1>
          <p className="mt-3 max-w-[680px] text-base leading-[1.65] text-ink-muted">
            勾选加入小队的成员，再决定每位成员借出哪台智能体。模板里的「小队成员」步骤会派给借出的那台。
          </p>
        </div>
        <Link href={`/w/${slug}/squads`} className={buttonSecondaryClass}>
          返回小队
        </Link>
      </div>

      {readonly ? (
        <div className="mt-5 flex items-start gap-2.5 rounded-[12px] bg-warning-soft px-4 py-3 text-sm leading-relaxed text-[#664c25]">
          <span aria-hidden="true" className="font-semibold">
            !
          </span>
          <span>
            <strong>
              你是「{roleLabel(membership?.role)}」，这个小队对你只读。
            </strong>{" "}
            可以查看成员和借出关系；修改需要所有者或管理员。
          </span>
        </div>
      ) : null}

      {dirty && !readonly ? (
        <div className="mt-5 flex flex-wrap items-center justify-between gap-2 rounded-[12px] bg-warning-soft px-4 py-3 text-sm text-[#664c25]">
          <span>
            <strong>有未保存的修改。</strong>{" "}
            保存后，下一次派发才会使用新的成员和借出关系。
          </span>
          <span className="rounded-full bg-paper-raised/60 px-2.5 py-1 text-[12px] font-medium">
            未保存
          </span>
        </div>
      ) : null}

      {error ? <FormError>{error}</FormError> : null}

      <div className="mt-5 grid gap-4 xl:grid-cols-[minmax(0,1fr)_330px]">
        <div>
          <section className="rounded-[18px] bg-paper-raised p-5">
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-base font-semibold">小队信息</h2>
              <span className="text-[13px] text-ink-muted">SQUAD</span>
            </div>
            <div className="mt-4 grid gap-4 sm:grid-cols-2">
              <div>
                <label
                  htmlFor="squad-name"
                  className="block text-[13px] font-semibold"
                >
                  小队名称
                </label>
                <input
                  id="squad-name"
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                  maxLength={80}
                  disabled={readonly}
                  className={inputClass}
                />
              </div>
              <div>
                <label
                  htmlFor="squad-description"
                  className="block text-[13px] font-semibold"
                >
                  说明
                </label>
                <input
                  id="squad-description"
                  value={description}
                  onChange={(event) => setDescription(event.target.value)}
                  disabled={readonly}
                  className={inputClass}
                />
              </div>
            </div>
          </section>

          <section className="mt-4 rounded-[18px] bg-paper-raised p-5">
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-base font-semibold">成员与借出的智能体</h2>
              <span className="text-[13px] text-ink-muted">
                {Object.keys(draft).length} /{" "}
                {members.data?.members.length ?? 0} 位成员
              </span>
            </div>
            <p className="mt-1.5 text-[13px] leading-relaxed text-ink-muted">
              「暂不借出」的成员仍能接到人工步骤；只有借出智能体的成员才能承接「小队成员」自动步骤。
            </p>

            <div className="mt-4 grid gap-2">
              {(members.data?.members ?? []).map((member) => (
                <MemberEditRow
                  key={member.user_id}
                  member={member}
                  checked={Object.prototype.hasOwnProperty.call(
                    draft,
                    member.user_id,
                  )}
                  agentId={draft[member.user_id] ?? ""}
                  agents={availableAgents}
                  readonly={readonly}
                  onToggle={(checked) => toggleMember(member.user_id, checked)}
                  onAgent={(agentId) =>
                    setDraft((current) => ({
                      ...current,
                      [member.user_id]: agentId,
                    }))
                  }
                />
              ))}
            </div>

            {members.isPending || agents.isPending ? (
              <p className="mt-3 text-sm text-ink-muted">
                正在读取成员与智能体…
              </p>
            ) : null}

            {!readonly ? (
              <div className="mt-5 flex flex-wrap items-center gap-2 border-t border-line pt-4">
                <button
                  type="button"
                  className={buttonPrimaryClass}
                  disabled={busy || name.trim() === ""}
                  onClick={() => void save()}
                >
                  {busy ? "正在保存…" : squad ? "保存成员" : "创建小队"}
                </button>
                <Link
                  href={`/w/${slug}/squads`}
                  className={buttonSecondaryClass}
                >
                  取消
                </Link>
                <span className="flex-1" />
                {squad ? (
                  confirmDelete ? (
                    <span className="flex items-center gap-2 text-[13px]">
                      <button
                        type="button"
                        className="font-semibold text-danger hover:underline"
                        disabled={busy}
                        onClick={() => void remove()}
                      >
                        确认删除
                      </button>
                      <button
                        type="button"
                        className="text-ink-muted hover:text-ink"
                        onClick={() => setConfirmDelete(false)}
                      >
                        取消
                      </button>
                    </span>
                  ) : (
                    <button
                      type="button"
                      className="text-[13px] font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-danger"
                      onClick={() => setConfirmDelete(true)}
                    >
                      删除小队
                    </button>
                  )
                ) : null}
              </div>
            ) : null}
          </section>
        </div>

        <aside className="flex flex-col gap-3">
          <section className="rounded-[18px] bg-paper-raised p-5">
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-base font-semibold">绑定关系</h2>
              <span className="text-[13px] text-ink-muted">IN USE</span>
            </div>
            <div className="mt-3 h-1.5 rounded-full bg-paper-deep" />
            <div className="mt-2">
              <div className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-sm">
                <span className="text-ink-muted">使用这个小队的模板</span>
                <span className="text-[13px]">{usedTemplates.length} 个</span>
              </div>
              {usedTemplates.slice(0, 3).map((playbook) => (
                <Link
                  key={playbook.id}
                  href={`/w/${slug}/playbooks/${playbook.id}`}
                  className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px] text-ember-strong last:border-b-0 hover:underline"
                >
                  <span className="truncate">{playbook.name}</span>
                  <span className="shrink-0">v{playbook.version}</span>
                </Link>
              ))}
              {usedTemplates.length === 0 ? (
                <p className="py-2.5 text-[13px] leading-relaxed text-ink-muted">
                  还没有模板绑定这个小队。保存后可以在模板编辑页绑定。
                </p>
              ) : null}
            </div>
          </section>

          <section className="rounded-[18px] bg-paper-raised p-5">
            <h2 className="text-base font-semibold">借出规则</h2>
            <div className="mt-3 h-1.5 rounded-full bg-paper-deep" />
            <p className="mt-3 text-[13px] leading-relaxed text-ink-muted">
              借出只是授权：智能体仍归原成员所有，运行的日志和产物也记在他的运行时上。
            </p>
            <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
              小队解散或移除成员时，进行中的回合不受影响；从下一次派发开始生效。
            </p>
          </section>
        </aside>
      </div>
    </div>
  );
}

function MemberEditRow({
  member,
  checked,
  agentId,
  agents,
  readonly,
  onToggle,
  onAgent,
}: {
  member: Member;
  checked: boolean;
  agentId: string;
  agents: Agent[];
  readonly: boolean;
  onToggle: (checked: boolean) => void;
  onAgent: (agentId: string) => void;
}) {
  const selectedAgent = agents.find((agent) => agent.id === agentId);
  const hint = !checked
    ? agents.length > 0
      ? "未加入小队。"
      : "未加入小队，也没有智能体。"
    : !selectedAgent
      ? agents.length > 0
        ? `已加入，暂不借出智能体。`
        : "这位成员没有可借出的智能体，只能承接人工步骤。"
      : !selectedAgent.runtime_online
        ? `已加入，借出：${selectedAgent.name}；运行时离线，派发前建议换一台。`
        : `已加入，借出：${selectedAgent.name}${selectedAgent.runtime_name ? ` · ${selectedAgent.runtime_name}` : ""}`;

  return (
    <div className="grid items-center gap-3 rounded-[10px] bg-paper-deep px-3.5 py-3 sm:grid-cols-[auto_minmax(0,1fr)_minmax(180px,240px)]">
      <label className="flex items-center gap-2.5 text-[15px] font-semibold">
        <input
          type="checkbox"
          checked={checked}
          disabled={readonly}
          onChange={(event) => onToggle(event.target.checked)}
          className="h-[18px] w-[18px] accent-ember"
        />
        <HolderAvatar kind="member" label={member.display_name} size="sm" />
        {member.display_name}
        <span className="text-[13px] font-normal text-ink-muted">
          {roleLabel(member.role)}
        </span>
      </label>
      <span className="text-[13px] leading-relaxed text-ink-muted">{hint}</span>
      <select
        aria-label={`${member.display_name} 借出的智能体`}
        value={agentId}
        disabled={readonly || !checked}
        onChange={(event) => onAgent(event.target.value)}
        className={`${inputClass} mt-0 min-h-[38px] py-1.5 text-[13px]`}
      >
        <option value="">暂不借出</option>
        {agents.map((agent) => (
          <option key={agent.id} value={agent.id}>
            {agent.name}
            {agent.runtime_name
              ? ` · ${agent.runtime_name}`
              : " · 未绑定运行时"}
          </option>
        ))}
      </select>
    </div>
  );
}
