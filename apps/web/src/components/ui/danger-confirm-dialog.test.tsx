import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  DangerConfirmDialog,
  type DangerConfirmDialogProps,
} from "./danger-confirm-dialog";

function renderDialog(overrides: Partial<DangerConfirmDialogProps> = {}) {
  const props: DangerConfirmDialogProps = {
    open: true,
    title: "删除服务器配置？",
    description: "此操作会改变后续智能体运行。",
    targetTitle: "jira-stdio",
    targetMeta: "本地 stdio · 已绑定 2 个智能体",
    impacts: ["从工作区的 MCP 服务器列表移除。"],
    retained: ["历史运行日志与工具调用记录。"],
    alternative: "只是想暂停使用？取消后选择停用。",
    confirmLabel: "删除服务器配置",
    footnote: "单击取消不会发送请求",
    icon: "delete",
    onCancel: vi.fn(),
    onConfirm: vi.fn(),
    ...overrides,
  };
  return { ...render(<DangerConfirmDialog {...props} />), props };
}

describe("DangerConfirmDialog", () => {
  it("标准操作可以取消或确认，默认焦点在取消", () => {
    const { props } = renderDialog();
    const cancel = screen.getByRole("button", { name: "取消" });

    expect(
      screen.getByRole("dialog", { name: "删除服务器配置？" }),
    ).toBeTruthy();
    expect(document.activeElement).toBe(cancel);

    fireEvent.click(cancel);
    expect(props.onCancel).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole("button", { name: "删除服务器配置" }));
    expect(props.onConfirm).toHaveBeenCalledTimes(1);
  });

  it("高风险操作必须勾选后才能提交", () => {
    const onConfirm = vi.fn();
    const { props } = renderDialog({
      title: "清空本次运行目录并重试？",
      confirmLabel: "清空运行目录并重试",
      acknowledgeLabel: "我了解：未归档文件无法恢复。",
      icon: "retry",
      onConfirm,
    });
    const confirm = screen.getByRole("button", {
      name: "清空运行目录并重试",
    }) as HTMLButtonElement;

    expect(confirm.disabled).toBe(true);
    fireEvent.click(confirm);
    expect(onConfirm).not.toHaveBeenCalled();

    fireEvent.click(
      screen.getByRole("checkbox", {
        name: "我了解：未归档文件无法恢复。",
      }),
    );
    expect(confirm.disabled).toBe(false);
    fireEvent.click(confirm);
    expect(props.onConfirm).toHaveBeenCalledTimes(1);
  });

  it("重新打开时重置高风险勾选", () => {
    const { rerender, props } = renderDialog({
      acknowledgeLabel: "我了解操作影响。",
    });
    fireEvent.click(screen.getByRole("checkbox"));
    expect(
      (
        screen.getByRole("button", {
          name: "删除服务器配置",
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(false);

    rerender(<DangerConfirmDialog {...props} open={false} />);
    rerender(<DangerConfirmDialog {...props} open />);
    expect(
      (
        screen.getByRole("button", {
          name: "删除服务器配置",
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true);
  });

  it("按 Esc 取消", () => {
    const { props } = renderDialog();
    fireEvent.keyDown(document, { key: "Escape" });
    expect(props.onCancel).toHaveBeenCalledTimes(1);
  });

  it("提交中禁止重复提交，错误显示在弹窗内", () => {
    renderDialog({ pending: true, error: "删除失败，请重试。" });
    const confirm = screen.getByRole("button", {
      name: "正在提交…",
    }) as HTMLButtonElement;

    expect(confirm.disabled).toBe(true);
    expect(screen.getByRole("alert").textContent).toBe("删除失败，请重试。");
    expect(
      (screen.getByRole("button", { name: "取消" }) as HTMLButtonElement)
        .disabled,
    ).toBe(false);
  });
});
