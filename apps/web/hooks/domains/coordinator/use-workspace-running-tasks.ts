import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import {
  readOverviewRunningTasks,
  type OverviewRunningTasks,
} from "@/lib/api/domains/workspace-overview-api";
import {
  readOverviewTaskPagesBounded,
  workspaceOverviewReadIdentity,
  type OverviewTaskPageRead,
} from "./use-workspace-overview";

export type RunningTaskRead = OverviewTaskPageRead<OverviewRunningTasks>;

type RunningReadsSnapshot = {
  owner: object;
  reads: Record<string, RunningTaskRead>;
};

/**
 * Loads matching running tasks only while the summary is expanded. Requests
 * run with bounded per-board concurrency and abort when the scope, revision,
 * board set or expanded state changes.
 */
export function useWorkspaceRunningOverviewTasks(
  enabled: boolean,
  boardIds: string[],
  retry: number,
): Record<string, RunningTaskRead> {
  const identity = useAppStore(workspaceOverviewReadIdentity);
  const store = useAppStoreApi();
  const snapshotRevision = useAppStore(
    (state) => state.workspaceRunningTaskCounts.snapshotRevision,
  );
  const boardKey = boardIds.join("|");
  const ids = useMemo(() => (boardKey ? boardKey.split("|") : []), [boardKey]);
  const owner = useMemo(() => ({}), [enabled, identity, retry, snapshotRevision, boardKey]);
  const [snapshot, setSnapshot] = useState<RunningReadsSnapshot>();
  const committedOwner = useRef<object | null>(null);

  useLayoutEffect(() => {
    committedOwner.current = owner;
    return () => {
      committedOwner.current = null;
    };
  }, [owner]);

  useEffect(() => {
    if (!enabled || ids.length === 0) return;
    const controller = new AbortController();
    const { signal } = controller;
    const isCurrent = () =>
      !signal.aborted &&
      committedOwner.current === owner &&
      workspaceOverviewReadIdentity(store.getState()) === identity;
    const publish = (reads: Record<string, RunningTaskRead>) => {
      if (isCurrent()) setSnapshot({ owner, reads });
    };

    publish(Object.fromEntries(ids.map((id) => [id, { status: "loading" } as const])));
    void readOverviewTaskPagesBounded(ids, signal, readOverviewRunningTasks, (id, read) => {
      if (!isCurrent()) return;
      setSnapshot((previous) =>
        previous?.owner === owner ? { owner, reads: { ...previous.reads, [id]: read } } : previous,
      );
    });
    return () => controller.abort();
  }, [enabled, ids, identity, owner, store]);

  return enabled && snapshot?.owner === owner ? snapshot.reads : {};
}
