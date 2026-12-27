import { captureActiveTurnWindowObservation } from "@/lib/state/slices/session/turn-actions";
import type { useAppStoreApi } from "@/components/state-provider";
import { listTaskSessionMessages } from "@/lib/api";
import { createDebugLogger } from "@/lib/debug/log";
import { compareMessageTimestamps } from "@/lib/state/slices/session/message-timestamp";
import type { Message } from "@/lib/types/http";

const debug = createDebugLogger("messages:pagination");

export type OlderPageResult = {
  /** Rows returned by this page. */
  count: number;
  /** Rows actually prepended after deduplication and session-lifecycle checks. */
  prependedMessages: Message[];
  /** The page size this request used (first-request-wins per (session, cursor)). */
  effectiveLimit: number;
  /** Post-merge pagination metadata. */
  hasMore: boolean;
  oldestCursor: string | null;
};

type SessionMessageStore = ReturnType<typeof useAppStoreApi>;

type OlderPageValidator = (ordered: readonly Message[], cursor: string) => boolean;

type OlderFlight = {
  promise: Promise<OlderPageResult>;
  /** Any active subscriber may commit; inactive-only flights discard the page. */
  guards: Array<() => boolean>;
  validators: OlderPageValidator[];
};

type SessionFlights = {
  /** In-flight request count (all cursors) — drives the isLoadingMore lifecycle. */
  count: number;
  /** One promise per (session, cursor) so followers join, not duplicate. */
  byCursor: Map<string, OlderFlight>;
};

const inFlightBySession = new Map<string, SessionFlights>();

function compareMessageOrder(left: Message, right: Message): number {
  const time = compareMessageTimestamps(left.created_at, right.created_at);
  if (time !== null && time !== 0) return time < 0 ? -1 : 1;
  if (left.id === right.id) return 0;
  return left.id < right.id ? -1 : 1;
}

function currentOldestMessage(
  messages: readonly Message[],
  oldestCursor: string | null | undefined,
): Message | undefined {
  if (oldestCursor) {
    const match = messages.find((message) => message.id === oldestCursor);
    if (match) return match;
  }
  return messages[0];
}

function preservedOlderMetadata(
  existingMeta: { hasMore?: boolean; oldestCursor?: string | null } | undefined,
  currentOldest: Message,
  responseHasMore: boolean,
): { hasMore: boolean; oldestCursor: string | null } {
  return {
    hasMore: existingMeta?.hasMore ?? responseHasMore,
    oldestCursor: existingMeta?.oldestCursor ?? currentOldest.id,
  };
}

function olderPageMetadata({
  existingMessages,
  existingMeta,
  ordered,
  cursor,
  responseHasMore,
}: {
  existingMessages: readonly Message[];
  existingMeta: { hasMore?: boolean; oldestCursor?: string | null } | undefined;
  ordered: readonly Message[];
  cursor: string;
  responseHasMore: boolean;
}): { hasMore: boolean; oldestCursor: string | null } {
  const currentOldest = currentOldestMessage(existingMessages, existingMeta?.oldestCursor);
  if (existingMeta?.hasMore === false && currentOldest !== undefined) {
    return preservedOlderMetadata(existingMeta, currentOldest, responseHasMore);
  }
  const responseOldest = ordered[0];
  if (!currentOldest) {
    return { hasMore: responseHasMore, oldestCursor: responseOldest?.id ?? cursor };
  }
  if (!responseOldest) {
    if (cursor !== currentOldest.id) {
      return preservedOlderMetadata(existingMeta, currentOldest, responseHasMore);
    }
    return { hasMore: responseHasMore, oldestCursor: cursor };
  }
  if (compareMessageOrder(responseOldest, currentOldest) > 0) {
    return preservedOlderMetadata(existingMeta, currentOldest, responseHasMore);
  }
  return { hasMore: responseHasMore, oldestCursor: responseOldest.id };
}

/**
 * Shared per-session older-message coordinator. All older-message consumers —
 * the native transcript sentinel, automatic backfill, and the last-prompt/drain
 * preloads — route through here so one (sessionId, cursor) request serves every
 * caller with the first caller's limit, no
 * duplicate request or merge can be issued for one cursor, and `isLoadingMore`
 * cannot be cleared mid-flight by another consumer.
 *
 * A follower joining an in-flight (session, cursor) receives the same promise
 * (and therefore the same effectiveLimit and merged result). Zero-row responses
 * retain the cursor so a later retry re-requests the same page. The
 * `isLoadingMore` metadata flag is owned here: raised for the session's first
 * in-flight request and cleared only when the last one settles, never touching
 * the initial/refetch `isLoading` flag.
 */
/**
 * Returns the in-flight older-page request for (sessionId, cursor), or null
 * when none is pending. Callers use this BEFORE their local loading guards so
 * a concurrent caller (automatic backfill during transcript loading or a
 * last-prompt preload) joins the existing promise instead of skipping or
 * duplicating.
 */
export function joinOlderMessages(
  sessionId: string,
  cursor: string,
): Promise<OlderPageResult> | null {
  const flights = inFlightBySession.get(sessionId);
  return flights?.byCursor.get(cursor)?.promise ?? null;
}

export function requestOlderMessages(params: {
  sessionId: string;
  cursor: string;
  limit: number;
  store: SessionMessageStore;
  isCurrent?: () => boolean;
  validatePage?: OlderPageValidator;
}): Promise<OlderPageResult> {
  const { sessionId, cursor, limit, store, isCurrent, validatePage } = params;
  let flights = inFlightBySession.get(sessionId);
  if (!flights) {
    flights = { count: 0, byCursor: new Map() };
    inFlightBySession.set(sessionId, flights);
  }
  const existing = flights.byCursor.get(cursor);
  if (existing) {
    existing.guards.push(isCurrent ?? (() => true));
    if (validatePage) existing.validators.push(validatePage);
    return existing.promise;
  }

  flights.count += 1;
  if (flights.count === 1) {
    store.getState().setMessagesMetadata(sessionId, { isLoadingMore: true });
  }
  const flight: OlderFlight = {
    guards: [isCurrent ?? (() => true)],
    validators: validatePage ? [validatePage] : [],
    promise: Promise.resolve({
      count: 0,
      prependedMessages: [],
      effectiveLimit: limit,
      hasMore: false,
      oldestCursor: cursor,
    }),
  };
  flight.promise = performRequest(sessionId, cursor, limit, store, flight).finally(() => {
    const current = inFlightBySession.get(sessionId);
    if (!current) return;
    current.count -= 1;
    current.byCursor.delete(cursor);
    if (current.count === 0) {
      // Only touch the store when the session still has message state: it
      // may have been deleted while the request was in flight, and clearing
      // the flag would recreate a purged meta entry.
      if (store.getState().messages?.bySession?.[sessionId] !== undefined) {
        store.getState().setMessagesMetadata(sessionId, { isLoadingMore: false });
      }
    }
    if (current.count === 0 && current.byCursor.size === 0) {
      inFlightBySession.delete(sessionId);
    }
  });
  flights.byCursor.set(cursor, flight);
  return flight.promise;
}

type OlderPageResponse = Awaited<ReturnType<typeof listTaskSessionMessages>>;
type OlderPageMetadata = { hasMore: boolean; oldestCursor: string | null };

function olderPageResponseMeta(
  ordered: readonly Message[],
  cursor: string,
  response: OlderPageResponse,
): { newOldestCursor: string; responseHasMore: boolean } {
  return {
    newOldestCursor: ordered[0]?.id ?? cursor,
    responseHasMore: response.has_more ?? false,
  };
}

function olderMessagesNotLoaded(
  existingMessages: readonly Message[] | undefined,
  ordered: readonly Message[],
): Message[] {
  if (!existingMessages) return [];
  const existingIds = new Set(existingMessages.map((message) => message.id));
  return ordered.filter((message) => !existingIds.has(message.id));
}

function applyOlderPageMerge({
  sessionId,
  cursor,
  ordered,
  store,
  response,
  responseHasMore,
  newOldestCursor,
  turnWindowObservation,
}: {
  sessionId: string;
  cursor: string;
  ordered: Message[];
  store: SessionMessageStore;
  response: OlderPageResponse;
  responseHasMore: boolean;
  newOldestCursor: string;
  turnWindowObservation: ReturnType<typeof captureActiveTurnWindowObservation>;
}): OlderPageMetadata {
  const state = store.getState();
  const existingMessages = state.messages?.bySession?.[sessionId];
  if (existingMessages === undefined) {
    return { hasMore: responseHasMore, oldestCursor: newOldestCursor };
  }
  const metadata = olderPageMetadata({
    existingMessages,
    existingMeta: state.messages?.metaBySession?.[sessionId],
    ordered,
    cursor,
    responseHasMore,
  });
  state.prependMessages(sessionId, ordered, metadata);
  if (response.turn_coverage) {
    state.mergeTurnsWindow(
      sessionId,
      response.turns ?? [],
      response.turn_coverage,
      turnWindowObservation.reconcileEpoch,
      turnWindowObservation,
    );
  }
  return metadata;
}

function commitOlderPage({
  sessionId,
  cursor,
  limit,
  store,
  flight,
  response,
  ordered,
  turnWindowObservation,
}: {
  sessionId: string;
  cursor: string;
  limit: number;
  store: SessionMessageStore;
  flight: OlderFlight;
  response: OlderPageResponse;
  ordered: Message[];
  turnWindowObservation: ReturnType<typeof captureActiveTurnWindowObservation>;
}): OlderPageResult {
  const { newOldestCursor, responseHasMore } = olderPageResponseMeta(ordered, cursor, response);
  debug("older page: response", {
    sessionId,
    fetchedCount: ordered.length,
    responseHasMore,
    newOldestId: newOldestCursor,
    newOldestCreatedAt: ordered[0]?.created_at ?? null,
  });
  if (!flight.guards.some((guard) => guard())) {
    return {
      count: ordered.length,
      prependedMessages: [],
      effectiveLimit: limit,
      hasMore: responseHasMore,
      oldestCursor: newOldestCursor,
    };
  }
  // The session may have been deleted/archived while this request was in
  // flight: the store purge removes bySession/metaBySession entries, and an
  // unconditional prepend would resurrect orphaned conversation state. A
  // request can only legitimately be in flight when the session's message
  // state existed at start, so its absence now means it was purged.
  const existingMessages = store.getState().messages?.bySession?.[sessionId];
  let metadata: OlderPageMetadata = { hasMore: responseHasMore, oldestCursor: newOldestCursor };
  if (existingMessages !== undefined) {
    metadata = applyOlderPageMerge({
      sessionId,
      cursor,
      ordered,
      store,
      response,
      responseHasMore,
      newOldestCursor,
      turnWindowObservation,
    });
  }
  return {
    count: ordered.length,
    prependedMessages: olderMessagesNotLoaded(existingMessages, ordered),
    effectiveLimit: limit,
    ...metadata,
  };
}

async function performRequest(
  sessionId: string,
  cursor: string,
  limit: number,
  store: SessionMessageStore,
  flight: OlderFlight,
): Promise<OlderPageResult> {
  debug("older page: requesting", { sessionId, before: cursor, limit });
  const turnWindowObservation = captureActiveTurnWindowObservation(store.getState(), sessionId);
  const response = await listTaskSessionMessages(sessionId, {
    limit,
    before: cursor,
    sort: "desc",
    include_turns: true,
  });
  const ordered = [...(response.messages ?? [])].reverse();
  if (flight.validators.some((validate) => !validate(ordered, cursor))) {
    throw new Error("older message page failed validation");
  }
  return commitOlderPage({
    sessionId,
    cursor,
    limit,
    store,
    flight,
    response,
    ordered,
    turnWindowObservation,
  });
}
