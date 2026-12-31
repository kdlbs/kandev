import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type Dispatch,
  type MutableRefObject,
  type SetStateAction,
} from "react";
import { useAppStore } from "@/components/state-provider";
import { ApiError } from "@/lib/api/client";
import { listSubagentMessages } from "@/lib/api/domains/subagent-api";
import type { Message } from "@/lib/types/http";
import { getWebSocketClient } from "@/lib/ws/connection";
import { messageFromSessionPayload } from "@/lib/ws/handlers/messages";
import { mergeMessageLists, mergeSessionChildMessages } from "@/lib/subagents/subagent-messages";

export const SUBAGENT_MESSAGES_PAGE_SIZE = 50;
const EMPTY_MESSAGES: Message[] = [];

type SubagentMessagesState = {
  key: string;
  card: Message | null;
  loaded: Message[];
  hasMore: boolean;
  cursor: string | null;
  isLoading: boolean;
  isLoadingOlder: boolean;
  failedRequest: "newest" | "older" | null;
  notFound: boolean;
};

type RosterPage = Awaited<ReturnType<typeof listSubagentMessages>>;
type StateSetter = Dispatch<SetStateAction<SubagentMessagesState>>;
type LatestRef<T> = MutableRefObject<T>;

function messagesKey(sessionId: string | null, callId: string | null): string {
  if (!sessionId || !callId) return "";
  return `${sessionId}\u0000${callId}`;
}

function initialState(key: string): SubagentMessagesState {
  return {
    key,
    card: null,
    loaded: [],
    hasMore: false,
    cursor: null,
    isLoading: Boolean(key),
    isLoadingOlder: false,
    failedRequest: null,
    notFound: false,
  };
}

function oldestMessageId(messages: readonly Message[]): string | null {
  return messages[0]?.id ?? null;
}

function newerCard(previous: Message | null, incoming: Message | null | undefined) {
  if (!previous || !incoming) return incoming ?? previous;
  return mergeMessageLists([previous], [incoming])[0];
}

function applyNewestPage(
  previous: SubagentMessagesState,
  targetKey: string,
  response: RosterPage,
): SubagentMessagesState {
  if (previous.key !== targetKey) return previous;
  const merged = mergeMessageLists(previous.loaded, response.messages ?? []);
  return {
    ...previous,
    card: newerCard(previous.card, response.card),
    loaded: merged,
    hasMore: Boolean(response.has_more),
    cursor: response.cursor || oldestMessageId(merged) || previous.cursor,
    isLoading: false,
    failedRequest: null,
    notFound: false,
  };
}

function applyOlderPage(
  previous: SubagentMessagesState,
  targetKey: string,
  response: RosterPage,
): SubagentMessagesState {
  if (previous.key !== targetKey) return previous;
  const merged = mergeMessageLists(previous.loaded, response.messages ?? []);
  return {
    ...previous,
    card: newerCard(previous.card, response.card),
    loaded: merged,
    hasMore: Boolean(response.has_more),
    cursor: response.cursor || oldestMessageId(merged) || previous.cursor,
    isLoadingOlder: false,
    failedRequest: null,
  };
}

function useNewestPageRequest({
  key,
  sessionId,
  callId,
  setState,
  mountedRef,
}: {
  key: string;
  sessionId: string | null;
  callId: string | null;
  setState: StateSetter;
  mountedRef: LatestRef<boolean>;
}) {
  const tokenRef = useRef(0);
  const fetchNewest = useCallback(
    async (targetKey: string, targetSession: string, targetCall: string, token: number) => {
      try {
        const response = await listSubagentMessages(targetSession, targetCall, {
          limit: SUBAGENT_MESSAGES_PAGE_SIZE,
        });
        if (!mountedRef.current || tokenRef.current !== token) return;
        setState((previous) => applyNewestPage(previous, targetKey, response));
      } catch (error) {
        if (!mountedRef.current || tokenRef.current !== token) return;
        const notFound = error instanceof ApiError && error.status === 404;
        setState((previous) =>
          previous.key === targetKey
            ? { ...previous, isLoading: false, failedRequest: "newest", notFound }
            : previous,
        );
      }
    },
    [mountedRef, setState],
  );

  useEffect(() => {
    if (!key || !sessionId || !callId) {
      tokenRef.current += 1;
      setState(initialState(""));
      return;
    }
    const token = ++tokenRef.current;
    setState(initialState(key));
    void fetchNewest(key, sessionId, callId, token);
    return () => {
      if (tokenRef.current === token) tokenRef.current += 1;
    };
  }, [callId, fetchNewest, key, sessionId, setState]);

  const reload = useCallback(async () => {
    if (!key || !sessionId || !callId) return;
    const token = ++tokenRef.current;
    setState((previous) => {
      if (previous.key !== key) return initialState(key);
      return { ...previous, failedRequest: null, isLoading: previous.loaded.length === 0 };
    });
    await fetchNewest(key, sessionId, callId, token);
  }, [callId, fetchNewest, key, sessionId, setState]);

  return { reload };
}

function useOlderPageRequest({
  key,
  sessionId,
  callId,
  stateRef,
  setState,
  mountedRef,
}: {
  key: string;
  sessionId: string | null;
  callId: string | null;
  stateRef: LatestRef<SubagentMessagesState>;
  setState: StateSetter;
  mountedRef: LatestRef<boolean>;
}) {
  const tokenRef = useRef(0);
  const flightRef = useRef<{ key: string; promise: Promise<void> } | null>(null);

  useEffect(() => {
    tokenRef.current += 1;
    flightRef.current = null;
    return () => {
      tokenRef.current += 1;
      flightRef.current = null;
    };
  }, [key]);

  const loadOlder = useCallback((): Promise<void> => {
    const snapshot = stateRef.current;
    if (
      !key ||
      !sessionId ||
      !callId ||
      snapshot.key !== key ||
      !snapshot.hasMore ||
      !snapshot.cursor
    ) {
      return Promise.resolve();
    }
    const existing = flightRef.current;
    if (existing?.key === key) return existing.promise;
    const before = snapshot.cursor;
    const token = ++tokenRef.current;
    setState((previous) =>
      previous.key === key ? { ...previous, isLoadingOlder: true, failedRequest: null } : previous,
    );
    const flight: { key: string; promise: Promise<void> } = {
      key,
      promise: Promise.resolve(),
    };
    flight.promise = (async () => {
      try {
        const response = await listSubagentMessages(sessionId, callId, {
          before,
          limit: SUBAGENT_MESSAGES_PAGE_SIZE,
        });
        if (!mountedRef.current || tokenRef.current !== token) return;
        setState((previous) => applyOlderPage(previous, key, response));
      } catch {
        if (!mountedRef.current || tokenRef.current !== token) return;
        setState((previous) =>
          previous.key === key
            ? { ...previous, isLoadingOlder: false, failedRequest: "older" }
            : previous,
        );
      } finally {
        if (flightRef.current === flight) flightRef.current = null;
      }
    })();
    flightRef.current = flight;
    return flight.promise;
  }, [callId, key, mountedRef, sessionId, setState, stateRef]);

  return { loadOlder };
}

/** Live messages sent while the socket was down are missing from the store. */
function useReloadAfterReconnect(reload: () => Promise<void>) {
  const connected = useAppStore((state) => state.connection.status === "connected");
  const wasDisconnectedRef = useRef(false);
  useEffect(() => {
    if (!connected) {
      wasDisconnectedRef.current = true;
      return;
    }
    if (!wasDisconnectedRef.current) return;
    wasDisconnectedRef.current = false;
    void reload();
  }, [connected, reload]);
}

/** Changes missed by the session stream reach this view only through a new read. */
function useReloadAfterRecovery(sessionId: string | null, reload: () => Promise<void>) {
  const connected = useAppStore((state) => state.connection.status === "connected");
  useEffect(() => {
    if (!connected || !sessionId) return;
    return getWebSocketClient()?.registerCoreSessionRecovery(sessionId, async () => {
      await reload();
      // This view shows its own read errors, so delivery can resume.
      return true;
    });
  }, [connected, reload, sessionId]);
}

/** The session store discards updates for messages it never loaded. */
function useLoadedMessageUpdates(
  key: string,
  sessionId: string | null,
  callId: string | null,
  setState: StateSetter,
) {
  const connected = useAppStore((state) => state.connection.status === "connected");
  useEffect(() => {
    if (!connected || !sessionId || !callId) return;
    return getWebSocketClient()?.on("session.message.updated", ({ payload }) => {
      if (payload.session_id !== sessionId) return;
      const isCard = payload.metadata?.tool_call_id === callId;
      if (!isCard && payload.metadata?.parent_tool_call_id !== callId) return;
      const update = messageFromSessionPayload(payload);
      setState((previous) => {
        if (previous.key !== key) return previous;
        if (!isCard) return { ...previous, loaded: mergeMessageLists(previous.loaded, [update]) };
        return { ...previous, card: newerCard(previous.card, update) };
      });
    });
  }, [callId, connected, key, sessionId, setState]);
}

export type UseSubagentMessagesResult = {
  card: Message | null;
  messages: Message[];
  hasMore: boolean;
  isLoading: boolean;
  isLoadingOlder: boolean;
  loadError: boolean;
  /** The session holds no launch with this call ID. */
  notFound: boolean;
  loadOlder: () => Promise<void>;
  reload: () => Promise<void>;
  /** Repeats the request that failed. */
  retry: () => Promise<void>;
};

export function useSubagentMessages(
  sessionId: string | null,
  callId: string | null,
): UseSubagentMessagesResult {
  const liveMessages = useAppStore((state) =>
    sessionId ? (state.messages.bySession[sessionId] ?? EMPTY_MESSAGES) : EMPTY_MESSAGES,
  );
  const key = messagesKey(sessionId, callId);
  const [state, setState] = useState<SubagentMessagesState>(() => initialState(key));
  const stateRef = useRef(state);
  stateRef.current = state;
  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const { reload } = useNewestPageRequest({ key, sessionId, callId, setState, mountedRef });
  useReloadAfterReconnect(reload);
  useReloadAfterRecovery(sessionId, reload);
  useLoadedMessageUpdates(key, sessionId, callId, setState);
  const { loadOlder } = useOlderPageRequest({
    key,
    sessionId,
    callId,
    stateRef,
    setState,
    mountedRef,
  });
  const retry = useCallback(
    () => (stateRef.current.failedRequest === "older" ? loadOlder() : reload()),
    [loadOlder, reload],
  );
  const current = state.key === key ? state : initialState(key);
  const liveChildMessages = useMemo(
    () => mergeSessionChildMessages(liveMessages, callId),
    [callId, liveMessages],
  );
  const messages = useMemo(
    () => mergeMessageLists(current.loaded, liveChildMessages),
    [current.loaded, liveChildMessages],
  );
  return {
    card: current.card,
    messages,
    hasMore: current.hasMore,
    isLoading: current.isLoading,
    isLoadingOlder: current.isLoadingOlder,
    loadError: current.failedRequest !== null,
    notFound: current.notFound,
    loadOlder,
    reload,
    retry,
  };
}
