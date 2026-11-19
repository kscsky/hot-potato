import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { useCallback, useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Artifact, Attachment } from "@/lib/api/types";
import {
  FilePreviewDialog,
  parseCSV,
  type FilePreviewTarget,
} from "./file-preview";

const attachment: Attachment = {
  id: "attachment-1",
  issue_id: "issue-1",
  comment_id: null,
  name: "jobs.csv",
  mime_type: "text/csv",
  size_bytes: 40,
  sha256: "abc",
  created_at: "2026-11-18T03:00:00Z",
};

function Harness({ target }: { target: FilePreviewTarget }) {
  const [selected, setSelected] = useState<FilePreviewTarget | null>(null);
  const close = useCallback(() => setSelected(null), []);
  return (
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <button type="button" onClick={() => setSelected(target)}>
        打开文件
      </button>
      <FilePreviewDialog slug="spud-lab" target={selected} onClose={close} />
    </QueryClientProvider>
  );
}

beforeEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("FilePreviewDialog", () => {
  it("预览带引号的 CSV、切换原始内容，并在 Escape 后恢复焦点", async () => {
    const fetchMock = vi
      .fn()
      .mockImplementation(() =>
        Promise.resolve(
          new Response('name,description\n"Alpha","a,b"\n', { status: 200 }),
        ),
      );
    vi.stubGlobal("fetch", fetchMock);
    render(<Harness target={{ source: "attachments", file: attachment }} />);
    const trigger = screen.getByRole("button", { name: "打开文件" });
    trigger.focus();
    fireEvent.click(trigger);

    expect(
      await screen.findByRole("columnheader", { name: "name" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("cell", { name: "a,b" })).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining("/attachments/attachment-1/download"),
      expect.objectContaining({ credentials: "include" }),
    );
    fireEvent.click(screen.getByRole("tab", { name: "原始内容" }));
    expect(await screen.findByText(/"Alpha","a,b"/)).toBeInTheDocument();
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(trigger).toHaveFocus();
  });

  it("读取失败时显示服务端原因，并可重试恢复", async () => {
    const file = { ...attachment, name: "run.log", mime_type: "text/plain" };
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            data: null,
            error: { code: "not_found", message: "附件已归档到别处。" },
          }),
          { status: 404 },
        ),
      )
      .mockResolvedValueOnce(
        new Response("11:42:09 登录态失效", { status: 200 }),
      );
    vi.stubGlobal("fetch", fetchMock);
    render(<Harness target={{ source: "attachments", file }} />);
    fireEvent.click(screen.getByRole("button", { name: "打开文件" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "附件已归档到别处。",
    );
    fireEvent.click(screen.getByRole("button", { name: "重新读取" }));
    expect(await screen.findByText("登录态失效")).toBeInTheDocument();
    expect(screen.getByText("11:42:09")).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("使用 Diff 接口展示变更，原始内容仍读取真实文件", async () => {
    const artifact: Artifact = {
      id: "artifact-1",
      run_id: "run-1",
      issue_id: "issue-1",
      kind: "diff",
      name: "change.diff",
      mime_type: "text/x-diff",
      size_bytes: 20,
      sha256: "abc",
      external_url: "",
      created_at: "2026-11-18T03:00:00Z",
    };
    const fetchMock = vi.fn().mockImplementation((input: string) => {
      if (input.endsWith("/diff")) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              data: {
                artifact_id: artifact.id,
                truncated: false,
                lines: [
                  { kind: "add", text: "+hello", old_line: null, new_line: 1 },
                ],
              },
              error: null,
            }),
            { status: 200 },
          ),
        );
      }
      return Promise.resolve(new Response("+hello", { status: 200 }));
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<Harness target={{ source: "artifacts", file: artifact }} />);
    fireEvent.click(screen.getByRole("button", { name: "打开文件" }));
    expect(await screen.findByLabelText("代码差异")).toHaveTextContent(
      "+hello",
    );
    fireEvent.click(screen.getByRole("tab", { name: "原始内容" }));
    expect(await screen.findByText("+hello")).toBeInTheDocument();
  });

  it("大文件与二进制不读取到内存，提供明确下载提示", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    const binary = {
      ...attachment,
      name: "archive.zip",
      mime_type: "application/zip",
    };
    const { unmount } = render(
      <Harness target={{ source: "attachments", file: binary }} />,
    );
    fireEvent.click(screen.getByRole("button", { name: "打开文件" }));
    expect(
      await screen.findByText(
        "这个文件类型暂不支持安全预览，可下载后使用本地应用打开。",
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "下载文件" })).toHaveAttribute(
      "href",
      expect.stringContaining("/attachments/attachment-1/download"),
    );
    unmount();

    render(
      <Harness
        target={{
          source: "attachments",
          file: { ...attachment, size_bytes: 1024 * 1024 + 1 },
        }}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "打开文件" }));
    expect(
      await screen.findByText(
        "文本超过 1 MiB，为避免页面卡顿，请下载后查看完整文件。",
      ),
    ).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

describe("parseCSV", () => {
  it("支持换行、CRLF、逗号与双引号转义", () => {
    expect(parseCSV('a,b\r\n"1\n2","say ""hi"""\r\n')).toEqual([
      ["a", "b"],
      ["1\n2", 'say "hi"'],
    ]);
  });
});
