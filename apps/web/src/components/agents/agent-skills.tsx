"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { SkillsResponse } from "@/lib/api/types";
import { useAgentSkills, useSkills } from "@/lib/hooks/platform";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
} from "@/components/ui/form";

type AgentSkillsProps = {
  slug: string;
  agentId: string;
  canManage: boolean;
};

export function AgentSkills({ slug, agentId, canManage }: AgentSkillsProps) {
  const bound = useAgentSkills(slug, agentId);
  const [open, setOpen] = useState(false);
  const skills = bound.data?.skills ?? [];

  return (
    <div className="mt-3">
      <div className="flex flex-wrap items-center gap-1.5">
        {skills.length === 0 ? (
          <span className="rounded-full bg-paper-deep px-2.5 py-1 text-[11px] font-medium text-ink-muted">
            未绑定技能
          </span>
        ) : (
          skills.map((skill) => (
            <span
              key={skill.id}
              className="rounded-full bg-teal-soft px-2.5 py-1 text-[11px] font-medium text-ember-strong"
            >
              {skill.name}
            </span>
          ))
        )}
        <button
          type="button"
          onClick={() => setOpen((value) => !value)}
          aria-expanded={open}
          className="ml-auto text-[12px] font-semibold text-ink-muted hover:text-ink"
        >
          {open ? "收起" : canManage ? "管理技能" : "查看技能"}
        </button>
      </div>
      {open ? (
        <AgentSkillsEditor
          slug={slug}
          agentId={agentId}
          canManage={canManage}
        />
      ) : null}
    </div>
  );
}

function AgentSkillsEditor({ slug, agentId, canManage }: AgentSkillsProps) {
  const queryClient = useQueryClient();
  const skills = useSkills(slug);
  const bound = useAgentSkills(slug, agentId);
  const [selected, setSelected] = useState<string[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const current =
    selected ?? (bound.data?.skills ?? []).map((skill) => skill.id);

  function toggle(skillID: string, checked: boolean) {
    setSelected(
      checked
        ? [...current.filter((id) => id !== skillID), skillID]
        : current.filter((id) => id !== skillID),
    );
  }

  async function save() {
    setBusy(true);
    setError(null);
    try {
      await apiFetch<SkillsResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/agents/${encodeURIComponent(agentId)}/skills`,
        { method: "PUT", body: { skill_ids: current } },
      );
      await queryClient.invalidateQueries({
        queryKey: ["agent-skills", slug, agentId],
      });
      setSelected(null);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  const activeSkills = (skills.data?.skills ?? []).filter(
    (skill) => !skill.archived_at,
  );

  return (
    <div className="mt-2 rounded-[12px] bg-paper p-3">
      {activeSkills.length === 0 ? (
        <p className="text-[13px] text-ink-muted">
          还没有可用技能。先在工作区的“技能”页面创建。
        </p>
      ) : (
        <ul className="space-y-1.5 text-[13px]">
          {activeSkills.map((skill) => (
            <li key={skill.id}>
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={current.includes(skill.id)}
                  disabled={!canManage}
                  onChange={(event) => toggle(skill.id, event.target.checked)}
                />
                {skill.name}
              </label>
            </li>
          ))}
        </ul>
      )}
      {error ? <FormError>{error}</FormError> : null}
      {canManage ? (
        <div className="mt-3 flex gap-2">
          <button
            type="button"
            className={buttonPrimaryClass}
            disabled={busy || bound.isPending}
            onClick={save}
          >
            保存绑定
          </button>
          <button
            type="button"
            className={buttonSecondaryClass}
            onClick={() => setSelected(null)}
          >
            重置
          </button>
        </div>
      ) : null}
    </div>
  );
}
