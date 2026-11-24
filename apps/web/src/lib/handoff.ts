export type HandoffRisk = {
  tag: string;
  text: string;
};

export type HandoffSection = {
  title: string;
  body: string;
  risks: HandoffRisk[] | null;
};

export type ParsedHandoffSummary =
  | { kind: "sections"; tldr: string; sections: HandoffSection[] }
  | { kind: "bullets"; tldr: string; bullets: string[]; trailing: string }
  | { kind: "plain"; tldr: string; rest: string };

const SECTION_RE = /【([^【】]+)】/g;
const RISK_TITLE_RE = /风险|风险点|注意/;
const STANDALONE_RISK_RE = /(?:^|\n)\s*R\d+\s*[:：.]?\s*/;
const RISK_ITEM_RE = /(?:^|\n|[；;])\s*(R\d+)\s*[:：.]?\s*/g;

function parseRisks(title: string, body: string): HandoffRisk[] | null {
  const matches = [...body.matchAll(RISK_ITEM_RE)];
  if (matches.length > 0) {
    const risks: HandoffRisk[] = [];
    const prefix = body.slice(0, matches[0].index).trim();
    if (prefix) risks.push({ tag: "", text: prefix });
    for (let index = 0; index < matches.length; index++) {
      const match = matches[index];
      const start = (match.index ?? 0) + match[0].length;
      const end =
        index + 1 < matches.length ? matches[index + 1].index : body.length;
      const text = body.slice(start, end).trim();
      if (text) risks.push({ tag: match[1], text });
    }
    return risks.length > 0 ? risks : null;
  }

  if (!RISK_TITLE_RE.test(title)) return null;
  const items = body
    .split(/[；;]\s*|\n+/)
    .map((item) => item.trim())
    .filter(Boolean);
  return items.length >= 2 ? items.map((text) => ({ tag: "", text })) : null;
}

function parseSection(title: string, body: string): HandoffSection[] {
  if (RISK_TITLE_RE.test(title)) {
    return [{ title, body, risks: parseRisks(title, body) }];
  }

  const standaloneRisk = STANDALONE_RISK_RE.exec(body);
  if (!standaloneRisk) return [{ title, body, risks: null }];

  const factBody = body.slice(0, standaloneRisk.index).trim();
  const riskBody = body.slice(standaloneRisk.index).trim();
  const risks = parseRisks("主要风险", riskBody);
  if (!risks) return [{ title, body, risks: null }];

  const sections: HandoffSection[] = [];
  if (factBody) sections.push({ title, body: factBody, risks: null });
  sections.push({ title: "主要风险", body: riskBody, risks });
  return sections;
}

function splitTldr(text: string): { tldr: string; rest: string } {
  const newline = text.indexOf("\n");
  const period = text.indexOf("。");
  let cut = -1;
  if (newline >= 0 && period >= 0) {
    cut = Math.min(newline, period + 1);
  } else if (newline >= 0) {
    cut = newline;
  } else if (period >= 0) {
    cut = period + 1;
  }
  if (cut <= 0 || cut >= text.length) {
    return { tldr: text, rest: "" };
  }
  return { tldr: text.slice(0, cut).trim(), rest: text.slice(cut).trim() };
}

export function parseHandoffSummary(summary: string): ParsedHandoffSummary {
  const text = summary.replace(/\r\n/g, "\n").trim();
  if (!text) return { kind: "plain", tldr: "", rest: "" };

  const matches = [...text.matchAll(SECTION_RE)];
  if (matches.length > 0) {
    const tldr = text.slice(0, matches[0].index).trim();
    const sections = matches.flatMap((match, index) => {
      const start = (match.index ?? 0) + match[0].length;
      const end =
        index + 1 < matches.length ? matches[index + 1].index : text.length;
      const title = match[1].trim();
      const body = text.slice(start, end).trim();
      return parseSection(title, body);
    });
    return { kind: "sections", tldr, sections };
  }

  const lines = text
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);
  const bulletLines = lines.filter((line) => line.startsWith("- "));
  const firstBullet = lines.findIndex((line) => line.startsWith("- "));
  const lastBullet = lines.reduce(
    (last, line, index) => (line.startsWith("- ") ? index : last),
    -1,
  );
  const hasInnerProse = lines
    .slice(firstBullet + 1, lastBullet)
    .some((line) => !line.startsWith("- "));
  if (
    bulletLines.length >= 2 &&
    bulletLines.length >= lines.length - 1 &&
    !hasInnerProse
  ) {
    return {
      kind: "bullets",
      tldr: lines.slice(0, firstBullet).join("\n"),
      bullets: bulletLines.map((line) => line.slice(2)),
      trailing: lines.slice(lastBullet + 1).join("\n"),
    };
  }

  const { tldr, rest } = splitTldr(text);
  return { kind: "plain", tldr, rest };
}

export type BriefBranch = {
  title: string | null;
  body: string;
};

// 只认开头、空白/换行或句读之后、从 1 开始的连续编号列表（1) 2） 3. 4、），
// 避免把「3.82」「50 个」这类正文数字当成列表标记。
// 英文句点必须紧跟空白才视为列表标记（排除小数），其他记号允许直接接正文。
const BRIEF_MARKER_RE =
  /(?:^|(?<=[。！？!?；;])|(?<=\s))(\d+)(?:[)）]|、|[.](?=\s))\s*/g;

export function splitBriefBranches(text: string): BriefBranch[] | null {
  const matches = [...text.matchAll(BRIEF_MARKER_RE)];
  if (matches.length < 2) return null;
  for (let index = 0; index < matches.length; index++) {
    if (Number(matches[index][1]) !== index + 1) return null;
  }
  return matches.map((match, index) => {
    const start = (match.index ?? 0) + match[0].length;
    const end =
      index + 1 < matches.length ? matches[index + 1].index : text.length;
    const body = text.slice(start, end).trim();
    // 只有模型显式写了「标题：正文」才拆标题；没有就不造标题，
    // 不做定长截断，避免半个单词的标题和正文重复。
    const titleCut = body.search(/[：:]/);
    const candidate = titleCut > 0 ? body.slice(0, titleCut).trim() : "";
    const remainder = titleCut > 0 ? body.slice(titleCut + 1) : "";
    const syntaxColon =
      (/^[a-z][a-z\d+.-]*$/i.test(candidate) && remainder.startsWith("//")) ||
      (/^[a-z]$/i.test(candidate) && /^[\\/]/.test(remainder)) ||
      (/^\d{1,2}$/.test(candidate) && /^\d{2}(?:\D|$)/.test(remainder));
    const title =
      titleCut > 0 && titleCut <= 24 && !syntaxColon ? candidate : null;
    return {
      title,
      body: title ? body.slice(titleCut + 1).trim() : body,
    };
  });
}
