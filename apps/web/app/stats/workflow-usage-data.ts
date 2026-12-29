import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  fetchWorkflowStats,
  fetchWorkflowStatsTasks,
  type WorkflowStatsFilters,
} from "@/lib/api/domains/workflow-stats-api";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import type { WorkflowStats, WorkflowStatsTask } from "@/lib/types/workflow-usage";
import { DEFAULT_RANGE, isRangeKey, type RangeKey } from "./stats-utils";

export type WorkflowStatsFilterKey = Exclude<keyof WorkflowStatsFilters, "range">;

const PARAMS: WorkflowStatsFilterKey[] = ["workflow", "repository", "agent", "model"];

/** The filters live in the URL, so a view can be reloaded and shared. */
export function useWorkflowStatsFilters(activeRange?: RangeKey) {
  const router = useRouter();
  const searchParams = useSearchParams();
  const serialized = searchParams.toString();
  const filters = useMemo<WorkflowStatsFilters>(() => {
    const params = new URLSearchParams(serialized);
    const rawRange = params.get("range") ?? activeRange;
    const range: RangeKey = isRangeKey(rawRange) ? rawRange : DEFAULT_RANGE;
    const out: WorkflowStatsFilters = { range };
    for (const key of PARAMS) out[key] = params.get(key) ?? undefined;
    return out;
  }, [serialized, activeRange]);
  const setFilter = useCallback(
    (key: keyof WorkflowStatsFilters, value: string | undefined) => {
      const params = new URLSearchParams(serialized);
      if (value) params.set(key, value);
      else params.delete(key);
      router.replace(`/stats/workflows?${params.toString()}`, { scroll: false });
    },
    [router, serialized],
  );
  return { filters, setFilter };
}

/** A report together with the request that produced it. */
type Shown = { workspaceId: string; filters: WorkflowStatsFilters; data: WorkflowStats };

export type LoadedStats = {
  data: WorkflowStats | null;
  /** The filters that produced `data`; copy and drill-down must use these. */
  filters: WorkflowStatsFilters;
  /** True when `data` answers earlier filters than the requested ones. */
  stale: boolean;
  loading: boolean;
  error: boolean;
  retry: () => void;
};

/** Keeps the last report while a newer one loads or after a failed request. */
export function useWorkflowStats(
  workspaceId: string | undefined,
  filters: WorkflowStatsFilters,
): LoadedStats {
  const [state, setState] = useState<{ shown: Shown | null; loading: boolean; error: boolean }>({
    shown: null,
    loading: true,
    error: false,
  });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!workspaceId) return;
    let current = true;
    setState((previous) => ({ shown: previous.shown, loading: true, error: false }));
    fetchWorkflowStats(workspaceId, filters).then(
      (data) =>
        current &&
        setState({ shown: { workspaceId, filters, data }, loading: false, error: false }),
      () => current && setState((previous) => ({ ...previous, loading: false, error: true })),
    );
    return () => {
      current = false;
    };
  }, [workspaceId, filters, attempt]);

  // Another workspace's report is never shown, including with none selected.
  const shown = state.shown?.workspaceId === workspaceId ? state.shown : null;
  return {
    data: shown?.data ?? null,
    filters: shown?.filters ?? filters,
    stale: shown !== null && JSON.stringify(shown.filters) !== JSON.stringify(filters),
    loading: !!workspaceId && state.loading,
    error: !!workspaceId && state.error,
    retry: useCallback(() => setAttempt((value) => value + 1), []),
  };
}

export type StepTasksState = {
  tasks: WorkflowStatsTask[];
  total: number;
  loading: boolean;
  error: boolean;
  loadMore?: () => void;
};

type StepTasks = Omit<StepTasksState, "loadMore"> & { next?: number };

/** The tasks behind one step row, under the same filters, a page at a time. */
export function useStepTasks(
  workspaceId: string,
  stepKey: string,
  filters: WorkflowStatsFilters,
): StepTasksState {
  const [state, setState] = useState<StepTasks>({
    tasks: [],
    total: 0,
    loading: true,
    error: false,
  });
  const request = useRef(0);

  const load = useCallback(
    (offset: number) => {
      const id = ++request.current;
      setState((previous) => ({
        ...previous,
        tasks: offset === 0 ? [] : previous.tasks,
        loading: true,
        error: false,
      }));
      fetchWorkflowStatsTasks(workspaceId, stepKey, filters, offset).then(
        (page) => {
          if (id !== request.current) return;
          setState((previous) => ({
            tasks: offset === 0 ? page.tasks : [...previous.tasks, ...page.tasks],
            total: page.total,
            next: page.next_offset,
            loading: false,
            error: false,
          }));
        },
        () => {
          if (id === request.current) {
            setState((previous) => ({ ...previous, loading: false, error: true }));
          }
        },
      );
    },
    [workspaceId, stepKey, filters],
  );

  useEffect(() => {
    load(0);
    return () => {
      request.current += 1;
    };
  }, [load]);

  const { next, ...rest } = state;
  let loadMore: (() => void) | undefined;
  if (state.error) loadMore = () => load(state.tasks.length);
  else if (next !== undefined) loadMore = () => load(next);
  return { ...rest, loadMore };
}
