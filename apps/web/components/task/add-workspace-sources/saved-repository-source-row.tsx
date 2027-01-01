"use client";

import type { useDiscoverySettingsState } from "@/components/repository-discovery-dialog";
import type { TaskRepoRow } from "@/components/task-create-dialog-types";
import {
  collectExcludedRepoIds,
  collectSelectedRepoIdentities,
  RepoChip,
} from "@/components/task-create-dialog-workspace-repo-chips";
import { computeBranchIntent } from "@/components/task-create-dialog-branch-utils";
import type { WorkspaceSourceRow } from "@/components/workspace-source-picker/workspace-source-state";
import type { LocalRepository, Repository } from "@/lib/types/http";

type Props = {
  row: WorkspaceSourceRow;
  /** Every repository row, used to hide repositories another row already selected. */
  rows: WorkspaceSourceRow[];
  repositories: Repository[];
  discoveredRepositories: LocalRepository[];
  workspaceId: string | null;
  remoteOriginMode: boolean;
  discovery: ReturnType<typeof useDiscoverySettingsState>;
  repositoriesRefreshing: boolean;
  onRefreshRepositories: () => void;
  onUpdate: (key: string, patch: Partial<WorkspaceSourceRow>) => void;
  onRemove: () => void;
};

function toChipRow(row: WorkspaceSourceRow): TaskRepoRow {
  return {
    key: row.key,
    repositoryId: row.repositoryId,
    localPath: row.localPath,
    branch: row.baseBranch ?? "",
  };
}

function resolveRepositorySelection(
  value: string,
  discoveredRepositories: LocalRepository[],
): Partial<WorkspaceSourceRow> {
  const discovered = discoveredRepositories.find((repository) => repository.path === value);
  return discovered
    ? {
        sourceType: "local_repository",
        repositoryId: undefined,
        localPath: discovered.path,
        remoteUrl: undefined,
        baseBranch: discovered.default_branch ?? "",
        remoteBranches: undefined,
      }
    : {
        sourceType: "saved_repository",
        repositoryId: value,
        localPath: undefined,
        remoteUrl: undefined,
        baseBranch: "",
        remoteBranches: undefined,
      };
}

/** A saved or on-disk repository row: repository name pill plus branch selector. */
export function SavedRepositorySourceRow({
  row,
  rows,
  repositories,
  discoveredRepositories,
  workspaceId,
  remoteOriginMode,
  discovery,
  repositoriesRefreshing,
  onRefreshRepositories,
  onUpdate,
  onRemove,
}: Props) {
  const chip = toChipRow(row);
  const chipRows = rows.map(toChipRow);
  return (
    <>
      <RepoChip
        row={chip}
        workspaceId={workspaceId}
        repositories={repositories}
        discoveredRepositories={discoveredRepositories}
        excludedRepoIds={collectExcludedRepoIds(chipRows, chip, false)}
        selectedElsewhere={collectSelectedRepoIdentities(chipRows, chip)}
        isLocalExecutor={false}
        branchValue={row.baseBranch ?? ""}
        savedBaseBranch={row.baseBranch}
        remoteOriginMode={remoteOriginMode && Boolean(row.remoteBranches)}
        remoteBranches={row.remoteBranches}
        branchIntent={computeBranchIntent({
          isLocalExecutor: false,
          rowBranch: row.baseBranch ?? "",
          currentLocalBranch: "",
          freshBranchEnabled: false,
        })}
        showDiscoveryControls={discovery.showDiscoveryControls}
        onOpenDiscoverySettings={() => discovery.setDiscoverySettingsOpen(true)}
        onAddHomeAndOpenDiscovery={discovery.handleAddHomeAndOpenDiscovery}
        onRepositoryChange={(value) =>
          onUpdate(row.key, resolveRepositorySelection(value, discoveredRepositories))
        }
        onBranchChange={(baseBranch) => onUpdate(row.key, { baseBranch })}
        onRefreshRepositories={onRefreshRepositories}
        repositoriesRefreshing={repositoriesRefreshing}
        onRemove={onRemove}
      />
    </>
  );
}
