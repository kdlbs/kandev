"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import type { WorkflowUsageMeasure } from "@/lib/types/workflow-usage";
import { cn } from "@/lib/utils";
import {
  WORKFLOW_USAGE_METRICS,
  defaultUsageMetric,
  formatMetric,
  metricLabels,
  type WorkflowUsageMetric,
} from "@/lib/utils/workflow-usage";

const TILE_CLASS = "min-w-max flex-1 rounded-md px-2 py-1.5 text-left";
const LABEL_CLASS = "block text-[11px] font-normal text-muted-foreground";
const VALUE_CLASS = "block text-base/5 font-semibold tabular-nums text-foreground";

/** The user's choice, or cost, or agent time for work without a cost. */
export function useUsageMetric(totals: WorkflowUsageMeasure | undefined) {
  const [chosen, setMetric] = useState<WorkflowUsageMetric | null>(null);
  const metric = chosen ?? (totals ? defaultUsageMetric(totals) : "cost");
  return { metric, setMetric };
}

export function useMetricLabels() {
  const { t } = useTranslation();
  const byStep: Record<WorkflowUsageMetric, string> = {
    cost: t("task:workflowUsage.costByStep"),
    time: t("task:workflowUsage.timeByStep"),
    tokens: t("task:workflowUsage.tokensByStep"),
    turns: t("task:workflowUsage.turnsByStep"),
  };
  return { labels: metricLabels(t), byStep };
}

/** The four totals. Choosing one decides what the bars and rows below show. */
export function UsageMetricTiles({
  totals,
  metric,
  onChange,
  large,
  testId = "workflow-usage-totals",
}: {
  totals: WorkflowUsageMeasure;
  metric: WorkflowUsageMetric;
  onChange: (metric: WorkflowUsageMetric) => void;
  large?: boolean;
  testId?: string;
}) {
  const { t } = useTranslation();
  const { labels } = useMetricLabels();
  return (
    <ToggleGroup
      type="single"
      spacing={1.5}
      className="w-full flex-wrap"
      aria-label={t("task:workflowUsage.metric")}
      data-testid={testId}
      value={metric}
      onValueChange={(value) => value && onChange(value as WorkflowUsageMetric)}
    >
      {WORKFLOW_USAGE_METRICS.map((key) => (
        <ToggleGroupItem
          key={key}
          value={key}
          className={cn(
            TILE_CLASS,
            "group/tile block h-auto min-h-11 basis-[4.75rem] cursor-pointer border border-transparent bg-muted/60",
            "data-[state=on]:border-primary data-[state=on]:bg-primary/10",
            large && "basis-36 px-3 py-2.5",
          )}
        >
          <span
            className={cn(
              LABEL_CLASS,
              "group-data-[state=on]/tile:text-primary dark:group-data-[state=on]/tile:text-indigo-300",
            )}
          >
            {labels[key]}
          </span>
          <span className={cn(VALUE_CLASS, large && "text-xl/6")}>
            {formatMetric(t, totals, key)}
          </span>
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  );
}

/** Totals that choose nothing. */
export function UsageFactTiles({ tiles }: { tiles: [label: string, value: string][] }) {
  return (
    <dl className="flex flex-wrap gap-1.5">
      {tiles.map(([label, value]) => (
        <div key={label} className={cn(TILE_CLASS, "bg-muted/60")}>
          <dt className={LABEL_CLASS}>{label}</dt>
          <dd className={VALUE_CLASS}>{value}</dd>
        </div>
      ))}
    </dl>
  );
}
