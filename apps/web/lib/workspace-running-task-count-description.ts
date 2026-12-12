import type { TFunction } from "i18next";
import type { WorkspaceRunningTaskCount } from "@/lib/state/slices/workspace/workspace-running-counts";

/**
 * Human description of one workspace's running-task count. The same string
 * serves as the visible tooltip and as the accessible description for the
 * compact navigation badge.
 */
export function workspaceRunningTaskCountDescription(
  t: TFunction,
  workspaceName: string,
  count: WorkspaceRunningTaskCount | undefined,
): string {
  if (!count || count.status !== "ready" || count.runningTasks == null) {
    return t("sidebar:runningTaskCountUnknown", { name: workspaceName });
  }
  return t("sidebar:runningTaskCount", { count: count.runningTasks, name: workspaceName });
}
