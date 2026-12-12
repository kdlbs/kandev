import { describe, expect, it } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";

import { createWorkspaceSlice, defaultWorkspaceState } from "./workspace-slice";
import type { WorkspaceSlice } from "./types";
import type { WorkspaceRunningTaskCountsRequest } from "./workspace-running-counts";

function createStore() {
  return create<WorkspaceSlice>()(
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    immer((...args) => ({ ...(createWorkspaceSlice as any)(...args) })),
  );
}

function request(store: ReturnType<typeof createStore>): WorkspaceRunningTaskCountsRequest {
  const counts = store.getState().workspaceRunningTaskCounts;
  return {
    scopeRevision: counts.scopeRevision,
    allRevision: counts.allRevision,
    rowRevisionByWorkspaceId: counts.rowRevisionByWorkspaceId,
  };
}

describe("workspace running task counts", () => {
  it("applies ready rows including an explicit zero", () => {
    const store = createStore();

    const applied = store.getState().applyWorkspaceRunningTaskCounts(
      [
        { workspace_id: "ws-1", status: "ready", running_tasks: 2 },
        { workspace_id: "ws-2", status: "ready", running_tasks: 0 },
        { workspace_id: "ws-3", status: "unavailable" },
      ],
      request(store),
    );

    expect(applied).toBe(true);
    expect(store.getState().workspaceRunningTaskCounts.byWorkspaceId).toEqual({
      "ws-1": { status: "ready", runningTasks: 2 },
      "ws-2": { status: "ready", runningTasks: 0 },
      "ws-3": { status: "unavailable", runningTasks: null },
    });
    expect(store.getState().workspaceRunningTaskCounts.loaded).toBe(true);
  });

  it("applies unaffected rows and retains a raced row as dirty", () => {
    const store = createStore();
    const captured = request(store);

    store.getState().invalidateWorkspaceRunningTaskCounts("ws-2");

    const applied = store.getState().applyWorkspaceRunningTaskCounts(
      [
        { workspace_id: "ws-1", status: "ready", running_tasks: 1 },
        { workspace_id: "ws-2", status: "ready", running_tasks: 0 },
      ],
      captured,
    );

    expect(applied).toBe(true);
    expect(store.getState().workspaceRunningTaskCounts.byWorkspaceId).toEqual({
      "ws-1": { status: "ready", runningTasks: 1 },
    });
    expect(store.getState().workspaceRunningTaskCounts.staleWorkspaceIds).toEqual({
      "ws-2": true,
    });
  });
});

describe("workspace running task count invalidation", () => {
  it("rejects the entire response when every row was invalidated", () => {
    const store = createStore();
    const captured = request(store);
    store.getState().invalidateWorkspaceRunningTaskCounts();

    expect(
      store
        .getState()
        .applyWorkspaceRunningTaskCounts(
          [{ workspace_id: "ws-1", status: "ready", running_tasks: 1 }],
          captured,
        ),
    ).toBe(false);
    expect(store.getState().workspaceRunningTaskCounts.byWorkspaceId).toEqual({});
    expect(store.getState().workspaceRunningTaskCounts.staleAll).toBe(true);
  });

  it("drops a response from an earlier account scope", () => {
    const store = createStore();
    store.getState().resetWorkspaceRunningTaskCounts();
    const captured = request(store);

    expect(
      store
        .getState()
        .applyWorkspaceRunningTaskCounts(
          [{ workspace_id: "ws-1", status: "ready", running_tasks: 1 }],
          { ...captured, scopeRevision: captured.scopeRevision - 1 },
        ),
    ).toBe(false);
    expect(store.getState().workspaceRunningTaskCounts.byWorkspaceId).toEqual({});
  });

  it("clears authorized rows and advances the scope revision on access changes", () => {
    const store = createStore();
    const initial = store.getState().workspaceRunningTaskCounts;
    store
      .getState()
      .applyWorkspaceRunningTaskCounts(
        [{ workspace_id: "ws-1", status: "ready", running_tasks: 4 }],
        request(store),
      );
    store.getState().adjustWorkspacePickerSurfaceCount(1);

    store.getState().resetWorkspaceRunningTaskCounts();

    const reset = store.getState().workspaceRunningTaskCounts;
    expect(reset.byWorkspaceId).toEqual({});
    expect(reset.loaded).toBe(false);
    expect(reset.scopeRevision).toBe(initial.scopeRevision + 1);
    expect(reset.pickerSurfacesOpen).toBe(1);
    expect(defaultWorkspaceState.workspaceRunningTaskCounts.byWorkspaceId).toEqual({});
  });

  it("marks unfenced rows unavailable after a failed read but keeps raced rows dirty", () => {
    const store = createStore();
    store.getState().applyWorkspaceRunningTaskCounts(
      [
        { workspace_id: "ws-1", status: "ready", running_tasks: 1 },
        { workspace_id: "ws-2", status: "ready", running_tasks: 0 },
      ],
      request(store),
    );
    const captured = request(store);
    store.getState().invalidateWorkspaceRunningTaskCounts("ws-2");

    store.getState().markWorkspaceRunningTaskCountsUnavailable(captured);

    expect(store.getState().workspaceRunningTaskCounts.byWorkspaceId).toEqual({
      "ws-1": { status: "unavailable", runningTasks: null },
      "ws-2": { status: "ready", runningTasks: 0 },
    });
    expect(store.getState().workspaceRunningTaskCounts.staleWorkspaceIds).toEqual({
      "ws-2": true,
    });
  });

  it("never lets picker surface counts go negative", () => {
    const store = createStore();
    store.getState().adjustWorkspacePickerSurfaceCount(-1);
    expect(store.getState().workspaceRunningTaskCounts.pickerSurfacesOpen).toBe(0);
  });
});
