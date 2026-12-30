import { useCallback } from "react";
import { isTaskDetailPath, linkToTask } from "@/lib/links";
import { usePathname, useRouter, useSearchParams } from "@/lib/routing/client-router";

export const WORKFLOW_USAGE_PANEL = "workflow-usage";

/** Opens a task's full workflow usage breakdown through `?panel=`. */
export function useOpenWorkflowUsage(): (taskId: string) => void {
  const router = useRouter();
  const pathname = usePathname();
  const current = useSearchParams();
  return useCallback(
    (taskId: string) => {
      if (isTaskDetailPath(pathname, taskId)) {
        router.replace(linkToTask(taskId, { panel: WORKFLOW_USAGE_PANEL, searchParams: current }));
        return;
      }
      router.push(linkToTask(taskId, { panel: WORKFLOW_USAGE_PANEL }));
    },
    [router, pathname, current],
  );
}
