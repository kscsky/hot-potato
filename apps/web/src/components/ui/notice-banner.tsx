import type { ReactNode } from "react";

export function NoticeBanner({ children }: { children: ReactNode }) {
  return (
    <div className="mt-5 flex items-start gap-2.5 rounded-[12px] bg-warning-soft px-4 py-3 text-sm leading-relaxed text-warning-ink">
      <span aria-hidden="true" className="font-semibold">
        !
      </span>
      <span>{children}</span>
    </div>
  );
}
