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
      environmentApplyDismissed: {},
      ...buildEnvironmentApplyActions(set),
    })),
  );
}

describe("environment apply notice state", () => {
  it("records the environment identity at save time and clears on dismiss", () => {
    const store = makeStore();
    store.getState().markEnvironmentApplyPending("s-1", "env-1");
    expect(store.getState().environmentApplyPending["s-1"]).toEqual({ taskEnvironmentId: "env-1" });

    store.getState().dismissEnvironmentApplyPending("s-1");
    expect(store.getState().environmentApplyPending["s-1"]).toBeUndefined();
  });

  it("is pending only while the session is active in the recorded environment", () => {
    const entry = { taskEnvironmentId: "env-1" };
    expect(isEnvironmentApplyPending(entry, "env-1", true)).toBe(true);
    expect(isEnvironmentApplyPending(entry, "env-2", true)).toBe(false);
    expect(isEnvironmentApplyPending(entry, "env-1", false)).toBe(false);
    expect(isEnvironmentApplyPending(undefined, "env-1", true)).toBe(false);
  });

  it("remembers the dismissed reset-needed key list per session", () => {
    const store = makeStore();
    store.getState().dismissEnvironmentApplyKeys("s-1", "API_URL:changed");
    expect(store.getState().environmentApplyDismissed).toEqual({ "s-1": "API_URL:changed" });
  });

  it("forgets a dismissed key list so a later change shows the notice again", () => {
    const store = makeStore();
    store.getState().dismissEnvironmentApplyKeys("s-1", "API_URL:changed");
    store.getState().clearEnvironmentApplyDismissal("s-1");
    expect(store.getState().environmentApplyDismissed["s-1"]).toBeUndefined();
  });
});
