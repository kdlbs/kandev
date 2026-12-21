import type { StoreApi } from "zustand";
import { createDebugLogger } from "@/lib/debug/log";
import { isTerminalToolCallStatus } from "@/lib/utils/tool-call-status";
import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";
import type { AppState } from "@/lib/state/store";
import type { WsHandlers } from "@/lib/ws/handlers/types";
import { agentProfileId, sessionId, taskId } from "@/lib/types/http";
import { maybeEmitEmptyTurnNotice } from "@/lib/ws/handlers/empty-turn-notice";
import type { MessageUpdateScheduler } from "@/lib/ws/handlers/messages";

const debug = createDebugLogger("session:turns");

function markQuickChatTurnUnseen(
  store: StoreApi<AppState>,
  sessionId: string,
  completedAt: string | undefined,
  wasCompleted: boolean,
) {
  const quickChat = store.getState().quickChat;
  const session = quickChat.sessions.find((item) => item.sessionId === sessionId);
  if (!session || quickChat.isOpen || wasCompleted) return;
  if (!completedAt || store.getState().recordQuickChatSettled(sessionId, completedAt)) {
    store.getState().markQuickChatUnseenIdle(sessionId, session.workspaceId);
  }
}

function hasActiveDetachedBackgroundWork(metadata: Record<string, unknown> | undefined): boolean {
  if (metadata?.status === "unknown") return false;
  const normalized = metadata?.normalized;
  if (!normalized || typeof normalized !== "object") return false;
  const backgroundWork = (normalized as { background_work?: unknown }).background_work;
  if (!backgroundWork || typeof backgroundWork !== "object") return false;
  const work = backgroundWork as { detached?: unknown; ended?: unknown };
  return work.detached === true && work.ended !== true;
}

function activeDetachedBackgroundCardIds(
  messages: AppState["messages"]["bySession"][string],
): Set<string> {
  const ids = new Set<string>();
  for (const message of messages) {
    const metadata = message.metadata as Record<string, unknown> | undefined;
    if (!hasActiveDetachedBackgroundWork(metadata)) continue;
    const toolCallId = metadata?.tool_call_id;
    if (typeof toolCallId === "string" && toolCallId) ids.add(toolCallId);
  }
  return ids;
}

/** Marks in-flight foreground tool-call messages complete when a turn completes. */
function completePendingToolCalls(store: StoreApi<AppState>, sessionId: string): void {
  const messages = store.getState().messages.bySession[sessionId];
  if (!messages) return;
  const activeDetachedCardIds = activeDetachedBackgroundCardIds(messages);

  for (const message of messages) {
    if (message.type === "permission_request") continue;
    const metadata = message.metadata as Record<string, unknown> | undefined;
    if (metadata?.status === "unknown") continue;
    if (hasActiveDetachedBackgroundWork(metadata)) continue;
    const parentToolCallId = metadata?.parent_tool_call_id;
    if (typeof parentToolCallId === "string" && activeDetachedCardIds.has(parentToolCallId))
      continue;
    if (metadata?.tool_call_id && !isTerminalToolCallStatus(String(metadata.status ?? ""))) {
      store.getState().updateMessage({
        ...message,
        metadata: { ...metadata, status: "complete" },
      });
    }
  }
}

/** Registers the session.turn.* WebSocket handlers (started/completed) against the store. */
export function registerTurnsHandlers(
  store: StoreApi<AppState>,
  messageScheduler?: Pick<MessageUpdateScheduler, "flush">,
): WsHandlers {
  return {
    "session.turn.started": (message) => {
      const payload = message.payload;
      if (!payload.session_id) {
        return;
      }
      debug("turn.started", {
        sessionId: payload.session_id,
        task_id: payload.task_id ?? "-",
        turnId: payload.id,
      });
      store.getState().addTurn({
        id: payload.id,
        session_id: sessionId(payload.session_id),
        task_id: taskId(payload.task_id),
        started_at: payload.started_at,
        completed_at: payload.completed_at,
        execution_profile_id: payload.execution_profile_id
          ? agentProfileId(payload.execution_profile_id)
          : undefined,
        route_generation: payload.route_generation,
        metadata: payload.metadata,
        created_at: payload.created_at,
        updated_at: payload.updated_at,
      });
      // Track this as the active turn for the session — unless the turn
      // STARTED at/before the session's settled boundary (source adoption,
      // settled-session clear). An authoritative boundary retired every turn
      // that predates it, even ones this client had not seen yet; a delayed
      // delivery of an old start must not resurrect the marker. A malformed
      // started_at is stale data and is not marked either.
      const boundary = parseTurnTimestamp(
        store.getState().turns.settledBoundaryBySession[payload.session_id],
      );
      const started = parseTurnTimestamp(payload.started_at);
      if (started !== null && (boundary === null || started > boundary)) {
        store.getState().setActiveTurn(payload.session_id, payload.id);
      }
    },
    "session.turn.completed": (message) => {
      const payload = message.payload;
      if (!payload.session_id || !payload.id) {
        return;
      }
      const wasCompleted = store
        .getState()
        .turns.bySession[
          payload.session_id
        ]?.some((turn) => turn.id === payload.id && Boolean(turn.completed_at));
      messageScheduler?.flush();
      debug("turn.completed", {
        sessionId: payload.session_id,
        task_id: payload.task_id ?? "-",
        turnId: payload.id,
        completedAt: payload.completed_at ?? "-",
      });
      store.getState().addTurn({
        id: payload.id,
        session_id: sessionId(payload.session_id),
        task_id: taskId(payload.task_id),
        started_at: payload.started_at,
        completed_at: payload.completed_at || new Date().toISOString(),
        execution_profile_id: payload.execution_profile_id
          ? agentProfileId(payload.execution_profile_id)
          : undefined,
        route_generation: payload.route_generation,
        metadata: payload.metadata,
        created_at: payload.created_at,
        updated_at: payload.updated_at,
      });
      store
        .getState()
        .completeTurn(
          payload.session_id,
          payload.id,
          payload.completed_at || new Date().toISOString(),
          payload.metadata,
          payload.updated_at,
        );
      markQuickChatTurnUnseen(store, payload.session_id, payload.completed_at, wasCompleted);
      // Surface a notice when the turn finished with no agent output.
      maybeEmitEmptyTurnNotice(store, payload);

      // Safety net: mark in-flight foreground tool calls "complete" when their turn
      // ends. Active detached background-work cards keep their provider-tracked
      // status, and permission_request messages keep the user's decision status.
      completePendingToolCalls(store, payload.session_id);
    },
  };
}
