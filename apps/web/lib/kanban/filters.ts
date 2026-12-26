import type { Repository } from "@/lib/types/http";
import type { KanbanState } from "@/lib/state/store";

export type KanbanTask = KanbanState["tasks"][number];

// Minimal task membership shared by repository filtering and search.
export type FilterableTask = {
  id: string;
  repositoryId?: string;
  repositories?: ReadonlyArray<{ repository_id: string }>;
};

export function getTaskRepositoryIds(task: FilterableTask): string[] {
  return (
    task.repositories?.map((repository) => repository.repository_id) ??
    (task.repositoryId ? [task.repositoryId] : [])
  );
}

export type RepositorySearchLookup = ReadonlyMap<string, Pick<Repository, "name" | "local_path">>;

export function taskMatchesRepositorySearch(
  task: FilterableTask,
  query: string,
  repositoriesById?: RepositorySearchLookup,
): boolean {
  return getTaskRepositoryIds(task).some((id) => {
    const repository = repositoriesById?.get(id);
    return Boolean(
      repository?.name?.toLowerCase().includes(query) ||
      repository?.local_path?.toLowerCase().includes(query),
    );
  });
}

/**
 * Resolves the repository selection. While the workspace repository list has
 * not loaded (`listLoaded` false) the IDs count as given, so a selection never
 * widens the board before metadata arrives.
 */
export function mapSelectedRepositoryIds(
  repositories: Repository[],
  selectedIds: string[],
  listLoaded = true,
): Set<string> {
  if (selectedIds.length === 0) {
    return new Set();
  }
  if (!listLoaded) {
    return new Set(selectedIds);
  }
  const repoIds = new Set<string>();
  repositories.forEach((repo) => {
    if (selectedIds.includes(repo.id)) {
      repoIds.add(repo.id);
    }
  });
  return repoIds;
}

export function filterTasksByRepositories<T extends FilterableTask>(
  tasks: T[],
  selectedRepositoryIds: Set<string>,
): T[] {
  if (selectedRepositoryIds.size === 0) {
    return tasks;
  }
  return tasks.filter((task) =>
    getTaskRepositoryIds(task).some((repositoryId) => selectedRepositoryIds.has(repositoryId)),
  );
}
