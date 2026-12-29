import type { TFunction } from "i18next";
import type {
  TaskWorkflowUsage,
  WorkflowUsageMeasure,
  WorkflowUsageStep,
} from "@/lib/types/workflow-usage";
import { formatNumber } from "@/lib/i18n/formats";
import { formatUsageCost } from "@/lib/utils/conversation-usage";

export const WORKFLOW_USAGE_METRICS = ["cost", "time", "tokens", "turns"] as const;
export type WorkflowUsageMetric = (typeof WORKFLOW_USAGE_METRICS)[number];

export function metricLabels(t: TFunction): Record<WorkflowUsageMetric, string> {
  return {
    cost: t("task:workflowUsage.estCost"),
    time: t("task:workflowUsage.agentTime"),
    tokens: t("task:workflowUsage.tokens"),
    turns: t("task:workflowUsage.turns"),
  };
}

export function formatCompactTokens(value: string): string {
  return formatNumber(Number(value), { notation: "compact", maximumFractionDigits: 1 });
}

/** Appends the "at least" mark to a value that omits something. */
export function markPartial(value: string, partial?: boolean): string {
  return partial ? `${value}+` : value;
}

export function formatWorkflowDuration(t: TFunction, ms: number): string {
  const seconds = Math.floor(ms / 1000);
  const minutes = Math.floor(seconds / 60);
  const hours = Math.floor(minutes / 60);
  if (hours >= 48) {
    return t("task:workflowUsage.duration.daysHours", {
      days: Math.floor(hours / 24),
      hours: hours % 24,
    });
  }
  if (hours > 0) {
    return t("task:workflowUsage.duration.hoursMinutes", { hours, minutes: minutes % 60 });
  }
  // Seconds stay visible while a rounded minute would make short parts not add up.
  if (minutes > 0 && minutes < 10 && seconds % 60 > 0) {
    return t("task:workflowUsage.duration.minutesSeconds", { minutes, seconds: seconds % 60 });
  }
  if (minutes > 0) return t("task:workflowUsage.duration.minutes", { minutes });
  return t("task:workflowUsage.duration.seconds", { seconds });
}

/** The number a metric compares rows by, or null when it is unknown. */
export function metricAmount(
  measure: WorkflowUsageMeasure,
  metric: WorkflowUsageMetric,
): number | null {
  switch (metric) {
    case "cost":
      return measure.usage.cost ? Number(measure.usage.cost.subcents) : null;
    case "tokens":
      return measure.usage.events > 0 && !measure.usage.tokens_unavailable
        ? Number(measure.usage.tokens.total)
        : null;
    case "turns":
      return measure.turns;
    case "time":
      return measure.agent_time?.ms ?? null;
  }
}

export function formatMetric(
  t: TFunction,
  measure: WorkflowUsageMeasure,
  metric: WorkflowUsageMetric,
): string {
  const unknown = t("task:workflowUsage.unknown");
  switch (metric) {
    case "cost": {
      const cost = measure.usage.cost;
      const text = formatUsageCost(cost?.subcents);
      return text ? markPartial(text, cost?.partial) : t("common:unavailable");
    }
    case "tokens":
      return measure.usage.events > 0 && !measure.usage.tokens_unavailable
        ? markPartial(formatCompactTokens(measure.usage.tokens.total), measure.usage.tokens_partial)
        : t("common:unavailable");
    case "turns":
      return formatNumber(measure.turns);
    case "time":
      return measure.agent_time
        ? markPartial(formatWorkflowDuration(t, measure.agent_time.ms), measure.agent_time.partial)
        : unknown;
  }
}

/** A row's share of the task total, or null when either amount is unknown. */
export function metricShare(
  measure: WorkflowUsageMeasure,
  totals: WorkflowUsageMeasure,
  metric: WorkflowUsageMetric,
): number | null {
  const value = metricAmount(measure, metric);
  const total = metricAmount(totals, metric);
  if (value === null || !total) return null;
  return Math.min(1, Math.max(0, value / total));
}

/** Appends an older page of visits. Totals and visit counts cover every page. */
export function mergeWorkflowUsagePage(
  newer: TaskWorkflowUsage,
  older: TaskWorkflowUsage,
): TaskWorkflowUsage {
  const olderSteps = new Map(older.steps.map((step) => [step.key, step]));
  const steps = newer.steps.map((step): WorkflowUsageStep => {
    const match = olderSteps.get(step.key);
    if (!match) return step;
    const known = new Set(step.visits.map((visit) => visit.id));
    const added = match.visits.filter((visit) => !known.has(visit.id));
    return { ...step, visits: [...added, ...step.visits] };
  });
  return { ...newer, steps, hidden_visits: older.hidden_visits, next_before: older.next_before };
}

/** Adds the time since the snapshot to the running visit, its step and the total. */
export function tickWorkflowUsage(usage: TaskWorkflowUsage, sinceMs: number): TaskWorkflowUsage {
  if (sinceMs <= 0 || usage.activity !== "running") return usage;
  const tick = (measure: WorkflowUsageMeasure): WorkflowUsageMeasure => ({
    ...measure,
    agent_time: { ...measure.agent_time, ms: (measure.agent_time?.ms ?? 0) + sinceMs },
  });
  let ticked = false;
  const steps = usage.steps.map((step) => {
    if (!isCurrentStep(step)) return step;
    ticked = true;
    return {
      ...step,
      measure: tick(step.measure),
      visits: step.visits.map((visit) =>
        visit.current ? { ...visit, measure: tick(visit.measure) } : visit,
      ),
    };
  });
  return ticked ? { ...usage, steps, totals: tick(usage.totals) } : usage;
}

export function workflowUsageStepName(t: TFunction, step: WorkflowUsageStep): string {
  if (step.other) return t("task:workflowUsage.otherSteps");
  if (step.removed || !step.name) return t("task:workflowUsage.removedStep");
  return step.name;
}

export function isCurrentStep(step: WorkflowUsageStep): boolean {
  return step.visits.some((visit) => visit.current);
}

/** False for a visited step in which no agent has done anything. */
export function hasAgentWork(measure: WorkflowUsageMeasure): boolean {
  return measure.turns > 0 || measure.usage.events > 0 || (measure.agent_time?.ms ?? 0) > 0;
}

/** Cost, unless the measure has none above zero to compare. */
export function defaultUsageMetric(totals: WorkflowUsageMeasure): WorkflowUsageMetric {
  return (metricAmount(totals, "cost") ?? 0) > 0 ? "cost" : "time";
}

/** A share as a whole percentage; a small one never reads as zero. */
export function formatShare(share: number): string {
  if (share > 0 && share < 0.01) return `<${formatNumber(0.01, { style: "percent" })}`;
  return formatNumber(share, { style: "percent", maximumFractionDigits: 0 });
}

/** A task that was given a step but in which no agent has done anything. */
export function isWorkflowUsageEmpty(usage: TaskWorkflowUsage): boolean {
  return !hasAgentWork(usage.totals);
}
