import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  environmentReloadKey,
  subscribeEnvironmentRefresh,
  type RefreshEventSource,
} from "./environment-live-refresh";

type Handler = (message: { payload: unknown }) => void;

const SECRET_EVENT = "secret.changed";
const WORKSPACE_ID = "workspace-1";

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

  const targets = {
    executorProfileId: "exec-1",
    agentProfileId: "agent-1",
    workspaceId: WORKSPACE_ID,
    repositoryIds: ["repo-1"],
  };

  it("reloads once after a burst of matching profile and secret events", () => {
    const { client, emit } = fakeClient();
    const reload = vi.fn();
    subscribeEnvironmentRefresh(client, targets, reload);
    emit("executor.profile.updated", { id: "exec-1" });
    emit("agent.profile.updated", { profile: { id: "agent-1" } });
    emit(SECRET_EVENT, { workspace_id: WORKSPACE_ID });
    emit(SECRET_EVENT, {});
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

  it("reloads for the profile a dynamic profile selected", () => {
    const { client, emit } = fakeClient();
    const reload = vi.fn();
    subscribeEnvironmentRefresh(client, { ...targets, executionProfileId: "selected" }, reload);
    emit("agent.profile.updated", { profile: { id: "selected" } });
    vi.advanceTimersByTime(300);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("unsubscribes and cancels a pending reload", () => {
    const { client, emit, count } = fakeClient();
    const reload = vi.fn();
    const stop = subscribeEnvironmentRefresh(client, targets, reload);
    emit(SECRET_EVENT, {});
    stop();
    vi.advanceTimersByTime(300);
    expect(reload).not.toHaveBeenCalled();
    expect(count()).toBe(0);
  });

  it("refreshes only for binding updates on an attached repository", () => {
    const { client, emit } = fakeClient();
    const reload = vi.fn();
    subscribeEnvironmentRefresh(client, targets, reload);

    emit("repository.updated", { id: "repo-other", workspace_id: WORKSPACE_ID });
    emit("repository.updated", { id: "repo-1", workspace_id: "workspace-other" });
    expect(reload).not.toHaveBeenCalled();

    emit("repository.updated", { id: "repo-1", workspace_id: WORKSPACE_ID });
    vi.advanceTimersByTime(300);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("ignores shared secret changes for another workspace", () => {
    const { client, emit } = fakeClient();
    const reload = vi.fn();
    subscribeEnvironmentRefresh(client, targets, reload);

    emit(SECRET_EVENT, { workspace_id: "workspace-other" });
    vi.advanceTimersByTime(300);
    expect(reload).not.toHaveBeenCalled();
  });

  it("reloads on a workspace-only matching signal and on an owner-routed empty payload", () => {
    const { client, emit } = fakeClient();
    const reload = vi.fn();
    subscribeEnvironmentRefresh(client, targets, reload);

    emit(SECRET_EVENT, { workspace_id: WORKSPACE_ID });
    vi.advanceTimersByTime(300);
    expect(reload).toHaveBeenCalledTimes(1);

    emit(SECRET_EVENT, {});
    vi.advanceTimersByTime(300);
    expect(reload).toHaveBeenCalledTimes(2);
  });

  it("ignores malformed secret payloads", () => {
    const { client, emit } = fakeClient();
    const reload = vi.fn();
    subscribeEnvironmentRefresh(client, targets, reload);

    emit(SECRET_EVENT, null);
    emit(SECRET_EVENT, WORKSPACE_ID);
    emit(SECRET_EVENT, []);
    emit(SECRET_EVENT, { workspace_id: 7 });
    emit(SECRET_EVENT, { workspace_id: "" });
    emit(SECRET_EVENT, { workspace_id: WORKSPACE_ID, extra: true });
    emit(SECRET_EVENT, { secret_id: "legacy" });
    vi.advanceTimersByTime(300);
    expect(reload).not.toHaveBeenCalled();
  });
});

describe("environmentReloadKey", () => {
  const idle = { sessionState: "WAITING_FOR_INPUT", taskEnvironmentId: "env-1" };

  it("changes with the session state and the environment identity", () => {
    const base = environmentReloadKey(idle);
    expect(environmentReloadKey({ ...idle, sessionState: "RUNNING" })).not.toBe(base);
    expect(environmentReloadKey({ ...idle, taskEnvironmentId: "env-2" })).not.toBe(base);
  });
});
