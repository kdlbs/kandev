"use client";

import type { LocalRepositoryChoice } from "@/components/task-create-dialog-repository-picker";
import { MobileMixedRepositoryChips } from "@/components/task-create-dialog-mixed-repository-chips-surfaces";
import { MobileRepositoryBranchHydrators } from "@/components/task-create-dialog-mobile-branch-hydrators";
import type { MixedRepositoryChipsProps } from "@/components/task-create-dialog-mixed-repository-chips";
import type { TaskRepoRow, TaskWorkspaceSelection } from "@/components/task-create-dialog-types";
import type {
  RemoteRepository,
  UseRemoteRepositoriesResult,
} from "@/hooks/domains/integrations/use-remote-repositories";

type MobileMixedRepositoryActions = {
  addLocal: (choice: LocalRepositoryChoice) => void;
  addRemote: (repository: RemoteRepository) => void;
  addPastedRemote: (url: string) => void;
  addFolder: (path: string) => void;
  openNewLocalRepository: () => void;
  removeFolder: (key: string) => void;
  clearAll?: () => void;
};

export function MobileMixedRepositorySurface({
  props,
  localRows,
  accessible,
  selections,
  selectionRows,
  actions,
  onOpenRepositoryPicker,
}: {
  props: MixedRepositoryChipsProps;
  localRows: TaskRepoRow[];
  accessible: UseRemoteRepositoriesResult;
  selections: TaskWorkspaceSelection[];
  selectionRows: React.ReactNode;
  actions: MobileMixedRepositoryActions;
  onOpenRepositoryPicker: () => void;
}) {
  return (
    <>
      <MobileRepositoryBranchHydrators
        rows={localRows}
        repositories={props.repositories}
        fs={props.fs}
        workspaceId={props.workspaceId}
        isLocalExecutor={props.isLocalExecutor}
        onRowBranchChange={props.onRowBranchChange}
        lastUsedBranch={props.lastUsedBranch}
        userSettingsLoaded={props.userSettingsLoaded}
        remoteOriginMode={props.executorSourcePolicy?.capabilities.requiresCloneableLocalRepository}
        remoteOriginStates={props.remoteOriginStates}
      />
      {props.sourceActionPlacement === "toolbar" ? selectionRows : null}
      <MobileMixedRepositoryChips
        repositories={props.repositories}
        discoveredRepositories={props.fs.discoveredRepositories}
        accessible={accessible}
        onOpenRepositoryPicker={onOpenRepositoryPicker}
        selectedLocalRows={localRows}
        workspaceId={props.workspaceId}
        remoteOriginMode={props.executorSourcePolicy?.capabilities.requiresCloneableLocalRepository}
        selections={selections}
        isLocalExecutor={props.isLocalExecutor}
        selectionRows={selectionRows}
        freshBranchToggle={props.freshBranchToggle}
        branchLocked={props.branchLocked}
        repositoryLocked={props.repositoryLocked}
        repositorySets={props.repositorySets}
        onSelectLocal={actions.addLocal}
        onSelectRemote={actions.addRemote}
        onPasteRemote={actions.addPastedRemote}
        onSelectFolder={actions.addFolder}
        onCreateRepository={props.onCreateRepository ? actions.openNewLocalRepository : undefined}
        onRefreshRepositories={props.onRefreshRepositories}
        repositoriesRefreshing={props.repositoriesRefreshing}
        sourceActionPlacement={props.sourceActionPlacement}
        sourceActionTarget={props.sourceActionTarget}
        repositoryCreationOpen={props.repositoryCreationOpen}
        folderAvailable={props.executorSourcePolicy?.folderAvailable ?? props.isLocalExecutor}
        folderDisabledReason={props.folderDisabledReason}
        onClearAll={actions.clearAll}
      />
    </>
  );
}
