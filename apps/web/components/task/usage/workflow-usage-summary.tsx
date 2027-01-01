"use client";

import { useTranslation } from "react-i18next";
import { IconArrowRight, IconChartBar } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import type { WorkflowUsageState } from "@/hooks/domains/session/use-workflow-usage";
import type { TaskWorkflowUsage } from "@/lib/types/workflow-usage";
import { isWorkflowUsageEmpty } from "@/lib/utils/workflow-usage";
import { UsageMetricTiles, useUsageMetric } from "./usage-metric-tiles";
import { WorkflowUsageSplit } from "./workflow-usage-split";
import { WorkflowUsageSteps } from "./workflow-usage-steps";

export const USAGE_LINK_CLASS =
  "flex min-h-11 cursor-pointer items-center gap-1 rounded-sm text-xs font-medium text-primary hover:underline focus-visible:ring-1 focus-visible:ring-ring dark:text-indigo-300 pointer-fine:min-h-6";

export function EmptyWorkflowUsage() {
  const { t } = useTranslation();
  return (
    <div className="space-y-1 py-4 text-center" data-testid="workflow-usage-empty">
      <IconChartBar className="mx-auto mb-2 size-6 text-muted-foreground" aria-hidden="true" />
      <p className="text-sm font-medium">{t("task:workflowUsage.noAgentWork")}</p>
      <p className="text-xs text-muted-foreground">{t("task:workflowUsage.emptyNote")}</p>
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

export function WorkflowUsageSource({ usage }: { usage: TaskWorkflowUsage }) {
  const { t } = useTranslation();
  if (!usage.usage_pending && usage.usage_source !== "native") return null;
  return (
    <p className="text-xs text-muted-foreground" role="status">
      {usage.usage_pending
        ? t("task:workflowUsage.updatingSavedUsage")
        : t("task:workflowUsage.nativeUsageOnly")}
    </p>
  );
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

function SummaryBody({ state, usage }: { state: WorkflowUsageState; usage: TaskWorkflowUsage }) {
  const { t } = useTranslation();
  const { metric, setMetric } = useUsageMetric(usage.totals);
  const sessions = t("task:workflowUsage.sessionCount", { count: usage.session_count });
  return (
    <>
      <UsageMetricTiles totals={usage.totals} metric={metric} onChange={setMetric} />
      <WorkflowUsageSplit
        usage={usage}
        metric={metric}
        note={usage.workflow_name ? `${usage.workflow_name}, ${sessions}` : sessions}
      />
      <WorkflowUsageSteps usage={usage} metric={metric} />
      <EarlierVisitsNotice state={state} />
    </>
  );
}

/** The compact Workflow view of the Usage popover and drawer. */
export function WorkflowUsageSummary({
  state,
  onViewBreakdown,
}: {
  state: WorkflowUsageState;
  onViewBreakdown: () => void;
}) {
  const { t } = useTranslation();
  const usage = state.data;
  const empty = usage !== null && isWorkflowUsageEmpty(usage);
  return (
    <div className="space-y-3" data-testid="workflow-usage-summary">
      <WorkflowUsageStatus state={state} />
      {usage && <WorkflowUsageSource usage={usage} />}
      {empty && <EmptyWorkflowUsage />}
      {usage && !empty && <SummaryBody state={state} usage={usage} />}
      <div className="flex items-center justify-between gap-3 border-t pt-2 text-xs">
        <span className="text-muted-foreground">
          {usage && !empty && t("task:workflowUsage.listPriceNote")}
        </span>
        <button type="button" className={USAGE_LINK_CLASS} onClick={onViewBreakdown}>
          {t("task:workflowUsage.fullBreakdown")}
          <IconArrowRight className="size-3.5" aria-hidden="true" />
        </button>
      </div>
    </div>
  );
}
