import { useCallback, useEffect, useState } from "react";
import {
  removeAgentSubscription,
  type TaskAgentSubscriptions,
} from "@/lib/api/domains/agent-subscriptions-api";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";

import { refreshTaskSubscriptions, retainTaskSubscriptions } from "./task-subscriptions-loader";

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
  const hasSnapshot = useAppStore(
    (state) => !!(taskId && state.agentSubscriptions.byTaskId[taskId]),
  );
  const [removingSubscriptionIds, setRemovingSubscriptionIds] = useState<Set<string>>(
    () => new Set(),
  );
  const [removeError, setRemoveError] = useState(false);

  const refresh = useCallback(async () => {
    if (taskId) await refreshTaskSubscriptions(store, taskId);
  }, [store, taskId]);

  useEffect(() => {
    if (taskId) return retainTaskSubscriptions(store, taskId);
  }, [store, taskId]);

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
    hasSnapshot,
    status,
    error: status === "error",
    retry: refresh,
    remove,
    removingSubscriptionIds,
    removeError,
  };
}
