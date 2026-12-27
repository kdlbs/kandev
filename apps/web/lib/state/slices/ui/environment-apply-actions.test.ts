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
    const entry = { taskEnvironmentId: "env-1", agentExecutionId: "execution-1" };
    store.getState().markEnvironmentApplyPending("s-1", entry);
    expect(store.getState().environmentApplyPending["s-1"]).toEqual(entry);

    store.getState().clearEnvironmentApplyPending("s-1");
    expect(store.getState().environmentApplyPending["s-1"]).toBeUndefined();
  });

  it("publishes one query result for chat and Environment to read", () => {
    const store = makeStore();
    const pending = {
      status: "ready" as const,
      environment: true,
      recorded: true,
      keys: [{ key: "API_URL", change: "changed" as const }],
      identity: "env-1:execution-1",
      lastKnownPending: true,
    };
    store.getState().setEnvironmentFreshness("s-1", pending);

    expect(store.getState().environmentFreshnessBySession["s-1"]).toEqual(pending);
  });

  it("matches the local saved-change signal only to its original environment and execution", () => {
    const entry = { taskEnvironmentId: "env-1", agentExecutionId: "execution-1" };
    expect(isEnvironmentApplyPending(entry, entry, true)).toBe(true);
    expect(isEnvironmentApplyPending(entry, { ...entry, taskEnvironmentId: "env-2" }, true)).toBe(
      false,
    );
    expect(
      isEnvironmentApplyPending(entry, { ...entry, agentExecutionId: "execution-2" }, true),
    ).toBe(false);
    expect(isEnvironmentApplyPending(entry, entry, false)).toBe(false);
    expect(isEnvironmentApplyPending(undefined, entry, true)).toBe(false);
  });
});
