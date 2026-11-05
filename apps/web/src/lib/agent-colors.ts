export const AGENT_COLORS = {
  potato: "#0d7480",
  ember: "#b64843",
  butter: "#e8aa45",
  leaf: "#28765d",
  ink: "#172b33",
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
  return colorName === "butter" ? "#173b42" : "#f2f8f7";
}
