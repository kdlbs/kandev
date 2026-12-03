import { useMemo } from "react";
import {
  useNativeDashboards,
  useNativeHistory,
  useNativeTaskRows,
} from "@/hooks/domains/coordinator/use-control-native";
import type { NativeTask } from "@/lib/types/control-native";
import { useIntegratedControl } from "./integrated-control-provider";
import { buildAttention } from "./control-attention";
import { sumFigures, workspaceFigures, type WorkspaceFigures } from "./control-signals";
import { mergeHistories, repeatedMoves } from "./control-step-moves";

const NO_IDS: string[] = [];

/**
 * The recorded reads the summary and the task board share, and what they
 * derive from them. A `workspaceId` limits every read and figure to that
 * workspace. Each read follows the page's refresh revision; none has a timer.
 */
export function useControlSignals({ workspaceId }: { workspaceId?: string } = {}) {
  const control = useIntegratedControl();
  const data = control?.data;
  const ids = useMemo(
    () =>
      data?.workspaces
        .filter((workspace) => !workspaceId || workspace.id === workspaceId)
        .map((workspace) => workspace.id) ?? NO_IDS,
    [data, workspaceId],
  );
  const dashboards = useNativeDashboards(ids, data);
  const taskReads = useNativeTaskRows(ids, data);
  const historyReads = useNativeHistory(ids, data);
  const coordinatorEnabled = Boolean(control?.coordinatorEnabled);
  return useMemo(() => {
    const figures: Record<string, WorkspaceFigures | undefined> = {};
    for (const row of dashboards.data ?? []) {
      if (row.data) figures[row.id] = workspaceFigures(row.data);
    }
    const known = ids.filter((id) => figures[id]);
    const tasks: NativeTask[] = (taskReads.data ?? []).flatMap((row) => row.data?.tasks ?? []);
    const events = mergeHistories((historyReads.data ?? []).map((row) => row.data));
    const repeats = repeatedMoves(events);
    const coordinatorLists = ids.map((id) => data?.byWorkspace[id]);
    const coordinators = {
      enabled: coordinatorEnabled,
      known: coordinatorLists.every((list) => list && !list.error),
      total: coordinatorLists.reduce((sum, list) => sum + (list?.items.length ?? 0), 0),
    };
    return {
      dashboards,
      taskReads,
      historyReads,
      figures,
      loading: dashboards.status === "loading",
      complete: known.length === ids.length,
      total: sumFigures(known.map((id) => figures[id]!)),
      /** True when some workspace returned only its first page of task rows. */
      tasksTruncated: (taskReads.data ?? []).some((row) => row.data?.truncated),
      tasks,
      events,
      repeats,
      attention: buildAttention({ workspaceIds: ids, tasks, repeats, coordinators }),
    };
  }, [dashboards, taskReads, historyReads, data, ids, coordinatorEnabled]);
}

export type ControlSignals = ReturnType<typeof useControlSignals>;
