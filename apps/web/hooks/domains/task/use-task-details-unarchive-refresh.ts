import { useCallback, useEffect } from "react";
import { subscribeToTaskUnarchived } from "@/lib/tasks/task-unarchived-events";

type LoadTaskDetails = (
  refresh?: boolean,
  taskId?: string | null,
  manualRetry?: boolean,
  supersede?: boolean,
  foregroundRecoveryEpisode?: object,
) => Promise<void>;

export function useTaskDetailsUnarchiveRefresh(
  effectiveTaskId: string | null,
  loadTaskDetails: LoadTaskDetails,
) {
  const onTaskUnarchived = useCallback(
    (taskId: string) => {
      if (effectiveTaskId !== taskId) return;
      void loadTaskDetails(true, taskId, false, true);
    },
    [effectiveTaskId, loadTaskDetails],
  );

  useEffect(() => subscribeToTaskUnarchived(onTaskUnarchived), [onTaskUnarchived]);
  return onTaskUnarchived;
}
