import { useEffect } from "react";
import { useAppStore } from "@/components/state-provider";

/** The phone board follows the first step change of a task it just created. */
export function useFollowedTaskStep(
  workflowId: string,
  tasks: ReadonlyArray<{ id: string; workflowStepId: string }>,
): void {
  const follow = useAppStore((state) => state.mobileKanban.followedTask);
  const setFollow = useAppStore((state) => state.setMobileKanbanFollowedTask);
  const setActiveStep = useAppStore((state) => state.setMobileKanbanActiveStep);
  const nextStepId =
    follow?.workflowId === workflowId
      ? tasks.find((task) => task.id === follow.taskId)?.workflowStepId
      : undefined;

  useEffect(() => {
    if (!follow || !nextStepId || nextStepId === follow.stepId) return;
    setActiveStep(workflowId, nextStepId);
    setFollow(null);
  }, [follow, nextStepId, workflowId, setActiveStep, setFollow]);
}
