"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";
import { ApiError, apiUpload } from "@/lib/api/client";
import type { Attachment } from "@/lib/api/types";
import { useIssueArtifacts, useIssueAttachments } from "@/lib/hooks/platform";
import {
  buttonPrimaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import {
  downloadURL,
  FilePreviewDialog,
  fileExtension,
  formatBytes,
  type FilePreviewTarget,
} from "./file-preview";

export function ArtifactsPanel({
  slug,
  issueId,
}: {
  slug: string;
  issueId: string;
}) {
  const artifacts = useIssueArtifacts(slug, issueId);
  const attachments = useIssueAttachments(slug, issueId);
  const queryClient = useQueryClient();
  const [file, setFile] = useState<File | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [preview, setPreview] = useState<FilePreviewTarget | null>(null);
  const closePreview = useCallback(() => setPreview(null), []);

  async function upload(event: React.FormEvent) {
    event.preventDefault();
    if (!file) return;
    setBusy(true);
    setError(null);
    try {
      const formData = new FormData();
      formData.append("file", file);
      await apiUpload<Attachment>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/attachments`,
        formData,
      );
      setFile(null);
      const input = document.getElementById(
        "attachment-file",
      ) as HTMLInputElement | null;
      if (input) input.value = "";
      await queryClient.invalidateQueries({
        queryKey: ["attachments", slug, issueId],
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "上传失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section
      id="issue-artifacts"
      aria-labelledby="artifacts-heading"
      className="mt-5 scroll-mt-24 rounded-[18px] bg-paper-raised p-5"
    >
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <h2 id="artifacts-heading" className="text-base font-semibold">
          产物与附件
        </h2>
        <p className="text-xs text-ink-muted">
          {artifacts.data?.artifacts.length ?? 0} 个运行产物 ·{" "}
          {attachments.data?.attachments.length ?? 0} 个附件
        </p>
      </div>

      <div className="mt-4 grid gap-6 lg:grid-cols-2">
        <div>
          <h3 className="text-[13px] font-semibold text-[#61747b]">运行产物</h3>
          {artifacts.isPending ? (
            <p className="mt-2 text-sm text-ink-muted">正在读取…</p>
          ) : null}
          {artifacts.data?.artifacts.length === 0 ? (
            <p className="mt-2 text-sm text-ink-muted">
              Agent 运行提交后，diff 和文件产物会出现在这里。
            </p>
          ) : null}
          <ul className="mt-2 divide-y divide-line">
            {artifacts.data?.artifacts.map((artifact) => (
              <li
                key={artifact.id}
                className="flex flex-wrap items-center justify-between gap-2 py-2.5"
              >
                <div className="min-w-0">
                  <p className="truncate font-medium">{artifact.name}</p>
                  <p className="mt-0.5 font-mono text-[10px] text-ink-muted">
                    {artifact.kind} · {artifact.mime_type} ·{" "}
                    {formatBytes(artifact.size_bytes)} · sha{" "}
                    {artifact.sha256.slice(0, 10)}
                  </p>
                </div>
                <div className="flex items-center gap-3">
                  <button
                    type="button"
                    className="text-sm font-medium text-ember-strong hover:underline"
                    aria-label={`预览 ${artifact.name}`}
                    onClick={() =>
                      setPreview({ source: "artifacts", file: artifact })
                    }
                  >
                    预览
                  </button>
                  <a
                    href={downloadURL(slug, "artifacts", artifact.id)}
                    download={artifact.name}
                    className="text-sm font-medium text-ember-strong hover:underline"
                  >
                    下载
                  </a>
                </div>
              </li>
            ))}
          </ul>
        </div>

        <div>
          <h3 className="text-[13px] font-semibold text-[#61747b]">人工附件</h3>
          {attachments.data?.attachments.length === 0 ? (
            <p className="mt-2 text-sm text-ink-muted">
              还没有附件。可以上传日志、截图或复现材料。
            </p>
          ) : null}
          <ul className="mt-2 divide-y divide-line">
            {attachments.data?.attachments.map((attachment) => (
              <li
                key={attachment.id}
                className="flex flex-wrap items-center justify-between gap-2 py-2.5"
              >
                <div className="min-w-0">
                  <p className="truncate font-medium">{attachment.name}</p>
                  <p className="mt-0.5 font-mono text-[10px] text-ink-muted">
                    {fileExtension(attachment.name).toUpperCase()} ·{" "}
                    {attachment.mime_type} ·{" "}
                    {formatBytes(attachment.size_bytes)}
                    {attachment.comment_id ? " · 评论附件" : ""}
                  </p>
                </div>
                <div className="flex items-center gap-3">
                  <button
                    type="button"
                    className="text-sm font-medium text-ember-strong hover:underline"
                    aria-label={`预览 ${attachment.name}`}
                    onClick={() =>
                      setPreview({ source: "attachments", file: attachment })
                    }
                  >
                    预览
                  </button>
                  <a
                    href={downloadURL(slug, "attachments", attachment.id)}
                    download={attachment.name}
                    className="text-sm font-medium text-ember-strong hover:underline"
                  >
                    下载
                  </a>
                </div>
              </li>
            ))}
          </ul>
          <form
            className="mt-3 flex flex-wrap items-end gap-2"
            onSubmit={upload}
          >
            <label className="text-sm font-medium" htmlFor="attachment-file">
              上传附件
              <input
                id="attachment-file"
                type="file"
                className={`${inputClass} py-1.5 text-sm`}
                onChange={(event) => setFile(event.target.files?.[0] ?? null)}
              />
            </label>
            <button
              type="submit"
              className={buttonPrimaryClass}
              disabled={busy || !file}
            >
              {busy ? "上传中…" : "上传"}
            </button>
          </form>
          <p className="mt-1 text-xs text-ink-muted">单文件最大 25 MiB。</p>
        </div>
      </div>
      {error ? <FormError>{error}</FormError> : null}
      <FilePreviewDialog slug={slug} target={preview} onClose={closePreview} />
    </section>
  );
}
