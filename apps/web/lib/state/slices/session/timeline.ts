import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { Message } from "@/lib/types/http";
import type { MessagesState } from "./types";
import type { SessionTimelineState, TimelineWindow } from "@/lib/types/session-timeline";
import { compareMessageTimestamps } from "./message-timestamp";

function uniqueMessages(messages: Message[]) {
  return Array.from(new Map(messages.map((m) => [m.id, m])).values()).sort(
    (a, b) => compareMessageTimestamps(a.created_at, b.created_at) || a.id.localeCompare(b.id),
  );
}

export function timelineState(window: TimelineWindow, loadingOlder = false): SessionTimelineState {
  const visible = window.rows.flatMap((row) => (row.type === "message" ? [row.message] : []));
  const messages = uniqueMessages([...visible, ...window.pending_actions]);
  return {
    ...window,
    loadingOlder,
    messages,
    readerMessages: uniqueMessages([...Object.values(window.context), ...messages]),
  };
}

export function timelineMessages(messages: MessagesState, sessionId: string) {
  return messages.timelineBySession?.[sessionId]?.readerMessages ?? messages.bySession[sessionId];
}

export function timelineWindowMessages(messages: MessagesState, sessionId: string) {
  return messages.timelineBySession?.[sessionId]?.messages ?? messages.bySession[sessionId];
}

const pendingReaders = new WeakMap<MessagesState, Record<string, Message[] | undefined>>();

// A raw WS addition can predate the first authoritative pending-action read.
// Every task indicator selects this, so it is computed once per message state.
export function pendingReaderMessages(messages: MessagesState) {
  const cached = pendingReaders.get(messages);
  if (cached) return cached;
  const result: Record<string, Message[] | undefined> = { ...messages.bySession };
  for (const [id, meta] of Object.entries(messages.metaBySession ?? {})) {
    if (!meta.historyInitialized) delete result[id];
  }
  for (const [id, view] of Object.entries(messages.timelineBySession ?? {})) {
    if (!view.inactive) result[id] = view.pending_actions;
  }
  pendingReaders.set(messages, result);
  return result;
}

type Listener = {
  changed: (message: Message) => void;
  removed: (id: string) => void;
  settled: () => void;
};
const listeners = new WeakMap<StoreApi<AppState>, Map<string, Listener>>();

export function observeTimeline(store: StoreApi<AppState>, sid: string, listener: Listener) {
  const views = listeners.get(store) ?? new Map<string, Listener>();
  listeners.set(store, views);
  views.set(sid, listener);
  return () => {
    if (views.get(sid) === listener) views.delete(sid);
  };
}

export function timelineListener(store: StoreApi<AppState>, sid: string) {
  return listeners.get(store)?.get(sid);
}
