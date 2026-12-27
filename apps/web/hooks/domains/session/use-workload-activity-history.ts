import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { listTaskSessionMessages } from "@/lib/api/domains/session-api";
import {
  compareMessageTimestamps,
  isIncomingMessageAtLeastAsFresh,
} from "@/lib/state/slices/session/message-timestamp";
import type { ListMessagesResponse, Message } from "@/lib/types/http";
import { getWebSocketClient } from "@/lib/ws/connection";
import { messageFromSessionPayload } from "@/lib/ws/handlers/messages";

const PAGE_SIZE = 50;
const EMPTY: Message[] = [];

type HistoryWindow = { messages: Message[]; before?: string; newest?: string };
type HistoryRead = {
  window?: HistoryWindow;
  loading: boolean;
  failed?: { before?: string };
};

function appendFreshMessages(rows: Map<string, Message>, messages: Message[]) {
  for (const message of messages) {
    const stored = rows.get(message.id);
    if (!stored || isIncomingMessageAtLeastAsFresh(stored, message)) rows.set(message.id, message);
  }
}

function mergeMessages(...lists: Message[][]) {
  const rows = new Map<string, Message>();
  for (const messages of lists) appendFreshMessages(rows, messages);
  return [...rows.values()].sort(
    (a, b) => compareMessageTimestamps(a.created_at, b.created_at) || a.id.localeCompare(b.id),
  );
}

function mergePage(
  previous: HistoryWindow | undefined,
  page: ListMessagesResponse,
  before?: string,
) {
  const next = page.has_more && page.cursor && page.cursor !== before ? page.cursor : undefined;
  if (previous && before) {
    return { ...previous, before: next, messages: mergeMessages(previous.messages, page.messages) };
  }
  if (previous?.newest && page.messages.some((message) => message.id === previous.newest)) {
    return {
      ...previous,
      newest: page.messages[0]?.id,
      messages: mergeMessages(previous.messages, page.messages),
    };
  }
  return { before: next, newest: page.messages[0]?.id, messages: page.messages };
}

function useActivityPages(sessionId: string) {
  const connected = useAppStore((state) => state.connection.status === "connected");
  const request = useRef<AbortController | null>(null);
  const [history, setHistory] = useState<HistoryRead>({ loading: true });
  const read = useCallback(
    async (before?: string) => {
      if (request.current) return false;
      const controller = new AbortController();
      request.current = controller;
      const { signal } = controller;
      setHistory((state) => ({ window: state.window, loading: true }));
      try {
        const page = await listTaskSessionMessages(
          sessionId,
          { before, limit: PAGE_SIZE, sort: "desc" },
          { cache: "no-store", init: { signal } },
        );
        if (!signal.aborted) {
          setHistory((state) => ({
            window: mergePage(state.window, page, before),
            loading: false,
          }));
        }
        return !signal.aborted;
      } catch {
        if (!signal.aborted) {
          setHistory((state) => ({ window: state.window, loading: false, failed: { before } }));
        }
        return false;
      } finally {
        if (request.current === controller) request.current = null;
      }
    },
    [sessionId],
  );

  useEffect(() => {
    const client = getWebSocketClient();
    if (!connected || !client) return;
    const subscription = client.subscribeSessionWithReady(sessionId);
    let active = true;
    const abortRead = () => {
      request.current?.abort();
      request.current = null;
    };
    const stopRecovery = client.registerCoreSessionRecovery(sessionId, async () => {
      const ready = await subscription.ready.then(
        () => true,
        () => false,
      );
      if (active && ready) {
        abortRead();
        await read();
      }
      // The detail owns its read errors and can retry them after session delivery resumes.
      return true;
    });
    void subscription.ready.then(
      () => {
        if (active) void read();
      },
      () => {
        if (active) setHistory((state) => ({ window: state.window, loading: false, failed: {} }));
      },
    );
    return () => {
      active = false;
      stopRecovery();
      subscription.unsubscribe();
      abortRead();
    };
  }, [connected, read, sessionId]);

  return { history, read };
}

function useActivityUpdates(sessionId: string) {
  const connected = useAppStore((state) => state.connection.status === "connected");
  const [updates, setUpdates] = useState<Message[]>(EMPTY);
  useEffect(() => {
    if (!connected) return;
    // The raw cache can discard updates for rows it has never loaded.
    return getWebSocketClient()?.on("session.message.updated", ({ payload }) => {
      if (payload.session_id === sessionId && payload.metadata?.parent_tool_call_id) {
        setUpdates((rows) => mergeMessages(rows, [messageFromSessionPayload(payload)]));
      }
    });
  }, [connected, sessionId]);
  return updates;
}

/** A job's persisted pages are local. Only the session's live cache is shared with chat. */
export function useWorkloadActivityHistory(sessionId: string, sourceCallId: string) {
  const updates = useActivityUpdates(sessionId);
  const { history, read } = useActivityPages(sessionId);
  const live = useAppStore((state) => state.messages.bySession[sessionId] ?? EMPTY);
  const deleted = useAppStore((state) => state.messagePrompts.deletedIdsBySession[sessionId]);
  const persisted = history.window?.messages ?? EMPTY;
  const messages = useMemo(
    () => mergeMessages(persisted, live, updates).filter((message) => !deleted?.[message.id]),
    [persisted, live, updates, deleted],
  );
  const sourceCardLoaded = persisted.some(
    (message) => message.metadata?.tool_call_id === sourceCallId,
  );

  return {
    messages,
    sourceCardLoaded,
    hasOlder: Boolean(history.window?.before),
    loading: history.loading,
    failed: Boolean(history.failed),
    loadOlder: () => void read(history.window?.before),
    retry: () => {
      const before = history.failed?.before;
      const recovery = before
        ? undefined
        : getWebSocketClient()?.retryCoreSessionRecovery(sessionId);
      void (recovery ?? read(before));
    },
  };
}
