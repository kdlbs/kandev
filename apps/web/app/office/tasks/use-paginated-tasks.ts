import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { Dispatch, SetStateAction } from "react";
import { toast } from "@/lib/toast/sonner";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import { listTasks, type ListTasksParams } from "@/lib/api/domains/office-extended-api";
import type { TaskFilterState, TaskSortDir, TaskSortField } from "@/lib/state/slices/office/types";
import { canonicalStatusesToBackend } from "@/lib/api/domains/office-task-normalize";
import { generateUUID } from "@/lib/utils";
import {
  beginOfficeTaskSummaryRead,
  releaseOfficeTaskSummaryOwner,
} from "./task-summary-ownership";
// Module-level `t` (resolved at call time, not import time): these strings are
// error-only and live inside a fetching effect and its callbacks. Putting the
// hook's `t` in those dep arrays would re-issue the task list request on every
// locale switch.
import { t } from "@/lib/i18n";

const DEFAULT_PAGE_LIMIT = 200;

// Server-side sort allow-list (mirror of taskListSortColumns on the
// backend). Frontend "title" / "status" sorts have no SQL equivalent and
// are handled by the local re-sort in useIssuesTree.
function mapSortField(field: TaskSortField): ListTasksParams["sort"] | undefined {
  switch (field) {
    case "updated":
      return "updated_at";
    case "created":
      return "created_at";
    case "priority":
      return "priority";
    default:
      return undefined;
  }
}

function buildParams(
  filters: TaskFilterState,
  sortField: TaskSortField,
  sortDir: TaskSortDir,
  limit: number,
  includeSystem: boolean,
): ListTasksParams {
  const params: ListTasksParams = { limit };
  const status = canonicalStatusesToBackend(filters.statuses);
  if (status.length > 0) params.status = status;
  if (filters.priorities.length > 0) params.priority = filters.priorities;
  // Backend currently accepts a single assignee/project. With multi-select we
  // omit the server filter and let the page-local filter narrow what's
  // already loaded — so multi-value selections can miss matches beyond the
  // first page until the backend grows repeated `assignee[]` / `project[]`
  // params.
  if (filters.assigneeIds.length === 1) params.assignee = filters.assigneeIds[0];
  if (filters.projectIds.length === 1) params.project = filters.projectIds[0];
  const sort = mapSortField(sortField);
  if (sort) {
    params.sort = sort;
    params.order = sortDir;
  }
  if (includeSystem) params.include_system = true;
  return params;
}

export type UsePaginatedTasksResult = {
  loadMore: () => void;
  hasMore: boolean;
  isLoadingMore: boolean;
  refetch: () => Promise<void>;
};

type TaskListPage = {
  cursor?: string;
  id?: string;
  key: string;
};

type TaskListRefetchOptions = {
  workspaceId: string | null;
  paramsRef: { current: ListTasksParams };
  setTasks: AppState["setTasks"];
  setPage: Dispatch<SetStateAction<TaskListPage>>;
  store: ReturnType<typeof useAppStoreApi>;
  summaryOwner: string;
};

function useTaskListRefetch({
  workspaceId,
  paramsRef,
  setTasks,
  setPage,
  store,
  summaryOwner,
}: TaskListRefetchOptions) {
  return useCallback(async () => {
    if (!workspaceId) return;
    // Use the latest params snapshot via ref so a stale closure from a
    // long-lived WS subscription doesn't post old filters.
    const liveParams = paramsRef.current;
    const liveKey = JSON.stringify(liveParams) + ":" + workspaceId;
    const summaryRead = beginOfficeTaskSummaryRead(store, summaryOwner);
    try {
      const res = await listTasks(workspaceId, liveParams);
      const tasks = res.tasks ?? [];
      setTasks(tasks);
      summaryRead.accept(tasks);
      setPage({
        cursor: res.next_cursor || undefined,
        id: res.next_id || undefined,
        key: liveKey,
      });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("office:failedToRefreshTasks"));
    } finally {
      summaryRead.finish();
    }
  }, [workspaceId, paramsRef, setTasks, setPage, store, summaryOwner]);
}

/**
 * Owns the lifecycle of the office tasks list: server-side filter / sort /
 * keyset pagination via the Stream-E `/workspaces/:wsId/tasks?...` endpoint.
 *
 * Resets the cursor and replaces the list whenever the workspace, filters
 * or sort change. Exposes loadMore() to fetch the next page (appending to
 * the store) and refetch() for WS-driven invalidations.
 */
export function usePaginatedTasks(
  workspaceId: string | null,
  includeSystem: boolean,
): UsePaginatedTasksResult {
  const store = useAppStoreApi();
  const [summaryOwner] = useState(() => `office:task-list:${generateUUID()}`);
  const setTasks = useAppStore((s) => s.setTasks);
  const appendTasks = useAppStore((s) => s.appendTasks);
  const setTasksLoading = useAppStore((s) => s.setTasksLoading);
  const filters = useAppStore((s) => s.office.tasks.filters);
  const sortField = useAppStore((s) => s.office.tasks.sortField);
  const sortDir = useAppStore((s) => s.office.tasks.sortDir);

  // Cursor + the params snapshot that produced it, kept atomically so a
  // stale cursor from a previous filter set can't be used for loadMore.
  const [page, setPage] = useState<TaskListPage>({ key: "" });
  const [isLoadingMore, setIsLoadingMore] = useState(false);

  useEffect(() => () => releaseOfficeTaskSummaryOwner(store, summaryOwner), [store, summaryOwner]);

  // Derive the live params + key from filter/sort state so render and
  // event handlers see a consistent snapshot without ref reads.
  const params = useMemo(
    () => buildParams(filters, sortField, sortDir, DEFAULT_PAGE_LIMIT, includeSystem),
    [filters, sortField, sortDir, includeSystem],
  );
  const paramsKey = useMemo(
    () => JSON.stringify(params) + ":" + (workspaceId ?? ""),
    [params, workspaceId],
  );
  // Mirror the latest snapshot into a ref for refetch() callers (WS
  // events) so they don't pull from a stale closure.
  const paramsRef = useRef<ListTasksParams>(params);
  useEffect(() => {
    paramsRef.current = params;
  }, [params]);

  // Initial fetch + refetch on workspace / filter / sort change. Cursor
  // reset is rolled into the same setPage call as the fetch result to
  // avoid a separate setState pass inside the effect body. `params` and
  // `paramsKey` derive from the dependencies, so they need not be listed.
  useEffect(() => {
    if (!workspaceId) return;
    let cancelled = false;
    const summaryRead = beginOfficeTaskSummaryRead(store, summaryOwner);
    setTasksLoading(true);
    const key = paramsKey;
    listTasks(workspaceId, params)
      .then((res) => {
        if (cancelled) return;
        const tasks = res.tasks ?? [];
        setTasks(tasks);
        summaryRead.accept(tasks);
        setPage({ cursor: res.next_cursor || undefined, id: res.next_id || undefined, key });
      })
      .catch((err) => {
        if (!cancelled)
          toast.error(err instanceof Error ? err.message : t("office:failedToLoadTasks"));
      })
      .finally(() => {
        summaryRead.finish();
        if (!cancelled) setTasksLoading(false);
      });
    return () => {
      cancelled = true;
      summaryRead.finish();
    };
  }, [workspaceId, params, paramsKey, setTasks, setTasksLoading, store, summaryOwner]);

  const loadMore = useCallback(() => {
    // Only paginate when the cursor matches the current params snapshot.
    if (!workspaceId || !page.cursor || isLoadingMore) return;
    if (page.key !== paramsKey) return;
    const summaryRead = beginOfficeTaskSummaryRead(store, summaryOwner);
    setIsLoadingMore(true);
    const next: ListTasksParams = { ...params, cursor: page.cursor, cursor_id: page.id };
    listTasks(workspaceId, next)
      .then((res) => {
        appendTasks(res.tasks ?? []);
        summaryRead.accept(
          store.getState().office.tasks.items.filter((task) => task.workspaceId === workspaceId),
        );
        setPage({
          cursor: res.next_cursor || undefined,
          id: res.next_id || undefined,
          key: page.key,
        });
      })
      .catch((err) => {
        toast.error(err instanceof Error ? err.message : t("office:failedToLoadMoreTasks"));
      })
      .finally(() => {
        summaryRead.finish();
        setIsLoadingMore(false);
      });
  }, [workspaceId, page, paramsKey, params, isLoadingMore, appendTasks, store, summaryOwner]);

  const refetch = useTaskListRefetch({
    workspaceId,
    paramsRef,
    setTasks,
    setPage,
    store,
    summaryOwner,
  });

  return {
    loadMore,
    hasMore: !!page.cursor && page.key === paramsKey,
    isLoadingMore,
    refetch,
  };
}
