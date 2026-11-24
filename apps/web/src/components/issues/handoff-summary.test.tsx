import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { HandoffSummary } from "./handoff-summary";

describe("HandoffSummary", () => {
  it("renders bullets before a trailing risk instead of promoting the risk", () => {
    render(
      <HandoffSummary
        summary={"- 新增 API\n- 补充测试\n风险：尚未覆盖并发。"}
      />,
    );

    const api = screen.getByText("新增 API");
    const tests = screen.getByText("补充测试");
    const risk = screen.getByText("风险：尚未覆盖并发。");
    expect(
      api.compareDocumentPosition(tests) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      tests.compareDocumentPosition(risk) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });
});
