import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { getTaskAgentSubscriptions } from "@/lib/api/domains/agent-subscriptions-api";

type SubscriptionStore = StoreApi<AppState>;
type Loader = { consumers: number; stop: () => void };
const loaders = new WeakMap<SubscriptionStore, Map<string, Loader>>();

export async function refreshTaskSubscriptions(store: SubscriptionStore, taskId: string) {
  const token = store.getState().beginAgentSubscriptionsRead(taskId);
  try {
    const snapshot = await getTaskAgentSubscriptions(taskId, { cache: "no-store" });
    store.getState().applyAgentSubscriptionsSnapshot(taskId, token, snapshot);
  } catch {
    store.getState().failAgentSubscriptionsRead(taskId, token);
  }
}

function version(state: AppState, taskId: string) {
  return JSON.stringify([
    state.agentSubscriptions.changeVersionByTaskId[taskId] ?? 0,
    state.taskCIAutomation.byTaskId[taskId]?.updated_at ?? null,
    state.taskMRAutomation.byTaskId[taskId]?.automation_revision ?? null,
    state.taskMRAutomation.byTaskId[taskId]?.updated_at ?? null,
  ]);
}

function startLoader(store: SubscriptionStore, taskId: string): Loader {
  let previousVersion = version(store.getState(), taskId);
  let previousConnection = store.getState().connection.status;
  const stop = store.subscribe((state) => {
    const nextVersion = version(state, taskId);
    const nextConnection = state.connection.status;
    const changed = nextVersion !== previousVersion;
    const reconnected = nextConnection === "connected" && previousConnection !== "connected";
    previousVersion = nextVersion;
    previousConnection = nextConnection;
    if (changed || reconnected) void refreshTaskSubscriptions(store, taskId);
  });
  return { consumers: 0, stop };
}

/** One event-driven loader per task, shared by every mounted conversation and panel. */
export function retainTaskSubscriptions(store: SubscriptionStore, taskId: string) {
  let tasks = loaders.get(store);
  if (!tasks) {
    tasks = new Map();
    loaders.set(store, tasks);
  }
  let loader = tasks.get(taskId);
  if (!loader) {
    loader = startLoader(store, taskId);
    tasks.set(taskId, loader);
    void refreshTaskSubscriptions(store, taskId);
  }
  loader.consumers += 1;
  return () => {
    loader.consumers -= 1;
    // React session swaps and StrictMode remounts retain the same task owner.
    queueMicrotask(() => {
      if (loader.consumers !== 0) return;
      loader.stop();
      if (tasks.get(taskId) === loader) tasks.delete(taskId);
    });
  };
}
