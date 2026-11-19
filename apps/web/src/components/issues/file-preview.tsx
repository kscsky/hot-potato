"use client";

import { useQuery } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { API_BASE_URL, apiFetch } from "@/lib/api/client";
import type { Artifact, ArtifactDiff, Attachment } from "@/lib/api/types";
import { formatDateTime } from "@/lib/issues";

export type FilePreviewTarget = {
  source: "artifacts" | "attachments";
  file: Artifact | Attachment;
};

type PreviewKind =
  "diff" | "csv" | "log" | "json" | "image" | "text" | "binary";
type LoadedContent =
  | { status: "text"; text: string }
  | { status: "diff"; diff: ArtifactDiff }
  | { status: "image"; url: string }
  | { status: "unavailable"; message: string };

const TEXT_PREVIEW_LIMIT = 1024 * 1024;
const IMAGE_PREVIEW_LIMIT = 15 * 1024 * 1024;
const TEXT_EXTENSIONS = new Set([
  "css",
  "csv",
  "diff",
  "go",
  "html",
  "java",
  "js",
  "json",
  "jsx",
  "log",
  "md",
  "patch",
  "py",
  "sh",
  "sql",
  "text",
  "ts",
  "tsx",
  "txt",
  "xml",
  "yaml",
  "yml",
]);

export function formatBytes(value: number) {
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KiB`;
  return `${(value / (1024 * 1024)).toFixed(1)} MiB`;
}

export function fileExtension(name: string) {
  const base = name.split(/[\\/]/).pop() ?? name;
  const dot = base.lastIndexOf(".");
  return dot > 0 ? base.slice(dot + 1).toLowerCase() : "FILE";
}

export function downloadURL(
  slug: string,
  source: FilePreviewTarget["source"],
  id: string,
) {
  return `${API_BASE_URL}/api/workspaces/${encodeURIComponent(slug)}/${source}/${encodeURIComponent(id)}/download`;
}

function previewKind(target: FilePreviewTarget): PreviewKind {
  const extension = fileExtension(target.file.name);
  const mime = target.file.mime_type.toLowerCase().split(";")[0].trim();
  if (
    target.source === "artifacts" &&
    "kind" in target.file &&
    target.file.kind === "diff"
  )
    return "diff";
  if (
    target.source === "artifacts" &&
    (extension === "diff" || extension === "patch")
  )
    return "diff";
  if (extension === "csv" || mime === "text/csv") return "csv";
  if (extension === "log" || mime === "text/x-log") return "log";
  if (
    extension === "json" ||
    mime.endsWith("+json") ||
    mime === "application/json"
  )
    return "json";
  if (["image/png", "image/jpeg", "image/gif", "image/webp"].includes(mime))
    return "image";
  if (
    mime.startsWith("text/") ||
    TEXT_EXTENSIONS.has(extension) ||
    /(?:json|xml|yaml|javascript)/.test(mime)
  )
    return "text";
  return "binary";
}

async function responseError(response: Response) {
  try {
    const body = (await response.json()) as { error?: { message?: string } };
    return body.error?.message || "服务器未能读取这个文件。";
  } catch {
    return "服务器未能读取这个文件。";
  }
}

export function parseCSV(text: string): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let field = "";
  let quoted = false;
  for (let index = 0; index < text.length; index += 1) {
    const character = text[index];
    if (quoted) {
      if (character === '"' && text[index + 1] === '"') {
        field += '"';
        index += 1;
      } else if (character === '"') {
        quoted = false;
      } else {
        field += character;
      }
    } else if (character === '"') {
      quoted = true;
    } else if (character === ",") {
      row.push(field);
      field = "";
    } else if (character === "\n" || character === "\r") {
      if (character === "\r" && text[index + 1] === "\n") index += 1;
      row.push(field);
      rows.push(row);
      row = [];
      field = "";
    } else {
      field += character;
    }
  }
  if (field || row.length > 0) {
    row.push(field);
    rows.push(row);
  }
  return rows;
}

function PreviewContent({
  slug,
  target,
}: {
  slug: string;
  target: FilePreviewTarget;
}) {
  const kind = previewKind(target);
  const [mode, setMode] = useState<"preview" | "raw">("preview");
  const rawAvailable = kind !== "image" && kind !== "binary";
  const needsRaw = mode === "raw" && rawAvailable;
  const query = useQuery({
    queryKey: ["file-preview", slug, target.source, target.file.id, kind, mode],
    queryFn: async ({ signal }): Promise<LoadedContent> => {
      if (kind === "binary") {
        return {
          status: "unavailable",
          message: "这个文件类型暂不支持安全预览，可下载后使用本地应用打开。",
        };
      }
      const limit = kind === "image" ? IMAGE_PREVIEW_LIMIT : TEXT_PREVIEW_LIMIT;
      if (target.file.size_bytes > limit) {
        return {
          status: "unavailable",
          message:
            kind === "image"
              ? "图片超过 15 MiB，为避免占用过多内存，请下载后查看。"
              : "文本超过 1 MiB，为避免页面卡顿，请下载后查看完整文件。",
        };
      }
      if (kind === "diff" && !needsRaw) {
        const diff = await apiFetch<ArtifactDiff>(
          `/api/workspaces/${encodeURIComponent(slug)}/artifacts/${encodeURIComponent(target.file.id)}/diff`,
          { signal },
        );
        return { status: "diff", diff };
      }
      const response = await fetch(
        downloadURL(slug, target.source, target.file.id),
        {
          credentials: "include",
          signal,
        },
      );
      if (!response.ok) throw new Error(await responseError(response));
      if (kind === "image") {
        return {
          status: "image",
          url: URL.createObjectURL(await response.blob()),
        };
      }
      const bytes = await response.arrayBuffer();
      let text: string;
      try {
        text = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
      } catch {
        return {
          status: "unavailable",
          message: "文件不是可识别的 UTF-8 文本，请下载后查看。",
        };
      }
      return { status: "text", text };
    },
    retry: false,
    refetchOnWindowFocus: false,
    staleTime: Number.POSITIVE_INFINITY,
  });
  const content = query.data;

  useEffect(() => {
    if (content?.status !== "image") return;
    return () => URL.revokeObjectURL(content.url);
  }, [content]);

  const url = downloadURL(slug, target.source, target.file.id);
  const displayText = (text: string) => {
    if (kind === "json" && mode === "preview") {
      try {
        return JSON.stringify(JSON.parse(text), null, 2);
      } catch {
        return text;
      }
    }
    return text || "（空文件）";
  };

  return (
    <>
      <div className="ip-drawer-meta">
        <span>{formatBytes(target.file.size_bytes)}</span>
        <span>归档于 {formatDateTime(target.file.created_at)}</span>
        <span>
          {target.source === "artifacts"
            ? "运行产物 · 平台归档"
            : "人工附件 · 用户上传"}
        </span>
      </div>
      <div className="ip-drawer-toolbar">
        <div role="tablist" aria-label="文件查看方式" className="flex gap-1.5">
          <button
            type="button"
            role="tab"
            aria-selected={mode === "preview"}
            className="ip-view-tab"
            onClick={() => setMode("preview")}
          >
            预览
          </button>
          {rawAvailable ? (
            <button
              type="button"
              role="tab"
              aria-selected={mode === "raw"}
              className="ip-view-tab"
              onClick={() => setMode("raw")}
            >
              原始内容
            </button>
          ) : null}
        </div>
        <a
          href={url}
          download={target.file.name}
          className="ip-drawer-download"
        >
          下载文件
        </a>
      </div>
      <div
        className="ip-drawer-content"
        role="tabpanel"
        aria-live="polite"
        aria-busy={query.isPending}
      >
        {query.isPending ? (
          <p className="ip-preview-message">正在读取文件…</p>
        ) : null}
        {query.isError ? (
          <div className="ip-preview-message" role="alert">
            <p>
              {query.error instanceof Error
                ? query.error.message
                : "文件读取失败，请重试。"}
            </p>
            <button
              type="button"
              className="ip-preview-button mt-3"
              onClick={() => void query.refetch()}
            >
              重新读取
            </button>
          </div>
        ) : null}
        {content?.status === "unavailable" ? (
          <p className="ip-preview-message">{content.message}</p>
        ) : null}
        {content?.status === "image" ? (
          // The image comes from a credentialed request, so a blob URL is required.
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={content.url}
            alt={target.file.name}
            className="ip-preview-image"
          />
        ) : null}
        {content?.status === "diff" && mode === "preview" ? (
          <>
            <div className="ip-diff" aria-label="代码差异">
              {content.diff.lines.map((line, index) => (
                <div
                  key={`${index}-${line.text}`}
                  className={`ip-diff-row ${line.kind}`}
                >
                  <span className="ip-diff-line">{line.old_line ?? ""}</span>
                  <span className="ip-diff-line">{line.new_line ?? ""}</span>
                  <code>{line.text}</code>
                </div>
              ))}
            </div>
            {content.diff.truncated ? (
              <p className="ip-preview-note">
                Diff 较长，平台仅返回部分内容；完整内容请下载查看。
              </p>
            ) : null}
          </>
        ) : null}
        {content?.status === "text" && mode === "raw" ? (
          <pre className="ip-preview-raw">{content.text}</pre>
        ) : null}
        {content?.status === "text" && mode === "preview" && kind === "csv" ? (
          <CSVPreview text={content.text} />
        ) : null}
        {content?.status === "text" && mode === "preview" && kind === "log" ? (
          <LogPreview text={content.text} />
        ) : null}
        {content?.status === "text" &&
        mode === "preview" &&
        kind !== "csv" &&
        kind !== "log" ? (
          <pre className="ip-preview-raw">{displayText(content.text)}</pre>
        ) : null}
      </div>
      <p className="ip-preview-note px-[22px] pb-4">
        文件按纯文本、表格、图片或 Diff 安全展示，不执行其中的 HTML 或脚本。
      </p>
    </>
  );
}

function CSVPreview({ text }: { text: string }) {
  const rows = parseCSV(text);
  if (rows.length === 0)
    return <p className="ip-preview-message">这个 CSV 文件是空的。</p>;
  const header = rows[0];
  const body = rows.slice(1, 101);
  return (
    <>
      <div className="ip-preview-table-wrap">
        <table className="ip-preview-table">
          <thead>
            <tr>
              {header.map((cell, index) => (
                <th scope="col" key={`${index}-${cell}`}>
                  {cell || `列 ${index + 1}`}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {body.map((row, index) => (
              <tr key={index}>
                {header.map((_, column) => (
                  <td key={column}>{row[column] ?? ""}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="ip-preview-note">
        显示前 {Math.min(100, rows.length - 1)} 条数据，共{" "}
        {Math.max(0, rows.length - 1)} 条。可切换原始内容或下载完整文件。
      </p>
    </>
  );
}

function LogPreview({ text }: { text: string }) {
  if (!text) return <p className="ip-preview-message">这个日志文件是空的。</p>;
  return (
    <>
      <div>
        {text.split("\n").map((line, index) => {
          const match = line.match(/^(\d{2}:\d{2}:\d{2})\s(.*)$/);
          return (
            <div className="ip-preview-log-row" key={index}>
              <time>{match?.[1] ?? "—"}</time>
              <code>{match?.[2] ?? line}</code>
            </div>
          );
        })}
      </div>
      <p className="ip-preview-note">
        日志保留原始内容；模型自报不代表平台已复跑或验证。
      </p>
    </>
  );
}

export function FilePreviewDialog({
  slug,
  target,
  onClose,
}: {
  slug: string;
  target: FilePreviewTarget | null;
  onClose: () => void;
}) {
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!target) return;
    const previousFocus =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    closeRef.current?.focus();
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        event.preventDefault();
        onClose();
        return;
      }
      if (event.key !== "Tab") return;
      const focusable = dialogRef.current?.querySelectorAll<HTMLElement>(
        'a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])',
      );
      if (!focusable?.length) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    }
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.body.style.overflow = previousOverflow;
      document.removeEventListener("keydown", onKeyDown);
      if (previousFocus?.isConnected) previousFocus.focus();
    };
  }, [target, onClose]);

  if (!target || typeof document === "undefined") return null;
  return createPortal(
    <>
      <div className="ip-scrim" onClick={onClose} aria-hidden="true" />
      <aside
        ref={dialogRef}
        className="ip-preview-drawer"
        role="dialog"
        aria-modal="true"
        aria-labelledby="file-preview-title"
      >
        <div className="ip-drawer-head">
          <div className="ip-drawer-title">
            <span>
              {target.source === "artifacts" ? "运行产物" : "人工附件"} ·
              安全预览
            </span>
            <h2 id="file-preview-title">{target.file.name}</h2>
          </div>
          <button
            ref={closeRef}
            type="button"
            className="ip-close-button"
            onClick={onClose}
            aria-label="关闭附件预览"
          >
            ×
          </button>
        </div>
        <PreviewContent
          key={`${target.source}:${target.file.id}`}
          slug={slug}
          target={target}
        />
      </aside>
    </>,
    document.body,
  );
}
