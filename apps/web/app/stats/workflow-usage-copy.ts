import type { TFunction } from "i18next";
import type { WorkflowStats } from "@/lib/types/workflow-usage";
import { WORKFLOW_USAGE_METRICS, formatMetric, metricLabels } from "@/lib/utils/workflow-usage";
import {
  amountText,
  perCompletedTask,
  stepCells,
  stepColumns,
  stepDetails,
  stepName,
} from "./workflow-usage-format";

/** Plain text of the report on screen, for Copy Stats. */
export function buildWorkflowStatsCopy(
  report: WorkflowStats,
  rangeLabel: string,
  t: TFunction,
): string {
  const { summary } = report;
  const labels = metricLabels(t);
  const fact = (label: string, value: string) => `${label}: ${value}`;
  const lines = [
    `${t("stats:workflows.tab")} (${rangeLabel})`,
    ...WORKFLOW_USAGE_METRICS.map((key) =>
      fact(labels[key], formatMetric(t, summary.measure, key)),
    ),
    fact(
      t("stats:workflows.perCompletedTask"),
      perCompletedTask(t, report) ?? t("stats:workflows.noCompletedTasks"),
    ),
    fact(
      t("stats:workflows.rework"),
      summary.return_tasks > 0 ? amountText(t, summary.repeat.cost) : t("stats:workflows.noRework"),
    ),
  ];
  const rows = report.unattributed ? [...report.steps, report.unattributed] : report.steps;
  for (const step of rows) {
    const cells = stepCells(t, step, summary.measure, "cost");
    const values = [
      ...stepColumns(t, labels.cost).map(([key, label]) => fact(label, cells[key])),
      ...stepDetails(t, step, labels, "cost").map(([label, value]) => fact(label, value)),
    ];
    lines.push(`${stepName(t, step)} | ${values.join(" | ")}`);
  }
  return lines.join("\n");
}
