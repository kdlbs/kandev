import type { LocalRepositoryChoice } from "@/components/task-create-dialog-repository-picker";
import { normalizeRepoPath } from "@/components/task-create-dialog-repo-chip-utils";
import { normalizeRemoteRepositoryURL } from "@/components/task-create-dialog-remote-repo-identity";
import type { TaskRepoRow } from "@/components/task-create-dialog-types";
import type { RemoteRepository } from "@/hooks/domains/integrations/use-remote-repositories";
import type { WorkspaceSourceRow } from "@/components/workspace-source-picker/workspace-source-state";

type SourceType = NonNullable<WorkspaceSourceRow["sourceType"]>;
export type RepositorySourcePatch = { sourceType: SourceType; patch: Partial<WorkspaceSourceRow> };

/** A saved repository id becomes a saved row; a bare path becomes a local row. */
export function localChoiceToSource(choice: LocalRepositoryChoice): RepositorySourcePatch {
  const patch = {
    baseBranch: choice.defaultBranch ?? "",
    ...(choice.remoteBranches ? { remoteBranches: choice.remoteBranches } : {}),
  };
  return choice.repositoryId
    ? { sourceType: "saved_repository", patch: { ...patch, repositoryId: choice.repositoryId } }
    : { sourceType: "local_repository", patch: { ...patch, localPath: choice.localPath } };
}

export function remoteRepositoryToSource(repository: RemoteRepository): RepositorySourcePatch {
  return {
    sourceType: "remote_repository",
    patch: {
      remoteUrl: repository.url,
      provider: repository.provider,
      providerRepoId: repository.id,
      providerOwner: repository.owner,
      providerName: repository.name,
      baseBranch: repository.defaultBranch,
    },
  };
}

export function pastedRemoteToSource(url: string): RepositorySourcePatch {
  return { sourceType: "remote_repository", patch: { remoteUrl: url, baseBranch: "" } };
}

/** One identity per repository, independent of the branch chosen for it. */
export function repositorySourceIdentity(row: Partial<WorkspaceSourceRow>): string | undefined {
  if (row.repositoryId) return `saved:${row.repositoryId}`;
  if (row.localPath?.trim()) return `path:${normalizeRepoPath(row.localPath.trim())}`;
  if (row.provider && row.providerRepoId) return `${row.provider}:id:${row.providerRepoId}`;
  const url = row.remoteUrl ? normalizeRemoteRepositoryURL(row.remoteUrl) : undefined;
  return url ? `url:${url}` : undefined;
}

export function isRepositoryAlreadySelected(
  rows: WorkspaceSourceRow[],
  candidate: Partial<WorkspaceSourceRow>,
): boolean {
  const identity = repositorySourceIdentity(candidate);
  return Boolean(identity) && rows.some((row) => repositorySourceIdentity(row) === identity);
}

/** Local rows in the shape the shared picker uses to mark already-added entries. */
export function selectedLocalPickerRows(rows: WorkspaceSourceRow[]): TaskRepoRow[] {
  return rows
    .filter((row) => row.repositoryId || row.localPath)
    .map((row) => ({
      key: row.key,
      repositoryId: row.repositoryId,
      localPath: row.localPath,
      branch: row.baseBranch ?? "",
    }));
}
