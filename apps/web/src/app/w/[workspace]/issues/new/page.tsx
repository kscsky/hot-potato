"use client";

import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Agent, IssueDetail, Member } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useAgents, useMembers } from "@/lib/hooks/workspace-data";
import { useRepositories, useWorkspace } from "@/lib/hooks/platform";
import { useProjects } from "@/lib/hooks/platform-v2";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
  TextField,
} from "@/components/ui/form";
import { NoticeBanner } from "@/components/ui/notice-banner";

type Row = {
  key: string;
  holder: string;
  title: string;
  brief: string;
};

type TemplateStep = {
  kind: "member" | "agent";
  title: string;
  brief: string;
};

type Template = {
  id: string;
  name: string;
  tag: string;
  desc: string;
  title: string;
  description: string;
  steps: TemplateStep[];
};

const templates: Template[] = [
  {
    id: "blank",
    name: "空白任务",
    tag: "从零开始",
    desc: "自己写目标，自己排每一棒。",
    title: "",
    description: "",
    steps: [{ kind: "agent", title: "第一棒", brief: "" }],
  },
  {
    id: "release",
    name: "发布报告",
    tag: "3 棒",
    desc: "起草 → 审核定向 → 收尾交付，带发布与回滚说明。",
    title: "发布 Q3 报告",
    description: "这条路线是为了把 Q3 功能集发布到生产环境并保留回滚路径。",
    steps: [
      {
        kind: "agent",
        title: "起草第一棒",
        brief: "明确方向，把风险摆到台面上。",
      },
      {
        kind: "member",
        title: "审核与定向",
        brief: "在最后一棒前检查关键假设。",
      },
      {
        kind: "agent",
        title: "收尾交付",
        brief: "带着已确认的上下文交付最终结果。",
      },
    ],
  },
  {
    id: "essay",
    name: "分析长文",
    tag: "2 棒",
    desc: "确立方向与结构 → 成稿与审核，适合内容类接力。",
    title: "写一篇分析长文",
    description: "先对齐读者、文体和数据口径，再成稿。",
    steps: [
      {
        kind: "agent",
        title: "确立方向与结构",
        brief: "给出大纲、核心判断和风险清单。",
      },
      {
        kind: "member",
        title: "成稿与审核",
        brief: "按确认的方向完稿并通读校对。",
      },
    ],
  },
  {
    id: "pipeline",
    name: "功能发布流水线",
    tag: "路线模板",
    desc: "实现 → 测试与巡检 → 发布与回滚预案。",
    title: "功能发布流水线",
    description: "从实现到上线的标准三棒，发布棒必须附回滚预案。",
    steps: [
      { kind: "agent", title: "实现", brief: "按需求完成代码改动。" },
      { kind: "agent", title: "测试与巡检", brief: "跑测试并检查关键路径。" },
      {
        kind: "member",
        title: "发布与回滚预案",
        brief: "确认发布步骤和回滚路径后放行。",
      },
    ],
  },
];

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
  return (
    <Suspense
      fallback={<p className="mt-8 text-sm text-ink-muted">正在加载…</p>}
    >
      <NewIssueForm />
    </Suspense>
  );
}

function NewIssueForm() {
  const params = useParams<{ workspace: string }>();
  const router = useRouter();
  const searchParams = useSearchParams();
  const slug = params.workspace;
  const me = useMe();
  const members = useMembers(slug);
  const agents = useAgents(slug);
  const workspace = useWorkspace(slug);
  const repositories = useRepositories(slug);
  const projects = useProjects(slug, "active");

  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const isViewer = membership?.role === "viewer";

  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [projectID, setProjectID] = useState(
    searchParams.get("project_id") ?? "",
  );
  const [repositoryID, setRepositoryID] = useState(
    searchParams.get("repository_id") ?? "",
  );
  const [draftRows, setDraftRows] = useState<Row[] | null>(null);
  const [dragIndex, setDragIndex] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [startMode, setStartMode] = useState<"clarify" | "direct">("clarify");
  const [selectedTemplate, setSelectedTemplate] = useState<string | null>(null);

  useEffect(() => {
    if (error) {
      document
        .getElementById("issue-new-error")
        ?.scrollIntoView({ behavior: "smooth", block: "center" });
    }
  }, [error]);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);

  const membersData = members.data?.members ?? [];
  const enabledAgents = (agents.data?.agents ?? []).filter(
    (agent) => agent.enabled,
  );
  const defaultAgentId = workspace.data?.default_agent_id;
  const orderedAgents = defaultAgentId
    ? [...enabledAgents].sort((a, b) =>
        a.id === defaultAgentId ? -1 : b.id === defaultAgentId ? 1 : 0,
      )
    : enabledAgents;
  const meId = me.data?.user.id;
  const loadingRoster = me.isPending || members.isPending || agents.isPending;

  const initialRows = buildInitialRows(
    meId ?? membersData[0]?.user_id,
    orderedAgents,
  );
  const rows = draftRows ?? initialRows;
  const projectList = projects.data?.projects ?? [];
  const selectedProject = projectList.find(
    (project) => project.id === projectID,
  );
  const effectiveRepositoryID =
    repositoryID || selectedProject?.default_repository_id || "";
  const selectedRepository = (repositories.data?.repositories ?? []).find(
    (repository) => repository.id === effectiveRepositoryID,
  );

  function updateRow(key: string, patch: Partial<Row>) {
    setDraftRows((current) =>
      (current ?? initialRows).map((row) =>
        row.key === key ? { ...row, ...patch } : row,
      ),
    );
  }

  function applyTemplate(template: Template) {
    setSelectedTemplate(template.id);
    setTitle(template.title);
    setDescription(template.description);
    const person = meId ?? membersData[0]?.user_id;
    setDraftRows(
      template.steps.map((step, index) => ({
        key: `tpl-${template.id}-${index}`,
        holder:
          step.kind === "member"
            ? person
              ? `member:${person}`
              : "member:"
            : orderedAgents[0]
              ? `agent:${orderedAgents[0].id}`
              : "agent:",
        title: step.title,
        brief: step.brief,
      })),
    );
  }

  function addRow(kind: "member" | "agent") {
    const person = meId ?? membersData[0]?.user_id;
    const firstAgent = orderedAgents[0];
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

  function moveRow(index: number, direction: -1 | 1) {
    setDraftRows((current) => {
      const source = current ?? initialRows;
      const target = index + direction;
      if (target < 0 || target >= source.length) return source;
      const next = [...source];
      const [row] = next.splice(index, 1);
      next.splice(target, 0, row);
      return next;
    });
  }

  function dropRow(index: number) {
    if (dragIndex === null || dragIndex === index) return;
    setDraftRows((current) => {
      const source = current ?? initialRows;
      const next = [...source];
      const [row] = next.splice(dragIndex, 1);
      next.splice(index, 0, row);
      return next;
    });
    setDragIndex(null);
  }

  function holderLabel(holder: string) {
    const separator = holder.indexOf(":");
    const kind = holder.slice(0, separator);
    const id = holder.slice(separator + 1);
    if (kind === "member") {
      return membersData.find((member: Member) => member.user_id === id)
        ?.display_name;
    }
    if (!id) return "未绑定";
    return enabledAgents.find((agent: Agent) => agent.id === id)?.name;
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (loadingRoster || isViewer) return;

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
      setError("有内容需要修正：请检查标题和每一棒的承接人。");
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
            project_id: projectID || undefined,
            repository_id: effectiveRepositoryID || undefined,
            auto_start: startMode === "direct",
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
    ...membersData.map((member: Member) => ({
      value: `member:${member.user_id}`,
      label: member.display_name,
    })),
    ...enabledAgents.map((agent: Agent) => ({
      value: `agent:${agent.id}`,
      label: `${agent.name} · 智能体`,
    })),
    { value: "agent:", label: "不绑定智能体" },
  ];

  return (
    <div className="hp-rise">
      <nav aria-label="面包屑" className="text-[13px] text-ink-muted">
        <Link href={`/w/${slug}/issues`} className="hover:text-ember-strong">
          ← 全部任务
        </Link>
      </nav>

      <header className="mt-4">
        <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
          <span className="hp-title-reveal">排一条接力。</span>
        </h1>
        <p className="mt-3.5 max-w-[680px] text-base leading-[1.65] text-ink-muted">
          先写清目标，再排每一棒；第一棒会立刻开始，不要等到最后才填承接人。
        </p>
      </header>

      {isViewer ? (
        <NoticeBanner>
          <strong>你是观察者，不能发起接力。</strong>{" "}
          可以查看任务和评论；创建、交棒、审批和派发只读。
        </NoticeBanner>
      ) : null}

      {!agents.isPending && enabledAgents.length === 0 ? (
        <div className="mt-5 rounded-[12px] bg-warning-soft px-4 py-3 text-sm text-warning-ink">
          <p className="font-semibold">还没有启用的智能体。</p>
          <p className="mt-1">
            你仍然可以排一条纯成员路线，或者先{" "}
            <Link
              href={`/w/${slug}/agents`}
              className="font-medium underline underline-offset-4"
            >
              添加一个智能体
            </Link>
            。
          </p>
        </div>
      ) : null}

      {error ? (
        <div id="issue-new-error">
          <FormError>{error}</FormError>
        </div>
      ) : null}

      <form
        className="mt-5 grid gap-4 xl:grid-cols-[minmax(0,1fr)_330px]"
        onSubmit={onSubmit}
        noValidate
      >
        <div>
          <section className="rounded-[18px] bg-paper-raised p-5">
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-base font-semibold">模板</h2>
              <span className="text-[13px] text-ink-muted">省得每次重写</span>
            </div>
            <p className="mt-1 text-[13px] text-ink-muted">
              选一个模板，标题、说明、路线一次填好；填完还能继续改。
            </p>
            <div className="mt-4 grid gap-3 sm:grid-cols-2">
              {templates.map((template) => {
                const active = selectedTemplate === template.id;
                return (
                  <button
                    key={template.id}
                    type="button"
                    onClick={() => applyTemplate(template)}
                    disabled={isViewer}
                    aria-pressed={active}
                    className={`rounded-[14px] border p-3.5 text-left transition-colors ${
                      active
                        ? "border-teal bg-teal-soft"
                        : "border-line bg-paper hover:border-teal/60"
                    } disabled:opacity-50`}
                  >
                    <span className="flex items-center justify-between gap-2">
                      <span className="text-[14px] font-semibold">
                        {template.name}
                      </span>
                      <span
                        className={`rounded-full px-2 py-0.5 text-[11px] ${
                          active
                            ? "bg-teal/15 text-teal-deep"
                            : "bg-paper-deep text-ink-muted"
                        }`}
                      >
                        {template.tag}
                      </span>
                    </span>
                    <span className="mt-1 block text-[12px] leading-[1.6] text-ink-muted">
                      {template.desc}
                    </span>
                  </button>
                );
              })}
            </div>
            <div className="mt-3 text-[13px]">
              <Link
                href={`/w/${slug}/playbooks`}
                className="font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
              >
                团队路线模板库 →
              </Link>
            </div>
          </section>

          <section className="mt-4 rounded-[18px] bg-paper-raised p-5">
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-base font-semibold">任务</h2>
              <span className="text-[13px] text-ink-muted">ISSUE</span>
            </div>
            <div className="mt-4 grid gap-4 sm:grid-cols-2">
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
                  className="block text-[13px] font-semibold"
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
              <div>
                <label
                  htmlFor="issue-project"
                  className="block text-[13px] font-semibold"
                >
                  项目{" "}
                  <span className="font-normal text-ink-muted">（可选）</span>
                </label>
                <select
                  id="issue-project"
                  value={projectID}
                  onChange={(event) => {
                    setProjectID(event.target.value);
                    setRepositoryID("");
                  }}
                  className={inputClass}
                  disabled={isViewer}
                >
                  <option value="">不归属项目</option>
                  {projectList.map((project) => (
                    <option key={project.id} value={project.id}>
                      {project.name}
                    </option>
                  ))}
                </select>
                <p className="mt-1.5 text-[13px] text-ink-muted">
                  归档项目不会出现在这里；选择项目会自动带出默认仓库。
                </p>
              </div>
              <div>
                <label
                  htmlFor="issue-repository"
                  className="block text-[13px] font-semibold"
                >
                  执行位置{" "}
                  <span className="font-normal text-ink-muted">（可选）</span>
                </label>
                <select
                  id="issue-repository"
                  value={effectiveRepositoryID}
                  onChange={(event) => setRepositoryID(event.target.value)}
                  className={inputClass}
                  disabled={isViewer}
                >
                  <option value="">不指定（daemon 工作根目录）</option>
                  {(repositories.data?.repositories ?? []).some(
                    (repository) =>
                      !repository.archived_at && repository.kind !== "workdir",
                  ) ? (
                    <optgroup label="Git 仓库 · 有隔离和 diff">
                      {(repositories.data?.repositories ?? [])
                        .filter(
                          (repository) =>
                            !repository.archived_at &&
                            repository.kind !== "workdir",
                        )
                        .map((repository) => (
                          <option key={repository.id} value={repository.id}>
                            {repository.name} · {repository.execution_mode}
                          </option>
                        ))}
                    </optgroup>
                  ) : null}
                  {(repositories.data?.repositories ?? []).some(
                    (repository) =>
                      !repository.archived_at && repository.kind === "workdir",
                  ) ? (
                    <optgroup label="工作目录 · 直接执行">
                      {(repositories.data?.repositories ?? [])
                        .filter(
                          (repository) =>
                            !repository.archived_at &&
                            repository.kind === "workdir",
                        )
                        .map((repository) => (
                          <option key={repository.id} value={repository.id}>
                            {repository.name}
                          </option>
                        ))}
                    </optgroup>
                  ) : null}
                </select>
                <p className="mt-1.5 text-[13px] text-ink-muted">
                  {selectedRepository?.kind === "workdir"
                    ? "工作目录没有 worktree 隔离和 diff；运行直接读写该目录，交付物路径仍会记录，可跨棒引用。"
                    : "绑定 Git 仓库后，智能体回合会在 worktree 中执行，产出分支和 diff。"}
                </p>
              </div>
            </div>
          </section>

          <section className="mt-4 rounded-[18px] bg-paper-raised p-5">
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-base font-semibold">开始方式</h2>
              <span className="text-[13px] text-ink-muted">创建时定一次</span>
            </div>
            <p className="mt-1 text-[13px] text-ink-muted">
              要不要先澄清在创建时选好，任务详情里就不会再出现「跳过澄清」。
            </p>
            <div
              className="mt-4 grid gap-3 sm:grid-cols-2"
              role="radiogroup"
              aria-label="开始方式"
            >
              <button
                type="button"
                role="radio"
                aria-checked={startMode === "clarify"}
                onClick={() => setStartMode("clarify")}
                disabled={isViewer}
                className={`rounded-[14px] border p-3.5 text-left transition-colors ${
                  startMode === "clarify"
                    ? "border-teal bg-teal-soft"
                    : "border-line bg-paper hover:border-teal/60"
                } disabled:opacity-50`}
              >
                <span className="flex items-center gap-2">
                  <span className="text-[14px] font-semibold">开工前澄清</span>
                  <span className="rounded-full bg-teal/15 px-2 py-0.5 text-[11px] text-teal-deep">
                    默认 · 推荐
                  </span>
                </span>
                <span className="mt-1 block text-[12px] leading-[1.6] text-ink-muted">
                  第 1
                  棒先需求预检：不清楚就摆出结构化问题找你，清楚了给出理解确认单，你确认后才真正执行。适合重要、模糊或第一次做的任务。
                </span>
              </button>
              <button
                type="button"
                role="radio"
                aria-checked={startMode === "direct"}
                onClick={() => setStartMode("direct")}
                disabled={isViewer}
                className={`rounded-[14px] border p-3.5 text-left transition-colors ${
                  startMode === "direct"
                    ? "border-teal bg-teal-soft"
                    : "border-line bg-paper hover:border-teal/60"
                } disabled:opacity-50`}
              >
                <span className="flex items-center gap-2">
                  <span className="text-[14px] font-semibold">直接开工</span>
                </span>
                <span className="mt-1 block text-[12px] leading-[1.6] text-ink-muted">
                  跳过澄清，创建后第 1
                  棒立即执行。适合需求已经很明确、或模板化反复执行的任务——跑歪了可以随时退回重做。
                </span>
              </button>
            </div>
          </section>

          <section className="mt-4 rounded-[18px] bg-paper-raised p-5">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <h2 className="text-base font-semibold">路线</h2>
                <p className="mt-1 text-[13px] text-ink-muted">
                  每一棒都要有人承接；智能体会自动执行，成员只负责审核。
                </p>
              </div>
              <div className="flex flex-wrap gap-2">
                <button
                  type="button"
                  className={buttonSecondaryClass}
                  onClick={() => addRow("member")}
                  disabled={isViewer}
                >
                  + 成员回合
                </button>
                <button
                  type="button"
                  className={buttonSecondaryClass}
                  onClick={() => addRow("agent")}
                  disabled={isViewer}
                >
                  + 智能体回合
                </button>
              </div>
            </div>

            {fieldErrors.turns ? (
              <p className="mt-3 text-sm text-danger">{fieldErrors.turns}</p>
            ) : null}

            {loadingRoster ? (
              <p className="mt-4 text-sm text-ink-muted">
                正在加载成员与智能体…
              </p>
            ) : (
              <ol className="mt-4 grid gap-1.5">
                {rows.map((row, index) => {
                  const kind = holderKind(row.holder);
                  const rowError = Object.entries(fieldErrors).find(([key]) =>
                    key.startsWith(`turns[${index}]`),
                  )?.[1];
                  const holderId = row.holder.slice(
                    row.holder.indexOf(":") + 1,
                  );
                  const label = holderLabel(row.holder);
                  return (
                    <li
                      key={row.key}
                      onDragOver={(event) => {
                        if (!isViewer) event.preventDefault();
                      }}
                      onDrop={() => dropRow(index)}
                      className={`grid gap-3 rounded-[10px] px-3.5 py-3.5 transition-colors sm:grid-cols-[22px_34px_minmax(0,1fr)] ${
                        dragIndex === index
                          ? "bg-teal-soft"
                          : "hover:bg-paper-deep"
                      }`}
                    >
                      <span
                        aria-hidden="true"
                        draggable={!isViewer}
                        onDragStart={() => setDragIndex(index)}
                        onDragEnd={() => setDragIndex(null)}
                        className={`grid h-[34px] w-[22px] place-items-center text-slate-muted ${
                          isViewer ? "opacity-40" : "cursor-grab"
                        }`}
                      >
                        <svg
                          width="12"
                          height="18"
                          viewBox="0 0 12 18"
                          fill="currentColor"
                        >
                          <circle cx="3" cy="3" r="1.6" />
                          <circle cx="9" cy="3" r="1.6" />
                          <circle cx="3" cy="9" r="1.6" />
                          <circle cx="9" cy="9" r="1.6" />
                          <circle cx="3" cy="15" r="1.6" />
                          <circle cx="9" cy="15" r="1.6" />
                        </svg>
                      </span>
                      <span
                        className={`grid h-[34px] w-[34px] place-items-center rounded-full text-[13px] font-semibold ${
                          dragIndex === index
                            ? "bg-ember text-white"
                            : "bg-slate text-white"
                        }`}
                      >
                        {index + 1}
                      </span>
                      <div className="grid gap-3">
                        <div className="grid gap-3 sm:grid-cols-2">
                          <div>
                            <label
                              htmlFor={`turn-title-${row.key}`}
                              className="block text-[13px] font-semibold"
                            >
                              步骤标题
                            </label>
                            <input
                              id={`turn-title-${row.key}`}
                              value={row.title}
                              onChange={(event) =>
                                updateRow(row.key, {
                                  title: event.target.value,
                                })
                              }
                              placeholder={`第 ${index + 1} 棒`}
                              disabled={isViewer}
                              className={inputClass}
                            />
                          </div>
                          <div>
                            <label
                              htmlFor={`holder-${row.key}`}
                              className="block text-[13px] font-semibold"
                            >
                              承接人
                            </label>
                            <select
                              id={`holder-${row.key}`}
                              value={row.holder}
                              onChange={(event) =>
                                updateRow(row.key, {
                                  holder: event.target.value,
                                })
                              }
                              disabled={isViewer}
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
                                label={label ?? "未绑定"}
                                color={
                                  kind === "agent"
                                    ? enabledAgents.find(
                                        (agent: Agent) => agent.id === holderId,
                                      )?.color
                                    : undefined
                                }
                                size="sm"
                              />
                              <span className="text-[12px] text-ink-muted">
                                {label ?? "还没绑定承接人"}
                              </span>
                            </div>
                          </div>
                        </div>
                        <div>
                          <label
                            htmlFor={`turn-brief-${row.key}`}
                            className="block text-[13px] font-semibold"
                          >
                            这一步的说明（可选）
                          </label>
                          <input
                            id={`turn-brief-${row.key}`}
                            value={row.brief}
                            onChange={(event) =>
                              updateRow(row.key, {
                                brief: event.target.value,
                              })
                            }
                            placeholder="承接人开始前需要知道什么？"
                            disabled={isViewer}
                            className={inputClass}
                          />
                        </div>
                        {rowError ? (
                          <p className="text-sm text-danger">{rowError}</p>
                        ) : null}
                        {!isViewer ? (
                          <div className="flex flex-wrap items-center gap-3 text-[13px]">
                            <button
                              type="button"
                              className="font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink disabled:opacity-40"
                              disabled={index === 0}
                              onClick={() => moveRow(index, -1)}
                            >
                              上移
                            </button>
                            <button
                              type="button"
                              className="font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink disabled:opacity-40"
                              disabled={index === rows.length - 1}
                              onClick={() => moveRow(index, 1)}
                            >
                              下移
                            </button>
                            <button
                              type="button"
                              onClick={() => removeRow(row.key)}
                              disabled={rows.length <= 1}
                              className="font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-danger disabled:opacity-40"
                            >
                              移除
                            </button>
                          </div>
                        ) : null}
                      </div>
                    </li>
                  );
                })}
              </ol>
            )}

            {!isViewer ? (
              <div className="mt-5 flex flex-wrap items-center gap-2 border-t border-line pt-4">
                <button
                  type="submit"
                  className={buttonPrimaryClass}
                  disabled={pending || loadingRoster}
                >
                  {pending ? "正在发起接力…" : "创建任务"}
                </button>
                <Link
                  href={`/w/${slug}/issues`}
                  className={buttonSecondaryClass}
                >
                  取消
                </Link>
              </div>
            ) : null}
          </section>
        </div>

        <aside className="flex flex-col gap-3">
          <section className="rounded-[18px] bg-paper-raised p-5">
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-base font-semibold">路线摘要</h2>
              <span className="text-[13px] text-ink-muted">
                {rows.length} 棒
              </span>
            </div>
            <div className="mt-3 h-1.5 rounded-full bg-paper-deep" />
            <div className="mt-2">
              {rows.map((row, index) => (
                <div
                  key={row.key}
                  className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px] last:border-b-0"
                >
                  <span className="text-ink-muted">第 {index + 1} 棒</span>
                  <span className="truncate text-right">
                    {holderLabel(row.holder) ?? "未绑定"} ·{" "}
                    {row.title || "未命名"}
                  </span>
                </div>
              ))}
              <div className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px]">
                <span className="text-ink-muted">开始方式</span>
                <span className="truncate text-right">
                  {startMode === "clarify" ? "开工前澄清" : "直接开工"}
                </span>
              </div>
              <div className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px]">
                <span className="text-ink-muted">执行位置</span>
                <span className="truncate text-right">
                  {selectedRepository
                    ? selectedRepository.kind === "workdir"
                      ? `${selectedRepository.name} · 工作目录`
                      : `${selectedRepository.name} · ${selectedRepository.execution_mode}`
                    : "不指定"}
                </span>
              </div>
              <div className="flex items-center justify-between gap-3 py-2.5 text-[13px]">
                <span className="text-ink-muted">记忆</span>
                <span>默认带入团队记忆</span>
              </div>
            </div>
          </section>

          <section className="rounded-[18px] bg-paper-raised p-5">
            <h2 className="text-base font-semibold">保存前</h2>
            <div className="mt-3 h-1.5 rounded-full bg-paper-deep" />
            <p className="mt-3 text-[13px] leading-relaxed text-ink-muted">
              {startMode === "clarify"
                ? `开始方式选了「开工前澄清」：创建后第 1 棒先需求预检${
                    rows[0]
                      ? `，由「${holderLabel(rows[0].holder) ?? "未绑定"}」承接`
                      : ""
                  }，你确认理解确认单后才真正执行。`
                : `开始方式选了「直接开工」：创建后第 1 棒立即执行${
                    rows[0]
                      ? `，由「${holderLabel(rows[0].holder) ?? "未绑定"}」承接`
                      : ""
                  }，任务详情里不会再有澄清环节。`}
            </p>
            {selectedRepository ? (
              <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
                {selectedRepository.kind === "workdir"
                  ? `这个任务会在工作目录「${selectedRepository.name}」里直接执行；没有分支和 diff，请确认目录里的文件可以接受改动。`
                  : `这个任务会使用仓库「${selectedRepository.name}」的 worktree；运行结束后保留分支和 diff。`}
              </p>
            ) : null}
          </section>
        </aside>
      </form>
    </div>
  );
}
