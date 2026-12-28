"use client";

import { useEffect } from "react";
import type { FileEditorState } from "@/lib/state/dockview-store";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { getWebSocketClient } from "@/lib/ws/connection";
import { requestFileContent } from "@/lib/ws/workspace-files";
import { calculateHash } from "@/lib/utils/file-diff";
import { tooLargeFileState } from "@/lib/plugins/file-viewer-selection";
import { updatePanelAfterSave } from "./use-file-save-delete";
import type { FileInfo } from "@/lib/state/store";
import type { GitStatusEntry } from "@/lib/state/slices/session-runtime/types";

function buildChangeFacetSignature(facet: FileInfo["staged_change"]): string {
  if (!facet) return "";
  return [
    facet.status,
    facet.is_symlink ?? "",
    facet.additions ?? 0,
    facet.deletions ?? 0,
    facet.old_path ?? "",
    facet.diff ?? "",
    facet.diff_skip_reason ?? "",
  ].join("\0");
}

/**
 * Builds a stable signature string from a file's git status entry. The hook
 * compares signatures across renders to decide whether the editor's content
 * needs re-syncing from the workspace.
 */
export function buildGitFileSignature(file: FileInfo | undefined): string {
  if (!file) return "__clean__";
  return [
    file.status ?? "",
    file.is_symlink ?? "",
    file.staged ? "1" : "0",
    String(file.additions ?? 0),
    String(file.deletions ?? 0),
    file.old_path ?? "",
    file.diff ?? "",
    buildChangeFacetSignature(file.staged_change),
    buildChangeFacetSignature(file.unstaged_change),
  ].join("|");
}

export type SyncOpenFileArgs = {
  client: ReturnType<typeof getWebSocketClient>;
  sessionId: string;
  fileKey: string;
  path: string;
  repo?: string;
  updateFileState: (path: string, updates: Partial<FileEditorState>) => void;
  isCurrent: () => boolean;
};

const pendingRefreshes = new Map<string, symbol>();

function captureRefreshOwner({ fileKey, path, repo, isCurrent }: SyncOpenFileArgs) {
  const { api, openFiles } = useDockviewStore.getState();
  const instanceId = openFiles.get(fileKey)?.instanceId;
  const readBuffer = () => {
    if (!isCurrent()) return;
    const state = useDockviewStore.getState();
    const file = state.openFiles.get(fileKey);
    if (
      state.api !== api ||
      !instanceId ||
      file?.instanceId !== instanceId ||
      file.path !== path ||
      file.repo !== repo
    )
      return;
    return file;
  };
  if (!readBuffer()) return;
  const token = Symbol();
  pendingRefreshes.set(fileKey, token);
  return {
    readCurrent: () => (pendingRefreshes.get(fileKey) === token ? readBuffer() : undefined),
    release: () => {
      if (pendingRefreshes.get(fileKey) === token) pendingRefreshes.delete(fileKey);
    },
  };
}

/**
 * Re-fetches file content from the workspace and reconciles it with the open
 * editor buffer. Behavior depends on dirty state:
 *  - Clean buffer: replaces `content` + `originalContent` so the editor shows
 *    the latest disk state without losing user focus/cursor.
 *  - Dirty buffer with matching remote content: clears dirty flag (the user's
 *    edits happen to equal what landed on disk).
 *  - Dirty buffer with different remote content: surfaces a "Reload" affordance
 *    via `hasRemoteUpdate` so the user explicitly chooses to clobber edits.
 */
export async function syncOpenFileFromWorkspace(args: SyncOpenFileArgs): Promise<void> {
  if (!args.client || useDockviewStore.getState().openFiles.get(args.fileKey)?.previewOnly) return;
  const owner = captureRefreshOwner(args);
  if (!owner) return;
  try {
    const response = await requestFileContent(args.client, args.sessionId, args.path, args.repo);
    if (!owner.readCurrent()) return;
    const remoteHash = await calculateHash(response.content);
    publishWorkspaceContent(args, response, remoteHash, owner.readCurrent);
  } catch (error) {
    // Other failures are ignored; the user can continue editing.
    publishTooLargeRefresh(args, owner, error);
  } finally {
    owner.release();
  }
}

/** Moves a clean buffer that grew past the read limit to the too-large state; drafts keep their content. */
function publishTooLargeRefresh(
  { fileKey, path, repo, updateFileState }: SyncOpenFileArgs,
  owner: NonNullable<ReturnType<typeof captureRefreshOwner>>,
  error: unknown,
) {
  const refusal = tooLargeFileState(error, path, repo);
  const latest = owner.readCurrent();
  if (!refusal || !latest || latest.isDirty) return;
  updateFileState(fileKey, {
    tooLarge: refusal.tooLarge,
    originalHash: refusal.originalHash,
    content: "",
    originalContent: "",
  });
}

function publishWorkspaceContent(
  { fileKey, path, updateFileState }: SyncOpenFileArgs,
  response: Awaited<ReturnType<typeof requestFileContent>>,
  remoteHash: string,
  readCurrent: () => FileEditorState | undefined,
) {
  const latest = readCurrent();
  if (!latest) return;
  const workspaceSnapshot = { content: response.content, hash: remoteHash };
  if (latest.isDirty) {
    if (response.content === latest.content) {
      updateFileState(fileKey, {
        workspaceSnapshot,
        acceptedWorkspaceSnapshot: workspaceSnapshot,
        resolvedPath: response.resolved_path,
        originalContent: response.content,
        originalHash: remoteHash,
        isDirty: false,
        hasRemoteUpdate: false,
        remoteContent: undefined,
        remoteOriginalHash: undefined,
      });
      if (readCurrent()) updatePanelAfterSave(path, latest.name, latest.repo);
      return;
    }
    if (
      latest.hasRemoteUpdate &&
      latest.remoteContent === response.content &&
      latest.resolvedPath === response.resolved_path
    )
      return;
    updateFileState(fileKey, {
      workspaceSnapshot,
      resolvedPath: response.resolved_path,
      hasRemoteUpdate: true,
      remoteContent: response.content,
      remoteOriginalHash: remoteHash,
    });
    return;
  }

  if (
    latest.content === response.content &&
    latest.originalHash === remoteHash &&
    latest.resolvedPath === response.resolved_path &&
    !latest.hasRemoteUpdate
  ) {
    return;
  }

  updateFileState(fileKey, {
    workspaceSnapshot,
    acceptedWorkspaceSnapshot: workspaceSnapshot,
    resolvedPath: response.resolved_path,
    content: response.content,
    originalContent: response.content,
    originalHash: remoteHash,
    isDirty: false,
    isBinary: response.is_binary,
    tooLarge: undefined,
    hasRemoteUpdate: false,
    remoteContent: undefined,
    remoteOriginalHash: undefined,
  });
}

export type OpenFileWorkspaceSyncParams = {
  gitStatus: GitStatusEntry | undefined;
  openFiles: Map<string, FileEditorState>;
  updateFileState: (path: string, updates: Partial<FileEditorState>) => void;
  activeSessionIdRef: React.MutableRefObject<string | null>;
  activeEditorVisitRef: React.MutableRefObject<symbol | null>;
  gitFileSignaturesRef: React.MutableRefObject<Map<string, string>>;
};

/**
 * Watches gitStatus + openFiles and refetches open editor buffers from disk
 * whenever a file's git signature changes (the agent edited it, the user ran
 * git pull, etc.). Skips the very first observation per file so that opening
 * a file doesn't trigger an immediate redundant refetch.
 */
export function useOpenFileWorkspaceSync({
  gitStatus,
  openFiles,
  updateFileState,
  activeSessionIdRef,
  activeEditorVisitRef,
  gitFileSignaturesRef,
}: OpenFileWorkspaceSyncParams) {
  useEffect(() => {
    const sigMap = gitFileSignaturesRef.current;
    for (const path of Array.from(sigMap.keys())) {
      if (!openFiles.has(path)) sigMap.delete(path);
    }
  }, [openFiles, gitFileSignaturesRef]);

  useEffect(() => {
    const client = getWebSocketClient();
    const sessionId = activeSessionIdRef.current;
    const visit = activeEditorVisitRef.current;
    if (!client || !sessionId || !visit) return;

    const gitFiles = gitStatus?.files ?? {};
    const sigMap = gitFileSignaturesRef.current;
    for (const [fileKey, file] of openFiles.entries()) {
      if ((gitStatus?.repository_name ?? "") !== (file.repo ?? "")) continue;
      // For symlinks, also check the resolved target path in git status
      const gitFileInfo = (gitFiles[file.path] ??
        (file.resolvedPath ? gitFiles[file.resolvedPath] : undefined)) as FileInfo | undefined;
      const nextSignature = buildGitFileSignature(gitFileInfo);
      const prevSignature = sigMap.get(fileKey);
      if (prevSignature === undefined) {
        sigMap.set(fileKey, nextSignature);
        continue;
      }
      if (prevSignature === nextSignature) continue;

      sigMap.set(fileKey, nextSignature);
      void syncOpenFileFromWorkspace({
        client,
        sessionId,
        fileKey,
        path: file.path,
        repo: file.repo,
        updateFileState,
        isCurrent: () =>
          activeSessionIdRef.current === sessionId && activeEditorVisitRef.current === visit,
      });
    }
  }, [
    gitStatus,
    openFiles,
    updateFileState,
    activeSessionIdRef,
    activeEditorVisitRef,
    gitFileSignaturesRef,
  ]);
}
