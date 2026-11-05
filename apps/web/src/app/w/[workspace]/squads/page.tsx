"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Agent, Member, Squad } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useSquads } from "@/lib/hooks/platform";
import { useAgents, useMembers } from "@/lib/hooks/workspace-data";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

export default function SquadsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const squads = useSquads(slug);
  const members = useMembers(slug);
  const agents = useAgents(slug);
  const queryClient = useQueryClient();

  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<Squad | null>(null);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  function openCreate() {
    setEditing(null);
    setName("");
    setDescription("");
    setError(null);
    setDialogOpen(true);
  }

  function openEdit(squad: Squad) {
    setEditing(squad);
    setName(squad.name);
    setDescription(squad.description);
    setError(null);
    setDialogOpen(true);
  }

  async function save() {
    setBusy(true);
    setError(null);
    try {
      const path = editing
        ? `/api/workspaces/${encodeURIComponent(slug)}/squads/${encodeURIComponent(editing.id)}`
        : `/api/workspaces/${encodeURIComponent(slug)}/squads`;
      await apiFetch(path, {
        method: editing ? "PATCH" : "POST",
        body: { name, description },
      });
      await queryClient.invalidateQueries({ queryKey: ["squads", slug] });
      setDialogOpen(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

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

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
            工作区
          </p>
          <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
            小队。
          </h1>
          <p className="mt-2 max-w-2xl leading-relaxed text-ink-muted">
            小队把成员和成员借出的智能体放在一起。派发路线时，成员步骤会交给这位成员借出的智能体。
          </p>
        </div>
        {canManage ? (
          <button
            type="button"
            className={buttonPrimaryClass}
            onClick={openCreate}
          >
            新建小队
          </button>
        ) : null}
      </div>

      {error ? <FormError>{error}</FormError> : null}

      {dialogOpen ? (
        <div className="mt-6 rounded-lg border border-line bg-paper-raised p-5">
          <h2 className="font-display text-xl font-semibold">
            {editing ? "编辑小队" : "新建小队"}
          </h2>
          <div className="mt-4 grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="squad-name" className="block text-sm font-medium">
                小队名称
              </label>
              <input
                id="squad-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                maxLength={80}
                className={inputClass}
              />
            </div>
            <div>
              <label
                htmlFor="squad-description"
                className="block text-sm font-medium"
              >
                说明
              </label>
              <input
                id="squad-description"
                value={description}
                onChange={(event) => setDescription(event.target.value)}
                className={inputClass}
              />
            </div>
          </div>
          <div className="mt-4 flex gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={busy || name.trim() === ""}
              onClick={save}
            >
              保存
            </button>
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setDialogOpen(false)}
            >
              取消
            </button>
          </div>
        </div>
      ) : null}

      <section className="mt-7">
        {squads.isPending || members.isPending || agents.isPending ? (
          <div className="grid gap-4 md:grid-cols-2" aria-busy="true">
            <div className="h-48 animate-pulse rounded-lg bg-line/40" />
            <div className="h-48 animate-pulse rounded-lg bg-line/40" />
          </div>
        ) : squads.isError ? (
          <div className="rounded-lg border border-line bg-paper-raised p-6">
            <p className="text-ink-muted">小队加载失败。</p>
            <button
              type="button"
              onClick={() => squads.refetch()}
              className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
            >
              重试
            </button>
          </div>
        ) : squads.data.squads.length === 0 ? (
          <div className="rounded-lg border border-dashed border-line p-8 text-center">
            <h2 className="font-display text-xl font-semibold">还没有小队。</h2>
            <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-ink-muted">
              先建一个小队，把成员和借出的智能体绑在一起，路线模板才有可用的负责人。
            </p>
          </div>
        ) : (
          <ul className="grid gap-4 lg:grid-cols-2">
            {squads.data.squads.map((squad) => (
              <SquadCard
                key={squad.id}
                squad={squad}
                members={members.data?.members ?? []}
                agents={agents.data?.agents ?? []}
                canManage={canManage}
                busy={busy}
                onEdit={() => openEdit(squad)}
                onDelete={() => remove(squad)}
              />
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

function SquadCard({
  squad,
  members,
  agents,
  canManage,
  busy,
  onEdit,
  onDelete,
}: {
  squad: Squad;
  members: Member[];
  agents: Agent[];
  canManage: boolean;
  busy: boolean;
  onEdit: () => void;
  onDelete: () => void;
}) {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const queryClient = useQueryClient();
  const [editingMembers, setEditingMembers] = useState(false);
  const [draft, setDraft] = useState<Record<string, string>>(() =>
    Object.fromEntries(
      squad.members.map((member) => [member.user_id, member.agent_id ?? ""]),
    ),
  );
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  function toggleMember(userID: string, checked: boolean) {
    setDraft((current) => {
      const next = { ...current };
      if (checked) {
        next[userID] = "";
      } else {
        delete next[userID];
      }
      return next;
    });
  }

  async function saveMembers() {
    setSaving(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/squads/${encodeURIComponent(squad.id)}/members`,
        {
          method: "PUT",
          body: {
            members: Object.entries(draft).map(([userID, agentID]) => ({
              user_id: userID,
              agent_id: agentID || null,
            })),
          },
        },
      );
      await queryClient.invalidateQueries({ queryKey: ["squads", slug] });
      setEditingMembers(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setSaving(false);
    }
  }

  return (
    <li className="rounded-lg border border-line bg-paper-raised p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="font-display text-xl font-semibold">{squad.name}</h2>
          <p className="mt-1 text-sm text-ink-muted">
            {squad.description || "没有写说明。"}
          </p>
        </div>
        <span className="rounded-full border border-line px-2.5 py-1 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
          {squad.members.length} 位成员
        </span>
      </div>

      <ul className="mt-4 space-y-2">
        {squad.members.length === 0 ? (
          <li className="text-sm text-ink-muted">
            还没有成员。编辑成员后，模板里的“小队成员”步骤才能派发。
          </li>
        ) : (
          squad.members.map((member) => (
            <li
              key={member.user_id}
              className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line bg-paper px-3 py-2 text-sm"
            >
              <span>{member.display_name}</span>
              <span
                className={
                  member.agent_name
                    ? "font-mono text-[10px] uppercase tracking-wider text-ink-muted"
                    : "font-mono text-[10px] uppercase tracking-wider text-danger"
                }
              >
                {member.agent_name || "未借出智能体"}
              </span>
            </li>
          ))
        )}
      </ul>

      {error ? <FormError>{error}</FormError> : null}

      {editingMembers ? (
        <div className="mt-4 space-y-2 rounded-md border border-line bg-paper p-3">
          {members.map((member) => {
            const checked = Object.prototype.hasOwnProperty.call(
              draft,
              member.user_id,
            );
            return (
              <div
                key={member.user_id}
                className="flex flex-wrap items-center gap-3 text-sm"
              >
                <label className="flex min-w-40 items-center gap-2">
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={(event) =>
                      toggleMember(member.user_id, event.target.checked)
                    }
                  />
                  {member.display_name}
                </label>
                {checked ? (
                  <label className="flex items-center gap-2 text-xs text-ink-muted">
                    借出
                    <select
                      aria-label={`${member.display_name} 借出的智能体`}
                      value={draft[member.user_id] ?? ""}
                      onChange={(event) =>
                        setDraft((current) => ({
                          ...current,
                          [member.user_id]: event.target.value,
                        }))
                      }
                      className="rounded-md border border-line bg-paper-raised px-2 py-1"
                    >
                      <option value="">暂不借出</option>
                      {agents.map((agent) => (
                        <option key={agent.id} value={agent.id}>
                          {agent.name}
                        </option>
                      ))}
                    </select>
                  </label>
                ) : null}
              </div>
            );
          })}
          <div className="flex gap-2 pt-1">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={saving}
              onClick={saveMembers}
            >
              保存成员
            </button>
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setEditingMembers(false)}
            >
              取消
            </button>
          </div>
        </div>
      ) : null}

      {canManage && !editingMembers ? (
        <div className="mt-4 flex flex-wrap gap-3 text-sm">
          <button
            type="button"
            className="font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
            onClick={() => {
              setDraft(
                Object.fromEntries(
                  squad.members.map((member) => [
                    member.user_id,
                    member.agent_id ?? "",
                  ]),
                ),
              );
              setEditingMembers(true);
            }}
          >
            编辑成员
          </button>
          <button
            type="button"
            className="font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
            onClick={onEdit}
          >
            编辑信息
          </button>
          <button
            type="button"
            className="font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-danger"
            disabled={busy}
            onClick={onDelete}
          >
            删除
          </button>
        </div>
      ) : null}
    </li>
  );
}
