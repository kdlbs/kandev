"use client";

import { useState } from "react";
import { CreateLocalRepositorySurface } from "@/components/create-local-repository-surface";
import { useAppStore } from "@/components/state-provider";
import { AddRepositoryPicker } from "@/components/task-create-dialog-repository-picker";
import type { UseRemoteRepositoriesResult } from "@/hooks/domains/integrations/use-remote-repositories";
import type { LocalRepository, Repository } from "@/lib/types/http";
import type { WorkspaceSourceRow } from "@/components/workspace-source-picker/workspace-source-state";
import {
  isRepositoryAlreadySelected,
  localChoiceToSource,
  pastedRemoteToSource,
  remoteRepositoryToSource,
  selectedLocalPickerRows,
  type RepositorySourcePatch,
} from "./workspace-source-picker-mapping";

type Props = {
  rows: WorkspaceSourceRow[];
  repositories: Repository[];
  discoveredRepositories: LocalRepository[];
  accessible: UseRemoteRepositoriesResult;
  workspaceId: string | null;
  remoteOriginMode: boolean;
  canCreateRepository: boolean;
  repositoriesRefreshing: boolean;
  onOpen: () => void;
  onRefreshRepositories: () => void;
  onAdd: (
    kind: NonNullable<WorkspaceSourceRow["sourceType"]>,
    patch: Partial<WorkspaceSourceRow>,
  ) => void;
};

/** The single "Add repository" control: the task-creation picker mapped onto source rows. */
export function WorkspaceRepositoryPicker({
  rows,
  repositories,
  discoveredRepositories,
  accessible,
  workspaceId,
  remoteOriginMode,
  canCreateRepository,
  repositoriesRefreshing,
  onOpen,
  onRefreshRepositories,
  onAdd,
}: Props) {
  const [creating, setCreating] = useState(false);
  const upsertRepository = useAppStore((state) => state.upsertRepository);
  const add = ({ sourceType, patch }: RepositorySourcePatch) => {
    if (!isRepositoryAlreadySelected(rows, patch)) onAdd(sourceType, patch);
  };
  const addCreated = (repository: Repository) => {
    if (workspaceId) upsertRepository(workspaceId, repository);
    add(
      localChoiceToSource({
        repositoryId: repository.id,
        defaultBranch: repository.default_branch || "main",
      }),
    );
  };
  return (
    <>
      <AddRepositoryPicker
        combinedSources
        repositories={repositories}
        discoveredRepositories={discoveredRepositories}
        selectedLocalRows={selectedLocalPickerRows(rows)}
        accessible={accessible}
        workspaceId={workspaceId}
        remoteOriginMode={remoteOriginMode}
        scopeKey={workspaceId ?? ""}
        onOpen={onOpen}
        onSelectLocal={(choice) => add(localChoiceToSource(choice))}
        onSelectRemote={(repository) => add(remoteRepositoryToSource(repository))}
        onPasteRemote={(url) => add(pastedRemoteToSource(url))}
        onRefresh={onRefreshRepositories}
        refreshing={repositoriesRefreshing}
        onCreateRepository={canCreateRepository ? () => setCreating(true) : undefined}
      />
      <CreateLocalRepositorySurface
        open={creating}
        onOpenChange={setCreating}
        workspaceId={workspaceId}
        executorSelection={null}
        context="workspace"
        onCreated={addCreated}
      />
    </>
  );
}
