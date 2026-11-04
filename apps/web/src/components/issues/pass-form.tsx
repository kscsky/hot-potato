"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { IssueDetail, Turn } from "@/lib/api/types";
import { buttonPrimaryClass, FormError, TextField } from "@/components/ui/form";

type PassFormProps = {
  slug: string;
  issue: IssueDetail;
  turn: Turn;
  hasNext: boolean;
};

export function PassForm({ slug, issue, turn, hasNext }: PassFormProps) {
  const queryClient = useQueryClient();
  const [summary, setSummary] = useState("");
  const [nextBrief, setNextBrief] = useState("");
  const [questions, setQuestions] = useState<string[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [conflict, setConflict] = useState(false);
  const [pending, setPending] = useState(false);

  async function refresh() {
    setConflict(false);
    await queryClient.invalidateQueries({
      queryKey: ["issue", slug, issue.issue.id],
    });
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError(null);
    setFieldErrors({});

    try {
      const detail = await apiFetch<IssueDetail>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issue.issue.id)}/turns/${encodeURIComponent(turn.id)}/pass`,
        {
          method: "POST",
          body: {
            summary,
            next_brief: hasNext ? nextBrief : "",
            open_questions: questions
              .map((question) => question.trim())
              .filter(Boolean),
          },
        },
      );
      queryClient.setQueryData(["issue", slug, issue.issue.id], detail);
      void queryClient.invalidateQueries({ queryKey: ["issues", slug] });
      setSummary("");
      setNextBrief("");
      setQuestions([]);
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.code === "turn_state_changed") {
          setConflict(true);
        } else {
          setError(err.message);
          setFieldErrors(err.fields);
        }
      } else {
        setError("出了点问题，草稿还在。");
      }
      setPending(false);
    }
  }

  return (
    <form className="mt-5 space-y-4" onSubmit={onSubmit} noValidate>
      <div>
        <label htmlFor="pass-summary" className="block text-sm font-medium">
          交接摘要 <span className="text-danger">*</span>
        </label>
        <textarea
          id="pass-summary"
          name="summary"
          rows={5}
          value={summary}
          onChange={(event) => setSummary(event.target.value)}
          aria-invalid={fieldErrors.summary ? true : undefined}
          aria-describedby={
            fieldErrors.summary ? "pass-summary-error" : undefined
          }
          placeholder="这一棒产出了什么？下一位承接人需要知道什么？"
          className="mt-1.5 w-full rounded-md border border-line bg-paper px-3 py-2.5 text-ink placeholder:text-ink-muted/60"
        />
        {fieldErrors.summary ? (
          <p id="pass-summary-error" className="mt-1.5 text-sm text-danger">
            {fieldErrors.summary}
          </p>
        ) : null}
      </div>

      {hasNext ? (
        <div>
          <label
            htmlFor="pass-next-brief"
            className="block text-sm font-medium"
          >
            给下一棒的说明 <span className="text-danger">*</span>
          </label>
          <textarea
            id="pass-next-brief"
            name="next_brief"
            rows={3}
            value={nextBrief}
            onChange={(event) => setNextBrief(event.target.value)}
            aria-invalid={fieldErrors.next_brief ? true : undefined}
            aria-describedby={
              fieldErrors.next_brief ? "pass-next-brief-error" : undefined
            }
            placeholder="下一步具体要接什么？"
            className="mt-1.5 w-full rounded-md border border-line bg-paper px-3 py-2.5 text-ink placeholder:text-ink-muted/60"
          />
          {fieldErrors.next_brief ? (
            <p
              id="pass-next-brief-error"
              className="mt-1.5 text-sm text-danger"
            >
              {fieldErrors.next_brief}
            </p>
          ) : null}
        </div>
      ) : null}

      <div>
        <p className="text-sm font-medium">未决问题</p>
        <p className="mt-1 text-xs text-ink-muted">
          可选。把下一棒不能默认跳过的问题留在这里。
        </p>
        <ul className="mt-2 space-y-2">
          {questions.map((question, index) => (
            <li key={index} className="flex gap-2">
              <TextField
                id={`open-question-${index}`}
                label={`问题 ${index + 1}`}
                value={question}
                onChange={(event) => {
                  const next = [...questions];
                  next[index] = event.target.value;
                  setQuestions(next);
                }}
                className="flex-1"
              />
              <button
                type="button"
                onClick={() =>
                  setQuestions(questions.filter((_, i) => i !== index))
                }
                className="mt-7 h-10 shrink-0 rounded-md border border-line px-3 text-sm text-ink-muted hover:border-danger hover:text-danger"
                aria-label={`移除问题 ${index + 1}`}
              >
                移除
              </button>
            </li>
          ))}
        </ul>
        <button
          type="button"
          onClick={() => setQuestions([...questions, ""])}
          className="mt-2 text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
        >
          添加问题
        </button>
        {fieldErrors.open_questions ? (
          <p className="mt-1.5 text-sm text-danger">
            {fieldErrors.open_questions}
          </p>
        ) : null}
      </div>

      {conflict ? (
        <div
          role="alert"
          className="rounded-md border border-ember/60 bg-ember/10 p-3 text-sm"
        >
          <p className="font-medium text-danger">有人先处理了这一棒。</p>
          <p className="mt-1 text-ink-muted">
            你的草稿还在这里。刷新最新状态，再决定下一步。
          </p>
          <button
            type="button"
            onClick={refresh}
            className="mt-2 rounded-md border border-line bg-paper-raised px-3 py-2 font-medium hover:border-potato"
          >
            刷新任务
          </button>
        </div>
      ) : null}

      {error ? <FormError>{error}</FormError> : null}

      <button type="submit" className={buttonPrimaryClass} disabled={pending}>
        {pending ? "正在交棒…" : "交棒"}
      </button>
    </form>
  );
}
