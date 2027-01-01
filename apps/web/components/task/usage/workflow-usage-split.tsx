"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { formatDateTime } from "@/lib/i18n/formats";
import type { TaskWorkflowUsage, WorkflowUsageMeasure } from "@/lib/types/workflow-usage";
import {
  formatMetric,
  formatShare,
  metricAmount,
  metricShare,
  workflowUsageStepName,
  type WorkflowUsageMetric,
} from "@/lib/utils/workflow-usage";
import { NEUTRAL_USAGE_COLOR, stepColors } from "./usage-colors";
import { useMetricLabels } from "./usage-metric-tiles";
import { UsageSplitBar, type UsageMark } from "./workflow-usage-bar";

export function UsageSectionHeading({ title, note }: { title: string; note?: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-3 text-xs">
      <h3 className="shrink-0 font-semibold">{title}</h3>
      {note && <span className="min-w-0 truncate text-muted-foreground">{note}</span>}
    </div>
  );
}

/** The total of the chosen metric, split by step. */
export function WorkflowUsageSplit({
  usage,
  metric,
  note,
}: {
  usage: TaskWorkflowUsage;
  metric: WorkflowUsageMetric;
  note?: string;
}) {
  const { t } = useTranslation();
  const { byStep } = useMetricLabels();
  const colors = stepColors(usage.steps);
  const mark = (key: string, name: string, measure: WorkflowUsageMeasure): UsageMark => {
    const share = metricShare(measure, usage.totals, metric);
    const amount = formatMetric(t, measure, metric);
    return {
      key,
      name,
      text: share === null ? amount : `${amount}, ${formatShare(share)}`,
      value: metricAmount(measure, metric) ?? 0,
      className: colors.get(key) ?? NEUTRAL_USAGE_COLOR,
    };
  };
  const marks = usage.steps.map((step) =>
    mark(step.key, workflowUsageStepName(t, step), step.measure),
  );
  if (usage.unattributed) {
    marks.push(mark("unattributed", t("task:workflowUsage.unattributed"), usage.unattributed));
  }
  return (
    <section className="space-y-1.5" data-testid="workflow-usage-split">
      <UsageSectionHeading title={byStep[metric]} note={note} />
      <UsageSplitBar label={byStep[metric]} marks={marks} />
    </section>
  );
}

/** Every visit in order, sized by agent time, so waiting takes no room. */
export function WorkflowUsagePath({ usage }: { usage: TaskWorkflowUsage }) {
  const { t } = useTranslation();
  const colors = stepColors(usage.steps);
  const title = t("task:workflowUsage.path");
  const visits = usage.steps
    .flatMap((step) => step.visits.map((visit) => ({ step, visit })))
    .sort((a, b) => Date.parse(a.visit.entered_at) - Date.parse(b.visit.entered_at));
  const marks = visits.map(
    ({ step, visit }): UsageMark => ({
      key: visit.id,
      name: t("task:workflowUsage.pathVisit", {
        step: workflowUsageStepName(t, step),
        number: visit.number,
      }),
      text: formatMetric(t, visit.measure, "time"),
      note: formatDateTime(visit.entered_at),
      value: visit.measure.agent_time?.ms ?? 0,
      className: colors.get(step.key) ?? NEUTRAL_USAGE_COLOR,
    }),
  );
  return (
    <section className="space-y-1.5" data-testid="workflow-usage-path">
      <UsageSectionHeading title={title} note={t("task:workflowUsage.pathNote")} />
      <UsageSplitBar label={title} marks={marks} />
      <div className="flex justify-between gap-3 text-xs text-muted-foreground">
        {visits.length > 0 && <span>{formatDateTime(visits[0].visit.entered_at)}</span>}
        <span className="ml-auto">
          {t("task:workflowUsage.agentTimeAmount", {
            duration: formatMetric(t, usage.totals, "time"),
          })}
        </span>
      </div>
    </section>
  );
}
