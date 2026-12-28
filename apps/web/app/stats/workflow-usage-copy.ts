import type { TFunction } from "i18next";
import type { WorkflowStats } from "@/lib/types/workflow-usage";
import { perCompletedTask } from "./workflow-usage-charts";
import {
  costText,
  percentText,
  stepCells,
  stepColumns,
  stepName,
  subcents,
} from "./workflow-usage-format";

/** Plain text of the report on screen, for Copy Stats. */
export function buildWorkflowStatsCopy(
  report: WorkflowStats,
  rangeLabel: string,
  t: TFunction,
): string {
  const { summary } = report;
  const fact = (label: string, value: string) => `${label}: ${value}`;
  const lines = [
    `${t("stats:workflows.tab")} (${rangeLabel})`,
    fact(t("stats:workflows.costInRange"), costText(t, summary.measure)),
    fact(t("stats:workflows.perCompletedTask"), perCompletedTask(t, report)),
    fact(t("stats:workflows.returnShare"), percentText(summary.return_tasks, summary.tasks)),
  ];
  const rows = report.unattributed ? [...report.steps, report.unattributed] : report.steps;
  for (const step of rows) {
    const cells = stepCells(t, step, subcents(summary.measure), "totals");
    const values = stepColumns(t).map(([key, label]) => fact(label, cells[key]));
    lines.push(`${stepName(t, step)} | ${values.join(" | ")}`);
  }
  return lines.join("\n");
}
