import type { TFunction } from "i18next";
import { formatNumber } from "@/lib/i18n/formats";
import type { WorkflowStatsStep, WorkflowUsageMeasure } from "@/lib/types/workflow-usage";
import { formatUsageCost } from "@/lib/utils/conversation-usage";
import { formatMetric, formatWorkflowDuration, markPartial } from "@/lib/utils/workflow-usage";

export type StatsMode = "totals" | "perTask";

export function stepName(t: TFunction, step: WorkflowStatsStep): string {
  if (step.key === "unattributed") return t("stats:workflows.unattributed");
  if (step.other) return t("task:workflowUsage.otherSteps");
  if (step.removed || !step.name) return t("task:workflowUsage.removedStep");
  return step.name;
}

export function costText(t: TFunction, measure: WorkflowUsageMeasure): string {
  return formatMetric(t, measure, "cost");
}

/** An absent cost is unknown, never zero; a partial one keeps its marker. */
export function amountText(t: TFunction, cost: WorkflowUsageMeasure["usage"]["cost"]): string {
  const text = cost && formatUsageCost(cost.subcents);
  return text ? markPartial(text, cost.partial) : t("task:workflowUsage.unknown");
}

export function durationText(
  t: TFunction,
  value: { ms: number; partial?: boolean } | undefined,
  divisor = 1,
): string {
  if (!value) return t("task:workflowUsage.unknown");
  return markPartial(formatWorkflowDuration(t, value.ms / divisor), value.partial);
}

export function percentText(part: number, whole: number): string {
  if (whole <= 0) return formatNumber(0, { style: "percent" });
  return formatNumber(part / whole, { style: "percent", maximumFractionDigits: 1 });
}

export function subcents(measure: WorkflowUsageMeasure): number {
  return Number(measure.usage.cost?.subcents ?? 0);
}

/** One step row's cells; per-task mode divides amounts by the row's tasks. */
export function stepCells(
  t: TFunction,
  step: WorkflowStatsStep,
  totalCost: number,
  mode: StatsMode,
) {
  const divisor = mode === "perTask" ? Math.max(step.tasks, 1) : 1;
  const { measure } = step;
  const unknown = t("task:workflowUsage.unknown");
  const amount = (value: number) =>
    formatNumber(value / divisor, { maximumFractionDigits: divisor === 1 ? 0 : 1 });
  const cost = measure.usage.cost;
  const percentile = (ms: number | undefined) =>
    ms === undefined ? unknown : formatWorkflowDuration(t, ms);
  return {
    tasks: formatNumber(step.tasks),
    visits: amount(step.visits),
    turns: amount(measure.turns),
    tokens: formatNumber(Number(measure.usage.tokens.total) / divisor, {
      notation: "compact",
      maximumFractionDigits: 1,
    }),
    cost: cost
      ? markPartial(
          formatUsageCost(String(Math.round(Number(cost.subcents) / divisor))) ?? unknown,
          cost.partial,
        )
      : unknown,
    share: cost ? percentText(Number(cost.subcents), totalCost) : unknown,
    active: durationText(t, measure.active, divisor),
    waiting: durationText(t, measure.waiting, divisor),
    median: percentile(step.median_ms),
    p90: percentile(step.p90_ms),
    samples: formatNumber(step.samples),
    coverage: measure.turns === 0 ? unknown : percentText(measure.covered_turns, measure.turns),
  };
}

export type StepColumn = keyof ReturnType<typeof stepCells>;

export function stepColumns(t: TFunction): [StepColumn, string][] {
  return [
    ["tasks", t("stats:workflows.tasks")],
    ["visits", t("stats:workflows.visits")],
    ["turns", t("task:workflowUsage.turns")],
    ["tokens", t("task:workflowUsage.tokens")],
    ["cost", t("task:workflowUsage.estCost")],
    ["share", t("task:workflowUsage.share")],
    ["active", t("task:workflowUsage.active")],
    ["waiting", t("task:workflowUsage.waiting")],
    ["median", t("stats:workflows.median")],
    ["p90", t("stats:workflows.p90")],
    ["samples", t("stats:workflows.sample")],
    ["coverage", t("stats:workflows.coverage")],
  ];
}

export type PhoneMetric = "cost" | "tokens" | "turns" | "time";

export function phoneDivisor(mode: StatsMode, step: WorkflowStatsStep): number {
  return mode === "perTask" ? Math.max(step.tasks, 1) : 1;
}

/** The number a phone bar draws, in the same units and mode as its label. */
export function phoneValue(metric: PhoneMetric, step: WorkflowStatsStep, mode: StatsMode): number {
  const divisor = phoneDivisor(mode, step);
  if (metric === "cost") return subcents(step.measure) / divisor;
  if (metric === "tokens") return Number(step.measure.usage.tokens.total) / divisor;
  if (metric === "turns") return step.measure.turns / divisor;
  return (step.measure.elapsed?.ms ?? 0) / divisor;
}
