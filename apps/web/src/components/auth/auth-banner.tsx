import type { ReactNode } from "react";

type AuthBannerTone = "danger" | "info" | "success";

const toneClasses: Record<AuthBannerTone, string> = {
  danger: "bg-danger-soft text-[#7f3733]",
  info: "bg-teal-soft text-[#244e53]",
  success: "bg-success-soft text-leaf",
};

const badgeClasses: Record<AuthBannerTone, string> = {
  danger: "bg-[#eccfca]",
  info: "bg-[#cfdfe0]",
  success: "bg-[#cfe5d9]",
};

const marks: Record<AuthBannerTone, string> = {
  danger: "!",
  info: "i",
  success: "✓",
};

export function AuthBanner({
  tone = "danger",
  role = "alert",
  children,
}: {
  tone?: AuthBannerTone;
  role?: "alert" | "note" | "status";
  children: ReactNode;
}) {
  return (
    <div
      role={role}
      className={`mt-6 flex items-start gap-2.5 rounded-[12px] px-3.5 py-3 text-sm leading-relaxed ${toneClasses[tone]}`}
    >
      <span
        aria-hidden="true"
        className={`mt-px flex h-4 w-4 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold ${badgeClasses[tone]}`}
      >
        {marks[tone]}
      </span>
      <div className="min-w-0">{children}</div>
    </div>
  );
}
