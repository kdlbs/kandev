import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { WsHandlers } from "@/lib/ws/handlers/types";
import { currentAgentExecutionId } from "@/lib/state/task-environment-freshness";

/** Records reload progress for the session's current agent execution only. */
export function registerSessionEnvironmentReloadHandlers(store: StoreApi<AppState>): WsHandlers {
  return {
    "session.environment_reload": ({ payload }) => {
      if (!payload?.session_id || !payload.agent_execution_id) return;
      const state = store.getState();
      const session = state.taskSessions.items[payload.session_id];
      if (!session || session.task_id !== payload.task_id) return;
      const executionId = currentAgentExecutionId(state, payload.session_id);
      if (executionId && executionId !== payload.agent_execution_id) return;
      state.setEnvironmentReload(payload.session_id, {
        state: payload.state,
        executionId: payload.agent_execution_id,
        ...(payload.code ? { code: payload.code } : {}),
        ...(payload.key ? { key: payload.key } : {}),
      });
    },
  };
}
