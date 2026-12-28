import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import type { Dispatch, SetStateAction } from "react";
import { toast } from "@/lib/toast/sonner";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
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
  if (filters.assigneeIds.length === 1 && filters.assigneeIds[0] !== "__unassigned__") {
    params.assignee = filters.assigneeIds[0];
  }
  if (filters.projectIds.length === 1 && filters.projectIds[0] !== "__unassigned__") {
    params.project = filters.projectIds[0];
  }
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

type TaskListQuery = {
  workspaceId: string;
  workspaceRevision: number;
  key: string;
  params: ListTasksParams;
  controller: AbortController;
  requestGeneration: number;
  pageGeneration: number;
};

type TaskListPage = {
  query: TaskListQuery;
  generation: number;
  cursor?: string;
  id?: string;
};

type TaskListReader = {
  currentQuery: { current: TaskListQuery | null };
  store: ReturnType<typeof useAppStoreApi>;
  summaryOwner: string;
  setPage: Dispatch<SetStateAction<TaskListPage | null>>;
};

function isCurrentQuery(reader: TaskListReader, query: TaskListQuery) {
  const { activeId, activeIdRevision = 0 } = reader.store.getState().workspaces;
  return (
    reader.currentQuery.current === query &&
    query.workspaceId === activeId &&
    query.workspaceRevision === activeIdRevision
  );
}

function useReadFirstPage({ currentQuery, store, summaryOwner, setPage }: TaskListReader) {
  return useCallback(
    async (showLoading: boolean) => {
      const query = currentQuery.current;
      if (!query) return;
      const reader = { currentQuery, store, summaryOwner, setPage };
      if (!isCurrentQuery(reader, query)) return;
      const generation = ++query.requestGeneration;
      const ownsRead = () =>
        isCurrentQuery(reader, query) && generation === query.requestGeneration;
      const summaryRead = beginOfficeTaskSummaryRead(store, summaryOwner);
      if (showLoading) store.getState().setTasksLoading(true);
      try {
        const res = await listTasks(query.workspaceId, query.params, {
          init: { signal: query.controller.signal },
        });
        if (!ownsRead()) return;
        query.pageGeneration = generation;
        const tasks = res.tasks ?? [];
        store.getState().setTasks(tasks);
        summaryRead.accept(tasks);
        setPage({ query, generation, cursor: res.next_cursor, id: res.next_id });
      } catch (err) {
        if (ownsRead()) {
          const message = showLoading
            ? t("office:failedToLoadTasks")
            : t("office:failedToRefreshTasks");
          toast.error(err instanceof Error ? err.message : message);
        }
      } finally {
        summaryRead.finish();
        if (ownsRead()) store.getState().setTasksLoading(false);
      }
    },
    [currentQuery, store, summaryOwner, setPage],
  );
}

function useReadMorePages(reader: TaskListReader, page: TaskListPage | null) {
  const pending = useRef<TaskListPage | null>(null);
  const [loadingPage, setLoadingPage] = useState<TaskListPage | null>(null);
  const loadMore = async () => {
    if (!page?.cursor || pending.current === page) return;
    const { query, generation } = page;
    const ownsPage = () => isCurrentQuery(reader, query) && generation === query.pageGeneration;
    if (!ownsPage()) return;
    const { store, summaryOwner, setPage } = reader;
    const summaryRead = beginOfficeTaskSummaryRead(store, summaryOwner);
    pending.current = page;
    setLoadingPage(page);
    try {
      const res = await listTasks(
        query.workspaceId,
        { ...query.params, cursor: page.cursor, cursor_id: page.id },
        { init: { signal: query.controller.signal } },
      );
      if (!ownsPage()) return;
      store.getState().appendTasks(res.tasks ?? []);
      summaryRead.accept(store.getState().office.tasks.items);
      setPage({ query, generation, cursor: res.next_cursor, id: res.next_id });
    } catch (err) {
      if (ownsPage()) {
        toast.error(err instanceof Error ? err.message : t("office:failedToLoadMoreTasks"));
      }
    } finally {
      summaryRead.finish();
      if (pending.current === page) pending.current = null;
      setLoadingPage((current) => (current === page ? null : current));
    }
  };
  return { loadMore, isLoadingMore: page !== null && loadingPage === page };
}

export function usePaginatedTasks(
  workspaceId: string,
  includeSystem: boolean,
  filters: TaskFilterState,
): UsePaginatedTasksResult {
  const store = useAppStoreApi();
  const [summaryOwner] = useState(() => `office:task-list:${generateUUID()}`);
  const [page, setPage] = useState<TaskListPage | null>(null);
  const currentQuery = useRef<TaskListQuery | null>(null);
  const sortField = useAppStore((s) => s.office.tasks.sortField);
  const sortDir = useAppStore((s) => s.office.tasks.sortDir);
  const workspaceRevision = useAppStore((s) => s.workspaces.activeIdRevision ?? 0);
  const key = JSON.stringify(
    buildParams(filters, sortField, sortDir, DEFAULT_PAGE_LIMIT, includeSystem),
  );

  useLayoutEffect(() => {
    const controller = new AbortController();
    currentQuery.current = {
      workspaceId,
      workspaceRevision,
      key,
      params: JSON.parse(key) as ListTasksParams,
      controller,
      requestGeneration: 0,
      pageGeneration: 0,
    };
    return () => {
      currentQuery.current = null;
      controller.abort();
    };
  }, [key, workspaceId, workspaceRevision]);

  useEffect(() => () => releaseOfficeTaskSummaryOwner(store, summaryOwner), [store, summaryOwner]);

  const reader = { currentQuery, store, summaryOwner, setPage };
  const readFirstPage = useReadFirstPage(reader);
  useEffect(() => {
    void readFirstPage(true);
  }, [readFirstPage, key, workspaceId, workspaceRevision]);
  const pagination = useReadMorePages(reader, page);

  return {
    loadMore: () => {
      void pagination.loadMore();
    },
    isLoadingMore: pagination.isLoadingMore,
    hasMore:
      !!page?.cursor &&
      page.query.key === key &&
      page.query.workspaceId === workspaceId &&
      page.query.workspaceRevision === workspaceRevision,
    refetch: () => readFirstPage(false),
  };
}
