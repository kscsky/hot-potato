import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import HomePage from "./page";

describe("HomePage", () => {
  it("renders the brand promise", () => {
    render(<HomePage />);

    expect(
      screen.getByRole("heading", {
        level: 1,
        name: /把活传下去/,
      }),
    ).toBeInTheDocument();
    expect(screen.getByText("Hot Potato")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /跳到正文/i })).toHaveAttribute(
      "href",
      "#main",
    );
  });

  it("points the primary action at registration", () => {
    render(<HomePage />);

    const startLinks = screen.getAllByRole("link", { name: /发起接力/ });
    expect(startLinks.length).toBeGreaterThan(0);
    for (const link of startLinks) {
      expect(link).toHaveAttribute("href", "/register");
    }
    expect(
      screen.getByRole("link", { name: /看一次现场接力/i }),
    ).toHaveAttribute("href", "#live-demo");
  });
});
