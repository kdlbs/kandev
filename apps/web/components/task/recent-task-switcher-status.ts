import { useEffect, useEffectEvent, useMemo, useRef, useState } from "react";
import { useShallow } from "zustand/react/shallow";
import { shallow } from "zustand/shallow";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { ApiError } from "@/lib/api/client";
import { fetchTask } from "@/lib/api/domains/kanban-api";
import type { RecentTaskEntry } from "@/lib/recent-tasks";
import { selectTaskStatusSummary } from "@/lib/task-status-summary";
import type { AppState } from "@/lib/state/store";
import { isStaleTaskOverviewPatch } from "@/lib/state/slices/task-overview-merge";
import type { Task } from "@/lib/types/http";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";
import type { RecentTaskStatusSource } from "./recent-task-switcher-model";

type StatusStore = Pick<
  AppState,
  "taskOverview" | "sidebarStatusSummaryByWorkspaceId" | "workspaces"
>;
type StatusRequest = { scope: string; connected: boolean };
type StatusSnapshot = Pick<
  Task,
  "id" | "workspace_id" | "updated_at" | "state" | "status_summary" | "primary_session_state"
>;
type StatusRead =
  | { kind: "covered" }
  | { kind: "checking"; revision?: number }
  | { kind: "loaded"; task: StatusSnapshot; revision?: number }
  | { kind: "denied" };
type StatusBatch = {
  request: StatusRequest;
  reads: Record<string, StatusRead>;
  summaries: Record<string, TaskStatusSummary>;
};
type StatusOpening = {
  controller: AbortController;
  admitted: Set<string>;
  refreshAll: boolean;
};

function readLiveStatus(
  state: StatusStore,
  entry: RecentTaskEntry,
  snapshot?: StatusSnapshot,
  retained?: TaskStatusSummary,
) {
  const overview = state.taskOverview.byId[entry.taskId];
  const activeWorkspace = state.workspaces.activeId;
  const workspaceId = snapshot?.workspace_id ?? overview?.workspaceId ?? entry.workspaceId;
  const task =
    overview && (!workspaceId || !overview.workspaceId || overview.workspaceId === workspaceId)
      ? overview
      : undefined;
  const summary = selectTaskStatusSummary(retained, [
    task?.statusSummary,
    state.sidebarStatusSummaryByWorkspaceId[workspaceId ?? activeWorkspace ?? ""]?.[entry.taskId],
  ]);

  return {
    task,
    summary,
    inActiveWorkspace: Boolean(activeWorkspace && workspaceId === activeWorkspace),
  };
}

function requiresStatusRead(connected: boolean, live: ReturnType<typeof readLiveStatus>) {
  const primaryState = live.summary?.primary_session?.state;
  return (
    !connected ||
    !live.inActiveWorkspace ||
    !live.summary ||
    (!live.task?.state && !primaryState && !live.summary.has_running_session) ||
    live.summary.has_running_session === true ||
    primaryState === "RUNNING" ||
    primaryState === "STARTING"
  );
}

function resolveSnapshotStatus(
  live: ReturnType<typeof readLiveStatus>,
  read: Extract<StatusRead, { kind: "loaded" }>,
): RecentTaskStatusSource {
  const snapshot = read.task;
  const patch = { id: snapshot.id, updatedAt: snapshot.updated_at };
  const newerLiveSummary = (live.summary?.revision ?? -1) > (read.revision ?? -1);
  return {
    taskState: isStaleTaskOverviewPatch(live.task, patch) ? live.task?.state : snapshot.state,
    summary:
      snapshot.status_summary || newerLiveSummary
        ? selectTaskStatusSummary(snapshot.status_summary, [live.summary])
        : undefined,
    primarySessionState: snapshot.primary_session_state,
  };
}

function resolveStatus(
  state: StatusStore,
  entry: RecentTaskEntry,
  request: StatusRequest,
  read: StatusRead | undefined,
  retained: TaskStatusSummary | undefined,
): RecentTaskStatusSource | undefined {
  if (read?.kind === "denied") return undefined;
  if (read?.kind === "loaded")
    return resolveSnapshotStatus(readLiveStatus(state, entry, read.task, retained), read);

  const live = readLiveStatus(state, entry, undefined, retained);
  if (read?.kind === "checking" && (live.summary?.revision ?? -1) <= (read.revision ?? -1)) {
    return undefined;
  }
  if (!read && requiresStatusRead(request.connected, live)) return undefined;
  return { taskState: live.task?.state, summary: live.summary };
}

function resolveVisibleStatuses(
  state: StatusStore | null,
  entries: RecentTaskEntry[],
  request: StatusRequest | null,
  batch: StatusBatch | undefined,
) {
  if (!request || !state) return {};
  const current = batch?.request === request ? batch : undefined;
  return Object.fromEntries(
    entries.map((entry) => [
      entry.taskId,
      resolveStatus(
        state,
        entry,
        request,
        current?.reads[entry.taskId],
        current?.summaries[entry.taskId],
      ),
    ]),
  );
}

async function loadStatus(
  taskId: string,
  signal: AbortSignal,
  revision?: number,
): Promise<StatusRead | undefined> {
  try {
    const task = await fetchTask(taskId, { cache: "no-store", init: { signal } });
    if (task.id !== taskId) return undefined;
    return {
      kind: "loaded",
      revision,
      task: {
        id: task.id,
        workspace_id: task.workspace_id,
        updated_at: task.updated_at,
        state: task.state,
        status_summary: task.status_summary,
        primary_session_state: task.primary_session_state,
      },
    };
  } catch (error) {
    if (error instanceof ApiError && [401, 403, 404].includes(error.status)) {
      return { kind: "denied" };
    }
    return undefined;
  }
}

export function useRecentTaskStatuses(entries: RecentTaskEntry[], open: boolean) {
  const store = useAppStoreApi();
  const scope = useAppStore((state) => state.taskOverview.scope);
  const connected = useAppStore((state) => state.connection.status === "connected");
  const authenticated = useAppStore(
    (state) => state.auth.mode === "disabled" || state.auth.authenticated,
  );
  const request = useMemo(
    () => (open && authenticated ? { scope, connected } : null),
    [open, authenticated, scope, connected],
  );
  const state = useAppStore(
    useShallow((state) =>
      request
        ? {
            taskOverview: state.taskOverview,
            sidebarStatusSummaryByWorkspaceId: state.sidebarStatusSummaryByWorkspaceId,
            workspaces: state.workspaces,
          }
        : null,
    ),
  );
  const previousRequest = useRef<StatusRequest | null>(null);
  const opening = useRef<StatusOpening | null>(null);
  const [batch, setBatch] = useState<StatusBatch>();
  const begin = useEffectEvent(
    (current: StatusRequest, { controller, admitted, refreshAll }: StatusOpening) => {
      const { signal } = controller;
      const latest = store.getState();
      const reads: Record<string, StatusRead> = Object.create(null);
      for (const entry of entries) {
        if (admitted.has(entry.taskId)) continue;
        admitted.add(entry.taskId);
        const live = readLiveStatus(latest, entry);
        reads[entry.taskId] =
          refreshAll || requiresStatusRead(current.connected, live)
            ? { kind: "checking", revision: live.summary?.revision }
            : { kind: "covered" };
      }
      if (Object.keys(reads).length === 0) return;
      setBatch((active) => ({
        request: current,
        reads: active?.request === current ? { ...active.reads, ...reads } : reads,
        summaries: active?.request === current ? active.summaries : {},
      }));

      for (const [taskId, read] of Object.entries(reads)) {
        if (read.kind !== "checking") continue;
        void loadStatus(taskId, signal, read.revision).then((result) => {
          if (result && !signal.aborted) {
            setBatch((active) =>
              active?.request === current
                ? { ...active, reads: { ...active.reads, [taskId]: result } }
                : active,
            );
          }
        });
      }
    },
  );

  useEffect(() => {
    const previous = previousRequest.current;
    previousRequest.current = request;
    if (!request) {
      setBatch(undefined);
      return;
    }
    const controller = new AbortController();
    opening.current = {
      controller,
      admitted: new Set(),
      refreshAll: previous?.connected === false && request.connected,
    };
    return () => {
      controller.abort();
      opening.current = null;
    };
  }, [request]);

  useEffect(() => {
    if (request && opening.current) begin(request, opening.current);
  }, [request, entries]);

  const statuses = useMemo(
    () => resolveVisibleStatuses(state, entries, request, batch),
    [state, entries, request, batch],
  );

  useEffect(() => {
    if (!request) return;
    const summaries: Record<string, TaskStatusSummary> = {};
    for (const [taskId, status] of Object.entries(statuses)) {
      if (status?.summary) summaries[taskId] = status.summary;
    }
    setBatch((active) =>
      active?.request === request && !shallow(active.summaries, summaries)
        ? { ...active, summaries }
        : active,
    );
  }, [request, statuses]);

  return statuses;
}
