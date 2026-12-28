"use client";

import { useTranslation } from "react-i18next";
import type { TaskWorkflowUsage, WorkflowUsageVisit } from "@/lib/types/workflow-usage";
import {
  formatMetric,
  formatWorkflowDuration,
  workflowUsageStepName,
} from "@/lib/utils/workflow-usage";
import { cn } from "@/lib/utils";
import { WAITING_PATTERN_CLASS } from "./workflow-usage-bar";
import { formatRangeTime, visitEnd, visitRangeText } from "./workflow-usage-visit-time";

export type TimelineDomain = { from: number; to: number };
export type TimelineSpan = { left: number; width: number };

/** The time axis every visit is drawn against. */
export function timelineDomain(usage: TaskWorkflowUsage): TimelineDomain {
  const starts: number[] = [];
  const ends: number[] = [];
  for (const step of usage.steps) {
    for (const visit of step.visits) {
      starts.push(Date.parse(visit.entered_at));
      const recorded = [...visit.segments, ...(visit.active_segments ?? [])].map((s) => s.to);
      const end = visitEnd(visit) ?? (visit.current ? usage.as_of : visit.entered_at);
      ends.push(...[end, ...recorded].map((value) => Date.parse(value)));
    }
  }
  if (starts.length === 0) return { from: 0, to: 0 };
  return { from: Math.min(...starts), to: Math.max(...ends) };
}

/** Places a recorded interval on the axis as percentages. */
export function timelineSpan(
  span: { from: string; to: string },
  domain: TimelineDomain,
): TimelineSpan {
  const length = domain.to - domain.from;
  if (length <= 0) return { left: 0, width: 0 };
  const clamp = (value: number) => Math.min(100, Math.max(0, value));
  const left = clamp(((Date.parse(span.from) - domain.from) / length) * 100);
  const right = clamp(((Date.parse(span.to) - domain.from) / length) * 100);
  return { left, width: Math.max(0, right - left) };
}

function useVisitDescription() {
  const { t } = useTranslation();
  return (step: string, visit: WorkflowUsageVisit) => {
    const unknown = t("task:workflowUsage.unknown");
    const duration = (value?: { ms: number }) =>
      value ? formatWorkflowDuration(t, value.ms) : unknown;
    return t("task:workflowUsage.visitDescription", {
      step,
      number: visit.number,
      ...visitRangeText(t, visit),
      active: duration(visit.measure.active),
      waiting: duration(visit.measure.waiting),
    });
  };
}

function Track({ children }: { children: React.ReactNode }) {
  return <div className="relative h-4 w-full rounded-sm bg-muted/50">{children}</div>;
}

/** Waiting is striped over the open periods; active intervals are solid above. */
function VisitBar({
  visit,
  domain,
  label,
}: {
  visit: WorkflowUsageVisit;
  domain: TimelineDomain;
  label: string;
}) {
  const block = (span: { from: string; to: string }, className: string, kind: string) => {
    const { left, width } = timelineSpan(span, domain);
    return (
      <span
        key={`${kind}-${span.from}`}
        data-kind={kind}
        className={cn("absolute inset-y-0 min-w-px", className)}
        style={{ left: `${left}%`, width: `${width}%` }}
      />
    );
  };
  return (
    <span role="img" aria-label={label} title={label} className="contents">
      {visit.segments.map((span) =>
        block(span, visit.measure.waiting ? WAITING_PATTERN_CLASS : "border border-dashed", "open"),
      )}
      {(visit.active_segments ?? []).map((span) => block(span, "bg-primary", "active"))}
    </span>
  );
}

function TimelineLegend() {
  const { t } = useTranslation();
  const item = (label: string, className: string) => (
    <span className="flex items-center gap-1">
      <span className={cn("h-3 w-4 rounded-sm", className)} aria-hidden="true" />
      {label}
    </span>
  );
  return (
    <div className="flex gap-4 text-xs text-muted-foreground">
      {item(t("task:workflowUsage.active"), "bg-primary")}
      {item(t("task:workflowUsage.waiting"), WAITING_PATTERN_CLASS)}
    </div>
  );
}

/** Desktop: one track per step with every visit at its real position. */
export function WorkflowUsageTimeline({ usage }: { usage: TaskWorkflowUsage }) {
  const { t } = useTranslation();
  const describe = useVisitDescription();
  const domain = timelineDomain(usage);
  return (
    <section className="space-y-1" data-testid="workflow-usage-timeline">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-xs font-semibold text-muted-foreground">
          {t("task:workflowUsage.timelineTitle")}
        </h3>
        <TimelineLegend />
      </div>
      {usage.steps.map((step) => {
        const name = workflowUsageStepName(t, step);
        return (
          <div key={step.key} className="grid grid-cols-[minmax(6rem,12rem)_1fr] gap-2">
            <span className="truncate text-xs">{name}</span>
            <Track>
              {step.visits.map((visit) => (
                <VisitBar
                  key={visit.id}
                  visit={visit}
                  domain={domain}
                  label={describe(name, visit)}
                />
              ))}
            </Track>
          </div>
        );
      })}
      {domain.to > domain.from && (
        <div className="grid grid-cols-[minmax(6rem,12rem)_1fr] gap-2 text-xs text-muted-foreground">
          <span />
          <span className="flex justify-between tabular-nums">
            <span>{formatRangeTime(domain.from, domain.from, domain.to)}</span>
            <span>{formatRangeTime(domain.to, domain.from, domain.to)}</span>
          </span>
        </div>
      )}
    </section>
  );
}

/** Phones: newest visit first, each with its bar and the same facts as text. */
export function WorkflowUsageVisitTimeline({ usage }: { usage: TaskWorkflowUsage }) {
  const { t } = useTranslation();
  const describe = useVisitDescription();
  const domain = timelineDomain(usage);
  const visits = usage.steps
    .flatMap((step) => step.visits.map((visit) => ({ step, visit })))
    .sort((a, b) => Date.parse(b.visit.entered_at) - Date.parse(a.visit.entered_at));
  return (
    <div className="space-y-3" data-testid="workflow-usage-visit-timeline">
      <TimelineLegend />
      <ul className="space-y-3">
        {visits.map(({ step, visit }) => {
          const name = workflowUsageStepName(t, step);
          return (
            <li key={visit.id} className="space-y-1">
              <div className="flex justify-between gap-2 text-sm">
                <span className="min-w-0 truncate">
                  {name}
                  {visit.number > 1 && (
                    <span className="ml-2 text-xs text-muted-foreground">
                      {t("task:workflowUsage.return")}
                    </span>
                  )}
                </span>
                <span className="shrink-0 tabular-nums">
                  {formatMetric(t, visit.measure, "cost")}
                </span>
              </div>
              <Track>
                <VisitBar visit={visit} domain={domain} label={describe(name, visit)} />
              </Track>
              <p className="text-xs text-muted-foreground">{describe(name, visit)}</p>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
