import { isKanbanOff } from "@/lib/navigation/workspace-apps";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import {
  readOverviewCounts,
  readOverviewWaitingTasks,
  type OverviewCountRow,
  type OverviewWaitingTasks,
} from "@/lib/api/domains/workspace-overview-api";
import { stateReadScopeIdentity } from "@/lib/state/shared-resource-reads";
import type { AppState } from "@/lib/state/store";

/** Per-workspace task reads run with this fixed concurrency limit. */
export const OVERVIEW_TASK_CONCURRENCY = 4;

export type OverviewTaskPageRead<T> =
  | { status: "loading" }
  | { status: "ready"; data: T }
  | { status: "unavailable" };

export type OverviewTaskRead = OverviewTaskPageRead<OverviewWaitingTasks>;

export type WorkspaceOverviewState =
  | { status: "loading" }
  | { status: "unavailable" }
  | {
      status: "ready";
      rows: OverviewCountRow[];
      countsPartial: boolean;
      tasks: Record<string, OverviewTaskRead>;
    };

type WorkspaceOverviewSnapshot = {
  owner: object;
  state: WorkspaceOverviewState;
};

export function workspaceOverviewReadIdentity(state: AppState): string {
  return JSON.stringify([
    stateReadScopeIdentity(state),
    state.workspaces.items.map((workspace) => [
      workspace.id,
      workspace.name,
      workspace.office_workflow_id ?? "",
      isKanbanOff(workspace, state.features.office),
    ]),
  ]);
}

export async function readOverviewTaskPagesBounded<T>(
  ids: string[],
  signal: AbortSignal,
  read: (
    workspaceId: string,
    options: { cache: "no-store"; init: { signal: AbortSignal } },
  ) => Promise<T>,
  publish: (id: string, result: OverviewTaskPageRead<T>) => void,
) {
  let next = 0;
  const worker = async () => {
    while (next < ids.length && !signal.aborted) {
      const id = ids[next++];
      try {
        const data = await read(id, { cache: "no-store", init: { signal } });
        publish(id, { status: "ready", data });
      } catch {
        if (!signal.aborted) publish(id, { status: "unavailable" });
      }
    }
  };
  await Promise.all(
    Array.from({ length: Math.min(OVERVIEW_TASK_CONCURRENCY, ids.length) }, worker),
  );
}

/**
 * Reads the Workspace overview: one batched count request, then the recorded
 * waiting tasks of each ready workspace. A scope, workspace list, or refresh
 * change aborts the previous read so older responses never replace visible data.
 */
export function useWorkspaceOverview(revision: number): WorkspaceOverviewState {
  const identity = useAppStore(workspaceOverviewReadIdentity);
  const store = useAppStoreApi();
  const owner = useMemo(() => ({}), [identity, revision]);
  const [snapshot, setSnapshot] = useState<WorkspaceOverviewSnapshot>();
  const request = useRef<AbortController | null>(null);
  const committedOwner = useRef<object | null>(null);

  useLayoutEffect(() => {
    committedOwner.current = owner;
    return () => {
      committedOwner.current = null;
      request.current?.abort();
    };
  }, [owner]);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    request.current?.abort();
    request.current = controller;
    const isCurrent = () =>
      !signal.aborted &&
      committedOwner.current === owner &&
      workspaceOverviewReadIdentity(store.getState()) === identity;
    const publish = (state: WorkspaceOverviewState) => {
      if (isCurrent()) setSnapshot({ owner, state });
    };

    publish({ status: "loading" });
    void (async () => {
      let counts;
      try {
        counts = await readOverviewCounts({ cache: "no-store", init: { signal } });
      } catch {
        publish({ status: "unavailable" });
        return;
      }
      if (!isCurrent()) return;
      const { workspaces, features } = store.getState();
      const off = new Set(
        workspaces.items
          .filter((workspace) => isKanbanOff(workspace, features.office))
          .map((workspace) => workspace.id),
      );
      const rows = counts.workspaces.filter((row) => !off.has(row.workspace_id));
      const readyIds = rows.filter((row) => row.status === "ready").map((row) => row.workspace_id);
      publish({
        status: "ready",
        rows,
        countsPartial: counts.partial,
        tasks: Object.fromEntries(readyIds.map((id) => [id, { status: "loading" } as const])),
      });
      if (rows.length < 2) return;
      await readOverviewTaskPagesBounded(readyIds, signal, readOverviewWaitingTasks, (id, read) => {
        if (!isCurrent()) return;
        setSnapshot((previous) =>
          previous?.owner === owner && previous.state.status === "ready"
            ? {
                owner,
                state: {
                  ...previous.state,
                  tasks: { ...previous.state.tasks, [id]: read },
                },
              }
            : previous,
        );
      });
    })();
    return () => controller.abort();
  }, [identity, owner, revision, store]);

  return snapshot?.owner === owner ? snapshot.state : { status: "loading" };
}
