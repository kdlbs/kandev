import { isTaskDeleteDirtyWorktreeError } from "@/lib/api/task-delete-errors";

export type TaskRemovalFeedbackAction = "archive" | "delete";

/**
 * Returns the localized error title key for a rejected archive or delete.
 * A dirty-worktree delete already shows its own confirmation toast, so the
 * generic failure notice must not duplicate it.
 */
export function taskRemovalFailureTitleKey(
  action: TaskRemovalFeedbackAction,
  error: unknown,
): string | null {
  if (action === "delete" && isTaskDeleteDirtyWorktreeError(error)) return null;
  return action === "archive" ? "tasks:failedToArchiveTask" : "tasks:failedToDeleteTask";
}
