"use client";

import { useEffect, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { getLocalRepositoryStatusAction } from "@/app/actions/workspaces";
import { deriveExecutorSourcePolicy } from "@/components/task-create-dialog-executor-source-policy";
import { buildWorkspaceSourcesPayload } from "@/components/task-create-dialog-repository-payload";
import type { TaskWorkspaceSelection } from "@/components/task-create-dialog-types";
import type { QuickChatLastUsedState } from "@/lib/state/slices/settings/types";
import type { WorkspaceSourceRequest } from "@/lib/types/http-workspace-sources";
import type { QuickChatSessionKind } from "@/lib/state/slices/ui/types";
import type { QuickChatSetupDraft } from "./use-quick-chat-setup-draft";
import { useQuickChatEnvironment } from "./use-quick-chat-environment";
import {
  finalizeQuickChatSources,
  useQuickChatSourcesData,
  type QuickChatSourcesResult,
} from "./use-quick-chat-sources";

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

function useSourcePickerProps(args: {
  sources: QuickChatSourcesResult;
  environment: QuickChatEnvironment;
  draft: QuickChatSetupDraft;
  isStarting: boolean;
  pendingCreation: boolean;
  onDraftChange: SetupEnvironmentArgs["onDraftChange"];
}) {
  const { sources, environment, draft, isStarting, pendingCreation, onDraftChange } = args;
  const implicitFirstRepository = !draft.destinationExplicit && sources.repositoryCount === 0;
  const worktreePolicy = useMemo(
    () =>
      implicitFirstRepository
        ? deriveExecutorSourcePolicy({
            executorType: "worktree",
            counts: {
              sourceCount: sources.sourceCount,
              repositoryCount: sources.repositoryCount,
              folderCount: sources.folderCount,
            },
          })
        : undefined,
    [implicitFirstRepository, sources.folderCount, sources.repositoryCount, sources.sourceCount],
  );
  return useMemo(
    () => ({
      ...sources.sourcePickerProps,
      isLocalExecutor: implicitFirstRepository ? false : environment.isLocalExecutor,
      executorSourcePolicy: worktreePolicy ?? environment.executorSourcePolicy,
      folderDisabledReason: worktreePolicy ? undefined : environment.folderDisabledReason,
      remoteOriginStates: environment.remoteOriginStates,
      onRefreshRemoteOrigins: environment.refreshRemoteOrigins,
      repositoryLocked: isStarting || pendingCreation,
      branchLocked: isStarting,
      onFolderSelectionAdded: (wasEmpty: boolean) => {
        if (
          wasEmpty &&
          !draft.destinationExplicit &&
          environment.profile &&
          !environment.isLocalExecutor
        ) {
          onDraftChange({ environmentNotice: "folder-local" });
        }
      },
      onRepositorySelectionAdded: () => {
        if (!draft.destinationExplicit && sources.repositoryCount === 0) {
          onDraftChange({ environmentNotice: "repository-worktree" });
        }
      },
      onRepositorySelectionRemoved: (remaining: TaskWorkspaceSelection[]) => {
        if (draft.destinationExplicit) return;
        const selected = remaining.filter(hasSelectionValue);
        if (selected.length > 0 && selected.every((selection) => selection.kind === "folder")) {
          onDraftChange({ environmentNotice: "folder-local" });
        }
      },
      onAllWorkspaceSourcesRemoved: () => {
        if (draft.environmentNotice) {
          onDraftChange({ environmentNotice: undefined });
        }
      },
      repositorySets: {
        ...sources.repositorySets,
        onApply: (set: Parameters<typeof sources.repositorySets.onApply>[0]) => {
          sources.repositorySets.onApply(set);
          const hasAvailableMember = set.repositories.some((member) =>
            sources.repositories.some((repository) => repository.id === member.repository_id),
          );
          if (!draft.destinationExplicit && sources.repositoryCount === 0 && hasAvailableMember) {
            onDraftChange({ environmentNotice: "repository-worktree" });
          }
        },
      },
    }),
    [
      draft.destinationExplicit,
      draft.environmentNotice,
      environment.executorSourcePolicy,
      environment.folderDisabledReason,
      environment.isLocalExecutor,
      environment.profile,
      environment.refreshRemoteOrigins,
      environment.remoteOriginStates,
      implicitFirstRepository,
      isStarting,
      onDraftChange,
      pendingCreation,
      sources,
      worktreePolicy,
    ],
  );
}

function useLocalBranchForQuickChat(args: {
  workspaceId: string;
  kind: QuickChatSessionKind;
  environment: QuickChatEnvironment;
  sources: QuickChatSourcesResult;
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
  sources: QuickChatSourcesResult,
) {
  if (selection?.kind !== "local") return "";
  return (
    selection.localPath ||
    sources.repositories.find((repository) => repository.id === selection.repositoryId)
      ?.local_path ||
    ""
  );
}

export function useQuickChatSetupEnvironment(args: SetupEnvironmentArgs) {
  const { t } = useTranslation();
  const sourceData = useQuickChatSourcesData({
    workspaceId: args.workspaceId,
    kind: args.kind,
    draft: args.draft,
    lastUsed: args.lastUsed,
    onDraftChange: args.onDraftChange,
  });
  const environmentSources = useMemo(
    () => ({
      selections: sourceData.selection.selections,
      repositories: sourceData.queries.repositories,
      remoteOriginFormState: sourceData.picker.remoteOriginFormState,
    }),
    [
      sourceData.picker.remoteOriginFormState,
      sourceData.queries.repositories,
      sourceData.selection.selections,
    ],
  );
  const environment = useQuickChatEnvironment({
    workspaceId: args.workspaceId,
    agentProfileId: args.agentProfileId,
    lastUsed: args.lastUsed,
    destination: args.draft.destination,
    destinationExplicit: args.draft.destinationExplicit,
    sources: environmentSources,
  });
  const sources = useMemo(
    () =>
      finalizeQuickChatSources(sourceData, {
        workspaceId: args.workspaceId,
        kind: args.kind,
        draft: args.draft,
        lastUsed: args.lastUsed,
        onDraftChange: args.onDraftChange,
        isLocalExecutor: environment.isLocalExecutor,
        executorProfileId: environment.destination?.profileId ?? "",
        translate: t,
      }),
    [
      args.draft,
      args.kind,
      args.lastUsed,
      args.onDraftChange,
      args.workspaceId,
      environment.destination?.profileId,
      environment.isLocalExecutor,
      sourceData,
      t,
    ],
  );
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
