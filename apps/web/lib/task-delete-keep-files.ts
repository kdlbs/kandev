import type { TaskDeletePreflightScope } from "@/lib/api/domains/kanban-api";

export function resolveTaskDeleteKeepFilesState(
  keepFiles: boolean,
  scope: TaskDeletePreflightScope | undefined,
  requiresDiscardConsent: boolean,
  workspaceInspection?: "complete" | "unknown" | "not_requested",
) {
  const hideKeepFiles =
    scope?.folder_only_host === true &&
    !requiresDiscardConsent &&
    workspaceInspection !== "unknown";
  return {
    hideKeepFiles,
    effectiveKeepFiles: hideKeepFiles ? false : keepFiles,
  };
}
