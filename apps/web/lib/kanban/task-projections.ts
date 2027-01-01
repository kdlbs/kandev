import type { Task } from "@/components/kanban-card";
import {
  filterTasksByRepositories,
  mapSelectedRepositoryIds,
  taskMatchesRepositorySearch,
  type RepositorySearchLookup,
} from "@/lib/kanban/filters";
import { taskMatchesPriorityFilter } from "@/lib/kanban/priority-filter-tokens";
import { changeRequestSearchText } from "@/lib/kanban/task-search-index";
import type { TaskPriority } from "@/lib/types/http";

/** Maximum description prefix board quick-search may match, in code points. */
export const DESCRIPTION_SEARCH_PREVIEW_LENGTH = 512;

/**
 * Returns the deterministic description prefix used by client-side board
 * quick-search. Summary projections are truncated at exactly this boundary, so
 * matching the prefix keeps results identical before and after hydration.
 */
export function descriptionSearchPreview(description: string | undefined | null): string {
  if (!description) return "";
  const codePoints = Array.from(description);
  return codePoints.length <= DESCRIPTION_SEARCH_PREVIEW_LENGTH
    ? description
    : codePoints.slice(0, DESCRIPTION_SEARCH_PREVIEW_LENGTH).join("");
}

type FilterTasksOptions = {
  searchQuery?: string;
  repositoriesById?: RepositorySearchLookup;
  vcsSearchTextByTaskId?: Record<string, string>;
  matchesPluginTaskFilters?: (taskId: string) => boolean;
  hiddenStepIds?: Set<string>;
  /** A view lens like search: excluded from `occupancyTasks` in `projectWorkflowTasks`. */
  priorityFilterTokens?: TaskPriority[];
};

export function filterTasks(
  snapshots: Record<string, { tasks: Task[]; steps: { id: string }[] }>,
  workflowId: string,
  repoFilter: ReturnType<typeof mapSelectedRepositoryIds>,
  options?: FilterTasksOptions,
): Task[] {
  const snapshot = snapshots[workflowId];
  if (!snapshot) return [];
  let tasks = snapshot.tasks;
  const {
    hiddenStepIds,
    searchQuery,
    repositoriesById,
    vcsSearchTextByTaskId,
    matchesPluginTaskFilters,
    priorityFilterTokens,
  } = options ?? {};
  if (hiddenStepIds && hiddenStepIds.size > 0) {
    const liveStepIds = new Set(snapshot.steps.map((step) => step.id));
    const effectiveHidden = new Set([...hiddenStepIds].filter((id) => liveStepIds.has(id)));
    if (effectiveHidden.size > 0) {
      tasks = tasks.filter((task) => !effectiveHidden.has(task.workflowStepId));
    }
  }
  tasks = filterTasksByRepositories(tasks, repoFilter);
  if (searchQuery) {
    const query = searchQuery.toLowerCase();
    tasks = tasks.filter(
      (task) =>
        task.title.toLowerCase().includes(query) ||
        descriptionSearchPreview(task.description).toLowerCase().includes(query) ||
        taskMatchesRepositorySearch(task, query, repositoriesById) ||
        changeRequestSearchText(task).toLowerCase().includes(query) ||
        (vcsSearchTextByTaskId?.[task.id]?.toLowerCase().includes(query) ?? false),
    );
  }
  if (matchesPluginTaskFilters) {
    tasks = tasks.filter((task) => matchesPluginTaskFilters(task.id));
  }
  if (priorityFilterTokens && priorityFilterTokens.length > 0) {
    tasks = tasks.filter((task) => taskMatchesPriorityFilter(task.priority, priorityFilterTokens));
  }
  return tasks;
}

type WorkflowTaskProjectionOptions = {
  searchQuery: string;
  repositoriesById?: RepositorySearchLookup;
  vcsSearchTextByTaskId?: Record<string, string>;
  matchesPluginTaskFilters?: (taskId: string) => boolean;
  hiddenStepIds?: Set<string>;
  priorityFilterTokens?: TaskPriority[];
};

export function projectWorkflowTasks(
  snapshots: Record<string, { tasks: Task[]; steps: { id: string }[] }>,
  workflowId: string,
  repoFilter: ReturnType<typeof mapSelectedRepositoryIds>,
  options: WorkflowTaskProjectionOptions,
): { visibleTasks: Task[]; occupancyTasks: Task[] } {
  return {
    visibleTasks: filterTasks(snapshots, workflowId, repoFilter, options),
    occupancyTasks: filterTasks(snapshots, workflowId, repoFilter, {
      matchesPluginTaskFilters: options.matchesPluginTaskFilters,
    }),
  };
}
