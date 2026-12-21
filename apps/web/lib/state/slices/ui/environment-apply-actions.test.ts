import { describe, expect, it } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";
import {
  buildEnvironmentApplyActions,
  isEnvironmentApplyPending,
  type EnvironmentApplySlice,
} from "./environment-apply-actions";

function makeStore() {
  return create<EnvironmentApplySlice>()(
    immer((set) => ({
      environmentApplyPending: {},
      environmentFreshnessBySession: {},
      ...buildEnvironmentApplyActions(set),
    })),
  );
}

describe("environment freshness state", () => {
  it("keeps the saved-change signal session-scoped until a verified response clears it", () => {
    const store = makeStore();
    store.getState().markEnvironmentApplyPending("s-1", "env-1");
    expect(store.getState().environmentApplyPending["s-1"]).toEqual({ taskEnvironmentId: "env-1" });

    store.getState().clearEnvironmentApplyPending("s-1");
    expect(store.getState().environmentApplyPending["s-1"]).toBeUndefined();
  });

  it("ignores a save without an environment because the next launch reads current settings", () => {
    const store = makeStore();
    store.getState().markEnvironmentApplyPending("s-1", null);
    expect(store.getState().environmentApplyPending["s-1"]).toBeUndefined();
  });

  it("drops every saved-change signal of a reset environment", () => {
    const store = makeStore();
    store.getState().markEnvironmentApplyPending("s-1", "env-1");
    store.getState().markEnvironmentApplyPending("s-2", "env-1");
    store.getState().markEnvironmentApplyPending("s-3", "env-2");

    store.getState().clearTaskEnvironmentApplyPending("env-1");

    expect(Object.keys(store.getState().environmentApplyPending)).toEqual(["s-3"]);
  });

  it("publishes one query result for chat and Environment to read", () => {
    const store = makeStore();
    const pending = {
      status: "ready" as const,
      environment: true,
      recorded: true,
      untracked: false,
      keys: [{ key: "API_URL", change: "changed" as const }],
      identity: "env-1:execution-1",
      lastKnownPending: true,
    };
    store.getState().setEnvironmentFreshness("s-1", pending);

    expect(store.getState().environmentFreshnessBySession["s-1"]).toEqual(pending);
  });

  it("matches the local saved-change signal only to its original environment", () => {
    const entry = { taskEnvironmentId: "env-1" };
    expect(isEnvironmentApplyPending(entry, "env-1", true)).toBe(true);
    expect(isEnvironmentApplyPending(entry, "env-2", true)).toBe(false);
    expect(isEnvironmentApplyPending(entry, "env-1", false)).toBe(false);
    expect(isEnvironmentApplyPending(undefined, "env-1", true)).toBe(false);
  });
});
