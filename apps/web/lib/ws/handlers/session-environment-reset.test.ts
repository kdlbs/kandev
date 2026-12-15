import { describe, expect, it } from "vitest";
import { createAppStore } from "@/lib/state/store";
import type { BackendMessageMap } from "@/lib/types/backend";
import { registerWsHandlers } from "@/lib/ws/router";
import { registerSessionEnvironmentResetHandlers } from "./session-environment-reset";

const ACTION = "session.environment.reset";

function resetMessage(sessionIds: string[]): BackendMessageMap[typeof ACTION] {
  return {
    type: "notification",
    action: ACTION,
    payload: { task_id: "task-1", environment_id: "env-1", session_ids: sessionIds },
  };
}

describe("session environment reset handler", () => {
  it("marks every named session as reset", () => {
    const store = createAppStore();
    store.getState().registerSessionEnvironment("session-1", "env-1");
    store.getState().registerSessionEnvironment("session-2", "env-1");
    const registered = registerWsHandlers(store).handlers as Record<string, unknown>;
    expect(registered[ACTION]).toEqual(expect.any(Function));

    registerSessionEnvironmentResetHandlers(store)[ACTION]!(
      resetMessage(["session-1", "session-2"]),
    );

    expect(store.getState().environmentResetBySessionId).toEqual({
      "session-1": "env-1",
      "session-2": "env-1",
    });
    expect(store.getState().environmentIdBySessionId).toEqual({});
  });
});
