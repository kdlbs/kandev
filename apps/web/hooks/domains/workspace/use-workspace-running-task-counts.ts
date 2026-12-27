import { useCallback, useEffect, useMemo, useRef } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useForegroundRefresh } from "@/hooks/use-foreground-refresh";
import { getWorkspaceRunningTaskCounts } from "@/lib/api/domains/workspace-api";
import type { AppState } from "@/lib/state/store";
import type { WorkspaceRunningTaskCount } from "@/lib/state/slices/workspace/workspace-running-counts";
import { workspaceRunningTaskCountDescription } from "@/lib/workspace-running-task-count-description";

const RUNNING_TASK_COUNT_REQUEST_TIMEOUT_MS = 15_000;

/** One workspace row from the shared shell snapshot, or undefined while unknown. */
export function useWorkspaceRunningTaskCount(
  workspaceId: string | null,
): WorkspaceRunningTaskCount | undefined {
  return useAppStore((state) =>
    workspaceId ? state.workspaceRunningTaskCounts?.byWorkspaceId[workspaceId] : undefined,
  );
}

/** Tooltip and accessible description for one workspace's visible row. */
export function useWorkspaceRunningTaskCountDescription(
  workspaceId: string | null,
  workspaceName: string,
): string {
  const { t } = useTranslation();
  const count = useWorkspaceRunningTaskCount(workspaceId);
  return workspaceRunningTaskCountDescription(t, workspaceName, count);
}

function shouldRefreshNow(state: AppState): boolean {
  const counts = state.workspaceRunningTaskCounts;
  if (counts.retryPending || counts.staleAll) return true;
  const activeWorkspaceId = state.workspaces.activeId;
  if (activeWorkspaceId && counts.staleWorkspaceIds[activeWorkspaceId]) return true;
  return (
    (counts.pickerSurfacesOpen > 0 || counts.overviewSurfacesOpen > 0) &&
    Object.keys(counts.staleWorkspaceIds).length > 0
  );
}

function useWorkspaceIdsKey(workspaceItems: AppState["workspaces"]["items"]): string {
  return useMemo(
    () =>
      workspaceItems
        .map((workspace) => workspace.id)
        .sort()
        .join("|"),
    [workspaceItems],
  );
}

/**
 * The one shell-level reader for running-task counts. It fetches the
 * authorized snapshot for every visible workspace, defers background-only
 * invalidations while no picker is open, and keeps one trailing read for a
 * change that races an in-flight response.
 */
export function useWorkspaceRunningTaskCountsController(): void {
  const store = useAppStoreApi();
  const authUserId = useAppStore((state) => state.auth.user?.id ?? null);
  const workspaceItems = useAppStore((state) => state.workspaces.items);
  const workspaceIdsKey = useWorkspaceIdsKey(workspaceItems);
  const connectionStatus = useAppStore((state) => state.connection.status);
  const revision = useAppStore((state) => state.workspaceRunningTaskCounts.revision);
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId);
  const summarySurfaceOpen = useAppStore(
    (state) =>
      state.workspaceRunningTaskCounts.pickerSurfacesOpen > 0 ||
      state.workspaceRunningTaskCounts.overviewSurfacesOpen > 0,
  );

  const mounted = useRef(true);
  const inFlight = useRef(false);
  const trailing = useRef(false);
  const requestAbort = useRef<AbortController | null>(null);
  const requestTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const refreshRef = useRef<(force?: boolean) => void>(() => undefined);
  const previousScope = useRef<{ userId: string | null; workspaceIdsKey: string } | null>(null);
  const previousConnection = useRef(connectionStatus);
  const watchedStateReady = useRef(false);

  const refresh = useCallback(
    (force = false) => {
      if (!force && !shouldRefreshNow(store.getState())) return;
      if (inFlight.current) {
        trailing.current = true;
        return;
      }
      inFlight.current = true;
      const { scopeRevision, allRevision, rowRevisionByWorkspaceId } =
        store.getState().workspaceRunningTaskCounts;
      const request = { scopeRevision, allRevision, rowRevisionByWorkspaceId };
      const controller = new AbortController();
      requestAbort.current = controller;
      const timeout = setTimeout(() => controller.abort(), RUNNING_TASK_COUNT_REQUEST_TIMEOUT_MS);
      requestTimer.current = timeout;
      getWorkspaceRunningTaskCounts({ init: { signal: controller.signal } })
        .then((response) => {
          if (!mounted.current) return;
          const applied = store
            .getState()
            .applyWorkspaceRunningTaskCounts(response.workspaces, request);
          if (!applied || shouldRefreshNow(store.getState())) trailing.current = true;
        })
        .catch(() => {
          if (!mounted.current) return;
          store.getState().markWorkspaceRunningTaskCountsUnavailable(request);
        })
        .finally(() => {
          clearTimeout(timeout);
          if (requestAbort.current === controller) requestAbort.current = null;
          if (requestTimer.current === timeout) requestTimer.current = null;
          inFlight.current = false;
          if (trailing.current && mounted.current) {
            trailing.current = false;
            refreshRef.current(true);
          }
        });
    },
    [store],
  );

  useEffect(() => {
    refreshRef.current = refresh;
  }, [refresh]);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      requestAbort.current?.abort();
      if (requestTimer.current) clearTimeout(requestTimer.current);
    };
  }, []);

  useEffect(() => {
    const scope = { userId: authUserId, workspaceIdsKey };
    const changed =
      previousScope.current !== null &&
      (previousScope.current.userId !== scope.userId ||
        previousScope.current.workspaceIdsKey !== scope.workspaceIdsKey);
    previousScope.current = scope;
    if (changed) store.getState().resetWorkspaceRunningTaskCounts();
    refreshRef.current(true);
  }, [authUserId, workspaceIdsKey, store]);

  useEffect(() => {
    const reconnected =
      previousConnection.current !== "connected" && connectionStatus === "connected";
    previousConnection.current = connectionStatus;
    if (reconnected) refreshRef.current(true);
  }, [connectionStatus]);

  useEffect(() => {
    if (!watchedStateReady.current) {
      watchedStateReady.current = true;
      return;
    }
    if (shouldRefreshNow(store.getState())) refreshRef.current(false);
  }, [revision, activeWorkspaceId, summarySurfaceOpen, store]);

  useForegroundRefresh(() => refreshRef.current(true), true);
}
