"use client";

import type { LocalRepository, Repository } from "@/lib/types/http";
import type {
  TaskRemoteRepoRow,
  TaskRepoRow,
  TaskWorkspaceSelection,
  TaskRepositorySetsConfig,
} from "@/components/task-create-dialog-types";
import type { MixedRepositoryChipsState } from "@/components/task-create-dialog-mixed-repository-types";
import { resolveRepositorySelections } from "@/components/task-create-dialog-repositories-state";
import {
  collectExcludedRepoIds,
  collectSelectedRepoIdentities,
  RepoChip,
  type RepoChipProps,
} from "@/components/task-create-dialog-workspace-repo-chips";
import {
  RemoteRepoChip,
  selectedRemoteRepositoryIdentity,
} from "@/components/task-create-dialog-remote-repo-chip";
import {
  makeURLChange,
  retryRemoteResolution,
} from "@/components/task-create-dialog-remote-repo-chips";
import { DesktopMixedRepositoryChips } from "@/components/task-create-dialog-mixed-repository-chips-surfaces";
import { MobileMixedRepositorySurface } from "@/components/task-create-dialog-mobile-mixed-repository-surface";
import { useMixedRepositoryActions } from "@/components/task-create-dialog-mixed-repository-actions";
export { buildLocalRepositorySelection } from "@/components/task-create-dialog-mixed-repository-actions";
import { FolderSelectionChip } from "@/components/task-create-dialog-workspace-folder-chip";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { computeBranchIntent } from "@/components/task-create-dialog-branch-utils";
import type { ExecutorSourcePolicy } from "@/components/task-create-dialog-executor-source-policy";
import type { RepositoryCloneSourceState } from "@/hooks/domains/repositories/use-repository-clone-source";
import {
  remoteOriginBranchesForState,
  isHostRepositorySelection,
  remoteOriginSelectionNeedsRecovery,
} from "@/components/task-create-dialog-remote-origin-inspection";
import { useTranslation } from "react-i18next";
import type { useRemoteRepositories } from "@/hooks/domains/integrations/use-remote-repositories";
import {
  isRemoteProviderConnectionUnavailable,
  useMixedRepositoryPicker,
} from "@/components/task-create-dialog-mixed-repository-picker";

type DiscoveryActions = Pick<
  RepoChipProps,
  "onOpenDiscoverySettings" | "onAddHomeAndOpenDiscovery"
>;

export type MixedRepositoryChipsProps = {
  fs: MixedRepositoryChipsState;
  repositories: Repository[];
  workspaceId: string | null;
  isLocalExecutor: boolean;
  executorSourcePolicy?: ExecutorSourcePolicy;
  folderDisabledReason?: string;
  remoteOriginStates?: Record<string, RepositoryCloneSourceState>;
  onRefreshRemoteOrigins?: () => void;
  repositoryLocked?: boolean;
  branchLocked?: boolean;
  freshBranchEnabled?: boolean;
  branchPolicyDisabledReason?: string;
  freshBranchToggle?: React.ReactNode;
  onRowRepositoryChange: (key: string, value: string) => void;
  onRowBranchChange: (key: string, value: string) => void;
  onRowPolicyChange?: (key: string, policyId: string, baseBranch: string) => void;
  onPolicySelected?: () => void;
  onWorkspacePathChange?: (value: string) => void;
  lastUsedBranch?: string | null;
  userSettingsLoaded?: boolean;
  onCreateRepository?: (key: string) => void;
  repositoryCreationOpen?: boolean;
  discoveryActions?: DiscoveryActions;
  onRefreshRepositories?: () => void;
  repositoriesRefreshing?: boolean;
  repositorySets?: TaskRepositorySetsConfig;
  invalidFolderKeys?: string[];
  compact?: boolean;
  sourceActionPlacement?: "inline" | "toolbar";
  sourceActionTarget?: HTMLElement | null;
  onSelectionValidationChange?: (key: string, state: "checking" | "valid" | "invalid") => void;
  onFolderSelectionAdded?: (wasEmpty: boolean) => void;
  onRepositorySelectionAdded?: (wasFolderOnly: boolean) => void;
  onAllWorkspaceSourcesRemoved?: () => void;
  onRepositorySelectionRemoved?: (remaining: TaskWorkspaceSelection[]) => void;
};

function usePickerLayout(props: MixedRepositoryChipsProps) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const inline = props.sourceActionPlacement !== "toolbar";
  const mobile = !isFinePointer || (isMobile && inline);
  const draft = props.fs.noRepository ? [] : resolveRepositorySelections(props.fs);
  // A new local repository has an empty draft row until creation completes.
  const selections =
    mobile && inline
      ? draft.filter((row) => row.kind !== "local" || row.repositoryId || row.localPath)
      : draft;
  return { mobile, selections };
}

/** Renders the ordered local and remote rows with one shared source picker. */
export function MixedRepositoryChips(props: MixedRepositoryChipsProps) {
  const { mobile, selections } = usePickerLayout(props);
  const localRows = selections.filter(isLocalSelection);
  const remoteRows = selections.filter(isRemoteSelection);
  const { accessible, onOpenRepositoryPicker } = useMixedRepositoryPicker(
    props.workspaceId,
    props.fs,
    remoteRows,
  );
  const actions = useMixedRepositoryActions({
    accessible,
    fs: props.fs,
    selectionCount: selections.length,
    isLocalExecutor: props.isLocalExecutor,
    repositoryLocked: props.repositoryLocked,
    onCreateRepository: props.onCreateRepository,
    onFolderSelectionAdded: props.onFolderSelectionAdded,
    onRepositorySelectionAdded: props.onRepositorySelectionAdded,
    onAllWorkspaceSourcesRemoved: props.onAllWorkspaceSourcesRemoved,
    onRepositorySelectionRemoved: props.onRepositorySelectionRemoved,
  });
  const selectionRows = (
    <RepositorySelectionRows
      selections={selections}
      localRows={localRows}
      remoteRows={remoteRows}
      repositories={props.repositories}
      fs={props.fs}
      invalidFolderKeys={props.invalidFolderKeys}
      workspaceId={props.workspaceId}
      isLocalExecutor={props.isLocalExecutor}
      freshBranchEnabled={props.freshBranchEnabled}
      branchPolicyDisabledReason={props.branchPolicyDisabledReason}
      onRowRepositoryChange={props.onRowRepositoryChange}
      onRowBranchChange={props.onRowBranchChange}
      onSelectionValidationChange={props.onSelectionValidationChange}
      onRowPolicyChange={props.onRowPolicyChange}
      onPolicySelected={props.onPolicySelected}
      lastUsedBranch={props.lastUsedBranch}
      userSettingsLoaded={props.userSettingsLoaded}
      onCreateRepository={props.onCreateRepository}
      onRefreshRepositories={props.onRefreshRepositories}
      repositoriesRefreshing={props.repositoriesRefreshing}
      repositoryLocked={props.repositoryLocked}
      branchLocked={props.branchLocked}
      accessible={accessible}
      remoteOriginMode={props.executorSourcePolicy?.capabilities.requiresCloneableLocalRepository}
      remoteOriginStates={props.remoteOriginStates}
      onRefreshRemoteOrigins={props.onRefreshRemoteOrigins}
      onRemoveLocal={actions.removeLocal}
      onRemoveRemote={actions.removeRemote}
      onRemoveFolder={actions.removeFolder}
      discoveryActions={props.discoveryActions}
    />
  );
  if (mobile) {
    return (
      <MobileMixedRepositorySurface
        props={props}
        localRows={localRows}
        accessible={accessible}
        selections={selections}
        selectionRows={selectionRows}
        actions={actions}
        onOpenRepositoryPicker={onOpenRepositoryPicker}
      />
    );
  }

  return (
    <DesktopMixedRepositoryChips
      selectionsCount={selections.length}
      repositories={props.repositories}
      discoveredRepositories={props.fs.discoveredRepositories}
      accessible={accessible}
      workspaceId={props.workspaceId}
      remoteOriginMode={props.executorSourcePolicy?.capabilities.requiresCloneableLocalRepository}
      selectionRows={selectionRows}
      onOpenRepositoryPicker={onOpenRepositoryPicker}
      selectedLocalRows={localRows}
      freshBranchToggle={props.freshBranchToggle}
      branchLocked={props.branchLocked}
      compact={props.compact}
      repositoryLocked={props.repositoryLocked}
      repositorySets={props.repositorySets}
      folderAvailable={props.executorSourcePolicy?.folderAvailable ?? props.isLocalExecutor}
      folderDisabledReason={props.folderDisabledReason}
      onSelectLocal={actions.addLocal}
      onSelectRemote={actions.addRemote}
      onPasteRemote={actions.addPastedRemote}
      onSelectFolder={actions.addFolder}
      onCreateRepository={props.onCreateRepository ? actions.openNewLocalRepository : undefined}
      onRefreshRepositories={props.onRefreshRepositories}
      repositoriesRefreshing={props.repositoriesRefreshing}
      sourceActionPlacement={props.sourceActionPlacement}
      sourceActionTarget={props.sourceActionTarget}
      onClearAll={actions.clearAll}
    />
  );
}

type RepositorySelectionRowsProps = {
  selections: TaskWorkspaceSelection[];
  localRows: TaskRepoRow[];
  remoteRows: TaskRemoteRepoRow[];
  repositories: Repository[];
  fs: MixedRepositoryChipsState;
  invalidFolderKeys?: string[];
  workspaceId: string | null;
  isLocalExecutor: boolean;
  freshBranchEnabled?: boolean;
  branchPolicyDisabledReason?: string;
  onRowRepositoryChange: (key: string, value: string) => void;
  onRowBranchChange: (key: string, value: string) => void;
  onSelectionValidationChange?: (key: string, state: "checking" | "valid" | "invalid") => void;
  onRowPolicyChange?: (key: string, policyId: string, baseBranch: string) => void;
  onPolicySelected?: () => void;
  lastUsedBranch?: string | null;
  userSettingsLoaded?: boolean;
  onCreateRepository?: (key: string) => void;
  onRefreshRepositories?: () => void;
  repositoriesRefreshing?: boolean;
  repositoryLocked?: boolean;
  branchLocked?: boolean;
  accessible: ReturnType<typeof useRemoteRepositories>;
  onRemoveLocal: (key: string) => void;
  onRemoveRemote: (key: string) => void;
  onRemoveFolder: (key: string) => void;
  remoteOriginMode?: boolean;
  remoteOriginStates?: Record<string, RepositoryCloneSourceState>;
  onRefreshRemoteOrigins?: () => void;
  discoveryActions?: DiscoveryActions;
};

function RepositorySelectionRows({
  selections,
  localRows,
  remoteRows,
  repositories,
  fs,
  invalidFolderKeys,
  workspaceId,
  isLocalExecutor,
  freshBranchEnabled,
  branchPolicyDisabledReason,
  onRowRepositoryChange,
  onRowBranchChange,
  onSelectionValidationChange,
  onRowPolicyChange,
  onPolicySelected,
  lastUsedBranch,
  userSettingsLoaded,
  onCreateRepository,
  onRefreshRepositories,
  repositoriesRefreshing,
  repositoryLocked,
  branchLocked,
  accessible,
  onRemoveLocal,
  onRemoveRemote,
  onRemoveFolder,
  remoteOriginMode,
  remoteOriginStates,
  onRefreshRemoteOrigins,
  discoveryActions,
}: RepositorySelectionRowsProps) {
  return (
    <>
      {selections.map((selection) => {
        if (selection.kind === "local") {
          return (
            <LocalSelectionChip
              key={selection.key}
              row={selection}
              rows={localRows}
              repositories={repositories}
              discoveredRepositories={fs.discoveredRepositories}
              fs={fs}
              workspaceId={workspaceId}
              isLocalExecutor={isLocalExecutor}
              freshBranchEnabled={freshBranchEnabled}
              branchPolicyDisabledReason={branchPolicyDisabledReason}
              onRowRepositoryChange={onRowRepositoryChange}
              onRowBranchChange={onRowBranchChange}
              onSelectionValidationChange={onSelectionValidationChange}
              onRowPolicyChange={onRowPolicyChange}
              onPolicySelected={onPolicySelected}
              lastUsedBranch={lastUsedBranch}
              userSettingsLoaded={userSettingsLoaded}
              onCreateRepository={onCreateRepository}
              onRefreshRepositories={onRefreshRepositories}
              repositoriesRefreshing={repositoriesRefreshing}
              repositoryLocked={repositoryLocked}
              branchLocked={branchLocked}
              remoteOriginMode={
                remoteOriginMode && isHostRepositorySelection(selection, repositories)
              }
              remoteOriginState={remoteOriginStates?.[selection.key]}
              onRefreshRemoteOrigins={onRefreshRemoteOrigins}
              discoveryActions={discoveryActions}
              onRemove={() => onRemoveLocal(selection.key)}
            />
          );
        }
        if (selection.kind === "remote") {
          return (
            <RemoteSelectionChip
              key={selection.key}
              row={selection}
              rows={remoteRows}
              fs={fs}
              workspaceId={workspaceId}
              accessible={accessible}
              repositoryLocked={repositoryLocked}
              branchLocked={branchLocked}
              onRemove={() => onRemoveRemote(selection.key)}
            />
          );
        }
        return (
          <FolderSelectionChip
            key={selection.key}
            selection={selection}
            invalid={invalidFolderKeys?.includes(selection.key)}
            repositoryLocked={repositoryLocked}
            onRemove={() => onRemoveFolder(selection.key)}
          />
        );
      })}
    </>
  );
}

type LocalSelectionChipProps = {
  row: TaskRepoRow & { kind: "local" };
  rows: TaskRepoRow[];
  repositories: Repository[];
  discoveredRepositories: LocalRepository[];
  fs: MixedRepositoryChipsState;
  workspaceId: string | null;
  isLocalExecutor: boolean;
  freshBranchEnabled?: boolean;
  branchPolicyDisabledReason?: string;
  onRowRepositoryChange: (key: string, value: string) => void;
  onRowBranchChange: (key: string, value: string) => void;
  onSelectionValidationChange?: (key: string, state: "checking" | "valid" | "invalid") => void;
  onRowPolicyChange?: (key: string, policyId: string, baseBranch: string) => void;
  onPolicySelected?: () => void;
  lastUsedBranch?: string | null;
  userSettingsLoaded?: boolean;
  onCreateRepository?: (key: string) => void;
  onRefreshRepositories?: () => void;
  repositoriesRefreshing?: boolean;
  repositoryLocked?: boolean;
  branchLocked?: boolean;
  remoteOriginMode?: boolean;
  remoteOriginState?: RepositoryCloneSourceState;
  onRefreshRemoteOrigins?: () => void;
  onRemove: () => void;
  discoveryActions?: DiscoveryActions;
};

function LocalSelectionChip(props: LocalSelectionChipProps) {
  const { row, fs, isLocalExecutor, remoteOriginMode, remoteOriginState } = props;
  const remoteOriginRecoveryNeeded = remoteOriginSelectionNeedsRecovery(
    remoteOriginMode,
    row,
    remoteOriginState,
  );
  const handleBranchChange = (value: string) => {
    if (!isLocalExecutor && row.baseBranch) {
      fs.updateRepository(row.key, { baseBranch: value || undefined });
      return;
    }
    props.onRowBranchChange(row.key, value);
  };
  return (
    <div className="flex max-w-full flex-col items-start gap-1">
      <LocalSelectionChipRepository {...props} onBranchChange={handleBranchChange} />
      <LocalSelectionChipFooter
        checkoutSource={row.checkoutSource}
        remoteOriginMode={remoteOriginMode}
        remoteOriginState={remoteOriginState}
        remoteOriginRecoveryNeeded={remoteOriginRecoveryNeeded}
        onRefreshRemoteOrigins={props.onRefreshRemoteOrigins}
      />
    </div>
  );
}

function LocalSelectionChipRepository({
  row,
  rows,
  repositories,
  discoveredRepositories,
  fs,
  workspaceId,
  isLocalExecutor,
  freshBranchEnabled,
  branchPolicyDisabledReason,
  onRowRepositoryChange,
  onRowPolicyChange,
  onPolicySelected,
  lastUsedBranch,
  userSettingsLoaded,
  onCreateRepository,
  onRefreshRepositories,
  repositoriesRefreshing,
  repositoryLocked,
  branchLocked,
  remoteOriginMode,
  remoteOriginState,
  discoveryActions,
  onRemove,
  onBranchChange,
  onSelectionValidationChange,
}: LocalSelectionChipProps & { onBranchChange: (value: string) => void }) {
  return (
    <RepoChip
      row={row}
      workspaceId={workspaceId}
      repositories={repositories}
      discoveredRepositories={discoveredRepositories}
      excludedRepoIds={collectExcludedRepoIds(rows, row, true)}
      selectedElsewhere={collectSelectedRepoIdentities(rows, row)}
      preferredDefaultBranch={isLocalExecutor ? fs.currentLocalBranch : undefined}
      preferredDefaultBranchLoading={isLocalExecutor ? fs.currentLocalBranchLoading : false}
      lastUsedBranch={lastUsedBranch}
      userSettingsLoaded={userSettingsLoaded}
      isLocalExecutor={isLocalExecutor}
      branchValue={isLocalExecutor ? row.branch : row.baseBranch || row.branch}
      savedBaseBranch={row.baseBranch}
      remoteBranches={remoteOriginBranchesForState(
        remoteOriginMode,
        remoteOriginState,
        row.remoteBranches,
      )}
      remoteOriginMode={remoteOriginMode}
      remoteOriginInspectionLoading={
        remoteOriginMode && (!remoteOriginState || remoteOriginState.status === "checking")
      }
      branchPolicyDisabledReason={branchPolicyDisabledReason}
      onRepositoryChange={(value) => onRowRepositoryChange(row.key, value)}
      onBranchChange={onBranchChange}
      onSelectionValidationChange={
        onSelectionValidationChange
          ? (state) => onSelectionValidationChange(row.key, state)
          : undefined
      }
      onBaseBranchChange={(value) =>
        fs.updateRepository(row.key, { baseBranch: value || undefined })
      }
      onPolicyChange={
        onRowPolicyChange
          ? (policyId, baseBranch) => onRowPolicyChange(row.key, policyId, baseBranch)
          : undefined
      }
      onPolicySelected={onPolicySelected}
      showBranchPolicies
      showDiscoveryControls={Boolean(discoveryActions)}
      {...discoveryActions}
      onCreateRepository={onCreateRepository ? () => onCreateRepository(row.key) : undefined}
      onRefreshRepositories={onRefreshRepositories}
      repositoriesRefreshing={repositoriesRefreshing}
      repositoryLocked={repositoryLocked}
      onRemove={onRemove}
      branchIntent={computeBranchIntent({
        isLocalExecutor,
        rowBranch: isLocalExecutor ? row.branch : row.baseBranch || row.branch,
        currentLocalBranch: fs.currentLocalBranch,
        freshBranchEnabled: !!freshBranchEnabled,
      })}
      branchLocked={branchLocked}
    />
  );
}

function LocalSelectionChipFooter({
  checkoutSource,
  remoteOriginMode,
  remoteOriginState,
  remoteOriginRecoveryNeeded,
  onRefreshRemoteOrigins,
}: {
  checkoutSource?: TaskRepoRow["checkoutSource"];
  remoteOriginMode?: boolean;
  remoteOriginState?: RepositoryCloneSourceState;
  remoteOriginRecoveryNeeded?: boolean;
  onRefreshRemoteOrigins?: () => void;
}) {
  const { t } = useTranslation();
  const showRemoteMode = remoteOriginMode ?? checkoutSource === "remote_origin";
  if (!showRemoteMode) return null;
  if (!remoteOriginState || remoteOriginState.status === "checking") {
    return (
      <span className="text-[10px] text-muted-foreground" data-testid="clone-from-remote-checking">
        {t("task:checkingRepositoryOrigin")}
      </span>
    );
  }
  if (
    remoteOriginRecoveryNeeded ||
    remoteOriginState.status === "unavailable" ||
    remoteOriginState.status === "error"
  ) {
    return (
      <span className="flex min-h-11 items-center gap-2 text-[10px] text-destructive sm:min-h-6">
        <span data-testid="clone-from-remote-unavailable">
          {t("task:noUsableRepositoryOrigin")}
        </span>
        {onRefreshRemoteOrigins ? (
          <button
            type="button"
            className="min-h-11 cursor-pointer underline sm:min-h-6"
            onClick={onRefreshRemoteOrigins}
            data-testid="retry-repository-origin"
          >
            {t("task:retry")}
          </button>
        ) : null}
      </span>
    );
  }
  if (checkoutSource !== "remote_origin") return null;
  return (
    <span className="text-[10px] text-muted-foreground" data-testid="clone-from-remote-label">
      {t("task:cloneFromRemote")}
    </span>
  );
}

function RemoteSelectionChip({
  row,
  rows,
  fs,
  workspaceId,
  accessible,
  repositoryLocked,
  branchLocked,
  onRemove,
}: {
  row: TaskRemoteRepoRow & { kind: "remote" };
  rows: TaskRemoteRepoRow[];
  fs: MixedRepositoryChipsState;
  workspaceId: string | null;
  accessible: ReturnType<typeof useRemoteRepositories>;
  repositoryLocked?: boolean;
  branchLocked?: boolean;
  onRemove: () => void;
}) {
  const selectedRepositoryIdentities = rows
    .filter((otherRow) => otherRow.key !== row.key)
    .map(selectedRemoteRepositoryIdentity)
    .filter((identity): identity is string => Boolean(identity));
  const connectionUnavailable = isRemoteProviderConnectionUnavailable(row, accessible);
  return (
    <RemoteRepoChip
      row={row}
      workspaceId={workspaceId}
      executorProfileId={fs.executorProfileId}
      onOptionsChange={(checkoutOptions) => fs.updateRemoteRepo(row.key, { checkoutOptions })}
      branches={fs.branchesByUrl.branches(row.url)}
      branchesLoading={fs.branchesByUrl.loading(row.url)}
      prInfo={fs.prInfoByUrl.info(row.url)}
      resolutionError={fs.branchesByUrl.error(row.url) ?? fs.prInfoByUrl.error(row.url)}
      connectionUnavailable={connectionUnavailable}
      accessibleRepos={accessible}
      selectedRepositoryIdentities={selectedRepositoryIdentities}
      onURLChange={makeURLChange(fs.updateRemoteRepo, row.key)}
      onBranchChange={(branch) => fs.updateRemoteRepo(row.key, { branch })}
      onRetry={() => {
        accessible.refresh?.();
        retryRemoteResolution(fs, row.url);
      }}
      onRemove={onRemove}
      repositoryLocked={repositoryLocked}
      branchLocked={branchLocked}
    />
  );
}

function isLocalSelection(
  selection: TaskWorkspaceSelection,
): selection is Extract<TaskWorkspaceSelection, { kind: "local" }> {
  return selection.kind === "local";
}

function isRemoteSelection(
  selection: TaskWorkspaceSelection,
): selection is Extract<TaskWorkspaceSelection, { kind: "remote" }> {
  return selection.kind === "remote";
}
