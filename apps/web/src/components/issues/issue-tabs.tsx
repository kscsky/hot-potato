"use client";

import { useCallback, useState } from "react";
import type { IssueDetail } from "@/lib/api/types";
import { useIssueArtifacts } from "@/lib/hooks/platform";
import { formatDateTime, verbLabel } from "@/lib/issues";
import { RunLogPanel } from "@/components/issues/run-log-panel";
import {
  downloadURL,
  FilePreviewDialog,
  type FilePreviewTarget,
} from "./file-preview";

export type IssueTab = "log" | "diff" | "history";

const tabs: { key: IssueTab; label: string }[] = [
  { key: "log", label: "运行日志" },
  { key: "diff", label: "Diff" },
  { key: "history", label: "历史交接" },
];

export function IssueTabs({
  slug,
  detail,
  tab,
  onTabChange,
  canCancel,
}: {
  slug: string;
  detail: IssueDetail;
  tab: IssueTab;
  onTabChange: (tab: IssueTab) => void;
  canCancel: boolean;
}) {
  const artifacts = useIssueArtifacts(slug, detail.issue.id);
  const [preview, setPreview] = useState<FilePreviewTarget | null>(null);
  const closePreview = useCallback(() => setPreview(null), []);
  const run = detail.latest_run;
  const diffArtifacts = (artifacts.data?.artifacts ?? []).filter(
    (artifact) => artifact.kind === "diff",
  );
  const otherArtifacts = (artifacts.data?.artifacts ?? []).filter(
    (artifact) => artifact.kind !== "diff",
  );

  return (
    <section
      id="issue-tabs"
      aria-label="任务详情页签"
      className="mt-4 overflow-hidden rounded-[18px] bg-paper-raised"
    >
      <div
        role="tablist"
        aria-label="任务详情"
        className="flex items-center gap-1.5 overflow-x-auto px-4 pt-3"
      >
        {tabs.map((item) => (
          <button
            key={item.key}
            type="button"
            role="tab"
            aria-selected={tab === item.key}
            aria-controls={`panel-${item.key}`}
            onClick={() => onTabChange(item.key)}
            className={
              tab === item.key
                ? "inline-flex min-h-[38px] items-center gap-1.5 whitespace-nowrap rounded-[9px] bg-slate px-3.5 py-2 text-sm font-semibold text-[#f0f6f6]"
                : "inline-flex min-h-[38px] items-center gap-1.5 whitespace-nowrap rounded-[9px] px-3.5 py-2 text-sm font-semibold text-ink-muted hover:bg-paper-deep hover:text-ink"
            }
          >
            {item.label}
            {item.key === "diff" && diffArtifacts.length > 0 ? (
              <span className="text-[12px] opacity-75">
                {diffArtifacts.length}
              </span>
            ) : null}
          </button>
        ))}
      </div>

      <div className="p-4">
        {tab === "log" ? (
          <div
            role="tabpanel"
            id="panel-log"
            aria-labelledby="tab-log"
            className="rounded-[12px] bg-[#f1f5f6] p-4"
          >
            {run ? (
              <RunLogPanel
                slug={slug}
                issueId={detail.issue.id}
                run={run}
                canCancel={canCancel}
              />
            ) : (
              <p className="text-sm text-ink-muted">
                这一棒还没有运行日志。智能体开始执行后，输出会出现在这里。
              </p>
            )}
          </div>
        ) : null}

        {tab === "diff" ? (
          <div role="tabpanel" id="panel-diff" aria-labelledby="tab-diff">
            {diffArtifacts.length === 0 ? (
              <p className="rounded-[12px] bg-[#f1f5f6] p-4 text-sm text-ink-muted">
                这次运行还没有 Diff 产物。daemon 会在运行结束时生成并归档。
              </p>
            ) : (
              <div className="space-y-2">
                {diffArtifacts.map((artifact) => (
                  <div
                    key={artifact.id}
                    className="flex flex-wrap items-center justify-between gap-3 rounded-[12px] bg-[#f1f5f6] px-4 py-3 transition-colors hover:bg-teal-soft"
                  >
                    <div className="min-w-0">
                      <p className="truncate text-sm font-semibold">
                        {artifact.name}
                      </p>
                      <p className="mt-0.5 text-[12px] text-ink-muted">
                        diff · {(artifact.size_bytes / 1024).toFixed(1)} KiB ·
                        sha {artifact.sha256.slice(0, 10)}
                      </p>
                    </div>
                    <div className="flex items-center gap-3 text-[13px] font-medium text-ember-strong">
                      <button
                        type="button"
                        onClick={() =>
                          setPreview({ source: "artifacts", file: artifact })
                        }
                        aria-label={`预览 ${artifact.name}`}
                        className="hover:underline"
                      >
                        预览 Diff
                      </button>
                      <a
                        href={downloadURL(slug, "artifacts", artifact.id)}
                        download={artifact.name}
                        className="hover:underline"
                      >
                        下载 →
                      </a>
                    </div>
                  </div>
                ))}
              </div>
            )}
            {otherArtifacts.length > 0 ? (
              <p className="mt-3 text-[12px] text-ink-muted">
                另有 {otherArtifacts.length}{" "}
                个文件产物，见页面底部的「产物与附件」。
              </p>
            ) : null}
            <p className="mt-3 text-[12px] text-ink-muted">
              Diff 由 daemon 在运行结束时生成，baseline
              固定在本次运行起点；不展示宿主机路径。
            </p>
          </div>
        ) : null}

        {tab === "history" ? (
          <div
            role="tabpanel"
            id="panel-history"
            aria-labelledby="tab-history"
            className="rounded-[12px] bg-[#f1f5f6] p-4"
          >
            {detail.activities.length === 0 ? (
              <p className="text-sm text-ink-muted">还没有历史记录。</p>
            ) : (
              <ol className="flex flex-col">
                {detail.activities.map((activity, index) => (
                  <li
                    key={activity.id}
                    className={`flex gap-3 py-3 ${
                      index === 0 ? "" : "border-t border-line"
                    }`}
                  >
                    <span className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-teal-soft text-[12px] font-semibold text-ember-strong">
                      {activity.actor_label?.slice(0, 1) || "·"}
                    </span>
                    <div className="min-w-0 text-sm leading-relaxed">
                      <p>
                        <span className="font-semibold">
                          {activity.actor_label || activity.actor_kind}
                        </span>{" "}
                        <span className="text-ink-muted">
                          {verbLabel(activity.verb)}
                        </span>
                      </p>
                      <p className="mt-1 text-[12px] text-ink-muted">
                        {formatDateTime(activity.created_at)}
                      </p>
                    </div>
                  </li>
                ))}
              </ol>
            )}
          </div>
        ) : null}
      </div>
      <FilePreviewDialog slug={slug} target={preview} onClose={closePreview} />
    </section>
  );
}
