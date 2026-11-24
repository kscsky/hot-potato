import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { TurnStateBadge } from "./turn-state-badge";

describe("TurnStateBadge", () => {
  it("当前用户是承接人时显示轮到我", () => {
    render(<TurnStateBadge state="ready" isCurrentHolder />);
    expect(screen.getByText("轮到我")).toBeTruthy();
  });

  it("当前用户不是承接人时显示等待承接人", () => {
    render(<TurnStateBadge state="ready" isCurrentHolder={false} />);
    expect(screen.getByText("等待承接人")).toBeTruthy();
    expect(screen.queryByText("轮到我")).toBeNull();
  });

  it("非 ready 状态不受承接人身份影响", () => {
    render(<TurnStateBadge state="review" isCurrentHolder={false} />);
    expect(screen.getByText("待审核")).toBeTruthy();
  });
});
