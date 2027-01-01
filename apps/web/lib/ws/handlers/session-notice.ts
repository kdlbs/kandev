import type { StoreApi } from "zustand";
import { mergeSessionNotices } from "@/lib/session-notices";
import type { AppState } from "@/lib/state/store";
import type { WsHandlers } from "@/lib/ws/handlers/types";

export function registerSessionNoticeHandlers(store: StoreApi<AppState>): WsHandlers {
  return {
    "session.notice_changed": ({ payload }) => {
      if (!payload?.session_id || !payload.notice?.key) return;
      const state = store.getState();
      const session = state.taskSessions.items[payload.session_id];
      if (!session || session.task_id !== payload.task_id) return;
      const notices = mergeSessionNotices(session.session_notices, [payload.notice]);
      if (notices === session.session_notices) return;
      state.setTaskSession({ ...session, session_notices: notices });
    },
  };
}
