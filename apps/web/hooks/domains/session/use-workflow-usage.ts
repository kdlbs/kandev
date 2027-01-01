"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { usePendingUsageRefresh } from "./use-pending-usage-refresh";
import { fetchTaskWorkflowUsage } from "@/lib/api/domains/workflow-usage-api";
import { getWebSocketClient } from "@/lib/ws/connection";
import type { TaskWorkflowUsage } from "@/lib/types/workflow-usage";
import { mergeWorkflowUsagePage, tickWorkflowUsage } from "@/lib/utils/workflow-usage";

const REFETCH_COALESCE_MS = 1000;
const TICK_MS = 1000;

type State = {
  taskId: string;
  data: TaskWorkflowUsage | null;
  receivedAt: number;
  loading: boolean;
  error: boolean;
};

const emptyState = (taskId: string): State => ({
  taskId,
  data: null,
  receivedAt: 0,
  loading: false,
  error: false,
});

async function fetchPages(taskId: string, pages: number): Promise<TaskWorkflowUsage> {
  let result = await fetchTaskWorkflowUsage(taskId);
  for (let page = 1; page < pages && result.next_before; page += 1) {
    const older = await fetchTaskWorkflowUsage(taskId, result.next_before);
    result = mergeWorkflowUsagePage(result, older);
  }
  return result;
}

/** Calls refresh once per second at most for events that change a task's usage. */
function useTaskUsageEvents(taskId: string | null, enabled: boolean, refresh: () => void) {
  useEffect(() => {
    const client = getWebSocketClient();
    if (!client || !taskId || !enabled) return;
    let timer: ReturnType<typeof setTimeout> | null = null;
    const schedule = (message: { payload?: { task_id?: string; id?: string } }) => {
      const id = message.payload?.task_id ?? message.payload?.id;
      if (id !== taskId || timer !== null) return;
      timer = setTimeout(() => {
        timer = null;
        refresh();
      }, REFETCH_COALESCE_MS);
    };
    const release = client.subscribe(taskId);
    const listeners = [
      client.on("task.usage_updated", schedule),
      client.on("task.updated", schedule),
      client.on("task.state_changed", schedule),
    ];
    return () => {
      if (timer !== null) clearTimeout(timer);
      listeners.forEach((off) => off());
      release();
    };
  }, [enabled, refresh, taskId]);
}

/** Milliseconds since the snapshot, advancing while an agent runs. */
function useSinceSnapshot(receivedAt: number, running: boolean): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!running) return;
    setNow(Date.now());
    const timer = setInterval(() => setNow(Date.now()), TICK_MS);
    return () => clearInterval(timer);
  }, [running, receivedAt]);
  return running && receivedAt > 0 ? Math.max(0, now - receivedAt) : 0;
}

/**
 * One task's usage by workflow step. It is keyed by task only, so switching
 * session keeps the data. `live` follows events and advances agent time; a
 * view that is closed loads once.
 */
export function useWorkflowUsage(taskId: string | null, live: boolean) {
  const connectionStatus = useAppStore((state) => state.connection.status);
  const [state, setState] = useState<State>(() => emptyState(""));
  const request = useRef(0);
  const pages = useRef({ taskId: "", count: 1 });

  const load = useCallback(async () => {
    if (!taskId) return;
    if (pages.current.taskId !== taskId) pages.current = { taskId, count: 1 };
    const current = ++request.current;
    setState((previous) => ({
      ...(previous.taskId === taskId ? previous : emptyState(taskId)),
      loading: true,
    }));
    try {
      const data = await fetchPages(taskId, pages.current.count);
      if (current !== request.current) return;
      setState({ taskId, data, receivedAt: Date.now(), loading: false, error: false });
    } catch {
      if (current !== request.current) return;
      setState((previous) => ({
        ...(previous.taskId === taskId ? previous : emptyState(taskId)),
        loading: false,
        error: true,
      }));
    }
  }, [taskId]);

  const refresh = useCallback(() => void load(), [load]);

  useEffect(() => {
    if (!taskId || connectionStatus !== "connected") return;
    refresh();
    return () => {
      request.current += 1;
    };
  }, [connectionStatus, live, refresh, taskId]);

  useTaskUsageEvents(taskId, live, refresh);

  const loadEarlier = useCallback(() => {
    pages.current = { taskId: taskId ?? "", count: pages.current.count + 1 };
    refresh();
  }, [refresh, taskId]);

  const current = state.taskId === taskId ? state : emptyState(taskId ?? "");
  const awaitingPublication = current.data?.usage_pending === true && !current.error;
  usePendingUsageRefresh(live && awaitingPublication, refresh);

  const since = useSinceSnapshot(
    current.receivedAt,
    live && !current.error && current.data?.activity === "running",
  );
  return {
    data: current.data ? tickWorkflowUsage(current.data, since) : null,
    loading: current.loading,
    error: current.error,
    refresh,
    loadEarlier,
  };
}

export type WorkflowUsageState = ReturnType<typeof useWorkflowUsage>;
