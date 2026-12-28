"use client";

import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useWorkflowUsage } from "@/hooks/domains/session/use-workflow-usage";
import { isWorkflowUsageEmpty } from "@/lib/utils/workflow-usage";
import {
  EarlierVisitsNotice,
  EmptyWorkflowUsage,
  WorkflowUsageStatus,
  WorkflowUsageTotals,
} from "./workflow-usage-summary";
import { WorkflowUsageTable } from "./workflow-usage-table";
import { WorkflowUsageTimeline } from "./workflow-usage-timeline";

function PanelBody({ taskId }: { taskId: string }) {
  const { t } = useTranslation();
  const state = useWorkflowUsage(taskId, true);
  const usage = state.data;
  return (
    <div className="space-y-4 p-4">
      <WorkflowUsageStatus state={state} />
      {usage && (
        <>
          <h2 className="text-sm font-semibold">
            {usage.workflow_name && <span className="mr-2">{usage.workflow_name}</span>}
            <span className="font-normal text-muted-foreground">
              {t("task:workflowUsage.allTime")}
            </span>
          </h2>
          {isWorkflowUsageEmpty(usage) ? (
            <EmptyWorkflowUsage usage={usage} />
          ) : (
            <>
              <WorkflowUsageTotals usage={usage} />
              <WorkflowUsageTimeline usage={usage} />
              <WorkflowUsageTable usage={usage} />
              <EarlierVisitsNotice state={state} />
              <p className="text-xs text-muted-foreground">
                {t("task:workflowUsage.estimateNote")}
              </p>
            </>
          )}
        </>
      )}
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
