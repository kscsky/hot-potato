import { useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/lib/api/client";

export type ClarifyQuestion = {
  id: string;
  kind: "single" | "multi" | "text";
  text: string;
  why: string;
  options: string[];
  allow_model_decide: boolean;
};

export type ClarifyAnswer = {
  question_id: string;
  values: string[];
  model_decide: boolean;
};

export type ClarifyDecision = { from: string; text: string };

export type ClarifyRound = {
  round: number;
  message: string;
  questions: ClarifyQuestion[];
  answers: ClarifyAnswer[];
};

export type ClarifyUnderstanding = {
  task: string;
  decisions: ClarifyDecision[];
  plan: string[];
  risks: string[];
};

export type ClarifySession = {
  status:
    | "checking"
    | "questions"
    | "confirm"
    | "clear"
    | "confirmed"
    | "skipped"
    | "failed";
  round: number;
  max_rounds: number;
  agent_id: string;
  agent_name: string;
  runtime_id: string;
  runtime_name: string;
  turn_id: string;
  invocation_id: string;
  message: string;
  questions: ClarifyQuestion[];
  history: ClarifyRound[];
  discarded: ClarifyRound[];
  recheck_note?: string;
  understanding: ClarifyUnderstanding | null;
  assumptions: string[];
  error?: string;
  failure_class?: string;
  failure_subtype?: string;
};

type ClarificationResponse = { clarification: ClarifySession | null };

export function useClarification(
  slug: string,
  issueId: string,
  active: boolean,
) {
  return useQuery({
    queryKey: ["clarification", slug, issueId],
    queryFn: () =>
      apiFetch<ClarificationResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/clarification`,
      ),
    // SSE 推送 clarification.updated；轮询只做断线兜底。
    refetchInterval: active ? 10000 : false,
  });
}
