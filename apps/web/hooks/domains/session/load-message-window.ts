import { captureActiveTurnWindowObservation } from "@/lib/state/slices/session/turn-actions";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { listTaskSessionMessages } from "@/lib/api/domains/session-api";
import { currentTimeline } from "./use-session-timeline";
import type { Message } from "@/lib/types/http";
import {
  compareMessageTimestamps,
  isIncomingMessageAtLeastAsFresh,
} from "@/lib/state/slices/session/message-timestamp";

export type LoadMessageWindowResult =
  | { kind: "merged"; merged: true; current: true; targetFound: true }
  | { kind: "deleted-target"; merged: false; current: true; targetFound: false }
  | { kind: "stale"; merged: false; current: false; targetFound: false };

type SessionStore = StoreApi<AppState>;
/** Compares message IDs using deterministic code-unit ordering. */
function compareMessageIDs(left: Message, right: Message) {
  if (left.id < right.id) return -1;
  if (left.id > right.id) return 1;
  return 0;
}
/** Merges an around-window response without regressing newer transcript rows. */
function mergeWindowRows(existing: Message[], window: Message[]): Message[] {
  const byID = new Map(existing.map((message) => [message.id, message]));
  for (const message of window) {
    const current = byID.get(message.id);
    if (!current || isIncomingMessageAtLeastAsFresh(current, message)) {
      byID.set(message.id, message);
    } else if (current.prompt_index === undefined && message.prompt_index !== undefined) {
      byID.set(message.id, { ...current, prompt_index: message.prompt_index });
    }
  }
  return [...byID.values()].sort((left, right) => {
    const timeDelta = compareMessageTimestamps(left.created_at, right.created_at);
    return timeDelta !== null && timeDelta !== 0 ? timeDelta : compareMessageIDs(left, right);
  });
}

/** Fetches and merges the window containing a scroll target without changing transcript pagination. */
export async function loadMessageWindowAround(
  sessionId: string,
  targetMessageId: string,
  guard: () => boolean,
  store: SessionStore,
): Promise<LoadMessageWindowResult> {
  const view = currentTimeline(store, sessionId);
  if (view) {
    const path = await view.around(targetMessageId, guard);
    if (!guard()) return { kind: "stale", merged: false, current: false, targetFound: false };
    if (!path?.includes(targetMessageId))
      return { kind: "deleted-target", merged: false, current: true, targetFound: false };
    return { kind: "merged", merged: true, current: true, targetFound: true };
  }
  const turnWindowObservation = captureActiveTurnWindowObservation(store.getState(), sessionId);
  const turnHydrationEpoch = turnWindowObservation.reconcileEpoch;
  const response = await listTaskSessionMessages(sessionId, {
    around: targetMessageId,
    limit: 100,
    sort: "desc",
    include_turns: true,
  });
  if (!guard()) return { kind: "stale", merged: false, current: false, targetFound: false };
  const window = (response.messages ?? []).filter((message) => message.session_id === sessionId);
  if (!window.some((message) => message.id === targetMessageId)) {
    return { kind: "deleted-target", merged: false, current: true, targetFound: false };
  }
  const existing = store.getState().messages.bySession[sessionId] ?? [];
  store.getState().mergeMessages(sessionId, mergeWindowRows(existing, window));
  if (response.turn_coverage) {
    store
      .getState()
      .mergeTurnsWindow(
        sessionId,
        response.turns ?? [],
        response.turn_coverage,
        turnHydrationEpoch,
        turnWindowObservation,
      );
  }
  return { kind: "merged", merged: true, current: true, targetFound: true };
}
