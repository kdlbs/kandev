"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { fetchTask } from "@/lib/api";
import { toKanbanTask } from "@/lib/kanban/map-task";
import type { Task } from "@/lib/types/http";

export type EditTaskHydrationStatus = "idle" | "loading" | "ready" | "error";

type HydrationState = {
  taskId: string | null;
  status: EditTaskHydrationStatus;
  task: Task | null;
};

type UseEditTaskFullHydrationOptions = {
  open: boolean;
  mode: "create" | "edit" | "session";
  taskId: string | null;
  projection?: "full" | "summary" | "partial";
  workspaceId: string | null;
  onHydrated?: (task: Task) => void;
};

const HYDRATION_OWNER = "edit-task-hydration";
const MAX_HYDRATION_ATTEMPTS = 3;

function isAbortError(error: unknown): boolean {
  return error instanceof Error && error.name === "AbortError";
}

/**
 * Fetches the canonical task record for an edit dialog whenever the cached
 * row is not confirmed full. Readiness is derived from the reconciled shared
 * store row, not from a bare fetch success: a newer summary that overtook the
 * in-flight GET keeps the editor blocked and triggers a bounded re-read.
 */
// eslint-disable-next-line max-lines-per-function -- one hook owns accepted-version hydration and live invalidation.
export function useEditTaskFullHydration({
  open,
  mode,
  taskId,
  projection,
  workspaceId,
  onHydrated,
}: UseEditTaskFullHydrationOptions) {
  const store = useAppStoreApi();
  const storeRef = useRef(store);
  storeRef.current = store;
  const workspaceContextGeneration = useAppStore((state) => state.workspaceContextGeneration);
  const liveRow = useAppStore((state) => (taskId ? state.taskOverview?.byId[taskId] : undefined));
  const liveRowRef = useRef(liveRow);
  liveRowRef.current = liveRow;
  const forceReadRef = useRef(false);
  const [state, setState] = useState<HydrationState>({
    taskId: null,
    status: "idle",
    task: null,
  });
  const [retryVersion, setRetryVersion] = useState(0);
  const onHydratedRef = useRef(onHydrated);
  onHydratedRef.current = onHydrated;

  useEffect(() => {
    if (!open || mode !== "edit" || !taskId) {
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

    // eslint-disable-next-line complexity -- bounded attempts distinguish network failure from overtaken versions.
    const hydrate = async () => {
      for (let attempt = 0; attempt < MAX_HYDRATION_ATTEMPTS; attempt += 1) {
        if (canceled || controller.signal.aborted) return;
        const readId = storeRef.current.getState().beginTaskOverviewRead();
        try {
          const task = await fetchTask(taskId, {
            cache: "no-store",
            init: { signal: controller.signal },
          });
          if (canceled || controller.signal.aborted) return;
          const mapped = toKanbanTask(task, { defaultProjection: "full" });
          const accepted = storeRef.current
            .getState()
            .retainTaskOverviews(HYDRATION_OWNER, [mapped], readId);
          const row = storeRef.current.getState().taskOverview.byId[taskId];
          if (accepted && row?.projection === "full" && row.updatedAt === mapped.updatedAt) {
            if (canceled) return;
            setState({ taskId, status: "ready", task });
            onHydratedRef.current?.(task);
            return;
          }
          // A newer summary or partial row won reconciliation. Re-read instead
          // of marking the editor ready from the discarded canonical response.
        } catch (error) {
          if (canceled || isAbortError(error)) return;
          setState({ taskId, status: "error", task: null });
          return;
        } finally {
          storeRef.current.getState().finishTaskOverviewRead(readId);
          storeRef.current.getState().releaseTaskOverviews(HYDRATION_OWNER);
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
  }, [open, mode, taskId, projection, workspaceId, workspaceContextGeneration, retryVersion]);

  // A live summary or partial update invalidates an already-ready editor. The
  // next read must prove full provenance; keep the hydrated task during the
  // re-read so a promoted full row never wipes the form values.
  useEffect(() => {
    if (!open || mode !== "edit" || !taskId) return;
    if (state.taskId !== taskId || state.status !== "ready") return;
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
  }, [liveRow?.projection, liveRow?.updatedAt, open, mode, taskId, state.status, state.taskId]);

  const retry = useCallback(() => setRetryVersion((value) => value + 1), []);
  const status = resolveHydrationStatus(open, mode, taskId, projection, state);

  return {
    status,
    task: state.taskId === taskId ? state.task : null,
    editCanonicalReady: status === "ready",
    retry,
  };
}

function resolveHydrationStatus(
  open: boolean,
  mode: "create" | "edit" | "session",
  taskId: string | null,
  projection: "full" | "summary" | "partial" | undefined,
  state: HydrationState,
): EditTaskHydrationStatus {
  if (!open || mode !== "edit" || !taskId) return "idle";
  if (state.taskId === taskId && state.status !== "ready") return state.status;
  if (projection === "full") return "ready";
  if (state.taskId === taskId) return state.status;
  return "loading";
}
