import type { TFunction } from "i18next";
import { formatNumber } from "@/lib/i18n/formats";
import type {
  WorkflowStats,
  WorkflowStatsStep,
  WorkflowUsageMeasure,
} from "@/lib/types/workflow-usage";
import { formatUsageCost } from "@/lib/utils/conversation-usage";
import {
  formatCompactTokens,
  formatMetric,
  formatShare,
  formatWorkflowDuration,
  markPartial,
  metricShare,
  type WorkflowUsageMetric,
} from "@/lib/utils/workflow-usage";

export function stepName(t: TFunction, step: WorkflowStatsStep): string {
  if (step.key === "unattributed") return t("stats:workflows.unattributed");
  if (step.other) return t("task:workflowUsage.otherSteps");
  if (step.removed || !step.name) return t("task:workflowUsage.removedStep");
  return step.name;
}

/** An absent cost is unknown, never zero; a partial one keeps its marker. */
export function amountText(t: TFunction, cost: WorkflowUsageMeasure["usage"]["cost"]): string {
  const text = cost && formatUsageCost(cost.subcents);
  return text ? markPartial(text, cost.partial) : t("task:workflowUsage.unknown");
}

/** An amount divided by the distinct tasks behind it. */
export function perTaskText(
  t: TFunction,
  measure: WorkflowUsageMeasure,
  tasks: number,
  metric: WorkflowUsageMetric,
): string {
  const divisor = Math.max(tasks, 1);
  const { cost, tokens } = measure.usage;
  switch (metric) {
    case "cost":
      return amountText(
        t,
        cost && { ...cost, subcents: String(Math.round(Number(cost.subcents) / divisor)) },
      );
    case "time":
      return measure.agent_time
        ? markPartial(
            formatWorkflowDuration(t, measure.agent_time.ms / divisor),
            measure.agent_time.partial,
          )
        : t("task:workflowUsage.unknown");
    case "tokens":
      return formatCompactTokens(String(Number(tokens.total) / divisor));
    case "turns":
      return formatNumber(measure.turns / divisor, { maximumFractionDigits: 1 });
  }
}

/** The figures that compare steps under the chosen metric. */
export function stepCells(
  t: TFunction,
  step: WorkflowStatsStep,
  totals: WorkflowUsageMeasure,
  metric: WorkflowUsageMetric,
) {
  const share = metricShare(step.measure, totals, metric);
  const visit = (ms: number | undefined) =>
    ms === undefined ? t("stats:workflows.noFinishedVisits") : formatWorkflowDuration(t, ms);
  return {
    value: formatMetric(t, step.measure, metric),
    share: share === null ? t("task:workflowUsage.unknown") : formatShare(share),
    perTask: perTaskText(t, step.measure, step.tasks, metric),
    typical: visit(step.median_ms),
    slow: visit(step.p90_ms),
    tasks: formatNumber(step.tasks),
  };
}

export type StepColumn = keyof ReturnType<typeof stepCells>;

export function stepColumns(t: TFunction, metricLabel: string): [StepColumn, string][] {
  return [
    ["value", metricLabel],
    ["share", t("task:workflowUsage.share")],
    ["perTask", t("stats:workflows.perTask")],
    ["typical", t("stats:workflows.typicalVisit")],
    ["slow", t("stats:workflows.slowVisit")],
    ["tasks", t("stats:workflows.tasks")],
  ];
}

/** What an expanded step adds: the metrics not chosen and what the figures rest on. */
export function stepDetails(
  t: TFunction,
  step: WorkflowStatsStep,
  labels: Record<WorkflowUsageMetric, string>,
  metric: WorkflowUsageMetric,
): [string, string][] {
  const { measure } = step;
  const others = (["cost", "time", "tokens", "turns"] as const).filter((key) => key !== metric);
  const facts = others.map((key): [string, string] => [labels[key], formatMetric(t, measure, key)]);
  facts.push([t("stats:workflows.visits"), formatNumber(step.visits)]);
  facts.push([t("stats:workflows.finishedVisits"), formatNumber(step.samples)]);
  if (measure.turns > 0) {
    facts.push([t("stats:workflows.coverage"), formatShare(measure.covered_turns / measure.turns)]);
  }
  return facts;
}

/** Lifetime cost per task completed in range, or null when none was. */
export function perCompletedTask(t: TFunction, { summary }: WorkflowStats): string | null {
  const { tasks, usage } = summary.completed;
  if (tasks === 0) return null;
  const { cost } = usage;
  return amountText(
    t,
    cost && { ...cost, subcents: String(Math.round(Number(cost.subcents) / tasks)) },
  );
}
