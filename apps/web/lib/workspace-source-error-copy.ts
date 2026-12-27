import { ApiError } from "@/lib/api/client";
import { t } from "@/lib/i18n";

const WORKSPACE_SOURCE_ERROR_KEYS: Record<string, string> = {
  workspace_folder_managed_task_root: "task:workspaceFolderManagedTaskRoot",
};

export function workspaceSourceErrorMessage(error: unknown): string | undefined {
  if (!(error instanceof ApiError)) return undefined;
  const key = error.errorCode ? WORKSPACE_SOURCE_ERROR_KEYS[error.errorCode] : undefined;
  return key ? t(key) : undefined;
}
