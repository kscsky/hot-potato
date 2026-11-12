"use client";

import { Fragment, useMemo, useState } from "react";
import { parseHandoffSummary, type HandoffSection } from "@/lib/handoff";

function RiskList({ section }: { section: HandoffSection }) {
  return (
    <div className="mt-3">
      <p className="flex items-center gap-2 text-[13px] font-semibold text-[#61747b]">
        <span className="h-[7px] w-[7px] rounded-full bg-[#c9852c]" />
        {section.title}
      </p>
      <div className="ml-[15px] mt-2 grid grid-cols-[auto_minmax(0,1fr)] items-baseline gap-x-2.5 gap-y-[7px] text-[13.5px] leading-[1.65] text-ink-muted">
        {(section.risks ?? []).map((risk, index) => (
          <Fragment key={`${risk.tag}-${index}`}>
            {risk.tag ? (
              <span className="h-fit rounded-[6px] bg-[rgba(182,72,67,0.1)] px-1.5 py-px text-center text-[11px] font-semibold leading-[1.7] text-[#b04a41]">
                {risk.tag}
              </span>
            ) : (
              <span />
            )}
            <span>{risk.text}</span>
          </Fragment>
        ))}
      </div>
    </div>
  );
}

function SectionFold({
  section,
  defaultOpen,
}: {
  section: HandoffSection;
  defaultOpen: boolean;
}) {
  const [open, setOpen] = useState(defaultOpen);
  return (
    <details
      className="handoff-fold mt-2.5"
      open={open}
      onToggle={(event) => setOpen(event.currentTarget.open)}
    >
      <summary className="flex cursor-pointer list-none items-center gap-2 py-1 text-[13px] font-semibold text-[#61747b]">
        <span className="handoff-fold-chevron" aria-hidden="true" />
        <span className="h-[7px] w-[7px] rounded-full bg-[#6aaf93]" />
        {section.title}
      </summary>
      <p className="ml-[21px] mt-1 whitespace-pre-wrap text-[13.5px] leading-[1.7] text-ink-muted">
        {section.body}
      </p>
    </details>
  );
}

export function HandoffSummary({ summary }: { summary: string }) {
  const parsed = useMemo(() => parseHandoffSummary(summary), [summary]);

  if (parsed.kind === "plain") {
    return (
      <div className="mt-2 text-[15px] leading-[1.75]">
        <p className="font-semibold">{parsed.tldr}</p>
        {parsed.rest ? (
          <p className="mt-1.5 whitespace-pre-wrap text-[13.5px] leading-[1.7] text-ink-muted">
            {parsed.rest}
          </p>
        ) : null}
      </div>
    );
  }

  if (parsed.kind === "bullets") {
    return (
      <div className="mt-2">
        {parsed.tldr ? (
          <p className="text-[15px] font-semibold leading-[1.65]">
            {parsed.tldr}
          </p>
        ) : null}
        <ul className="mt-2 space-y-1.5 text-[13.5px] leading-[1.7] text-ink-muted">
          {parsed.bullets.map((bullet, index) => (
            <li key={index} className="flex gap-2">
              <span
                className="mt-[9px] h-[7px] w-[7px] shrink-0 rounded-full bg-[#6aaf93]"
                aria-hidden="true"
              />
              <span>{bullet}</span>
            </li>
          ))}
        </ul>
      </div>
    );
  }

  return (
    <div className="mt-2">
      {parsed.tldr ? (
        <p className="text-[15px] font-semibold leading-[1.65]">
          {parsed.tldr}
        </p>
      ) : null}
      {parsed.sections.map((section, index) =>
        section.risks ? (
          <RiskList key={section.title} section={section} />
        ) : (
          <SectionFold
            key={section.title}
            section={section}
            defaultOpen={index === 0}
          />
        ),
      )}
    </div>
  );
}
