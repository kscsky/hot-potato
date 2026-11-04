import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { LiveRouteDemo } from "./live-route-demo";

describe("LiveRouteDemo", () => {
  it("advances a real state machine and reaches completion", async () => {
    const user = userEvent.setup();
    render(<LiveRouteDemo />);

    expect(screen.getByText("待审核")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /审核土豆泥的交接/i }));
    expect(screen.getByText("待处理")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /^交棒$/i }));
    expect(screen.getByText("执行中")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /看薯条收尾/i }));
    expect(screen.getByText("待审核")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /审核并完成/i }));
    expect(
      screen.getByRole("button", { name: /重新演示/i }),
    ).toBeInTheDocument();
  });

  it("shows a stopped turn with an exact reason", async () => {
    const user = userEvent.setup();
    render(<LiveRouteDemo />);

    await user.click(screen.getByRole("button", { name: /看一个停住的回合/i }));

    expect(screen.getByText("等待中")).toBeInTheDocument();
    expect(
      screen.getByText(/没有绑定智能体。这个回合会停在这里/i),
    ).toBeInTheDocument();
  });
});
