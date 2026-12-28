import { useCallback, type RefObject } from "react";
import type { RenameAdapter } from "./file-rename-continuity";
import { useFileRename } from "./use-file-rename";
import { runFileOp } from "./file-operation-utils";
import { useTranslation } from "react-i18next";
import { getWebSocketClient } from "@/lib/ws/connection";
import { createFile, deleteFile } from "@/lib/ws/workspace-files";
import {
  checkWorkspaceFileDownload,
  workspaceFileDownloadUrl,
} from "@/lib/api/domains/workspace-file-api";
import { ApiError } from "@/lib/api/client";
import { fileBasename, triggerUrlDownload } from "@/lib/utils/file-download";
import { downloadBoundedWorkspaceFile } from "@/lib/utils/workspace-file-fallback-download";
import { tooLargeFileState } from "@/lib/plugins/file-viewer-selection";
import { useToast } from "@/components/toast-provider";
import { useAppStoreApi } from "@/components/state-provider";
import { captureTabletFileDeletion } from "@/lib/state/tablet-file-authority";

const ERROR_VARIANT = "error" as const;

export type WorkspaceDownloadOutcome = "started" | "read" | "too-large" | "failed";

/**
 * Hand one workspace file to the browser's download manager. The checked ETag pins
 * the version the browser downloads. A helper that predates the streaming route
 * gets the bounded read instead, and an over-limit file reports the helper update.
 */
export async function downloadWorkspaceFile(
  sessionId: string,
  path: string,
  repo?: string,
): Promise<WorkspaceDownloadOutcome> {
  let version: string | null;
  try {
    ({ version } = await checkWorkspaceFileDownload(sessionId, path, repo));
  } catch (error) {
    if (error instanceof ApiError && error.status === 501)
      return readBoundedWorkspaceFile(sessionId, path, repo);
    return "failed";
  }
  triggerUrlDownload(workspaceFileDownloadUrl(sessionId, path, repo, version), fileBasename(path));
  return "started";
}

async function readBoundedWorkspaceFile(
  sessionId: string,
  path: string,
  repo?: string,
): Promise<"read" | "too-large" | "failed"> {
  const client = getWebSocketClient();
  if (!client) return "failed";
  try {
    await downloadBoundedWorkspaceFile(client, sessionId, path, repo);
    return "read";
  } catch (error) {
    return tooLargeFileState(error, path, repo) ? "too-large" : "failed";
  }
}

export function useFileOperations(
  sessionId: string | null,
  options?: { dockview?: boolean; adapter?: RefObject<RenameAdapter | null> },
) {
  const { toast } = useToast();
  const store = useAppStoreApi();
  const { t } = useTranslation("task");
  const unknownError = t("common:anUnknownErrorOccurred");

  const handleCreateFile = useCallback(
    async (path: string): Promise<boolean> => {
      const client = getWebSocketClient();
      if (!client || !sessionId) return false;
      return runFileOp(
        () => createFile(client, sessionId, path),
        t("task:failedToCreateFile"),
        unknownError,
        toast,
      );
    },
    [sessionId, t, toast, unknownError],
  );

  const handleDeleteFile = useCallback(
    async (path: string): Promise<boolean> => {
      const client = getWebSocketClient();
      if (!client || !sessionId) return false;
      const confirmed = captureTabletFileDeletion(store, sessionId, path);
      const success = await runFileOp(
        () => deleteFile(client, sessionId, path),
        t("task:failedToDeleteItem"),
        unknownError,
        toast,
      );
      if (success) confirmed();
      return success;
    },
    [sessionId, t, toast, unknownError, store],
  );

  const handleRenameFile = useFileRename(sessionId, options);

  const handleDownloadFile = useCallback(
    async (path: string, repo?: string): Promise<boolean> => {
      if (!sessionId) return false;
      const outcome = await downloadWorkspaceFile(sessionId, path, repo);
      if (outcome === "failed" || outcome === "too-large") {
        toast({
          title: t("task:failedToDownloadFile"),
          description: t(
            outcome === "too-large"
              ? "task:downloadNeedsHelperUpdate"
              : "task:downloadCouldNotStart",
          ),
          variant: ERROR_VARIANT,
        });
      }
      return outcome === "started" || outcome === "read";
    },
    [sessionId, t, toast],
  );

  return {
    createFile: handleCreateFile,
    deleteFile: handleDeleteFile,
    renameFile: handleRenameFile,
    downloadFile: handleDownloadFile,
  };
}
