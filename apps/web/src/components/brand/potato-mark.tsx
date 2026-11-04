type MarkProps = {
  className?: string;
};

export function PotatoMark({ className }: MarkProps) {
  return (
    <svg
      viewBox="0 0 64 64"
      fill="none"
      aria-hidden="true"
      className={className}
    >
      <g
        stroke="var(--color-ink-muted)"
        strokeWidth="2.5"
        strokeLinecap="round"
        opacity="0.6"
      >
        <path d="M24 15.5c-2.6-2.6-2.6-5.2 0-7.8" />
        <path d="M33 13c-2.6-2.6-2.6-5.2 0-7.8" />
        <path d="M42 15.5c-2.6-2.6-2.6-5.2 0-7.8" />
      </g>
      <path
        d="M12 37.5c0-11 8.6-18.5 20-18.5s19 7.2 19 17.5c0 11-8 18.5-20 18.5s-19-7-19-17.5Z"
        fill="var(--color-potato)"
      />
      <path
        d="M19.5 31.5c1.7-5.3 6-8.6 11.7-9.2"
        stroke="var(--color-potato-light)"
        strokeWidth="4"
        strokeLinecap="round"
      />
      <ellipse cx="26.5" cy="38" rx="2.1" ry="2.7" fill="var(--color-ink)" />
      <ellipse cx="38.5" cy="34" rx="2.1" ry="2.7" fill="var(--color-ink)" />
      <path
        d="M10 52h30"
        stroke="var(--color-ember)"
        strokeWidth="3.5"
        strokeLinecap="round"
      />
      <path
        d="m35.5 46.5 5.5 5.5-5.5 5.5"
        stroke="var(--color-ember)"
        strokeWidth="3.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

export function Wordmark({ className }: MarkProps) {
  return (
    <span className={`inline-flex items-center gap-2.5 ${className ?? ""}`}>
      <PotatoMark className="h-9 w-9 shrink-0" />
      <span className="font-display text-2xl font-semibold tracking-tight text-ink">
        Hot Potato
      </span>
    </span>
  );
}
