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
import { fileBasename, triggerUrlDownload } from "@/lib/utils/file-download";
import { useToast } from "@/components/toast-provider";
import { useAppStoreApi } from "@/components/state-provider";
import { captureTabletFileDeletion } from "@/lib/state/tablet-file-authority";

const ERROR_VARIANT = "error" as const;

/** Hand one workspace file to the browser's download manager, unless it cannot start. */
export async function downloadWorkspaceFile(
  sessionId: string,
  path: string,
  repo?: string,
): Promise<boolean> {
  try {
    await checkWorkspaceFileDownload(sessionId, path, repo);
  } catch {
    return false;
  }
  triggerUrlDownload(workspaceFileDownloadUrl(sessionId, path, repo), fileBasename(path));
  return true;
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
      const started = await downloadWorkspaceFile(sessionId, path, repo);
      if (!started) {
        toast({
          title: t("task:failedToDownloadFile"),
          description: t("task:downloadCouldNotStart"),
          variant: ERROR_VARIANT,
        });
      }
      return started;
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
