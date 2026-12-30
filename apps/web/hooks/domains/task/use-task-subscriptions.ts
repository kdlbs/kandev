import { useCallback, useEffect, useRef, useState } from "react";
import {
  getTaskAgentSubscriptions,
  removeAgentSubscription,
  type TaskAgentSubscriptions,
} from "@/lib/api/domains/agent-subscriptions-api";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";

type LoadStatus = "idle" | "loading" | "ready" | "error";

const EMPTY_SUBSCRIPTIONS: TaskAgentSubscriptions = {
  watching: [],
  watched_by: [],
  history: [],
  pr_automation: [],
};

export function useTaskSubscriptions(taskId: string | null) {
  const store = useAppStoreApi();
  const data = useAppStore((state) =>
    taskId
      ? (state.agentSubscriptions.byTaskId[taskId] ?? EMPTY_SUBSCRIPTIONS)
      : EMPTY_SUBSCRIPTIONS,
  );
  const status = useAppStore(
    (state): LoadStatus =>
      taskId ? (state.agentSubscriptions.statusByTaskId[taskId] ?? "idle") : "idle",
  );
  const changeVersion = useAppStore((state) =>
    taskId ? (state.agentSubscriptions.changeVersionByTaskId[taskId] ?? 0) : 0,
  );
  const automationVersion = useAppStore((state) =>
    taskId
      ? JSON.stringify([
          state.taskCIAutomation.byTaskId[taskId]?.updated_at ?? null,
          state.taskMRAutomation.byTaskId[taskId]?.automation_revision ?? null,
          state.taskMRAutomation.byTaskId[taskId]?.updated_at ?? null,
        ])
      : "",
  );
  const connectionStatus = useAppStore((state) => state.connection.status);
  const [removingSubscriptionIds, setRemovingSubscriptionIds] = useState<Set<string>>(
    () => new Set(),
  );
  const [removeError, setRemoveError] = useState(false);

  const refresh = useCallback(async () => {
    if (!taskId) return;
    const token = store.getState().beginAgentSubscriptionsRead(taskId);
    try {
      const snapshot = await getTaskAgentSubscriptions(taskId, { cache: "no-store" });
      store.getState().applyAgentSubscriptionsSnapshot(taskId, token, snapshot);
    } catch {
      store.getState().failAgentSubscriptionsRead(taskId, token);
    }
  }, [store, taskId]);

  useEffect(() => {
    if (!taskId) return;
    if (store.getState().agentSubscriptions.statusByTaskId[taskId] === "loading") return;
    void refresh();
  }, [refresh, store, taskId]);

  const observedChangeRef = useRef({ taskId, changeVersion });
  useEffect(() => {
    if (observedChangeRef.current.taskId !== taskId) {
      observedChangeRef.current = { taskId, changeVersion };
      return;
    }
    if (observedChangeRef.current.changeVersion === changeVersion) return;
    observedChangeRef.current.changeVersion = changeVersion;
    void refresh();
  }, [changeVersion, refresh, taskId]);

  const observedAutomationRef = useRef({ taskId, automationVersion });
  useEffect(() => {
    if (observedAutomationRef.current.taskId !== taskId) {
      observedAutomationRef.current = { taskId, automationVersion };
      return;
    }
    if (observedAutomationRef.current.automationVersion === automationVersion) return;
    observedAutomationRef.current.automationVersion = automationVersion;
    void refresh();
  }, [automationVersion, refresh, taskId]);

  const previousConnectionStatusRef = useRef(connectionStatus);
  useEffect(() => {
    const previousStatus = previousConnectionStatusRef.current;
    previousConnectionStatusRef.current = connectionStatus;
    if (connectionStatus === "connected" && previousStatus !== "connected") {
      void refresh();
    }
  }, [connectionStatus, refresh]);

  const remove = useCallback(
    async (subscriptionId: string) => {
      setRemoveError(false);
      setRemovingSubscriptionIds((current) => new Set(current).add(subscriptionId));
      try {
        await removeAgentSubscription(subscriptionId, { cache: "no-store" });
        await refresh();
      } catch {
        setRemoveError(true);
      } finally {
        setRemovingSubscriptionIds((current) => {
          const next = new Set(current);
          next.delete(subscriptionId);
          return next;
        });
      }
    },
    [refresh],
  );

  return {
    data,
    status,
    error: status === "error",
    retry: refresh,
    remove,
    removingSubscriptionIds,
    removeError,
  };
}
