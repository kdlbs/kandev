"use client";

import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import {
  useWorkflowUsage,
  type WorkflowUsageState,
} from "@/hooks/domains/session/use-workflow-usage";
import type { TaskWorkflowUsage } from "@/lib/types/workflow-usage";
import { isWorkflowUsageEmpty, type WorkflowUsageMetric } from "@/lib/utils/workflow-usage";
import { UsageActivity } from "./usage-activity";
import { UsageMetricTiles, useUsageMetric } from "./usage-metric-tiles";
import { WorkflowUsagePath, WorkflowUsageSplit } from "./workflow-usage-split";
import {
  EarlierVisitsNotice,
  EmptyWorkflowUsage,
  WorkflowUsageStatus,
  WorkflowUsageSource,
} from "./workflow-usage-summary";
import { WorkflowUsageTable } from "./workflow-usage-table";

type BreakdownProps = {
  state: WorkflowUsageState;
  large?: boolean;
  /** The step list in the shape that fits the surface. */
  steps: (usage: TaskWorkflowUsage, metric: WorkflowUsageMetric) => React.ReactNode;
};

function Breakdown({ state, usage, large, steps }: BreakdownProps & { usage: TaskWorkflowUsage }) {
  const { t } = useTranslation();
  const { metric, setMetric } = useUsageMetric(usage.totals);
  return (
    <>
      <UsageMetricTiles totals={usage.totals} metric={metric} onChange={setMetric} large={large} />
      <WorkflowUsageSplit
        usage={usage}
        metric={metric}
        note={t("task:workflowUsage.sessionCount", { count: usage.session_count })}
      />
      <WorkflowUsagePath usage={usage} />
      {steps(usage, metric)}
      <EarlierVisitsNotice state={state} />
      <p className="text-xs text-muted-foreground">{t("task:workflowUsage.estimateNote")}</p>
    </>
  );
}

/** The whole-task breakdown that the desktop panel and the phone view share. */
export function WorkflowUsageBreakdown(props: BreakdownProps) {
  const usage = props.state.data;
  return (
    <>
      <WorkflowUsageStatus state={props.state} />
      {usage && <WorkflowUsageSource usage={usage} />}
      {usage &&
        (isWorkflowUsageEmpty(usage) ? (
          <EmptyWorkflowUsage />
        ) : (
          <Breakdown {...props} usage={usage} />
        ))}
    </>
  );
}

function PanelBody({ taskId }: { taskId: string }) {
  const { t } = useTranslation();
  const state = useWorkflowUsage(taskId, true);
  return (
    <div className="space-y-4 p-4">
      {state.data && (
        <div className="flex items-center justify-between gap-3">
          <h2 className="min-w-0 truncate text-sm font-semibold">
            {state.data.workflow_name}
            <span className="ml-2 font-normal text-muted-foreground">
              {t("task:workflowUsage.allTime")}
            </span>
          </h2>
          <UsageActivity activity={state.data.activity} />
        </div>
      )}
      <WorkflowUsageBreakdown
        state={state}
        large
        steps={(usage, metric) => <WorkflowUsageTable usage={usage} metric={metric} />}
      />
    </div>
  );
}

/** Workbench tab: the breakdown of whichever task is open. */
export function WorkflowUsagePanel() {
  const taskId = useAppStore((state) => state.tasks.activeTaskId);
  if (!taskId) return null;
  return (
    <div data-testid="workflow-usage-panel" className="h-full min-h-0 overflow-auto">
      <PanelBody key={taskId} taskId={taskId} />
    </div>
  );
}
