"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Agent, IssueDetail, Member } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useAgents, useMembers } from "@/lib/hooks/workspace-data";
import { useRepositories } from "@/lib/hooks/platform";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
  TextField,
} from "@/components/ui/form";

type Row = {
  key: string;
  holder: string;
  title: string;
  brief: string;
};

let rowCounter = 0;
function nextKey(): string {
  rowCounter += 1;
  return `row-${rowCounter}`;
}

function holderKind(holder: string): "member" | "agent" {
  return holder.startsWith("member:") ? "member" : "agent";
}

function buildInitialRows(person: string | undefined, agents: Agent[]): Row[] {
  const rows: Row[] = [];
  const first = agents[0];
  const second = agents[1] ?? agents[0];

  if (first) {
    rows.push({
      key: "initial-0",
      holder: `agent:${first.id}`,
      title: "起草第一棒",
      brief: "明确方向，把风险摆到台面上。",
    });
  }
  if (person) {
    rows.push({
      key: "initial-1",
      holder: `member:${person}`,
      title: "审核与定向",
      brief: "在最后一棒前检查关键假设。",
    });
  }
  if (second) {
    rows.push({
      key: "initial-2",
      holder: `agent:${second.id}`,
      title: "收尾交付",
      brief: "带着已确认的上下文交付最终结果。",
    });
  }
  if (rows.length === 0) {
    rows.push({
      key: "initial-0",
      holder: "agent:",
      title: "第一棒",
      brief: "",
    });
  }
  return rows;
}

export default function NewIssuePage() {
  const params = useParams<{ workspace: string }>();
  const router = useRouter();
  const slug = params.workspace;
  const me = useMe();
  const members = useMembers(slug);
  const agents = useAgents(slug);
  const repositories = useRepositories(slug);

  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [repositoryID, setRepositoryID] = useState("");
  const [draftRows, setDraftRows] = useState<Row[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);

  const membersData = members.data?.members ?? [];
  const enabledAgents = (agents.data?.agents ?? []).filter(
    (agent) => agent.enabled,
  );
  const meId = me.data?.user.id;
  const loadingRoster = me.isPending || members.isPending || agents.isPending;

  const initialRows = buildInitialRows(
    meId ?? membersData[0]?.user_id,
    enabledAgents,
  );
  const rows = draftRows ?? initialRows;

  function updateRow(key: string, patch: Partial<Row>) {
    setDraftRows((current) =>
      (current ?? initialRows).map((row) =>
        row.key === key ? { ...row, ...patch } : row,
      ),
    );
  }

  function addRow(kind: "member" | "agent") {
    const person = meId ?? membersData[0]?.user_id;
    const firstAgent = enabledAgents[0];
    const holder =
      kind === "member"
        ? person
          ? `member:${person}`
          : ""
        : firstAgent
          ? `agent:${firstAgent.id}`
          : "agent:";
    if (kind === "member" && !holder) return;
    setDraftRows([
      ...(draftRows ?? initialRows),
      { key: nextKey(), holder, title: "", brief: "" },
    ]);
  }

  function removeRow(key: string) {
    const current = draftRows ?? initialRows;
    if (current.length <= 1) return;
    setDraftRows(current.filter((row) => row.key !== key));
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (loadingRoster) return;

    const nextFieldErrors: Record<string, string> = {};
    if (title.trim() === "") {
      nextFieldErrors.title = "请填写标题。";
    }
    rows.forEach((row, index) => {
      const kind = holderKind(row.holder);
      const holderId = row.holder.slice(row.holder.indexOf(":") + 1);
      if (kind === "member" && holderId === "") {
        nextFieldErrors[`turns[${index}].holder_id`] = "请选择一位成员。";
      }
    });
    if (Object.keys(nextFieldErrors).length > 0) {
      setFieldErrors(nextFieldErrors);
      setError(null);
      return;
    }

    setPending(true);
    setError(null);
    setFieldErrors({});

    try {
      const turns = rows.map((row) => {
        const separator = row.holder.indexOf(":");
        return {
          holder_kind: row.holder.slice(0, separator),
          holder_id: row.holder.slice(separator + 1),
          title: row.title.trim(),
          brief: row.brief.trim(),
        };
      });
      const detail = await apiFetch<IssueDetail>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues`,
        {
          method: "POST",
          body: {
            title,
            description,
            repository_id: repositoryID || undefined,
            turns,
          },
        },
      );
      router.push(`/w/${slug}/issues/${detail.issue.id}`);
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
        setFieldErrors(err.fields);
      } else {
        setError("出了点问题，请重试。");
      }
      setPending(false);
    }
  }

  const options = [
    ...membersData.map((member) => ({
      value: `member:${member.user_id}`,
      label: member.display_name,
    })),
    ...enabledAgents.map((agent) => ({
      value: `agent:${agent.id}`,
      label: `${agent.name} · 智能体`,
    })),
    { value: "agent:", label: "不绑定智能体" },
  ];

  return (
    <div className="hp-rise">
      <nav aria-label="面包屑" className="text-[13px] text-ink-muted">
        <Link
          href={`/w/${slug}/issues`}
          className="hover:text-ink"
        >
          ← 全部任务
        </Link>
      </nav>

      <header className="mt-4">
        <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
          <span className="hp-title-reveal">发起一条接力。</span>
        </h1>
        <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
          先给工作起名，再排好回合。成员交棒时必须写摘要；智能体的产出先进入审核，路线才会前进。
        </p>
      </header>

      {!agents.isPending && enabledAgents.length === 0 ? (
        <div className="mt-5 rounded-md border border-butter/60 bg-butter/15 p-4 text-sm">
          <p className="font-medium">还没有启用的智能体。</p>
          <p className="mt-1 text-ink-muted">
            你仍然可以排一条纯成员路线，或者先{" "}
            <Link
              href={`/w/${slug}/agents`}
              className="font-medium underline decoration-line underline-offset-4 hover:decoration-potato"
            >
              添加一个智能体
            </Link>
            。
          </p>
        </div>
      ) : null}

      <form className="mt-6 space-y-6" onSubmit={onSubmit} noValidate>
        <section className="rounded-[24px] bg-paper-raised p-6">
          <div className="grid gap-4 sm:grid-cols-2">
            <TextField
              id="issue-title"
              name="title"
              label="任务标题"
              value={title}
              onChange={(event) => setTitle(event.target.value)}
              error={fieldErrors.title}
              placeholder="发布 Q3 报告"
              required
              className="sm:col-span-2"
            />
            <div className="sm:col-span-2">
              <label
                htmlFor="issue-description"
                className="block text-sm font-medium"
              >
                说明{" "}
                <span className="font-normal text-ink-muted">（可选）</span>
              </label>
              <textarea
                id="issue-description"
                rows={3}
                value={description}
                onChange={(event) => setDescription(event.target.value)}
                className={inputClass}
                placeholder="这条路线是为什么服务的？"
              />
            </div>
            <div className="sm:col-span-2">
              <label
                htmlFor="issue-repository"
                className="block text-sm font-medium"
              >
                仓库{" "}
                <span className="font-normal text-ink-muted">（可选）</span>
              </label>
              <select
                id="issue-repository"
                value={repositoryID}
                onChange={(event) => setRepositoryID(event.target.value)}
                className={inputClass}
              >
                <option value="">不绑定仓库</option>
                {(repositories.data?.repositories ?? [])
                  .filter((repository) => !repository.archived_at)
                  .map((repository) => (
                    <option key={repository.id} value={repository.id}>
                      {repository.name} · {repository.execution_mode}
                    </option>
                  ))}
              </select>
              <p className="mt-1.5 text-xs text-ink-muted">
                绑定后，这一棒会在仓库 worktree 中执行，产出分支和 diff。
              </p>
            </div>
          </div>
        </section>

        <section className="rounded-[24px] bg-paper-raised p-6">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="font-display text-xl font-semibold">路线</h2>
              <p className="mt-1 text-sm text-ink-muted">
                回合按顺序执行，只有第一棒会立刻激活。
              </p>
            </div>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                className={buttonSecondaryClass}
                onClick={() => addRow("member")}
              >
                + 成员回合
              </button>
              <button
                type="button"
                className={buttonSecondaryClass}
                onClick={() => addRow("agent")}
              >
                + 智能体回合
              </button>
            </div>
          </div>

          {fieldErrors.turns ? (
            <p className="mt-3 text-sm text-danger">{fieldErrors.turns}</p>
          ) : null}

          {loadingRoster ? (
            <p className="mt-4 text-sm text-ink-muted">正在加载成员与智能体…</p>
          ) : (
            <ol className="mt-4 space-y-3">
              {rows.map((row, index) => {
                const kind = holderKind(row.holder);
                const rowError = Object.entries(fieldErrors).find(([key]) =>
                  key.startsWith(`turns[${index}]`),
                )?.[1];
                const holderId = row.holder.slice(row.holder.indexOf(":") + 1);
                const holderLabel =
                  kind === "agent"
                    ? enabledAgents.find(
                        (agent: Agent) => agent.id === holderId,
                      )?.name
                    : membersData.find(
                        (member: Member) => member.user_id === holderId,
                      )?.display_name;
                return (
                  <li
                    key={row.key}
                    className="rounded-[14px] bg-paper p-4"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <span className="font-mono text-[11px] uppercase tracking-[0.12em] text-ink-muted">
                          第 {index + 1} 棒
                        </span>
                        <span className="rounded-full border border-line px-2 py-0.5 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                          {kind === "agent" ? "智能体" : "成员"}
                        </span>
                      </div>
                      <button
                        type="button"
                        onClick={() => removeRow(row.key)}
                        disabled={rows.length <= 1}
                        className="text-xs font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-danger disabled:opacity-40"
                      >
                        移除
                      </button>
                    </div>

                    <div className="mt-3 grid gap-3 sm:grid-cols-[220px_minmax(0,1fr)]">
                      <div>
                        <label
                          htmlFor={`holder-${row.key}`}
                          className="block text-sm font-medium"
                        >
                          承接人
                        </label>
                        <select
                          id={`holder-${row.key}`}
                          value={row.holder}
                          onChange={(event) =>
                            updateRow(row.key, { holder: event.target.value })
                          }
                          className={inputClass}
                        >
                          {options.map((option) => (
                            <option key={option.value} value={option.value}>
                              {option.label}
                            </option>
                          ))}
                        </select>
                        <div className="mt-2 flex items-center gap-2">
                          <HolderAvatar
                            kind={kind}
                            label={holderLabel ?? "未绑定"}
                            color={
                              kind === "agent"
                                ? enabledAgents.find(
                                    (agent) => agent.id === holderId,
                                  )?.color
                                : undefined
                            }
                            size="sm"
                          />
                          <span className="text-xs text-ink-muted">
                            {holderLabel ?? "还没绑定承接人"}
                          </span>
                        </div>
                      </div>

                      <div className="space-y-3">
                        <TextField
                          id={`turn-title-${row.key}`}
                          label="回合标题（可选）"
                          value={row.title}
                          onChange={(event) =>
                            updateRow(row.key, { title: event.target.value })
                          }
                          placeholder={`第 ${index + 1} 棒`}
                        />
                        <div>
                          <label
                            htmlFor={`turn-brief-${row.key}`}
                            className="block text-sm font-medium"
                          >
                            本棒说明（可选）
                          </label>
                          <textarea
                            id={`turn-brief-${row.key}`}
                            rows={2}
                            value={row.brief}
                            onChange={(event) =>
                              updateRow(row.key, { brief: event.target.value })
                            }
                            className={inputClass}
                            placeholder="承接人开始前需要知道什么？"
                          />
                        </div>
                      </div>
                    </div>

                    {rowError ? (
                      <p className="mt-2 text-sm text-danger">{rowError}</p>
                    ) : null}
                  </li>
                );
              })}
            </ol>
          )}
        </section>

        {error ? <FormError>{error}</FormError> : null}

        <div className="flex flex-wrap items-center gap-3">
          <button
            type="submit"
            className={buttonPrimaryClass}
            disabled={pending || loadingRoster}
          >
            {pending ? "正在发起接力…" : "创建任务"}
          </button>
          <Link
            href={`/w/${slug}/issues`}
            className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
          >
            取消
          </Link>
        </div>
      </form>
    </div>
  );
}
