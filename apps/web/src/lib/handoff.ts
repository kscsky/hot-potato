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
  | { kind: "bullets"; tldr: string; bullets: string[] }
  | { kind: "plain"; tldr: string; rest: string };

const SECTION_RE = /【([^【】]+)】/g;
const RISK_TAG_RE = /^(R\d+)\s*[:：.]?\s*(.*)$/;
const RISK_TITLE_RE = /风险|风险点|注意/;

function parseRisks(title: string, body: string): HandoffRisk[] | null {
  if (!RISK_TITLE_RE.test(title) && !/R\d+/.test(body)) return null;
  const items = body
    .split(/[；;]\s*|\n+/)
    .map((item) => item.trim())
    .filter(Boolean);
  const risks: HandoffRisk[] = [];
  for (const item of items) {
    const match = item.match(RISK_TAG_RE);
    if (match) {
      risks.push({ tag: match[1], text: match[2] });
    } else if (item) {
      risks.push({ tag: "", text: item });
    }
  }
  return risks.length >= 2 ? risks : null;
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
    const sections = matches.map((match, index) => {
      const start = (match.index ?? 0) + match[0].length;
      const end =
        index + 1 < matches.length ? matches[index + 1].index : text.length;
      const title = match[1].trim();
      const body = text.slice(start, end).trim();
      return { title, body, risks: parseRisks(title, body) };
    });
    return { kind: "sections", tldr, sections };
  }

  const lines = text
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);
  const bulletLines = lines.filter((line) => line.startsWith("- "));
  if (bulletLines.length >= 2 && bulletLines.length >= lines.length - 1) {
    const tldr = lines.find((line) => !line.startsWith("- ")) ?? "";
    return {
      kind: "bullets",
      tldr,
      bullets: bulletLines.map((line) => line.slice(2)),
    };
  }

  const { tldr, rest } = splitTldr(text);
  return { kind: "plain", tldr, rest };
}
