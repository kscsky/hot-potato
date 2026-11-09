import type { ReactNode } from "react";

export type StateIcon = "check" | "mail" | "warning" | "lock";

function Icon({ icon }: { icon: StateIcon }) {
  if (icon === "check") {
    return (
      <svg
        width="24"
        height="24"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-hidden="true"
      >
        <path d="m4 12.5 5 5L20 6.5" />
      </svg>
    );
  }
  if (icon === "mail") {
    return (
      <svg
        width="24"
        height="24"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.7"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-hidden="true"
      >
        <rect x="3" y="5" width="18" height="14" rx="2" />
        <path d="m3 7 9 6 9-6" />
      </svg>
    );
  }
  if (icon === "lock") {
    return (
      <svg
        width="24"
        height="24"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.7"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-hidden="true"
      >
        <rect x="4" y="10" width="16" height="11" rx="2" />
        <path d="M8 10V7a4 4 0 0 1 8 0v3" />
      </svg>
    );
  }
  return (
    <svg
      width="24"
      height="24"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M12 8v5" />
      <path d="M12 17h.01" />
      <path d="M10.3 3.7 2.6 17a2 2 0 0 0 1.7 3h15.4a2 2 0 0 0 1.7-3L13.7 3.7a2 2 0 0 0-3.4 0Z" />
    </svg>
  );
}

type StatePanelProps = {
  icon?: StateIcon;
  title: string;
  children: ReactNode;
  actions?: ReactNode;
  note?: ReactNode;
};

export function StatePanel({
  icon = "check",
  title,
  children,
  actions,
  note,
}: StatePanelProps) {
  return (
    <div className="mt-7 flex flex-col items-center text-center">
      <span className="inline-flex h-16 w-16 items-center justify-center rounded-[20px] bg-teal-soft text-ember-strong">
        <Icon icon={icon} />
      </span>
      <h2 className="mt-5 font-display text-[clamp(24px,3vw,32px)] font-medium tracking-[-0.035em]">
        {title}
      </h2>
      <p className="mt-2.5 max-w-[440px] text-[15px] leading-[1.65] text-ink-muted">
        {children}
      </p>
      {actions ? (
        <div className="mt-6 flex flex-wrap items-center justify-center gap-2.5">
          {actions}
        </div>
      ) : null}
      {note ? (
        <p className="mt-4 text-[13px] leading-relaxed text-ink-muted">
          {note}
        </p>
      ) : null}
    </div>
  );
}
