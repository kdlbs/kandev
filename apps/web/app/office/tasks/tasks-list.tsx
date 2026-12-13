"use client";

import { useCallback, useLayoutEffect, useMemo, useState, useSyncExternalStore } from "react";
import { Button } from "@kandev/ui/button";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { selectOfficeAgentProfiles } from "@/lib/state/slices/office/selectors";
import { useOfficeRefetch } from "@/hooks/use-office-refetch";
import type { OfficeTask } from "@/lib/state/slices/office/types";
import { NewTaskDialog } from "../components/new-task-dialog";
import { EmptyState } from "../components/shared/empty-state";
import { TasksToolbar } from "./tasks-toolbar";
import { TasksContent } from "./tasks-content";
import { getExpandableTaskIds, useIssuesTree } from "./use-tasks-tree";
import { useServerSearch } from "./use-server-search";
import { usePaginatedTasks } from "./use-paginated-tasks";
import { useTranslation } from "react-i18next";
import { bindTaskViewPreferences } from "./task-view-preferences";
import { importLegacyTaskFilters, useOfficeTaskFilters } from "./task-filter-settings";
import { t as i18nT } from "@/lib/i18n";
import { toast } from "@/lib/toast/sonner";

const SHOW_SYSTEM_STORAGE_KEY = "kandev-tasks-show-system";
const SHOW_SYSTEM_EVENT = "kandev:tasks-show-system";

function readShowSystemPref(): boolean {
  if (typeof window === "undefined") return false;
  try {
    return localStorage.getItem(SHOW_SYSTEM_STORAGE_KEY) === "true";
  } catch {
    return false;
  }
}

// Subscribes to localStorage changes (cross-tab) plus a same-tab
// custom event so toggling in one component refreshes the snapshot
// for any other consumer mounted in the same tab.
function subscribeShowSystem(cb: () => void): () => void {
  const onStorage = (e: StorageEvent) => {
    if (e.key === SHOW_SYSTEM_STORAGE_KEY) cb();
  };
  const onCustom = () => cb();
  window.addEventListener("storage", onStorage);
  window.addEventListener(SHOW_SYSTEM_EVENT, onCustom);
  return () => {
    window.removeEventListener("storage", onStorage);
    window.removeEventListener(SHOW_SYSTEM_EVENT, onCustom);
  };
}

function useShowSystemPref(): [boolean, (next: boolean) => void] {
  const value = useSyncExternalStore(
    subscribeShowSystem,
    readShowSystemPref,
    () => false, // SSR snapshot — toggle defaults to off pre-hydration.
  );
  const set = useCallback((next: boolean) => {
    if (typeof window === "undefined") return;
    try {
      localStorage.setItem(SHOW_SYSTEM_STORAGE_KEY, next ? "true" : "false");
    } catch {
      // ignore storage errors
    }
    window.dispatchEvent(new Event(SHOW_SYSTEM_EVENT));
  }, []);
  return [value, set];
}

function useExpandedTaskIds(
  tasks: OfficeTask[],
  collapsedIds: Set<string>,
  nestingEnabled: boolean,
) {
  return useMemo(() => {
    if (!nestingEnabled) return new Set<string>();
    const expandableIds = getExpandableTaskIds(tasks);
    for (const id of collapsedIds) {
      expandableIds.delete(id);
    }
    return expandableIds;
  }, [tasks, collapsedIds, nestingEnabled]);
}

export function TasksList() {
  const { t } = useTranslation();
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const store = useAppStoreApi();
  const [ready, setReady] = useState<string | null>(null);
  useLayoutEffect(() => {
    if (!workspaceId) {
      setReady(null);
      return;
    }
    const unsubscribe = bindTaskViewPreferences(store, workspaceId);
    let active = true;
    const imported = importLegacyTaskFilters(store, workspaceId);
    if (imported) {
      void imported
        .catch(() => toast.error(i18nT("office:failedToSaveSettings")))
        .finally(() => {
          if (active) setReady(workspaceId);
        });
    } else {
      setReady(workspaceId);
    }
    return () => {
      active = false;
      unsubscribe();
    };
  }, [store, workspaceId]);
  if (!workspaceId) return <EmptyState message={t("task:reasonSelectWorkspace")} />;
  if (ready !== workspaceId) return <EmptyState message={t("office:loadingTasks")} />;
  return <WorkspaceTasks key={workspaceId} workspaceId={workspaceId} />;
}

function WorkspaceTasks({ workspaceId }: { workspaceId: string }) {
  const tasks = useAppStore((s) => s.office.tasks.items);
  const { filters: savedFilters, changeFilters } = useOfficeTaskFilters(workspaceId);
  const [search, setSearch] = useState("");
  const filters = useMemo(() => ({ ...savedFilters, search }), [savedFilters, search]);
  const viewMode = useAppStore((s) => s.office.tasks.viewMode);
  const sortField = useAppStore((s) => s.office.tasks.sortField);
  const sortDir = useAppStore((s) => s.office.tasks.sortDir);
  const groupBy = useAppStore((s) => s.office.tasks.groupBy);
  const nestingEnabled = useAppStore((s) => s.office.tasks.nestingEnabled);
  const isLoading = useAppStore((s) => s.office.tasks.isLoading);
  const agents = useAppStore(selectOfficeAgentProfiles);

  const setTaskViewMode = useAppStore((s) => s.setTaskViewMode);
  const setTaskSortField = useAppStore((s) => s.setTaskSortField);
  const setTaskSortDir = useAppStore((s) => s.setTaskSortDir);
  const setTaskGroupBy = useAppStore((s) => s.setTaskGroupBy);
  const toggleNesting = useAppStore((s) => s.toggleNesting);

  const [collapsedIds, setCollapsedIds] = useState<Set<string>>(new Set());
  const [newTaskOpen, setNewTaskOpen] = useState(false);
  const [showSystem, setShowSystem] = useShowSystemPref();
  const { searchResults, triggerSearch, patchSearchResult } = useServerSearch(workspaceId);

  const agentMap = new Map(agents.map((a) => [a.id, a.name]));

  const { loadMore, hasMore, isLoadingMore, refetch } = usePaginatedTasks(
    workspaceId,
    showSystem,
    filters,
  );
  // WS-driven invalidation: refetch the current filter/sort/page-1 on
  // task lifecycle events (task created, etc.) — moved from the page
  // client so the refetch preserves the user's active filters.
  useOfficeRefetch("tasks", refetch);

  const handleSearchChange = useCallback(
    (search: string) => {
      setSearch(search);
      triggerSearch(search);
    },
    [triggerSearch],
  );

  const handleToggleExpand = useCallback((id: string) => {
    setCollapsedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }, []);

  const activeIssues = useMemo(
    () => (searchResults ?? tasks).filter((task) => task.workspaceId === workspaceId),
    [searchResults, tasks, workspaceId],
  );
  // Skip local search filter when using server results to avoid
  // rejecting matches on description or identifier.
  const treeFilters = searchResults ? { ...filters, search: "" } : filters;
  const expandedIds = useExpandedTaskIds(activeIssues, collapsedIds, nestingEnabled);

  const groups = useIssuesTree(
    {
      tasks: activeIssues,
      filters: treeFilters,
      sortField,
      sortDir,
      nestingEnabled,
      expandedIds,
    },
    viewMode === "list" ? groupBy : "none",
  );

  return (
    <div className="space-y-4 p-6">
      <TasksToolbar
        viewMode={viewMode}
        nestingEnabled={nestingEnabled}
        filters={filters}
        sortField={sortField}
        sortDir={sortDir}
        groupBy={groupBy}
        showSystem={showSystem}
        onViewModeChange={setTaskViewMode}
        onToggleNesting={toggleNesting}
        onFilterChange={changeFilters}
        onSortFieldChange={setTaskSortField}
        onSortDirChange={setTaskSortDir}
        onGroupByChange={setTaskGroupBy}
        onSearchChange={handleSearchChange}
        onShowSystemChange={setShowSystem}
        onNewIssue={() => setNewTaskOpen(true)}
      />

      <TasksContent
        viewMode={viewMode}
        isLoading={isLoading}
        groups={groups}
        groupBy={groupBy}
        tasks={activeIssues}
        expandedIds={expandedIds}
        onToggleExpand={handleToggleExpand}
        agentMap={agentMap}
        onTaskPatch={searchResults ? patchSearchResult : undefined}
      />

      <LoadMoreButton
        visible={hasMore && !searchResults}
        loading={isLoadingMore}
        onClick={loadMore}
      />
      <NewTaskDialog open={newTaskOpen} onOpenChange={setNewTaskOpen} />
    </div>
  );
}

function LoadMoreButton({
  visible,
  loading,
  onClick,
}: {
  visible: boolean;
  loading: boolean;
  onClick: () => void;
}) {
  const { t } = useTranslation();
  if (!visible) return null;
  return (
    <div className="flex justify-center pt-2">
      <Button
        variant="outline"
        size="sm"
        onClick={onClick}
        disabled={loading}
        className="cursor-pointer"
      >
        {loading ? t("common:loading") : t("office:loadMore")}
      </Button>
    </div>
  );
}
