"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { fetchTask } from "@/lib/api";
import { toKanbanTask } from "@/lib/kanban/map-task";
import type { Task } from "@/lib/types/http";

type PreviewHydrationState = {
  taskId: string | null;
  status: "idle" | "loading" | "ready" | "error";
  task: Task | null;
};

type PreviewTaskIdentity = {
  id: string;
  projection?: "full" | "summary" | "partial";
};

const PREVIEW_OWNER = "task-preview-hydration";
const MAX_HYDRATION_ATTEMPTS = 2;

function isAbortError(error: unknown): boolean {
  return error instanceof Error && error.name === "AbortError";
}

/**
 * Background canonical hydration for a previewed non-full task. Non-canonical
 * controls remain usable; canonical-dependent consumers can gate on readiness
 * and offer Retry from the returned error state.
 */
// eslint-disable-next-line max-lines-per-function -- one hook owns accepted-version hydration and live invalidation.
export function useTaskPreviewHydration(task: PreviewTaskIdentity | null) {
  const store = useAppStoreApi();
  const storeRef = useRef(store);
  storeRef.current = store;
  const workspaceContextGeneration = useAppStore((state) => state.workspaceContextGeneration);
  const taskId = task?.id ?? null;
  const projection = task?.projection;
  const liveRow = useAppStore((state) => (taskId ? state.taskOverview?.byId[taskId] : undefined));
  const liveRowRef = useRef(liveRow);
  liveRowRef.current = liveRow;
  const forceReadRef = useRef(false);
  const [state, setState] = useState<PreviewHydrationState>({
    taskId: null,
    status: "idle",
    task: null,
  });
  const [retryVersion, setRetryVersion] = useState(0);

  useEffect(() => {
    if (!taskId) {
      setState({ taskId: null, status: "idle", task: null });
      return;
    }
    const forceRead = forceReadRef.current;
    forceReadRef.current = false;
    const liveProjection = liveRowRef.current?.projection;
    if (
      !forceRead &&
      projection === "full" &&
      (liveProjection === undefined || liveProjection === "full")
    ) {
      setState((current) =>
        current.taskId === taskId && current.task
          ? { ...current, status: "ready" }
          : { taskId, status: "ready", task: null },
      );
      return;
    }
    const controller = new AbortController();
    let canceled = false;
    setState((current) => ({
      taskId,
      status: "loading",
      task: current.taskId === taskId ? current.task : null,
    }));
    const hydrate = async () => {
      for (let attempt = 0; attempt < MAX_HYDRATION_ATTEMPTS; attempt += 1) {
        if (canceled || controller.signal.aborted) return;
        const readId = storeRef.current.getState().beginTaskOverviewRead();
        try {
          const canonical = await fetchTask(taskId, {
            cache: "no-store",
            init: { signal: controller.signal },
          });
          if (canceled || controller.signal.aborted) return;
          const mapped = toKanbanTask(canonical, { defaultProjection: "full" });
          const accepted = storeRef.current
            .getState()
            .retainTaskOverviews(PREVIEW_OWNER, [mapped], readId);
          const row = storeRef.current.getState().taskOverview.byId[taskId];
          if (accepted && row?.projection === "full" && row.updatedAt === mapped.updatedAt) {
            setState({ taskId, status: "ready", task: canonical });
            return;
          }
        } catch (error) {
          if (canceled || isAbortError(error)) return;
          setState({ taskId, status: "error", task: null });
          return;
        } finally {
          storeRef.current.getState().finishTaskOverviewRead(readId);
          storeRef.current.getState().releaseTaskOverviews(PREVIEW_OWNER);
        }
      }
      if (!canceled) setState({ taskId, status: "error", task: null });
    };
    void hydrate().catch(() => {
      if (!canceled) setState({ taskId, status: "error", task: null });
    });
    return () => {
      canceled = true;
      controller.abort();
    };
  }, [taskId, projection, workspaceContextGeneration, retryVersion]);

  useEffect(() => {
    if (!taskId || state.taskId !== taskId || state.status !== "ready") return;
    const row = liveRowRef.current;
    // A missing row means it was released by an owner or not yet resident; it
    // is not evidence that an accepted canonical task was downgraded.
    if (!row) return;
    const staleFullRow =
      row?.projection === "full" && state.task !== null && row.updatedAt !== state.task.updated_at;
    if (row.projection === "full" && !staleFullRow) return;
    forceReadRef.current = true;
    setState((current) => ({ ...current, status: "loading" }));
    setRetryVersion((value) => value + 1);
  }, [liveRow?.projection, liveRow?.updatedAt, taskId, state.status, state.taskId]);

  const retry = useCallback(() => setRetryVersion((value) => value + 1), []);
  const status = resolveHydrationStatus(taskId, projection, state);
  return {
    status,
    task: state.taskId === taskId ? state.task : null,
    canonicalReady: status === "ready",
    retry,
  };
}

function resolveHydrationStatus(
  taskId: string | null,
  projection: PreviewTaskIdentity["projection"],
  state: PreviewHydrationState,
): PreviewHydrationState["status"] {
  if (!taskId) return "idle";
  if (state.taskId === taskId && state.status !== "ready") return state.status;
  if (projection === "full") return "ready";
  if (state.taskId === taskId) return state.status;
  return "loading";
}
