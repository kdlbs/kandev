export type TasksListArchiveMode = "active" | "archived" | "all";
export type TasksListScope = { workflowIds: string[]; repositoryIds: string[] };
export type TasksListMetadataReady = { workflows: boolean; repositories: boolean };
export type TasksListQuery = TasksListScope & {
  archiveMode: TasksListArchiveMode;
  searchQuery: string;
};

export function resolveTasksListQuery(
  params: URLSearchParams,
  defaults: TasksListScope,
): TasksListQuery {
  const archive = params.get("archive");
  return {
    archiveMode: archive === "archived" || archive === "all" ? archive : "active",
    searchQuery: params.get("q") ?? "",
    workflowIds: resolveScope(params.getAll("workflow"), defaults.workflowIds),
    repositoryIds: resolveScope(params.getAll("repository"), defaults.repositoryIds),
  };
}

/** Repeated URL values select IDs; `all` alone is an explicit empty selection. */
function resolveScope(values: string[], fallback: string[]): string[] {
  if (values.length === 0) return fallback;
  const ids = values.map((value) => value.trim());
  if (ids.includes("all")) return [];
  // A blank value stays a selected (unavailable) ID so a malformed link never widens the list.
  return Array.from(new Set(ids)).sort();
}

export function tasksListArchiveParams(mode: TasksListArchiveMode): {
  includeArchived?: boolean;
  onlyArchived?: boolean;
} {
  if (mode === "archived") return { onlyArchived: true };
  return mode === "all" ? { includeArchived: true } : {};
}

export function canUseTasksListBootData(
  params: URLSearchParams,
  bootWorkspaceId: string | null | undefined,
  workspaceId: string | null | undefined,
) {
  return (
    Boolean(workspaceId && bootWorkspaceId === workspaceId) &&
    !["archive", "q", "workflow", "repository"].some((field) => params.has(field))
  );
}

export function tasksListFilterStatus(input: {
  query: TasksListScope;
  workflowIds: readonly string[];
  repositoryIds: readonly string[];
  workflowReady: boolean;
  repositoryReady: boolean;
  workflowFailed: boolean;
  repositoryFailed: boolean;
}) {
  const workflow = filterFieldStatus(
    input.query.workflowIds,
    input.workflowIds,
    input.workflowReady,
    input.workflowFailed,
  );
  const repository = filterFieldStatus(
    input.query.repositoryIds,
    input.repositoryIds,
    input.repositoryReady,
    input.repositoryFailed,
  );
  const metadataError = workflow.failed || repository.failed;
  let unavailableFilter: "workflow" | "repository" | null = null;
  if (!metadataError && workflow.missing) unavailableFilter = "workflow";
  if (!metadataError && !unavailableFilter && repository.missing) unavailableFilter = "repository";
  return {
    unavailableFilter,
    metadataError,
    metadataLoading: !metadataError && (workflow.loading || repository.loading),
  };
}

/** Only a dimension with a selected ID waits on, or fails with, its option list. */
function filterFieldStatus(
  selected: readonly string[],
  ids: readonly string[],
  ready: boolean,
  failed: boolean,
) {
  const active = selected.length > 0;
  return {
    loading: active && !ready && !failed,
    failed: active && failed,
    missing: active && ready && !failed && selected.some((id) => !ids.includes(id)),
  };
}
