"use client";

import { gitLabPasteMetadata } from "./task-create-dialog-remote-repo-picker";
import { useCallback } from "react";
import type { LocalRepositoryChoice } from "@/components/task-create-dialog-repository-picker";
import type {
  RemoteRepository,
  UseRemoteRepositoriesResult,
} from "@/hooks/domains/integrations/use-remote-repositories";
import type { TaskWorkspaceSelection } from "@/components/task-create-dialog-types";
import type { MixedRepositoryChipsState } from "@/components/task-create-dialog-mixed-repository-types";
import { resolveRepositorySelections } from "@/components/task-create-dialog-repositories-state";
import { normalizeRepoPath } from "@/components/task-create-dialog-repo-chip-utils";
import {
  normalizeRemoteRepositoryURL,
  remoteRepositoryMatchesSelection,
  selectedRemoteRepositoryIdentity,
} from "@/components/task-create-dialog-remote-repo-identity";

export function buildLocalRepositorySelection(
  choice: LocalRepositoryChoice,
  isLocalExecutor?: boolean,
): Omit<Extract<TaskWorkspaceSelection, { kind: "local" }>, "key"> {
  return {
    kind: "local",
    ...(choice.repositoryId ? { repositoryId: choice.repositoryId } : {}),
    ...(choice.localPath ? { localPath: choice.localPath } : {}),
    branch: isLocalExecutor === false ? (choice.defaultBranch ?? "") : "",
    ...(choice.checkoutSource ? { checkoutSource: choice.checkoutSource } : {}),
    ...(choice.expectedOrigin ? { expectedOrigin: choice.expectedOrigin } : {}),
    ...(choice.remoteBranches ? { remoteBranches: choice.remoteBranches } : {}),
  };
}

type MixedRepositoryActionsArgs = {
  accessible?: Pick<UseRemoteRepositoriesResult, "githubHost" | "gitlabHost">;
  fs: MixedRepositoryChipsState;
  selectionCount: number;
  isLocalExecutor: boolean;
  repositoryLocked?: boolean;
  onCreateRepository?: (key: string) => void;
  onFolderSelectionAdded?: (wasEmpty: boolean) => void;
  onRepositorySelectionAdded?: (wasFolderOnly: boolean) => void;
  onAllWorkspaceSourcesRemoved?: () => void;
  onRepositorySelectionRemoved?: (remaining: TaskWorkspaceSelection[]) => void;
};

export function useMixedRepositoryActions({
  fs,
  accessible,
  selectionCount,
  isLocalExecutor,
  repositoryLocked,
  onCreateRepository,
  onFolderSelectionAdded,
  onRepositorySelectionAdded,
  onAllWorkspaceSourcesRemoved,
  onRepositorySelectionRemoved,
}: MixedRepositoryActionsArgs) {
  const appendActions = useRepositoryAppendActions({
    fs,
    accessible,
    isLocalExecutor,
    onCreateRepository,
    selectionCount,
    onFolderSelectionAdded,
    onRepositorySelectionAdded,
    onRepositorySelectionRemoved,
  });
  const removeActions = useRepositoryRemoveActions(
    fs,
    selectionCount,
    onAllWorkspaceSourcesRemoved,
    onRepositorySelectionRemoved,
  );
  const clearAll = useRepositoryClearAll(
    fs,
    selectionCount,
    repositoryLocked,
    onAllWorkspaceSourcesRemoved,
  );
  return { ...appendActions, ...removeActions, clearAll };
}

/**
 * Clears the whole draft in the same sequence the final-row removal uses:
 * empty the selections, enter scratch, then run the all-sources-removed
 * executor adjustment. Only offered when the state shape carries the clear
 * action, the sources are unlocked, and two or more rows can be cleared.
 */
function useRepositoryClearAll(
  fs: MixedRepositoryChipsState,
  selectionCount: number,
  repositoryLocked: boolean | undefined,
  onAllWorkspaceSourcesRemoved?: () => void,
) {
  const clearSelections = fs.clearRepositorySelections;
  const clearAll = useCallback(() => {
    fs.clearRepositorySelections?.();
    fs.setNoRepository(true);
    // Remote and no-repository are mutually exclusive source modes.
    fs.setUseRemote(false);
    onAllWorkspaceSourcesRemoved?.();
  }, [fs, onAllWorkspaceSourcesRemoved]);
  const eligible = Boolean(clearSelections) && !repositoryLocked && selectionCount >= 2;
  return eligible ? clearAll : undefined;
}

type RepositoryAppendActionsArgs = Omit<MixedRepositoryActionsArgs, "onAllWorkspaceSourcesRemoved">;

function useRepositoryAppendActions({
  fs,
  accessible,
  isLocalExecutor,
  onCreateRepository,
  selectionCount = 0,
  onFolderSelectionAdded,
  onRepositorySelectionAdded,
}: RepositoryAppendActionsArgs) {
  const appendSelection = fs.appendRepositorySelection;
  const addLocal = useCallback(
    (choice: LocalRepositoryChoice) => {
      if (localRepositoryAlreadySelected(fs, choice)) return;
      onRepositorySelectionAdded?.(selectionIsFolderOnly(fs));
      fs.setNoRepository(false);
      if (appendSelection) {
        appendSelection(buildLocalRepositorySelection(choice, isLocalExecutor));
        return;
      }
      fs.addRepository();
    },
    [appendSelection, fs, isLocalExecutor, onRepositorySelectionAdded],
  );
  const addRemote = useCallback(
    (repository: RemoteRepository) => {
      if (remoteRepositoryAlreadySelected(fs, repository)) return;
      onRepositorySelectionAdded?.(selectionIsFolderOnly(fs));
      fs.setNoRepository(false);
      if (!appendSelection) {
        fs.addRemoteRepo();
        return;
      }
      appendSelection({
        kind: "remote",
        url: repository.url,
        branch: repository.defaultBranch,
        source: "picker",
        provider: repository.provider,
        remoteUrl: repository.provider === "github" ? undefined : repository.url,
        providerHost: repository.providerHost,
        providerScope: repository.providerScope,
        providerRepoId: repository.id,
        providerOwner: repository.owner,
        providerName: repository.name,
        fullName: repository.fullName,
      });
    },
    [appendSelection, fs, onRepositorySelectionAdded],
  );
  const addPastedRemote = useCallback(
    (url: string) => {
      if (pastedRemoteAlreadySelected(fs, url)) return;
      onRepositorySelectionAdded?.(selectionIsFolderOnly(fs));
      fs.setNoRepository(false);
      if (!appendSelection) {
        fs.addRemoteRepo();
        return;
      }
      const metadata = accessible && gitLabPasteMetadata(url, accessible);
      appendSelection({
        kind: "remote",
        url,
        branch: "",
        source: "paste",
        ...(metadata && {
          provider: metadata.provider,
          providerHost: metadata.providerHost,
          providerOwner: metadata.providerOwner,
          providerName: metadata.providerName,
          fullName: metadata.fullName,
        }),
      });
    },
    [accessible, appendSelection, fs, onRepositorySelectionAdded],
  );
  const addFolder = useCallback(
    (localPath: string) => {
      const path = localPath.trim();
      if (!path || folderAlreadySelected(fs, path)) return;
      onFolderSelectionAdded?.(selectionCount === 0);
      fs.setNoRepository(false);
      if (fs.appendFolderSelection) {
        fs.appendFolderSelection({ kind: "folder", localPath: path });
        return;
      }
      fs.setWorkspacePath(path);
    },
    [fs, onFolderSelectionAdded, selectionCount],
  );
  const openNewLocalRepository = useCallback(() => {
    if (!appendSelection || !onCreateRepository) return;
    onRepositorySelectionAdded?.(selectionIsFolderOnly(fs));
    fs.setNoRepository(false);
    const key = appendSelection({ kind: "local", branch: "" });
    onCreateRepository(key);
  }, [appendSelection, fs, onCreateRepository, onRepositorySelectionAdded]);
  return { addLocal, addRemote, addPastedRemote, addFolder, openNewLocalRepository };
}

function localRepositoryAlreadySelected(
  fs: MixedRepositoryChipsState,
  choice: LocalRepositoryChoice,
) {
  const path = choice.localPath ? normalizeRepoPath(choice.localPath) : "";
  return resolveRepositorySelections(fs).some(
    (selection) =>
      selection.kind === "local" &&
      ((choice.repositoryId && selection.repositoryId === choice.repositoryId) ||
        (path && selection.localPath && normalizeRepoPath(selection.localPath) === path)),
  );
}

function remoteRepositoryAlreadySelected(
  fs: MixedRepositoryChipsState,
  repository: RemoteRepository,
) {
  return resolveRepositorySelections(fs).some((selection) => {
    if (selection.kind !== "remote") return false;
    const identity = selectedRemoteRepositoryIdentity(selection);
    return Boolean(identity && remoteRepositoryMatchesSelection(repository, identity));
  });
}

function pastedRemoteAlreadySelected(fs: MixedRepositoryChipsState, url: string) {
  const normalized = normalizeRemoteRepositoryURL(url);
  return Boolean(
    normalized &&
    resolveRepositorySelections(fs).some(
      (selection) =>
        selection.kind === "remote" && normalizeRemoteRepositoryURL(selection.url) === normalized,
    ),
  );
}

function folderAlreadySelected(fs: MixedRepositoryChipsState, path: string): boolean {
  const normalizedPath = normalizeWorkspaceFolderPath(path);
  return resolveRepositorySelections(fs).some(
    (selection) =>
      selection.kind === "folder" &&
      normalizeWorkspaceFolderPath(selection.localPath) === normalizedPath,
  );
}

function useRepositoryRemoveActions(
  fs: MixedRepositoryChipsState,
  selectionCount: number,
  onAllWorkspaceSourcesRemoved?: () => void,
  onRepositorySelectionRemoved?: (remaining: TaskWorkspaceSelection[]) => void,
) {
  const shouldEnterScratch = selectionCount === 1;
  const removeLocal = useCallback(
    (key: string) => {
      const remaining = remainingSelections(fs, key);
      fs.removeRepository(key);
      if (shouldEnterScratch) {
        fs.setNoRepository(true);
        onAllWorkspaceSourcesRemoved?.();
      } else {
        onRepositorySelectionRemoved?.(remaining);
      }
    },
    [fs, shouldEnterScratch, onAllWorkspaceSourcesRemoved, onRepositorySelectionRemoved],
  );
  const removeRemote = useCallback(
    (key: string) => {
      const remaining = remainingSelections(fs, key);
      fs.removeRemoteRepo(key);
      if (shouldEnterScratch) {
        fs.setNoRepository(true);
        onAllWorkspaceSourcesRemoved?.();
      } else {
        onRepositorySelectionRemoved?.(remaining);
      }
    },
    [fs, shouldEnterScratch, onAllWorkspaceSourcesRemoved, onRepositorySelectionRemoved],
  );
  const removeFolder = useCallback(
    (key: string) => {
      fs.removeRepository(key);
      if (shouldEnterScratch) {
        fs.setNoRepository(true);
        onAllWorkspaceSourcesRemoved?.();
      }
    },
    [fs.removeRepository, fs.setNoRepository, shouldEnterScratch, onAllWorkspaceSourcesRemoved],
  );
  return { removeLocal, removeRemote, removeFolder };
}

function remainingSelections(
  fs: MixedRepositoryChipsState,
  removedKey: string,
): TaskWorkspaceSelection[] {
  return resolveRepositorySelections(fs).filter((selection) => selection.key !== removedKey);
}

function selectionIsFolderOnly(fs: MixedRepositoryChipsState): boolean {
  const selections = resolveRepositorySelections(fs).filter((selection) => {
    if (selection.kind === "remote") return Boolean(selection.url.trim());
    if (selection.kind === "folder") return Boolean(selection.localPath.trim());
    return Boolean(selection.repositoryId || selection.localPath);
  });
  return selections.length > 0 && selections.every((selection) => selection.kind === "folder");
}

function normalizeWorkspaceFolderPath(path: string): string {
  const normalized = path.replace(/\\/g, "/").replace(/\/+$/g, "");
  return normalized || "/";
}
