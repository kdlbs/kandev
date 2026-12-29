"use client";

import { useCallback, useState } from "react";
import { WORKFLOW_USAGE_PANEL } from "@/hooks/domains/task/use-open-workflow-usage";
import { usePanelRequest } from "@/hooks/domains/task/use-panel-request";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { MobileWorkflowUsage } from "./mobile-workflow-usage";

const addWorkflowUsageTab = () => useDockviewStore.getState().addWorkflowUsagePanel();

/** Fulfils `?panel=workflow-usage`: the dock panel on desktop, a full-height view on phones. */
export function WorkflowUsagePanelRequest({
  taskId,
  usesDockview,
}: {
  taskId: string;
  usesDockview: boolean;
}) {
  const [open, setOpen] = useState(false);
  const openSurface = useCallback(() => setOpen(true), []);
  usePanelRequest({
    panel: WORKFLOW_USAGE_PANEL,
    taskId,
    usesDockview,
    addPanel: addWorkflowUsageTab,
    openSurface,
  });

  if (usesDockview) return null;
  return <MobileWorkflowUsage taskId={taskId} open={open} onOpenChange={setOpen} />;
}
