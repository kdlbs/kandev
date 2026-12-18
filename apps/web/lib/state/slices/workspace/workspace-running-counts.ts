import type { WorkspaceRunningTaskCountStatus } from "@/lib/types/workspace-running-counts";
import type { WorkspaceRunningTaskCountRow } from "@/lib/types/workspace-running-counts";
import type { SliceSet } from "@/lib/state/slice-creator";
import type { WorkspaceSlice } from "./types";

export type WorkspaceRunningTaskCount = {
  status: WorkspaceRunningTaskCountStatus;
  runningTasks: number | null;
};

export type WorkspaceRunningTaskCountsState = {
  byWorkspaceId: Record<string, WorkspaceRunningTaskCount>;
  /** True after the first accepted authorized snapshot. */
  loaded: boolean;
  /** Bumps when the account or accessible workspace set changes. */
  scopeRevision: number;
  /** Bumps when any count-affecting task event invalidates the snapshot. */
  revision: number;
  /** Bumps when an authorized count read is applied. */
  snapshotRevision: number;
  /** Fences every row when an event cannot name a workspace. */
  allRevision: number;
  /** Per-workspace invalidation fences captured before a read. */
  rowRevisionByWorkspaceId: Record<string, number>;
  /** Marks every row stale without naming the workspaces. */
  staleAll: boolean;
  /** Workspaces invalidated while their rows stayed hidden. */
  staleWorkspaceIds: Record<string, true>;
  /** A failed read with no later successful snapshot still needs a retry. */
  retryPending: boolean;
  /** Number of workspace picker surfaces currently open. */
  pickerSurfacesOpen: number;
  /** Number of workspace overview pages currently mounted. */
  overviewSurfacesOpen: number;
};

export type WorkspaceRunningTaskCountsRequest = {
  scopeRevision: number;
  allRevision: number;
  rowRevisionByWorkspaceId: Record<string, number>;
};

export type WorkspaceRunningTaskCountsActions = {
  /**
   * Applies every row whose invalidation fence still matches the request.
   * Raced rows keep their prior value and stay dirty.
   */
  applyWorkspaceRunningTaskCounts: (
    rows: WorkspaceRunningTaskCountRow[],
    expected: WorkspaceRunningTaskCountsRequest,
  ) => boolean;
  invalidateWorkspaceRunningTaskCounts: (workspaceId?: string) => void;
  /** Marks unfenced rows unavailable after a failed read; raced rows stay dirty. */
  markWorkspaceRunningTaskCountsUnavailable: (
    expected: WorkspaceRunningTaskCountsRequest,
  ) => boolean;
  /** Clears authorized rows and advances the scope revision. */
  resetWorkspaceRunningTaskCounts: () => void;
  adjustWorkspacePickerSurfaceCount: (delta: 1 | -1) => void;
  adjustWorkspaceOverviewSurfaceCount: (delta: 1 | -1) => void;
};

export const defaultWorkspaceRunningTaskCountsState: WorkspaceRunningTaskCountsState = {
  byWorkspaceId: {},
  loaded: false,
  scopeRevision: 0,
  revision: 0,
  snapshotRevision: 0,
  allRevision: 0,
  rowRevisionByWorkspaceId: {},
  staleAll: false,
  staleWorkspaceIds: {},
  retryPending: false,
  pickerSurfacesOpen: 0,
  overviewSurfacesOpen: 0,
};

type SetWorkspaceSlice = SliceSet<WorkspaceSlice>;
type GetWorkspaceSlice = () => WorkspaceSlice;

function rowRaced(
  current: WorkspaceRunningTaskCountsState,
  expected: WorkspaceRunningTaskCountsRequest,
  workspaceId: string,
): boolean {
  return (
    (current.rowRevisionByWorkspaceId[workspaceId] ?? 0) !==
    (expected.rowRevisionByWorkspaceId[workspaceId] ?? 0)
  );
}

export function createWorkspaceRunningTaskCountActions(
  set: SetWorkspaceSlice,
  get: GetWorkspaceSlice,
): WorkspaceRunningTaskCountsActions {
  return {
    applyWorkspaceRunningTaskCounts: (rows, expected) => {
      const current = get().workspaceRunningTaskCounts;
      if (current.scopeRevision !== expected.scopeRevision) return false;
      if (current.allRevision !== expected.allRevision) return false;

      const nextByWorkspaceId: Record<string, WorkspaceRunningTaskCount> = {};
      const nextStaleIds: Record<string, true> = {};
      const returnedIds = new Set<string>();
      for (const row of rows) {
        returnedIds.add(row.workspace_id);
        if (rowRaced(current, expected, row.workspace_id)) {
          if (current.byWorkspaceId[row.workspace_id]) {
            nextByWorkspaceId[row.workspace_id] = current.byWorkspaceId[row.workspace_id];
          }
          nextStaleIds[row.workspace_id] = true;
          continue;
        }
        nextByWorkspaceId[row.workspace_id] =
          row.status === "ready"
            ? { status: "ready", runningTasks: row.running_tasks ?? 0 }
            : { status: "unavailable", runningTasks: null };
      }
      for (const [workspaceId, count] of Object.entries(current.byWorkspaceId)) {
        if (returnedIds.has(workspaceId)) continue;
        if (rowRaced(current, expected, workspaceId)) {
          nextByWorkspaceId[workspaceId] = count;
          nextStaleIds[workspaceId] = true;
        }
      }

      set((draft) => {
        const counts = draft.workspaceRunningTaskCounts;
        counts.byWorkspaceId = nextByWorkspaceId;
        counts.snapshotRevision += 1;
        counts.staleWorkspaceIds = nextStaleIds;
        counts.staleAll = false;
        counts.retryPending = false;
        counts.loaded = true;
      });
      return true;
    },
    invalidateWorkspaceRunningTaskCounts: (workspaceId) =>
      set((draft) => {
        const counts = draft.workspaceRunningTaskCounts;
        counts.revision += 1;
        if (!workspaceId) {
          counts.allRevision += 1;
          counts.staleAll = true;
          return;
        }
        counts.rowRevisionByWorkspaceId[workspaceId] =
          (counts.rowRevisionByWorkspaceId[workspaceId] ?? 0) + 1;
        counts.staleWorkspaceIds[workspaceId] = true;
      }),
    markWorkspaceRunningTaskCountsUnavailable: (expected) => {
      const current = get().workspaceRunningTaskCounts;
      if (current.scopeRevision !== expected.scopeRevision) return false;
      const allRaced = current.allRevision !== expected.allRevision;
      set((draft) => {
        const counts = draft.workspaceRunningTaskCounts;
        for (const workspaceId of Object.keys(counts.byWorkspaceId)) {
          if (allRaced || rowRaced(current, expected, workspaceId)) continue;
          counts.byWorkspaceId[workspaceId] = { status: "unavailable", runningTasks: null };
        }
        counts.retryPending = true;
        counts.loaded = true;
      });
      return true;
    },
    resetWorkspaceRunningTaskCounts: () =>
      set((draft) => {
        const current = draft.workspaceRunningTaskCounts;
        draft.workspaceRunningTaskCounts = {
          ...defaultWorkspaceRunningTaskCountsState,
          scopeRevision: current.scopeRevision + 1,
          pickerSurfacesOpen: current.pickerSurfacesOpen,
          overviewSurfacesOpen: current.overviewSurfacesOpen,
        };
      }),
    adjustWorkspacePickerSurfaceCount: (delta) =>
      set((draft) => {
        const counts = draft.workspaceRunningTaskCounts;
        counts.pickerSurfacesOpen = Math.max(0, counts.pickerSurfacesOpen + delta);
      }),
    adjustWorkspaceOverviewSurfaceCount: (delta) =>
      set((draft) => {
        const counts = draft.workspaceRunningTaskCounts;
        counts.overviewSurfacesOpen = Math.max(0, counts.overviewSurfacesOpen + delta);
      }),
  };
}
