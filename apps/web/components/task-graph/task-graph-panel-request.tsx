import { useCallback, useRef, useState } from "react";
import { usePanelRequest } from "@/hooks/domains/task/use-panel-request";
import { useDockviewStore } from "@/lib/state/dockview-store";
import {
  TASK_GRAPH_PANEL,
  takePendingTaskGraphFocusTarget,
} from "@/hooks/domains/task/use-open-task-graph";
import { TaskGraphDialog } from "./task-graph-dialog";

const addTaskGraphTab = () => useDockviewStore.getState().addTaskGraphPanel();

/** Fulfils `?panel=task-graph`: the workbench tab on desktop, a sheet on phones. */
export function TaskGraphPanelRequest({
  taskId,
  usesDockview,
}: {
  taskId: string;
  usesDockview: boolean;
}) {
  const [sheetOpen, setSheetOpen] = useState(false);
  const returnFocusTo = useRef<HTMLElement | null>(null);
  const openSheet = useCallback(() => {
    returnFocusTo.current = takePendingTaskGraphFocusTarget();
    setSheetOpen(true);
  }, []);
  usePanelRequest({
    panel: TASK_GRAPH_PANEL,
    taskId,
    usesDockview,
    addPanel: addTaskGraphTab,
    openSurface: openSheet,
  });

  if (usesDockview) return null;
  return (
    <TaskGraphDialog
      taskId={taskId}
      open={sheetOpen}
      onOpenChange={setSheetOpen}
      returnFocusTo={returnFocusTo}
    />
  );
}
