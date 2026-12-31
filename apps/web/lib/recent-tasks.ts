import { t } from "@/lib/i18n";

export const RECENT_TASKS_STORAGE_KEY = "kandev.recentTasks.v1";
const RECENT_TASK_REPOSITORIES_STORAGE_PREFIX = "kandev.recentTaskRepositories.v1";
export const RECENT_TASKS_CHANGED_EVENT = "kandev:recent-tasks-changed";
export const MAX_RECENT_TASKS = 12;
export const LOCAL_RECENT_TASK_SCOPE = "local";

export type RecentTaskEntry = {
  taskId: string;
  title: string;
  visitedAt: string;
  repositoryPath?: string | null;
  repositories?: string[];
  workflowId?: string | null;
  workflowName?: string | null;
  workflowStepTitle?: string | null;
  workspaceId?: string | null;
};

type RecentTasksChangedDetail = {
  entries: RecentTaskEntry[];
};

type RecentTaskRepositoryCacheEntry = Pick<RecentTaskEntry, "repositoryPath" | "repositories">;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function optionalString(value: unknown): string | null {
  return typeof value === "string" && value.length > 0 ? value : null;
}

function optionalNullableString(value: unknown): string | null | undefined {
  if (value === undefined) return undefined;
  if (value === null) return null;
  return optionalString(value);
}

function optionalStrings(value: unknown): string[] | undefined {
  if (!Array.isArray(value)) return undefined;
  return value.filter((item): item is string => typeof item === "string" && item.length > 0);
}

function normalizeEntry(value: unknown): RecentTaskEntry | null {
  if (!isRecord(value)) return null;
  const taskId = optionalString(value.taskId);
  if (!taskId) return null;
  const title = optionalString(value.title) ?? t("common:untitledTask");
  const visitedAt = optionalString(value.visitedAt) ?? new Date(0).toISOString();

  return {
    taskId,
    title,
    visitedAt,
    repositoryPath: optionalNullableString(value.repositoryPath),
    repositories: optionalStrings(value.repositories),
    workflowId: optionalString(value.workflowId),
    workflowName: optionalString(value.workflowName),
    workflowStepTitle: optionalString(value.workflowStepTitle),
    workspaceId: optionalString(value.workspaceId),
  };
}

function normalizeEntries(value: unknown): RecentTaskEntry[] {
  if (!Array.isArray(value)) return [];
  return value
    .map(normalizeEntry)
    .filter((entry): entry is RecentTaskEntry => entry !== null)
    .slice(0, MAX_RECENT_TASKS);
}

function emitRecentTasksChanged(entries: RecentTaskEntry[]): void {
  if (typeof window === "undefined") return;
  window.dispatchEvent(
    new CustomEvent<RecentTasksChangedDetail>(RECENT_TASKS_CHANGED_EVENT, {
      detail: { entries },
    }),
  );
}

export function getRecentTaskRepositoriesStorageKey(scope: string): string {
  return `${RECENT_TASK_REPOSITORIES_STORAGE_PREFIX}:${encodeURIComponent(scope)}`;
}

function normalizeRepositoryCache(value: unknown): Record<string, RecentTaskRepositoryCacheEntry> {
  if (!isRecord(value)) return {};
  const cache: Record<string, RecentTaskRepositoryCacheEntry> = {};
  for (const [taskId, item] of Object.entries(value)) {
    if (!isRecord(item)) continue;
    const repositoryPath = optionalNullableString(item.repositoryPath);
    const repositories = optionalStrings(item.repositories);
    if (repositoryPath === undefined && repositories === undefined) continue;
    cache[taskId] = { repositoryPath, repositories };
  }
  return cache;
}

function readRepositoryCache(scope: string): Record<string, RecentTaskRepositoryCacheEntry> {
  if (typeof window === "undefined") return {};
  try {
    const raw = window.localStorage.getItem(getRecentTaskRepositoriesStorageKey(scope));
    return raw ? normalizeRepositoryCache(JSON.parse(raw)) : {};
  } catch {
    return {};
  }
}

function withRepositoryCache(
  entries: RecentTaskEntry[],
  cache: Record<string, RecentTaskRepositoryCacheEntry>,
): RecentTaskEntry[] {
  return entries.map((entry) => ({
    ...entry,
    repositoryPath: cache[entry.taskId]?.repositoryPath,
    repositories: cache[entry.taskId]?.repositories,
  }));
}

function stripRepositoryData(
  entry: RecentTaskEntry,
): Omit<RecentTaskEntry, "repositoryPath" | "repositories"> {
  const metadata = { ...entry };
  delete metadata.repositoryPath;
  delete metadata.repositories;
  return metadata;
}

function readStoredRecentTasks(): RecentTaskEntry[] {
  if (typeof window === "undefined") return [];
  try {
    const raw = window.localStorage.getItem(RECENT_TASKS_STORAGE_KEY);
    if (!raw) return [];
    return normalizeEntries(JSON.parse(raw));
  } catch {
    return [];
  }
}

export function getRecentTasks(scope = LOCAL_RECENT_TASK_SCOPE): RecentTaskEntry[] {
  if (typeof window === "undefined") return [];
  return withRepositoryCache(readStoredRecentTasks(), readRepositoryCache(scope));
}

export function findMostRecentTaskForWorkspace(
  entries: RecentTaskEntry[],
  workspaceId: string | undefined,
): RecentTaskEntry | null {
  if (!workspaceId) return null;
  return entries.find((entry) => entry.workspaceId === workspaceId) ?? null;
}

export function setRecentTasks(
  entries: RecentTaskEntry[],
  scope = LOCAL_RECENT_TASK_SCOPE,
): RecentTaskEntry[] {
  const normalized = normalizeEntries(entries);
  if (typeof window === "undefined") return normalized;
  const previousCache = readRepositoryCache(scope);
  const repositoryCache: Record<string, RecentTaskRepositoryCacheEntry> = {};
  for (const entry of normalized) {
    const previous = previousCache[entry.taskId];
    const repositoryPath =
      entry.repositoryPath !== undefined ? entry.repositoryPath : previous?.repositoryPath;
    const repositories = entry.repositories ?? previous?.repositories;
    if (repositoryPath !== undefined || repositories !== undefined) {
      repositoryCache[entry.taskId] = { repositoryPath, repositories };
    }
  }
  const scopedEntries = withRepositoryCache(normalized, repositoryCache);
  try {
    window.localStorage.setItem(
      RECENT_TASKS_STORAGE_KEY,
      JSON.stringify(normalized.map(stripRepositoryData)),
    );
    window.localStorage.setItem(
      getRecentTaskRepositoriesStorageKey(scope),
      JSON.stringify(repositoryCache),
    );
    emitRecentTasksChanged(scopedEntries);
  } catch {
    // Ignore write failures: private browsing, blocked storage, or quota issues.
  }
  return scopedEntries;
}

export function upsertRecentTask(
  entry: RecentTaskEntry,
  scope = LOCAL_RECENT_TASK_SCOPE,
): RecentTaskEntry[] {
  const current = getRecentTasks(scope).filter((item) => item.taskId !== entry.taskId);
  return setRecentTasks([entry, ...current].slice(0, MAX_RECENT_TASKS), scope);
}

export function removeRecentTask(
  taskId: string,
  scope = LOCAL_RECENT_TASK_SCOPE,
): RecentTaskEntry[] {
  return setRecentTasks(
    getRecentTasks(scope).filter((entry) => entry.taskId !== taskId),
    scope,
  );
}
