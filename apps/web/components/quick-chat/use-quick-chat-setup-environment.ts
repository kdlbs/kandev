"use client";

import { useCallback, useEffect, useMemo } from "react";
import { getLocalRepositoryStatusAction } from "@/app/actions/workspaces";
import { buildWorkspaceSourcesPayload } from "@/components/task-create-dialog-repository-payload";
import type { TaskWorkspaceSelection } from "@/components/task-create-dialog-types";
import type { QuickChatLastUsedState } from "@/lib/state/slices/settings/types";
import type { WorkspaceSourceRequest } from "@/lib/types/http-workspace-sources";
import {
  shouldSwitchLocalToWorktree,
  shouldSwitchWorktreeToLocal,
} from "./quick-chat-environment-model";
import type { QuickChatSessionKind } from "@/lib/state/slices/ui/types";
import type { QuickChatSetupDraft } from "./use-quick-chat-setup-draft";
import { useQuickChatEnvironment } from "./use-quick-chat-environment";
import { useQuickChatSources } from "./use-quick-chat-sources";

type QuickChatSources = ReturnType<typeof useQuickChatSources>;
type QuickChatEnvironment = ReturnType<typeof useQuickChatEnvironment>;

type SetupEnvironmentArgs = {
  workspaceId: string;
  kind: QuickChatSessionKind;
  agentProfileId: string;
  draft: QuickChatSetupDraft;
  lastUsed?: QuickChatLastUsedState;
  isStarting: boolean;
  pendingCreation: boolean;
  onDraftChange: (patch: Partial<QuickChatSetupDraft>) => boolean | void;
};

function hasSelectionValue(selection: TaskWorkspaceSelection): boolean {
  if (selection.kind === "folder") return Boolean(selection.localPath.trim());
  if (selection.kind === "remote") return Boolean(selection.url.trim());
  return Boolean(selection.repositoryId || selection.localPath?.trim());
}

function useFolderDestinationTransition(args: {
  draft: QuickChatSetupDraft;
  environment: QuickChatEnvironment;
  onDraftChange: SetupEnvironmentArgs["onDraftChange"];
}) {
  const { draft, environment, onDraftChange } = args;
  return useCallback(() => {
    if (
      draft.destinationExplicit ||
      !shouldSwitchWorktreeToLocal(environment.profile?.executor_type, false)
    ) {
      return;
    }
    const localProfile = environment.profiles.find((candidate) => {
      const isLocal = candidate.executor_type === "local" || candidate.executor_type === "local_pc";
      const option = environment.options.find((entry) => entry.value === candidate.id);
      return isLocal && !option?.disabled;
    });
    if (!localProfile || !environment.destination) return;
    onDraftChange({
      destination: { executorId: localProfile.executor_id, profileId: localProfile.id },
      destinationAutomatic: true,
      automaticRestoreDestination: environment.destination,
      environmentNotice: "folder-local",
    });
  }, [
    draft.destinationExplicit,
    environment.destination,
    environment.options,
    environment.profile?.executor_type,
    environment.profiles,
    onDraftChange,
  ]);
}

function useSourcePickerProps(args: {
  sources: QuickChatSources;
  environment: QuickChatEnvironment;
  draft: QuickChatSetupDraft;
  isStarting: boolean;
  pendingCreation: boolean;
  onDraftChange: SetupEnvironmentArgs["onDraftChange"];
}) {
  const { sources, environment, draft, isStarting, pendingCreation, onDraftChange } = args;
  const changeFolderOnlyDestination = useFolderDestinationTransition({
    draft,
    environment,
    onDraftChange,
  });
  return useMemo<QuickChatSources["sourcePickerProps"]>(
    () => ({
      ...sources.sourcePickerProps,
      isLocalExecutor: environment.isLocalExecutor,
      executorSourcePolicy: environment.executorSourcePolicy,
      folderDisabledReason: environment.folderDisabledReason,
      remoteOriginStates: environment.remoteOriginStates,
      onRefreshRemoteOrigins: environment.refreshRemoteOrigins,
      repositoryLocked: isStarting || pendingCreation,
      branchLocked: isStarting,
      onFolderSelectionAdded: (wasEmpty) => {
        if (wasEmpty) changeFolderOnlyDestination();
      },
      onRepositorySelectionAdded: (wasFolderOnly) => {
        const restore = draft.automaticRestoreDestination;
        if (!wasFolderOnly || draft.destinationExplicit || !restore) return;
        onDraftChange({
          destination: restore,
          destinationAutomatic: false,
          automaticRestoreDestination: undefined,
          environmentNotice: undefined,
        });
      },
      onRepositorySelectionRemoved: (remaining) => {
        const selected = remaining.filter(hasSelectionValue);
        if (selected.length > 0 && selected.every((selection) => selection.kind === "folder")) {
          changeFolderOnlyDestination();
        }
      },
      onAllWorkspaceSourcesRemoved: () => {
        if (draft.destinationExplicit) return;
        const restore = draft.automaticRestoreDestination;
        if (restore) {
          onDraftChange({
            destination: restore,
            destinationAutomatic: false,
            automaticRestoreDestination: undefined,
            environmentNotice: undefined,
          });
        } else if (draft.destinationAutomatic) {
          onDraftChange({
            destination: undefined,
            destinationAutomatic: false,
            environmentNotice: undefined,
          });
        }
      },
    }),
    [
      changeFolderOnlyDestination,
      draft.automaticRestoreDestination,
      draft.destinationAutomatic,
      draft.destinationExplicit,
      environment.executorSourcePolicy,
      environment.folderDisabledReason,
      environment.isLocalExecutor,
      environment.refreshRemoteOrigins,
      environment.remoteOriginStates,
      isStarting,
      onDraftChange,
      pendingCreation,
      sources.sourcePickerProps,
    ],
  );
}

function useLocalBranchForQuickChat(args: {
  workspaceId: string;
  kind: QuickChatSessionKind;
  environment: QuickChatEnvironment;
  sources: QuickChatSources;
}) {
  const { workspaceId, kind, environment, sources } = args;
  useEffect(() => {
    const selection = sources.selections.length === 1 ? sources.selections[0] : undefined;
    const repositoryPath = getSelectedLocalRepositoryPath(selection, sources);
    if (
      kind !== "chat" ||
      !environment.isLocalExecutor ||
      sources.sourceCount !== 1 ||
      !repositoryPath
    ) {
      sources.setCurrentLocalBranch("");
      sources.setCurrentLocalBranchLoading(false);
      return;
    }
    let cancelled = false;
    sources.setCurrentLocalBranchLoading(true);
    getLocalRepositoryStatusAction(workspaceId, repositoryPath)
      .then((status) => {
        if (cancelled) return;
        sources.setCurrentLocalBranch(status.current_branch ?? "");
        sources.setCurrentLocalBranchLoading(false);
      })
      .catch(() => {
        if (cancelled) return;
        sources.setCurrentLocalBranch("");
        sources.setCurrentLocalBranchLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [
    environment.isLocalExecutor,
    kind,
    sources.repositories,
    sources.selections,
    sources.setCurrentLocalBranch,
    sources.setCurrentLocalBranchLoading,
    sources.sourceCount,
    workspaceId,
  ]);
}

function getSelectedLocalRepositoryPath(
  selection: TaskWorkspaceSelection | undefined,
  sources: QuickChatSources,
) {
  if (selection?.kind !== "local") return "";
  return (
    selection.localPath ||
    sources.repositories.find((repository) => repository.id === selection.repositoryId)
      ?.local_path ||
    ""
  );
}

function useRepositoryWorktreeTransition(args: {
  kind: QuickChatSessionKind;
  draft: QuickChatSetupDraft;
  sources: QuickChatSources;
  environment: QuickChatEnvironment;
  onDraftChange: SetupEnvironmentArgs["onDraftChange"];
}) {
  const { kind, draft, sources, environment, onDraftChange } = args;
  useEffect(() => {
    if (kind !== "chat" || draft.destinationExplicit) return;
    const repositoryCount = sources.repositoryCount;
    const folderCount = sources.folderCount;
    if (
      repositoryCount === 0 &&
      folderCount === 0 &&
      draft.destinationAutomatic &&
      draft.environmentNotice === "repository-worktree"
    ) {
      onDraftChange({
        destination: undefined,
        destinationAutomatic: false,
        environmentNotice: undefined,
      });
      return;
    }
    if (
      repositoryCount === 0 ||
      folderCount > 0 ||
      draft.destinationAutomatic ||
      !environment.profile ||
      !shouldSwitchLocalToWorktree(environment.profile.executor_type, false)
    ) {
      return;
    }
    const worktree = environment.profiles.find(
      (candidate) =>
        candidate.executor_type === "worktree" &&
        !environment.options.find((option) => option.value === candidate.id)?.disabled,
    );
    onDraftChange({
      destination: worktree
        ? { executorId: worktree.executor_id, profileId: worktree.id }
        : undefined,
      destinationAutomatic: true,
      environmentNotice: "repository-worktree",
    });
  }, [
    draft.destinationAutomatic,
    draft.destinationExplicit,
    draft.environmentNotice,
    environment.options,
    environment.profile,
    environment.profiles,
    kind,
    onDraftChange,
    sources.folderCount,
    sources.repositoryCount,
  ]);
}

export function useQuickChatSetupEnvironment(args: SetupEnvironmentArgs) {
  const sources = useQuickChatSources({
    workspaceId: args.workspaceId,
    kind: args.kind,
    executorProfileId: args.draft.destination?.profileId ?? args.lastUsed?.executorProfileId ?? "",
    draft: args.draft,
    lastUsed: args.lastUsed,
    onDraftChange: args.onDraftChange,
  });
  const environment = useQuickChatEnvironment({
    workspaceId: args.workspaceId,
    agentProfileId: args.agentProfileId,
    lastUsed: args.lastUsed,
    destination: args.draft.destination,
    destinationExplicit: args.draft.destinationExplicit,
    destinationAutomatic: args.draft.destinationAutomatic,
    sources,
  });
  const sourcePickerProps = useSourcePickerProps({
    sources,
    environment,
    draft: args.draft,
    isStarting: args.isStarting,
    pendingCreation: args.pendingCreation,
    onDraftChange: args.onDraftChange,
  });
  useLocalBranchForQuickChat({
    workspaceId: args.workspaceId,
    kind: args.kind,
    environment,
    sources,
  });
  useRepositoryWorktreeTransition({
    kind: args.kind,
    draft: args.draft,
    sources,
    environment,
    onDraftChange: args.onDraftChange,
  });
  const sourceState = useMemo(
    () => ({ ...sources, sourcePickerProps }),
    [sourcePickerProps, sources],
  );
  const resolvedDraft = useMemo<QuickChatSetupDraft>(
    () => ({ ...args.draft, destination: environment.destination }),
    [args.draft, environment.destination],
  );
  const workspaceSources = useMemo<WorkspaceSourceRequest[]>(
    () =>
      buildWorkspaceSourcesPayload({
        selections: sources.selections,
        useRemote: false,
        remoteRepos: sources.remoteRows,
        prInfoByUrl: sources.prInfoByUrl,
        repositories: sources.rows,
        discoveredRepositories: sources.discoveredRepositories,
        workspaceRepositories: sources.repositories,
        isLocalExecutor: environment.isLocalExecutor,
        remoteOriginMode:
          environment.executorSourcePolicy?.capabilities.requiresCloneableLocalRepository,
      }),
    [environment.executorSourcePolicy, environment.isLocalExecutor, sources],
  );
  return {
    environment,
    sources: sourceState,
    resolvedDraft,
    workspaceSources,
    selectionInvalid: sources.selectionInvalid || sources.rememberedInvalid,
  };
}
