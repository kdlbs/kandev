import { useEffect, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import {
  readOverviewCounts,
  readOverviewWaitingTasks,
  type OverviewCountRow,
  type OverviewWaitingTasks,
} from "@/lib/api/domains/workspace-overview-api";

/** Per-workspace task reads run with this fixed concurrency limit. */
export const OVERVIEW_TASK_CONCURRENCY = 4;

export type OverviewTaskRead =
  | { status: "loading" }
  | { status: "ready"; data: OverviewWaitingTasks }
  | { status: "unavailable" };

export type WorkspaceOverviewState =
  | { status: "loading" }
  | { status: "unavailable" }
  | {
      status: "ready";
      rows: OverviewCountRow[];
      countsPartial: boolean;
      tasks: Record<string, OverviewTaskRead>;
    };

async function readTasksBounded(
  ids: string[],
  signal: AbortSignal,
  publish: (id: string, read: OverviewTaskRead) => void,
) {
  let next = 0;
  const worker = async () => {
    while (next < ids.length && !signal.aborted) {
      const id = ids[next++];
      try {
        const data = await readOverviewWaitingTasks(id, { cache: "no-store", init: { signal } });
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
 * waiting tasks of each ready workspace. A new revision or account aborts the
 * previous read so older responses never replace the visible set.
 */
export function useWorkspaceOverview(revision: number): WorkspaceOverviewState {
  const account = useAppStore((s) => s.auth.user?.id ?? s.auth.mode);
  const [state, setState] = useState<WorkspaceOverviewState>({ status: "loading" });

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    setState({ status: "loading" });
    void (async () => {
      let counts;
      try {
        counts = await readOverviewCounts({ cache: "no-store", init: { signal } });
      } catch {
        if (!signal.aborted) setState({ status: "unavailable" });
        return;
      }
      if (signal.aborted) return;
      const readyIds = counts.workspaces
        .filter((row) => row.status === "ready")
        .map((row) => row.workspace_id);
      setState({
        status: "ready",
        rows: counts.workspaces,
        countsPartial: counts.partial,
        tasks: Object.fromEntries(readyIds.map((id) => [id, { status: "loading" } as const])),
      });
      if (counts.workspaces.length < 2) return;
      await readTasksBounded(readyIds, signal, (id, read) => {
        if (signal.aborted) return;
        setState((previous) =>
          previous.status === "ready"
            ? { ...previous, tasks: { ...previous.tasks, [id]: read } }
            : previous,
        );
      });
    })();
    return () => controller.abort();
  }, [revision, account]);

  return state;
}
