export const AGENT_COLORS = {
  potato: "#8A5A2B",
  ember: "#D94B2B",
  butter: "#F0B843",
  leaf: "#4A6A45",
  ink: "#24170F",
} as const;

export type AgentColorName = keyof typeof AGENT_COLORS;

export const AGENT_COLOR_NAMES = Object.keys(AGENT_COLORS) as AgentColorName[];

export const AGENT_COLOR_LABELS: Record<AgentColorName, string> = {
  potato: "土豆棕",
  ember: "炭火红",
  butter: "黄油黄",
  leaf: "叶绿",
  ink: "墨黑",
};

export function agentColor(name: string | null | undefined): string {
  if (name && name in AGENT_COLORS) {
    return AGENT_COLORS[name as AgentColorName];
  }
  return AGENT_COLORS.potato;
}

export function foregroundFor(colorName: string | null | undefined): string {
  return colorName === "butter" ? "#24170F" : "#FFF8EA";
}
