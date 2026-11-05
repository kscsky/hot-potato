type MarkProps = {
  className?: string;
};

export function RelayMark({ className }: MarkProps) {
  return (
    <svg
      viewBox="0 0 40 40"
      fill="none"
      aria-hidden="true"
      className={className}
    >
      <rect width="40" height="40" rx="12" fill="#b8e0d9" />
      <path
        d="M11 14h14m-4-4 4 4-4 4M29 26H15m4-4-4 4 4 4"
        stroke="#173b42"
        strokeWidth="2.2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}
