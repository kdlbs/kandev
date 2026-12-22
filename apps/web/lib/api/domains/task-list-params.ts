export type TaskListParams = {
  page?: number;
  pageSize?: number;
  query?: string;
  includeArchived?: boolean;
  onlyArchived?: boolean;
  commandPanelVisible?: boolean;
  workflowId?: string | null;
  repositoryId?: string | null;
  /** Repeated `workflow_id` values: OR within the dimension. */
  workflowIds?: readonly string[];
  /** Repeated `repository_id` values: OR within the dimension. */
  repositoryIds?: readonly string[];
  sort?: string;
};

const FLAG_PARAMS = [
  ["includeArchived", "include_archived"],
  ["onlyArchived", "only_archived"],
  ["commandPanelVisible", "command_panel_visible"],
] as const;

export function applyTaskListParams(url: URL, params: TaskListParams): void {
  const search = url.searchParams;
  search.set("view", "summary");
  if (params.page) search.set("page", String(params.page));
  if (params.pageSize) search.set("page_size", String(params.pageSize));
  if (params.query) search.set("query", params.query);
  for (const [field, key] of FLAG_PARAMS) if (params[field]) search.set(key, "true");
  const workflowIds = [params.workflowId, ...(params.workflowIds ?? [])];
  const repositoryIds = [params.repositoryId, ...(params.repositoryIds ?? [])];
  for (const id of workflowIds) if (id) search.append("workflow_id", id);
  for (const id of repositoryIds) if (id) search.append("repository_id", id);
  if (params.sort) search.set("sort", params.sort);
}
