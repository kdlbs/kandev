"use client";

import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import type { MixedRepositoryChipsProps } from "@/components/task-create-dialog-mixed-repository-chips";
import { useApplyRepositorySet } from "@/components/task-create-dialog-repository-sets-apply";
import { hasUnavailablePickerRemoteProvider } from "@/components/task-create-dialog-remote-provider-readiness";
import type { MixedRepositoryChipsState } from "@/components/task-create-dialog-mixed-repository-types";
import { listDirectory } from "@/lib/api/domains/fs-api";
import { useBranchesByURL } from "@/hooks/domains/github/use-branches-by-url";
import { usePRInfoByURL } from "@/hooks/domains/github/use-pr-info-by-url";
import { useRepositoryDiscovery } from "@/hooks/domains/workspace/use-repository-discovery";
import { useRepositorySets } from "@/hooks/domains/workspace/use-repository-sets";
import { useRepositories } from "@/hooks/domains/workspace/use-repositories";
import type { QuickChatLastUsedState } from "@/lib/state/slices/settings/types";
import type { QuickChatSetupDraft } from "./use-quick-chat-setup-draft";
import { useQuickChatSourceSelection } from "./use-quick-chat-source-selection";

export type QuickChatSourceOptions = {
  workspaceId: string;
  kind: "chat" | "config";
  executorProfileId: string;
  draft: QuickChatSetupDraft;
  lastUsed?: QuickChatLastUsedState;
  onDraftChange: (patch: Partial<QuickChatSetupDraft>) => boolean | void;
};

export type QuickChatSourceDataOptions = Omit<QuickChatSourceOptions, "executorProfileId">;

export type QuickChatSourcesFinalizeOptions = QuickChatSourceDataOptions & {
  isLocalExecutor: boolean;
  executorProfileId: string;
  translate: ReturnType<typeof useTranslation>["t"];
};

type SourceQueries = {
  repositories: ReturnType<typeof useRepositories>["repositories"];
  repositoriesLoading: boolean;
  discovery: ReturnType<typeof useRepositoryDiscovery>;
  repositorySets: ReturnType<typeof useRepositorySets>["sets"];
  branchesByUrl: ReturnType<typeof useBranchesByURL>;
  prInfoByUrl: ReturnType<typeof usePRInfoByURL>;
  refreshRepositories: () => Promise<void>;
};

type SourceSelection = ReturnType<typeof useQuickChatSourceSelection>;
type RememberedFolder = { key: string; localPath: string };
type FolderValidationStatus = "checking" | "valid" | "invalid";

function useRememberedFolderValidation(
  workspaceId: string,
  enabled: boolean,
  selections: SourceSelection["selections"],
  lastUsed?: QuickChatLastUsedState,
) {
  const folders = useMemo<RememberedFolder[]>(() => {
    if (!enabled) return [];
    const rememberedPaths = new Set(
      (lastUsed?.workspaceSources ?? []).flatMap((source) =>
        source.kind === "folder" && source.local_path ? [source.local_path] : [],
      ),
    );
    return selections.flatMap((selection) =>
      selection.kind === "folder" && rememberedPaths.has(selection.localPath)
        ? [{ key: selection.key, localPath: selection.localPath }]
        : [],
    );
  }, [enabled, lastUsed?.workspaceSources, selections]);
  const [statuses, setStatuses] = useState<
    Record<string, { localPath: string; status: FolderValidationStatus }>
  >({});

  useEffect(() => {
    if (!folders.length) {
      setStatuses({});
      return;
    }
    let cancelled = false;
    setStatuses(
      Object.fromEntries(
        folders.map((folder) => [folder.key, { localPath: folder.localPath, status: "checking" }]),
      ),
    );
    void Promise.all(
      folders.map(async (folder) => {
        try {
          await listDirectory(folder.localPath);
          return [folder.key, { localPath: folder.localPath, status: "valid" }] as const;
        } catch {
          return [folder.key, { localPath: folder.localPath, status: "invalid" }] as const;
        }
      }),
    ).then((results) => {
      if (!cancelled) setStatuses(Object.fromEntries(results));
    });
    return () => {
      cancelled = true;
    };
  }, [folders, workspaceId]);

  const invalidFolderKeys = folders.flatMap((folder) =>
    statuses[folder.key]?.localPath === folder.localPath &&
    statuses[folder.key]?.status === "invalid"
      ? [folder.key]
      : [],
  );
  const checking = folders.some(
    (folder) =>
      statuses[folder.key]?.localPath !== folder.localPath ||
      statuses[folder.key]?.status === "checking",
  );
  return { checking, invalidFolderKeys };
}

function useQuickChatPickerState(args: {
  workspaceId: string;
  executorProfileId: string;
  queries: SourceQueries;
  selection: SourceSelection;
}) {
  const { workspaceId, executorProfileId, queries, selection } = args;
  const fs = useMemo<MixedRepositoryChipsState>(
    () => ({
      noRepository: selection.selections.length === 0,
      setNoRepository: () => undefined,
      repositorySelections: selection.selections,
      repositories: selection.rows,
      remoteRepos: selection.remoteRows,
      remoteProviderReadiness: selection.remoteProviderReadiness,
      setRemoteProviderReadiness: selection.setRemoteProviderReadiness,
      discoveredRepositories: queries.discovery.repositories,
      currentLocalBranch: selection.currentLocalBranch,
      currentLocalBranchLoading: selection.currentLocalBranchLoading,
      executorProfileId,
      branchesByUrl: queries.branchesByUrl,
      prInfoByUrl: queries.prInfoByUrl,
      appendRepositorySelection: selection.appendRepositorySelection,
      appendFolderSelection: selection.appendFolderSelection,
      addRepository: selection.addRepository,
      addRemoteRepo: selection.addRemoteRepository,
      removeRepository: selection.removeSelection,
      removeRemoteRepo: selection.removeSelection,
      updateRepository: selection.updateLocalSelection,
      updateRemoteRepo: selection.updateRemoteSelection,
      setWorkspacePath: () => undefined,
      setUseRemote: () => undefined,
    }),
    [executorProfileId, queries, selection],
  );
  const setRepositorySelections = selection.setRepositorySelections;
  const applyRepositorySet = useApplyRepositorySet({
    rows: selection.rows,
    repositories: queries.repositories,
    setRepositories: () => undefined,
    setRepositoriesDirty: () => undefined,
    setNoRepository: () => undefined,
    selections: selection.selections,
    setRepositorySelections,
  });
  const repositorySets = useMemo(
    () => ({
      sets: queries.repositorySets,
      onApply: applyRepositorySet,
      rows: selection.rows,
      repositories: queries.repositories,
    }),
    [applyRepositorySet, queries.repositorySets, queries.repositories, selection.rows],
  );
  const remoteOriginFormState = useMemo(
    () => ({
      repositorySelections: selection.selections,
      repositories: selection.rows,
      remoteRepos: selection.remoteRows,
      remoteProviderReadiness: selection.remoteProviderReadiness,
      useRemote: false,
      updateRepository: selection.updateLocalSelection,
    }),
    [
      selection.remoteProviderReadiness,
      selection.remoteRows,
      selection.rows,
      selection.selections,
      selection.updateLocalSelection,
    ],
  );
  const sourcePickerProps = useMemo<MixedRepositoryChipsProps>(
    () => ({
      fs,
      repositories: queries.repositories,
      workspaceId,
      isLocalExecutor: false,
      compact: true,
      onSelectionValidationChange: selection.reportBranchValidation,
      onRowRepositoryChange: selection.updateRepositoryFromPicker,
      onRowBranchChange: (key, branch) => selection.updateLocalSelection(key, { branch }),
      onRefreshRepositories: () => void queries.refreshRepositories(),
      repositoriesRefreshing: queries.repositoriesLoading || queries.discovery.isRefreshing,
      repositorySets,
    }),
    [fs, queries, repositorySets, selection, workspaceId],
  );
  return { fs, repositorySets, remoteOriginFormState, sourcePickerProps };
}

function resolveSourceValidation(args: {
  enabled: boolean;
  isLocalExecutor: boolean;
  draft: QuickChatSetupDraft;
  lastUsed?: QuickChatLastUsedState;
  repositories: SourceQueries["repositories"];
  repositoriesLoading: boolean;
  discovery: SourceQueries["discovery"];
  selection: SourceSelection;
  rememberedFolderChecking: boolean;
  invalidFolderKeys: string[];
  t: ReturnType<typeof useTranslation>["t"];
}) {
  const {
    enabled,
    isLocalExecutor,
    draft,
    lastUsed,
    repositories,
    repositoriesLoading,
    discovery,
    selection,
    rememberedFolderChecking,
    invalidFolderKeys,
    t,
  } = args;
  const staleRepository = hasStaleRepository(
    selection.selections,
    repositories,
    repositoriesLoading,
  );
  const staleDiscoveredPath = hasStaleDiscoveredPath(selection.selections, discovery);
  const incompleteRepository = selection.selections.some((item) =>
    isIncompleteWorkspaceSource(item, isLocalExecutor),
  );
  const unvalidatedBranch = hasUnvalidatedLocalBranch(selection, isLocalExecutor);
  const unavailableProvider = hasUnavailablePickerRemoteProvider(
    selection.selections,
    selection.remoteProviderReadiness,
  );
  const invalidRememberedFolder = invalidFolderKeys.length > 0;
  const hasInvalidSource = Boolean(
    staleRepository ||
    staleDiscoveredPath ||
    incompleteRepository ||
    unvalidatedBranch ||
    unavailableProvider ||
    invalidRememberedFolder,
  );
  const rememberedInvalid = isRememberedSetupInvalid(
    enabled,
    draft,
    lastUsed,
    selection.selections.length,
    hasInvalidSource,
  );
  const validationMessage = getSourceValidationMessage(
    staleRepository || staleDiscoveredPath || rememberedInvalid || invalidRememberedFolder,
    incompleteRepository,
    unavailableProvider,
    t,
  );
  return {
    rememberedInvalid,
    selectionInvalid: hasInvalidSource || rememberedFolderChecking,
    invalidFolderKeys,
    repositoryCount: selection.selections.filter((item) => item.kind !== "folder").length,
    folderCount: selection.selections.filter((item) => item.kind === "folder").length,
    validationMessage,
  };
}

function hasStaleRepository(
  selections: SourceSelection["selections"],
  repositories: SourceQueries["repositories"],
  loading: boolean,
) {
  if (loading) return false;
  return selections.some(
    (item) =>
      item.kind === "local" &&
      item.repositoryId &&
      !repositories.some((repo) => repo.id === item.repositoryId),
  );
}

function hasStaleDiscoveredPath(
  selections: SourceSelection["selections"],
  discovery: SourceQueries["discovery"],
) {
  if (!discovery.hasSnapshot) return false;
  return selections.some(
    (item) =>
      item.kind === "local" &&
      item.localPath &&
      !discovery.repositories.some((repo) => repo.path === item.localPath),
  );
}

function isIncompleteWorkspaceSource(
  item: SourceSelection["selections"][number],
  isLocalExecutor: boolean,
) {
  if (item.kind === "folder") return !item.localPath.trim();
  if (item.kind === "local") {
    if (!item.repositoryId && !item.localPath) return true;
    return !(isLocalExecutor ? item.branch : item.baseBranch || item.branch).trim();
  }
  return !item.url.trim() || !item.branch.trim();
}

function hasUnvalidatedLocalBranch(selection: SourceSelection, isLocalExecutor: boolean) {
  return selection.selections.some((item) => {
    if (item.kind !== "local" || (!item.repositoryId && !item.localPath)) return false;
    const branch = isLocalExecutor ? item.branch : item.baseBranch || item.branch;
    return Boolean(branch.trim()) && selection.branchValidation[item.key] !== "valid";
  });
}

function isRememberedSetupInvalid(
  enabled: boolean,
  draft: QuickChatSetupDraft,
  lastUsed: QuickChatLastUsedState | undefined,
  selectionCount: number,
  hasInvalidSource: boolean,
) {
  if (!enabled || draft.repositoriesExplicit) return false;
  return selectionCount !== (lastUsed?.workspaceSources.length ?? 0) || hasInvalidSource;
}

function getSourceValidationMessage(
  rememberedUnavailable: boolean,
  incompleteRepository: boolean,
  unavailableProvider: boolean,
  translate: ReturnType<typeof useTranslation>["t"],
) {
  if (rememberedUnavailable) return translate("chat:quickChatRememberedSetupUnavailable");
  if (incompleteRepository) return translate("task:chooseBaseBranch");
  if (unavailableProvider) return translate("task:repositorySelectionUnavailable");
  return undefined;
}

export function useQuickChatSourcesData({
  workspaceId,
  kind,
  draft,
  lastUsed,
  onDraftChange,
}: QuickChatSourceDataOptions) {
  const enabled = kind === "chat";
  const repositoriesQuery = useRepositories(workspaceId, enabled);
  const repositories = repositoriesQuery.repositories;
  const discovery = useRepositoryDiscovery(workspaceId, enabled);
  const repositorySetQuery = useRepositorySets(workspaceId, enabled);
  const branchesByUrl = useBranchesByURL(workspaceId);
  const prInfoByUrl = usePRInfoByURL(workspaceId);
  const selection = useQuickChatSourceSelection({
    enabled,
    draft,
    lastUsed,
    repositoryIds: repositories.map((repository) => repository.id),
    onDraftChange,
  });
  const rememberedFolderValidation = useRememberedFolderValidation(
    workspaceId,
    enabled,
    selection.selections,
    lastUsed,
  );
  const queries: SourceQueries = {
    repositories,
    repositoriesLoading: repositoriesQuery.isLoading,
    discovery,
    repositorySets: repositorySetQuery.sets,
    branchesByUrl,
    prInfoByUrl,
    refreshRepositories: repositoriesQuery.refresh,
  };
  const picker = useQuickChatPickerState({
    workspaceId,
    executorProfileId: "",
    queries,
    selection,
  });
  return {
    selection,
    rememberedFolderValidation,
    queries,
    repositoriesLoading: repositoriesQuery.isLoading,
    picker,
  };
}

export type QuickChatSourceData = ReturnType<typeof useQuickChatSourcesData>;

export function finalizeQuickChatSources(
  data: QuickChatSourceData,
  options: QuickChatSourcesFinalizeOptions,
) {
  const { selection, rememberedFolderValidation, queries, repositoriesLoading, picker } = data;
  const enabled = options.kind === "chat";
  const validation = resolveSourceValidation({
    enabled,
    isLocalExecutor: options.isLocalExecutor,
    draft: options.draft,
    lastUsed: options.lastUsed,
    repositories: queries.repositories,
    repositoriesLoading,
    discovery: queries.discovery,
    selection,
    rememberedFolderChecking: rememberedFolderValidation.checking,
    invalidFolderKeys: rememberedFolderValidation.invalidFolderKeys,
    t: options.translate,
  });
  const sourcePickerProps = {
    ...picker.sourcePickerProps,
    fs: { ...picker.sourcePickerProps.fs, executorProfileId: options.executorProfileId },
    invalidFolderKeys: validation.invalidFolderKeys,
  };
  return {
    selections: selection.selections,
    rows: selection.rows,
    remoteRows: selection.remoteRows,
    branchesByUrl: queries.branchesByUrl,
    prInfoByUrl: queries.prInfoByUrl,
    discoveredRepositories: queries.discovery.repositories,
    repositorySets: picker.repositorySets,
    remoteOriginFormState: picker.remoteOriginFormState,
    repositoryIds: selection.rows.flatMap((row) => (row.repositoryId ? [row.repositoryId] : [])),
    repositoryCount: validation.repositoryCount,
    folderCount: validation.folderCount,
    sourceCount: selection.selections.length,
    repositories: queries.repositories,
    setCurrentLocalBranch: selection.setCurrentLocalBranch,
    setCurrentLocalBranchLoading: selection.setCurrentLocalBranchLoading,
    sourcePickerProps,
    selectionInvalid: validation.selectionInvalid,
    rememberedInvalid: validation.rememberedInvalid,
    validationMessage: validation.validationMessage,
  };
}

export type QuickChatSourcesResult = ReturnType<typeof finalizeQuickChatSources>;

export function useQuickChatSources({
  workspaceId,
  kind,
  executorProfileId,
  draft,
  lastUsed,
  onDraftChange,
}: QuickChatSourceOptions): QuickChatSourcesResult {
  const { t } = useTranslation();
  const data = useQuickChatSourcesData({ workspaceId, kind, draft, lastUsed, onDraftChange });
  const isLocalExecutor = useAppStore((state) => {
    const profile = state.executors.items
      .flatMap((executor) => executor.profiles ?? [])
      .find((candidate) => candidate.id === executorProfileId);
    return profile?.executor_type === "local" || profile?.executor_type === "local_pc";
  });
  return finalizeQuickChatSources(data, {
    workspaceId,
    kind,
    draft,
    lastUsed,
    onDraftChange,
    isLocalExecutor,
    executorProfileId,
    translate: t,
  });
}
