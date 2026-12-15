import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { subscribeEnvironmentRefresh, type RefreshEventSource } from "./environment-live-refresh";

type Handler = (message: { payload: unknown }) => void;

function fakeClient() {
  const handlers = new Map<string, Set<Handler>>();
  const client = {
    on(type: string, handler: Handler) {
      const set = handlers.get(type) ?? new Set();
      set.add(handler);
      handlers.set(type, set);
      return () => set.delete(handler);
    },
  };
  const emit = (type: string, payload: unknown) =>
    handlers.get(type)?.forEach((handler) => handler({ payload }));
  const count = () => [...handlers.values()].reduce((total, set) => total + set.size, 0);
  return { client: client as unknown as RefreshEventSource, emit, count };
}

describe("subscribeEnvironmentRefresh", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  const targets = { executorProfileId: "exec-1", agentProfileId: "agent-1" };

  it("reloads once after a burst of matching profile and secret events", () => {
    const { client, emit } = fakeClient();
    const reload = vi.fn();
    subscribeEnvironmentRefresh(client, targets, reload);
    emit("executor.profile.updated", { id: "exec-1" });
    emit("agent.profile.updated", { profile: { id: "agent-1" } });
    emit("secret.changed", { secret_id: "s1" });
    expect(reload).not.toHaveBeenCalled();
    vi.advanceTimersByTime(300);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("ignores events for other profiles", () => {
    const { client, emit } = fakeClient();
    const reload = vi.fn();
    subscribeEnvironmentRefresh(client, targets, reload);
    emit("executor.profile.updated", { id: "exec-2" });
    emit("agent.profile.deleted", { profile: { id: "agent-2" } });
    vi.advanceTimersByTime(300);
    expect(reload).not.toHaveBeenCalled();
  });

  it("unsubscribes and cancels a pending reload", () => {
    const { client, emit, count } = fakeClient();
    const reload = vi.fn();
    const stop = subscribeEnvironmentRefresh(client, targets, reload);
    emit("secret.changed", { secret_id: "s1" });
    stop();
    vi.advanceTimersByTime(300);
    expect(reload).not.toHaveBeenCalled();
    expect(count()).toBe(0);
  });
});
