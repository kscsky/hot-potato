import { describe, expect, it } from "vitest";
import { parseHandoffSummary } from "./handoff";

describe("parseHandoffSummary", () => {
  it("splits 【】sections and keeps the lead sentence as tldr", () => {
    const summary =
      "方向已锁定并经自检复现，风险全部写明。【语义切口】动机全下行。【曲式】D 小调 4/4 68BPM。";
    const parsed = parseHandoffSummary(summary);
    expect(parsed.kind).toBe("sections");
    if (parsed.kind !== "sections") return;
    expect(parsed.tldr).toBe("方向已锁定并经自检复现，风险全部写明。");
    expect(parsed.sections.map((s) => s.title)).toEqual(["语义切口", "曲式"]);
    expect(parsed.sections[0].body).toBe("动机全下行。");
    expect(parsed.sections[0].risks).toBeNull();
  });

  it("parses risk items with R tags from a risk section", () => {
    const summary =
      "完成了。【主要风险】R1 本环境无法试听，结果未被耳朵验证；R2 标题解读全权自主，可能动机级返工；R3 小节数与时长算术互斥";
    const parsed = parseHandoffSummary(summary);
    expect(parsed.kind).toBe("sections");
    if (parsed.kind !== "sections") return;
    const riskSection = parsed.sections[0];
    expect(riskSection.risks).not.toBeNull();
    expect(riskSection.risks?.map((r) => r.tag)).toEqual(["R1", "R2", "R3"]);
    expect(riskSection.risks?.[1].text).toContain("标题解读全权自主");
  });

  it("treats bullet-style summaries as tldr plus bullets", () => {
    const summary =
      "已完成订单模块。\n- 新增订单 API\n- 补充了单测\n- 风险：库存并发未覆盖";
    const parsed = parseHandoffSummary(summary);
    expect(parsed.kind).toBe("bullets");
    if (parsed.kind !== "bullets") return;
    expect(parsed.tldr).toBe("已完成订单模块。");
    expect(parsed.bullets).toHaveLength(3);
    expect(parsed.bullets[2]).toBe("风险：库存并发未覆盖");
  });

  it("falls back to first sentence as tldr for plain text", () => {
    const parsed = parseHandoffSummary(
      "冒烟脚本已在预览环境跑通。全部符合验收清单。",
    );
    expect(parsed.kind).toBe("plain");
    if (parsed.kind !== "plain") return;
    expect(parsed.tldr).toBe("冒烟脚本已在预览环境跑通。");
    expect(parsed.rest).toBe("全部符合验收清单。");
  });

  it("handles empty and single-sentence summaries", () => {
    expect(parseHandoffSummary("")).toEqual({
      kind: "plain",
      tldr: "",
      rest: "",
    });
    const single = parseHandoffSummary("完成。");
    expect(single).toEqual({ kind: "plain", tldr: "完成。", rest: "" });
  });

  it("does not tag a lone R mention as a risk list", () => {
    const parsed = parseHandoffSummary("【说明】参考 R1 的写法完成了实现。");
    expect(parsed.kind).toBe("sections");
    if (parsed.kind !== "sections") return;
    expect(parsed.sections[0].risks).toBeNull();
  });
});
