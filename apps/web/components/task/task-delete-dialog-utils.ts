import type { TaskDeletePreflightResult } from "@/hooks/use-task-delete-preflight";
import {
  getBulkCleanupSummary,
  getCleanupSummary,
  type CleanupSummary,
} from "./task-cleanup-summary";

export function getDialogCleanupSummary({
  isBulkOperation,
  executorType,
  executorTypes,
  sharesParentWorkspace,
  preflight,
}: {
  isBulkOperation?: boolean;
  executorType?: string | null;
  executorTypes?: Array<string | null | undefined>;
  sharesParentWorkspace?: boolean;
  preflight: TaskDeletePreflightResult;
}): CleanupSummary {
  if (isBulkOperation) {
    return getBulkCleanupSummary(executorTypes ?? [], preflight.scope, {
      suppressFolderNote: preflight.hideKeepFiles,
    });
  }
  return getCleanupSummary(executorType, {
    sharesParentWorkspace,
    scope: preflight.scope,
    suppressFolderNote: preflight.hideKeepFiles,
  });
}

export function getDiscardAcknowledgement(
  unknown: boolean,
  allowUnverifiedWorkspaceChanges: boolean,
  discardWorktreeChanges: boolean,
) {
  if (unknown) return allowUnverifiedWorkspaceChanges;
  return discardWorktreeChanges;
}
