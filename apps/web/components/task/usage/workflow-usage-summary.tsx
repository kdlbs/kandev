"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import type { WorkflowUsageState } from "@/hooks/domains/session/use-workflow-usage";
import type { TaskWorkflowUsage } from "@/lib/types/workflow-usage";
import {
  WORKFLOW_USAGE_METRICS,
  currentWorkflowUsageStep,
  formatMetric,
  formatWorkflowDuration,
  isWorkflowUsageEmpty,
  markPartial,
  workflowUsageStepName,
  type WorkflowUsageMetric,
} from "@/lib/utils/workflow-usage";
import { WorkflowUsageSteps } from "./workflow-usage-steps";

export function WorkflowUsageTotals({ usage }: { usage: TaskWorkflowUsage }) {
  const { t } = useTranslation();
  const { totals } = usage;
  const duration = (value?: { ms: number; partial?: boolean }) =>
    value
      ? markPartial(formatWorkflowDuration(t, value.ms), value.partial)
      : t("task:workflowUsage.unknown");
  const tiles = [
    [t("task:workflowUsage.elapsed"), duration(totals.elapsed)],
    [t("task:workflowUsage.active"), duration(totals.active)],
    [t("task:workflowUsage.turns"), formatMetric(t, totals, "turns")],
    [t("task:workflowUsage.tokens"), formatMetric(t, totals, "tokens")],
    [t("task:workflowUsage.estCost"), formatMetric(t, totals, "cost")],
  ];
  return (
    <dl className="flex flex-wrap gap-x-4 gap-y-2" data-testid="workflow-usage-totals">
      {tiles.map(([label, value]) => (
        <div key={label}>
          <dt className="text-xs text-muted-foreground">{label}</dt>
          <dd className="text-sm font-semibold tabular-nums">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

export function WorkflowUsageMetricSelector({
  metric,
  onChange,
}: {
  metric: WorkflowUsageMetric;
  onChange: (metric: WorkflowUsageMetric) => void;
}) {
  const { t } = useTranslation();
  const labels: Record<WorkflowUsageMetric, string> = {
    cost: t("task:workflowUsage.metricCost"),
    tokens: t("task:workflowUsage.tokens"),
    turns: t("task:workflowUsage.turns"),
    time: t("task:workflowUsage.metricTime"),
  };
  return (
    <ToggleGroup
      type="single"
      variant="outline"
      className="w-full"
      aria-label={t("task:workflowUsage.metric")}
      value={metric}
      onValueChange={(value) => value && onChange(value as WorkflowUsageMetric)}
    >
      {WORKFLOW_USAGE_METRICS.map((key) => (
        <ToggleGroupItem
          key={key}
          value={key}
          className="min-h-11 flex-1 cursor-pointer text-xs pointer-fine:min-h-7"
        >
          {labels[key]}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  );
}

export function EmptyWorkflowUsage({ usage }: { usage: TaskWorkflowUsage }) {
  const { t } = useTranslation();
  const step = currentWorkflowUsageStep(usage);
  const elapsed = step?.measure.elapsed?.ms;
  return (
    <div className="space-y-1" data-testid="workflow-usage-empty">
      <p className="text-sm font-medium">{t("task:workflowUsage.empty")}</p>
      {step && elapsed !== undefined && (
        <p className="text-xs text-muted-foreground">
          {t("task:workflowUsage.inStepFor", {
            step: workflowUsageStepName(t, step),
            duration: formatWorkflowDuration(t, elapsed),
          })}
        </p>
      )}
    </div>
  );
}

export function WorkflowUsageStatus({ state }: { state: WorkflowUsageState }) {
  const { t } = useTranslation();
  if (state.error) {
    return (
      <div role="alert" className="flex items-center justify-between gap-3">
        <p className="text-sm text-destructive">{t("task:workflowUsage.loadFailed")}</p>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="min-h-11 pointer-fine:min-h-7"
          onClick={state.refresh}
        >
          {t("task:conversationUsage.retry")}
        </Button>
      </div>
    );
  }
  if (state.loading && !state.data) {
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {t("task:workflowUsage.loading")}
      </p>
    );
  }
  return null;
}

export function EarlierVisitsNotice({ state }: { state: WorkflowUsageState }) {
  const { t } = useTranslation();
  const hidden = state.data?.hidden_visits ?? 0;
  if (hidden === 0) return null;
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <p className="text-xs text-muted-foreground">
        {t("task:workflowUsage.hiddenVisits", { count: hidden })}
      </p>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="min-h-11 pointer-fine:min-h-7"
        disabled={state.loading}
        onClick={state.loadEarlier}
      >
        {t("task:workflowUsage.loadEarlier")}
      </Button>
    </div>
  );
}

function WorkflowUsageBody({
  state,
  usage,
}: {
  state: WorkflowUsageState;
  usage: TaskWorkflowUsage;
}) {
  const { t } = useTranslation();
  const [metric, setMetric] = useState<WorkflowUsageMetric>("cost");
  if (isWorkflowUsageEmpty(usage)) return <EmptyWorkflowUsage usage={usage} />;
  return (
    <>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <span className="min-w-0 truncate text-sm font-medium">{usage.workflow_name}</span>
        <span className="text-xs text-muted-foreground">
          {t("task:workflowUsage.wholeTask", { count: usage.session_count })}
        </span>
      </div>
      <WorkflowUsageTotals usage={usage} />
      <WorkflowUsageMetricSelector metric={metric} onChange={setMetric} />
      <WorkflowUsageSteps usage={usage} metric={metric} />
      <EarlierVisitsNotice state={state} />
      <p className="text-xs text-muted-foreground">{t("task:workflowUsage.estimateNote")}</p>
    </>
  );
}

/** The compact Workflow view of the Usage popover and drawer. */
export function WorkflowUsageSummary({
  state,
  onViewBreakdown,
}: {
  state: WorkflowUsageState;
  onViewBreakdown?: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-3" data-testid="workflow-usage-summary">
      <WorkflowUsageStatus state={state} />
      {state.data && <WorkflowUsageBody state={state} usage={state.data} />}
      {onViewBreakdown && (
        <Button
          type="button"
          variant="outline"
          className="min-h-11 w-full cursor-pointer pointer-fine:min-h-7"
          onClick={onViewBreakdown}
        >
          {t("task:workflowUsage.viewBreakdown")}
        </Button>
      )}
    </div>
  );
}
