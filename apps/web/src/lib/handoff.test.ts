import { describe, expect, it } from "vitest";
import { parseHandoffSummary, splitBriefBranches } from "./handoff";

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

  it("keeps a trailing risk after bullets instead of promoting it to tldr", () => {
    const parsed = parseHandoffSummary(
      "- 新增 API\n- 补充测试\n风险：尚未覆盖并发。",
    );
    expect(parsed).toEqual({
      kind: "bullets",
      tldr: "",
      bullets: ["新增 API", "补充测试"],
      trailing: "风险：尚未覆盖并发。",
    });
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

  it("keeps factual R mentions separate and preserves risk mitigation after semicolons", () => {
    const parsed = parseHandoffSummary(
      "【说明】参考 R1 的写法；已完成实现。\nR1 本机 IP 被风控；短期内不要重试，需人工扫码。",
    );
    expect(parsed.kind).toBe("sections");
    if (parsed.kind !== "sections") return;
    expect(parsed.sections).toEqual([
      {
        title: "说明",
        body: "参考 R1 的写法；已完成实现。",
        risks: null,
      },
      {
        title: "主要风险",
        body: "R1 本机 IP 被风控；短期内不要重试，需人工扫码。",
        risks: [
          {
            tag: "R1",
            text: "本机 IP 被风控；短期内不要重试，需人工扫码。",
          },
        ],
      },
    ]);
  });
});

describe("splitBriefBranches", () => {
  // 真实事故样本：第 3 条里的「3.82」曾被误切出一个分支，
  // 导致 5 条说明渲染成 6 张卡片，第 4 张是残句。
  const realWorld = [
    "1) 先拿 CANDIDATE_INTAKE.md 向用户要输入，A（JD）与 B（联系方式+工作经历+教育）两块缺一不可，同时让他拍板经历重心与 QuickWork 提交归属；最省事的路径是要一个现成简历文件的绝对路径。",
    "2) 拿到 JD 后把原文与 company/title/url/job_id 写 jd_source.txt；拿到材料后 extract_resume.py 或用户文本统一落 candidate_source.txt——只能用系统 python，不要用 BossHunter\.venv。",
    "3) resume.json 只调顺序与措辞，禁止新增公司/时间/数字/项目；README 里的数字（如 hot-potato Web 组件测试 50 个、Playwright E2E 19 个、fretwright 平均 3.82 品）必须原样带口径，不得跨经历拼接。",
    "4) 依次跑 validate_candidate.py → render_resume.py（--preview-dir preview），再 Read preview/page1.png 验版式；渲染走 Chrome 157 或 Edge 157 均可。",
    "5) 不要重复踩坑：BossHunter DB 空、9222 无监听、zhipin 代理 code35/直连 code37、web_search key 失效——这四条本棒已实测，别再把时间花在自动采集上，除非用户自己起调试 Chrome 并扫码登录。外网统一走 python urllib 或 gh + HTTPS_PROXY=http://10.1.250.160:7777。",
  ].join("\n");

  it("keeps decimals inside an item instead of splitting a spurious branch", () => {
    const branches = splitBriefBranches(realWorld);
    expect(branches).not.toBeNull();
    expect(branches).toHaveLength(5);
    expect(branches?.[2].body).toContain("平均 3.82 品");
    expect(branches?.[2].body).toContain("不得跨经历拼接");
  });

  it("only splits an explicit short title; otherwise body stands alone", () => {
    const branches = splitBriefBranches(realWorld);
    expect(branches?.[0].title).toBeNull();
    expect(branches?.[0].body).toBe(
      "先拿 CANDIDATE_INTAKE.md 向用户要输入，A（JD）与 B（联系方式+工作经历+教育）两块缺一不可，同时让他拍板经历重心与 QuickWork 提交归属；最省事的路径是要一个现成简历文件的绝对路径。",
    );
    expect(branches?.[4].title).toBe("不要重复踩坑");
    expect(branches?.[4].body.startsWith("BossHunter DB 空")).toBe(true);
  });

  it("splits sequential items on the same line without losing punctuation", () => {
    const branches = splitBriefBranches(
      "1) 若用户贴出目标 JD 文本：只调整简历。2) 若用户提供登录态：重新采集岗位。",
    );
    expect(branches).toEqual([
      { title: "若用户贴出目标 JD 文本", body: "只调整简历。" },
      { title: "若用户提供登录态", body: "重新采集岗位。" },
    ]);
  });

  it("does not turn URL, Windows path, or time colons into titles", () => {
    const branches = splitBriefBranches(
      "1) https://example.com/docs\n2) D:\\IdeaProjects\\demo\n3) 12:30 前完成验证",
    );
    expect(branches).toEqual([
      { title: null, body: "https://example.com/docs" },
      { title: null, body: "D:\\IdeaProjects\\demo" },
      { title: null, body: "12:30 前完成验证" },
    ]);
  });

  it("returns null for a lone numbered item", () => {
    expect(splitBriefBranches("1) 只有一条说明。")).toBeNull();
  });

  it("returns null when numbering is not sequential from 1", () => {
    expect(splitBriefBranches("1) 第一条\n3) 跳号了")).toBeNull();
    expect(splitBriefBranches("2) 不从一开始\n3) 第二条")).toBeNull();
  });

  it("returns null for prose with numbers but no list markers", () => {
    expect(
      splitBriefBranches("平均耗时 3.82 秒。\n共修复 50 个用例，全部通过。"),
    ).toBeNull();
  });

  it("accepts full-width markers and keeps colon titles", () => {
    const branches = splitBriefBranches(
      "1）整理素材：把原始材料归档。\n2、验证结果：跑一遍冒烟。",
    );
    expect(branches).toHaveLength(2);
    expect(branches?.[0]).toEqual({
      title: "整理素材",
      body: "把原始材料归档。",
    });
    expect(branches?.[1]).toEqual({
      title: "验证结果",
      body: "跑一遍冒烟。",
    });
  });
});
