import { describe, it, expect } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";
import { applySessionEnvironmentReset, createSessionRuntimeSlice } from "./session-runtime-slice";
import type { SessionRuntimeSlice } from "./types";
import { syncEnvironmentMapping } from "@/lib/state/slices/session/session-environment-sync";

function makeStore() {
  return create<SessionRuntimeSlice>()(immer<SessionRuntimeSlice>(createSessionRuntimeSlice));
}

const SESSION_ID = "session-1";
const OLD_ENV = "env-old";
const NEW_ENV = "env-new";

function resetStore() {
  const store = makeStore();
  store.getState().registerSessionEnvironment(SESSION_ID, OLD_ENV);
  store.getState().appendShellOutput(SESSION_ID, "old shell");
  store.setState((draft) => applySessionEnvironmentReset(draft, SESSION_ID, OLD_ENV));
  return store;
}

describe("applySessionEnvironmentReset", () => {
  it("unmaps the session, records the reset, and drops the old environment's buffers", () => {
    const state = resetStore().getState();

    expect(state.environmentIdBySessionId[SESSION_ID]).toBeUndefined();
    expect(state.environmentResetBySessionId[SESSION_ID]).toBe(OLD_ENV);
    expect(state.shell.outputs[OLD_ENV]).toBeUndefined();
  });

  it("ignores a reset of an environment the session no longer uses", () => {
    const store = makeStore();
    store.getState().registerSessionEnvironment(SESSION_ID, NEW_ENV);

    store.setState((draft) => applySessionEnvironmentReset(draft, SESSION_ID, OLD_ENV));

    expect(store.getState().environmentIdBySessionId[SESSION_ID]).toBe(NEW_ENV);
    expect(store.getState().environmentResetBySessionId[SESSION_ID]).toBeUndefined();
  });

  it("refuses a late mapping back to the reset environment", () => {
    const store = resetStore();

    store.getState().registerSessionEnvironment(SESSION_ID, OLD_ENV);
    store.setState((draft) => syncEnvironmentMapping(draft, SESSION_ID, OLD_ENV));

    expect(store.getState().environmentIdBySessionId[SESSION_ID]).toBeUndefined();
    expect(store.getState().environmentResetBySessionId[SESSION_ID]).toBe(OLD_ENV);
  });

  it("clears the reset once the session maps to its new environment", () => {
    const store = resetStore();

    store.setState((draft) => syncEnvironmentMapping(draft, SESSION_ID, NEW_ENV));

    expect(store.getState().environmentIdBySessionId[SESSION_ID]).toBe(NEW_ENV);
    expect(store.getState().environmentResetBySessionId[SESSION_ID]).toBeUndefined();
  });
});
