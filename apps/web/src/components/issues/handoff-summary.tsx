"use client";

import { useMemo } from "react";
import { parseHandoffSummary, type HandoffSection } from "@/lib/handoff";

const RAIL_COLORS = ["#0d7480", "#28765d", "#172b33", "#e8aa45"];

export function SectionLabel({
  title,
  color = "#0d7480",
}: {
  title: string;
  color?: string;
}) {
  return (
    <p className="flex items-center gap-2.5 text-[11px] font-bold tracking-[0.14em] text-[#6f838a] uppercase">
      <span
        className="h-[7px] w-[7px] shrink-0 rounded-full"
        style={{ background: color }}
        aria-hidden="true"
      />
      {title}
      <span className="h-px flex-1 bg-[#e2e9ea]" aria-hidden="true" />
    </p>
  );
}

function TldrStrip({ text }: { text: string }) {
  return (
    <p className="rounded-[12px] border-l-[3px] border-ember bg-teal-soft px-4 py-3 text-[13.5px] leading-[1.65] font-medium text-[#17383f]">
      {text}
    </p>
  );
}

function RiskCards({ section }: { section: HandoffSection }) {
  return (
    <div className="grid gap-2">
      {(section.risks ?? []).map((risk, index) => (
        <div
          key={`${risk.tag}-${index}`}
          className="flex gap-2.5 rounded-[12px] border border-[#eed9ae] bg-warning-soft px-3.5 py-3"
        >
          {risk.tag ? (
            <span className="mt-0.5 h-fit shrink-0 rounded-[7px] bg-[#f4e2bd] px-2 py-0.5 text-[11px] font-extrabold text-[#8a5b13]">
              {risk.tag}
            </span>
          ) : null}
          <p className="text-[13px] leading-[1.55] text-[#6b4d17]">
            {risk.text}
          </p>
        </div>
      ))}
    </div>
  );
}

function FactCard({
  section,
  index,
}: {
  section: HandoffSection;
  index: number;
}) {
  const color = RAIL_COLORS[index % RAIL_COLORS.length];
  return (
    <div className="grid grid-cols-[4px_minmax(0,1fr)] overflow-hidden rounded-[12px] border border-[#e4ebec] bg-paper-raised">
      <span style={{ background: color }} aria-hidden="true" />
      <div className="px-3.5 py-3">
        <h4 className="mb-1 flex items-center gap-2 text-[12.5px] font-bold text-[#24424a]">
          <span
            className="grid h-[18px] w-[18px] shrink-0 place-items-center rounded-[6px] text-[10.5px] font-bold text-white"
            style={{ background: color }}
            aria-hidden="true"
          >
            {section.title.slice(0, 1)}
          </span>
          {section.title}
        </h4>
        <p className="text-[13px] leading-[1.6] whitespace-pre-wrap text-[#45565c]">
          {section.body}
        </p>
      </div>
    </div>
  );
}

export function HandoffSummary({ summary }: { summary: string }) {
  const parsed = useMemo(() => parseHandoffSummary(summary), [summary]);

  if (parsed.kind === "plain") {
    return (
      <div className="grid gap-2.5">
        {parsed.tldr ? <TldrStrip text={parsed.tldr} /> : null}
        {parsed.rest ? (
          <p className="text-[13.5px] leading-[1.7] whitespace-pre-wrap text-[#45565c]">
            {parsed.rest}
          </p>
        ) : null}
      </div>
    );
  }

  if (parsed.kind === "bullets") {
    return (
      <div className="grid gap-2.5">
        {parsed.tldr ? <TldrStrip text={parsed.tldr} /> : null}
        <div className="grid grid-cols-[4px_minmax(0,1fr)] overflow-hidden rounded-[12px] border border-[#e4ebec] bg-paper-raised">
          <span style={{ background: RAIL_COLORS[0] }} aria-hidden="true" />
          <ul className="grid gap-1.5 px-3.5 py-3 text-[13px] leading-[1.6] text-[#45565c]">
            {parsed.bullets.map((bullet, index) => (
              <li key={index} className="flex gap-2">
                <span
                  className="mt-[8px] h-[6px] w-[6px] shrink-0 rounded-full bg-ember"
                  aria-hidden="true"
                />
                <span>{bullet}</span>
              </li>
            ))}
          </ul>
        </div>
        {parsed.trailing ? (
          <p
            className={`rounded-[10px] px-3.5 py-2.5 text-[12.5px] leading-[1.65] whitespace-pre-wrap ${
              parsed.trailing.startsWith("风险")
                ? "border border-[#eed9ae] bg-[#fff8e9] text-[#6b4d17]"
                : "text-[#45565c]"
            }`}
          >
            {parsed.trailing}
          </p>
        ) : null}
      </div>
    );
  }

  const riskSections = parsed.sections.filter((section) => section.risks);
  const factSections = parsed.sections.filter((section) => !section.risks);

  return (
    <div className="grid gap-4">
      {parsed.tldr ? <TldrStrip text={parsed.tldr} /> : null}
      {factSections.length > 0 ? (
        <>
          <SectionLabel title="交付摘要" />
          <div className="grid gap-2.5">
            {factSections.map((section, index) => (
              <FactCard key={section.title} section={section} index={index} />
            ))}
          </div>
        </>
      ) : null}
      {riskSections.map((section) => (
        <div key={section.title} className="grid gap-2.5">
          <SectionLabel title={section.title} color="#e8aa45" />
          <RiskCards section={section} />
        </div>
      ))}
    </div>
  );
}
