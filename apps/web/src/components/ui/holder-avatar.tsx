import { agentColor, foregroundFor } from "@/lib/agent-colors";

type HolderAvatarProps = {
  kind: "member" | "agent";
  label: string;
  color?: string | null;
  size?: "sm" | "md" | "lg";
  className?: string;
};

const sizes = {
  sm: "h-7 w-7 text-[12px]",
  md: "h-8 w-8 text-[13px]",
  lg: "h-11 w-11 text-base",
};

export function HolderAvatar({
  kind,
  label,
  color,
  size = "md",
  className,
}: HolderAvatarProps) {
  const initials = label
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((word) => word[0]?.toUpperCase() ?? "")
    .join("");

  if (kind === "agent") {
    return (
      <span
        aria-hidden="true"
        className={`inline-flex shrink-0 items-center justify-center rounded-[9px] font-semibold ${sizes[size]} ${className ?? ""}`}
        style={{
          backgroundColor: agentColor(color),
          color: foregroundFor(color),
        }}
      >
        {initials || "A"}
      </span>
    );
  }

  return (
    <span
      aria-hidden="true"
      className={`inline-flex shrink-0 items-center justify-center rounded-full bg-teal-soft font-semibold text-ink ${sizes[size]} ${className ?? ""}`}
    >
      {initials || "H"}
    </span>
  );
}
