import { useCallback, useEffect, useLayoutEffect, useState } from "react";
import type { StoreApi } from "zustand";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import { observeTimeline, timelineState as toState } from "@/lib/state/slices/session/timeline";
import { compareMessageTimestamps } from "@/lib/state/slices/session/message-timestamp";
import {
  bridgeGap,
  combineCoverage,
  insertBefore,
  isStale,
  joinRows,
  mergeLatest,
  prependPage,
  settleRows,
  type Journal,
} from "./timeline-pages";
import { captureActiveTurnWindowObservation } from "@/lib/state/slices/session/turn-actions";
import { getWebSocketClient } from "@/lib/ws/connection";
import { SESSION_ENTRY_REQUEST_TIMEOUT_MS } from "@/lib/ws/client";
import { ApiError } from "@/lib/api/client";
import {
  readTimelineMembers,
  readTimelinePage,
  type MemberQuery,
  type TimelineWindow,
} from "@/lib/api/domains/session-api";
import type { GroupRow, SessionTimelineState, TimelineRow } from "@/lib/types/session-timeline";
import type { Message } from "@/lib/types/http";
import { isBackgroundTool } from "@/hooks/chat-activity";
import {
  isContextCompactionMessage,
  isRichOutputMessage,
  isSubagentMessage,
} from "@/components/task/chat/types";

type Store = StoreApi<AppState>;
type FetchWindow = (signal: AbortSignal) => Promise<TimelineWindow>;
class LegacyHistory extends Error {}
type Flight = { controller: AbortController; promise: Promise<TimelineWindow>; waiters: number };
const visits = new WeakMap<Store, Map<string, SessionTimeline>>();
export function currentTimeline(store: Store, id: string) {
  return visits.get(store)?.get(id);
}

export function sharedMemberPage(
  view: SessionTimeline,
  key: string,
  fetch: (signal: AbortSignal) => Promise<TimelineWindow>,
) {
  const flights = view.flights;
  let entry = flights.get(key);
  if (!entry) {
    const controller = new AbortController();
    const promise = fetch(controller.signal).finally(() => {
      if (flights.get(key)?.controller === controller) flights.delete(key);
    });
    entry = { controller, promise, waiters: 0 };
    flights.set(key, entry);
  }
  const flight = entry;
  flight.waiters++;
  let released = false;
  return {
    promise: flight.promise,
    release() {
      if (released) return;
      released = true;
      if (--flight.waiters === 0 && flights.get(key) === flight) {
        flights.delete(key);
        flight.controller.abort();
      }
    },
  };
}

function rowFor(message: Message): TimelineRow {
  return { type: "message", id: message.id, turn_id: message.turn_id ?? "", message };
}

function isOrdinaryTool(message: Message) {
  return (
    message.type.startsWith("tool_") &&
    !message.metadata?.parent_tool_call_id &&
    !message.requests_input &&
    !isBackgroundTool(message) &&
    !isSubagentMessage(message) &&
    !isContextCompactionMessage(message) &&
    !isRichOutputMessage(message)
  );
}

function textCount(page: TimelineWindow) {
  return page.rows.filter(
    (row) => row.type === "message" && ["message", "content"].includes(row.message.type),
  ).length;
}

// The empty-turn notice exists only in this client, so a server window never carries it.
function isLocalNotice(message: Message) {
  return message.metadata?.empty_turn === true;
}

function localNotices(store: Store, id: string) {
  const notices = (store.getState().messages.bySession[id] ?? []).filter(isLocalNotice);
  return new Map<string, Message | null>(notices.map((m) => [m.id, m]));
}

function insertionIndex(rows: TimelineRow[], message: Message) {
  if (isLocalNotice(message)) {
    const turn = rows.findLastIndex((row) => row.turn_id === message.turn_id);
    if (turn >= 0) return turn + 1;
  }
  const later = rows.findIndex(
    (row) =>
      row.type === "message" &&
      compareMessageTimestamps(row.message.created_at, message.created_at) === 1,
  );
  return later < 0 ? rows.length : later;
}

// An update to a row older than a partial window belongs to a page not yet loaded.
function placeRow(rows: TimelineRow[], message: Message, partial: boolean) {
  const existing = rows.findIndex((row) => row.id === message.id);
  if (existing >= 0) {
    // Keep server facts about the row, such as its subagent summary.
    const previous = rows[existing];
    rows[existing] = previous.type === "message" ? { ...previous, message } : rowFor(message);
    return;
  }
  const index = insertionIndex(rows, message);
  if (index > 0 || !partial || !rows.length) rows.splice(index, 0, rowFor(message));
}

type PendingById = Map<string, Message>;

function removeEverywhere(id: string, pending: PendingById, context: TimelineWindow["context"]) {
  pending.delete(id);
  for (const [key, m] of Object.entries(context)) if (m.id === id) delete context[key];
}

function trackPending(pending: PendingById, message: Message) {
  const status = message.metadata?.status;
  if (!status || status === "pending") pending.set(message.id, message);
  else pending.delete(message.id);
}

function isVisibleChange(message: Message, existing: TimelineRow | undefined) {
  return (
    message.type === "message" ||
    message.type === "content" ||
    existing?.type === "message" ||
    isLocalNotice(message)
  );
}

function overlay(window: TimelineWindow, changes: Map<string, Message | null>): TimelineWindow {
  const rows = [...window.rows];
  const pending = new Map(window.pending_actions.map((m) => [m.id, m]));
  const context = { ...window.context };
  for (const [id, message] of changes) {
    const index = rows.findIndex((row) => row.id === id);
    const existing = rows[index];
    if (isStale(existing, message)) continue;
    if (!message) {
      if (index >= 0) rows.splice(index, 1);
      removeEverywhere(id, pending, context);
    } else if (message.type === "permission_request" || message.type === "clarification_request") {
      trackPending(pending, message);
      // A settled interaction can also be a transcript row.
      if (index >= 0) placeRow(rows, message, window.has_more);
    } else if (isVisibleChange(message, existing)) {
      placeRow(rows, message, window.has_more);
    }
  }
  return { ...window, rows, pending_actions: [...pending.values()], context };
}

export class SessionTimeline {
  readonly flights = new Map<string, Flight>();
  readonly controller = new AbortController();
  private readonly stop: () => void;
  private refreshWindow?: FetchWindow;
  private loading?: Promise<void>;
  private latestRead?: AbortController;
  private connected?: boolean;
  private changes = new Map<string, Message | null>();
  private timer?: ReturnType<typeof setTimeout>;
  private dirty = false;
  private reconciling = false;
  private header?: GroupRow;
  private full = false;
  private navigation = 0;
  private users = 0;
  private published: boolean;
  private readonly journals = new Set<Journal>();

  constructor(
    private store: Store,
    readonly id: string,
  ) {
    this.published = !!this.current();
    const sessions = visits.get(store) ?? new Map<string, SessionTimeline>();
    visits.set(store, sessions);
    sessions.set(id, this);
    const stopSocket = observeTimeline(store, id, this);
    const stopWrites = this.observeClientWrites();
    this.stop = () => {
      stopSocket();
      stopWrites();
    };
  }

  current() {
    return this.store.getState().messages.timelineBySession?.[this.id];
  }

  // Send, review and notice actions write only the raw cache.
  private observeClientWrites() {
    return this.store.subscribe((state, previous) => {
      const next = state.messages.bySession[this.id];
      const before = previous.messages.bySession[this.id];
      if (next === before || !next) return;
      const known = new Set(before);
      for (const message of next) if (!known.has(message)) this.changed(message);
    });
  }

  retain() {
    this.users++;
    return () => {
      if (--this.users === 0) this.close();
    };
  }

  private publish(value: SessionTimelineState) {
    if (this.controller.signal.aborted) return;
    // The session was removed: a pending read must not bring its history back.
    if (this.published && !this.current()) return this.close();
    this.published = true;
    this.store.setState((state) => ({
      messages: {
        ...state.messages,
        timelineBySession: { ...state.messages.timelineBySession, [this.id]: value },
      },
    }));
  }

  private mergeTurns(
    window: Pick<TimelineWindow, "turns" | "active_turn_id">,
    observation: ReturnType<typeof captureActiveTurnWindowObservation>,
  ) {
    this.store
      .getState()
      .mergeTurnsWindow(
        this.id,
        window.turns ?? [],
        { message_ids: [], active_turn_id: window.active_turn_id ?? null },
        observation.reconcileEpoch,
        observation,
      );
  }

  private async journaled<T>(read: (journal: Journal) => Promise<T>) {
    const journal: Journal = new Map();
    this.journals.add(journal);
    try {
      return await read(journal);
    } finally {
      this.journals.delete(journal);
    }
  }

  private record(id: string, message: Message | null) {
    if (this.loading) this.changes.set(id, message);
    for (const journal of this.journals) journal.set(id, message);
  }

  refresh(fetch: FetchWindow): Promise<void> {
    this.refreshWindow = fetch;
    if (this.loading) return this.loading;
    this.changes.clear();
    const obs = captureActiveTurnWindowObservation(this.store.getState(), this.id);
    const read = new AbortController();
    this.latestRead = read;
    this.loading = fetch(read.signal)
      .then((window) =>
        bridgeGap(this.current(), window, (before) =>
          readTimelinePage(this.id, { before }, this.controller.signal),
        ),
      )
      .then((window) => {
        if (this.controller.signal.aborted || read.signal.aborted) return;
        const current = this.current();
        const next = overlay(
          mergeLatest(current, window),
          new Map([...localNotices(this.store, this.id), ...this.changes]),
        );
        this.mergeTurns(window, obs);
        this.publish({
          ...toState(next, current?.loadingOlder),
          path: current?.path,
          reveals: current?.reveals,
        });
      })
      .catch((error) => {
        if (!read.signal.aborted) throw error;
      })
      .finally(() => {
        if (this.latestRead !== read) return;
        this.loading = undefined;
        this.changes.clear();
        if (this.dirty) this.schedule();
      });
    return this.loading;
  }

  // A read sent or queued before the connection changed cannot serve the next one:
  // a dropped socket never answers, and a queued read can precede resubscription.
  connectionChanged(connected: boolean) {
    const previous = this.connected;
    this.connected = connected;
    if (previous === undefined || previous === connected) return;
    this.latestRead?.abort();
    this.latestRead = undefined;
    this.loading = undefined;
  }

  changed(message: Message) {
    const current = this.current();
    this.record(message.id, message);
    if (current) {
      const tail = current.rows.at(-1);
      if (
        isOrdinaryTool(message) &&
        tail?.type === "activity_group" &&
        tail.turn_id === message.turn_id
      ) {
        this.header = tail;
      } else {
        this.publish(
          toState(overlay(current, new Map([[message.id, message]])), current.loadingOlder),
        );
        this.full = true;
      }
    }
    this.schedule();
  }

  removed(id: string) {
    this.record(id, null);
    const current = this.current();
    if (current)
      this.publish(toState(overlay(current, new Map([[id, null]])), current.loadingOlder));
    this.settled();
  }

  settled() {
    this.full = true;
    this.schedule();
  }

  private schedule() {
    this.dirty = true;
    if (this.timer || this.loading || this.reconciling || this.controller.signal.aborted) return;
    this.timer = setTimeout(() => {
      this.timer = undefined;
      this.dirty = false;
      this.reconciling = true;
      void this.reconcile()
        .catch((error) => {
          const current = this.current();
          if (current) this.publish({ ...current, error });
        })
        .finally(() => {
          this.reconciling = false;
          if (this.dirty) this.schedule();
        });
    }, 250);
  }

  private async reconcile() {
    const header = this.header;
    const full = this.full;
    this.header = undefined;
    this.full = false;
    if (header && !full) {
      const result = await readTimelineMembers(
        this.id,
        { owner: header.id, kind: "activity", epoch: header.epoch, summaryOnly: true },
        this.controller.signal,
      ).catch((error) => {
        if (error instanceof ApiError && (error.status === 404 || error.status === 409))
          return null;
        throw error;
      });
      const current = this.current();
      const summary = result?.rows[0];
      if (
        current &&
        summary?.type === "activity_group" &&
        summary.id === header.id &&
        current.rows.at(-1) === header
      ) {
        this.publish({
          ...current,
          error: undefined,
          rows: [
            ...current.rows.slice(0, -1),
            {
              ...summary,
              turn_id: header.turn_id,
              // The cached live header carries no cursor marker.
              read_cursor: summary.read_cursor ?? header.read_cursor,
            },
          ],
        });
        return;
      }
    }
    if (this.refreshWindow && !this.controller.signal.aborted)
      await this.refresh(this.refreshWindow);
  }

  member(query: MemberQuery) {
    return sharedMemberPage(this, JSON.stringify(query), (signal) =>
      readTimelineMembers(this.id, query, signal),
    );
  }

  private async readOlder(before: string) {
    let page = await readTimelinePage(this.id, { before }, this.controller.signal);
    let count = textCount(page);
    const seen = new Set([before]);
    for (
      let n = 1;
      n < 10 && count < 20 && page.has_more && page.before && !seen.has(page.before);
      n++
    ) {
      seen.add(page.before);
      const next = await readTimelinePage(this.id, { before: page.before }, this.controller.signal);
      if (!next.rows.length) break;
      count += textCount(next);
      page = prependPage(next, page);
    }
    return page;
  }

  async older() {
    const current = this.current();
    if (!current?.has_more || !current.before || current.loadingOlder) return 0;
    const before = current.before;
    this.publish({ ...current, loadingOlder: true });
    try {
      return await this.journaled(async (journal) => {
        const observation = captureActiveTurnWindowObservation(this.store.getState(), this.id);
        const page = await this.readOlder(before);
        const latest = this.current();
        if (!latest || latest.before !== before) return 0;
        const rows = insertBefore(latest.rows, settleRows(page.rows, journal), before);
        this.mergeTurns(page, observation);
        this.publish(
          toState({
            ...latest,
            rows,
            has_more: page.has_more,
            before: page.before,
            timeline_coverage: combineCoverage(page, latest),
          }),
        );
        return rows.length - latest.rows.length;
      });
    } finally {
      const latest = this.current();
      if (latest?.loadingOlder) this.publish({ ...latest, loadingOlder: false });
    }
  }

  revealed() {
    const current = this.current();
    if (current) this.publish({ ...current, reveals: (current.reveals ?? 0) + 1 });
  }

  async around(id: string, owns: () => boolean = () => true) {
    const token = ++this.navigation;
    return this.journaled(async (journal) => {
      const observation = captureActiveTurnWindowObservation(this.store.getState(), this.id);
      const page = await readTimelinePage(this.id, { around: id }, this.controller.signal);
      if (this.controller.signal.aborted || this.navigation !== token || !owns()) return;
      const target = { ...page, rows: settleRows(page.rows, journal) };
      this.mergeTurns(page, observation);
      const current = this.current();
      if (current) {
        const index = current.rows.findIndex((row) => row.id === target.rows[0]?.id);
        const rows =
          index < 0
            ? joinRows(target.rows, current.rows)
            : joinRows(
                current.rows.slice(0, index),
                joinRows(target.rows, current.rows.slice(index)),
              );
        this.publish(
          toState({
            ...current,
            rows,
            path: target.path,
            timeline_coverage: { ...target.timeline_coverage, ...current.timeline_coverage },
          }),
        );
      } else this.publish(toState(target));
      return target.path;
    });
  }

  close() {
    this.stop();
    const current = this.current();
    // Nothing observes a closed view, so its pending list stops being authoritative.
    if (current) this.publish({ ...current, loadingOlder: false, path: undefined, inactive: true });
    this.controller.abort();
    clearTimeout(this.timer);
    for (const entry of this.flights.values()) entry.controller.abort();
    this.flights.clear();
    if (currentTimeline(this.store, this.id) === this) visits.get(this.store)?.delete(this.id);
  }
}

// The rendered list and the subscriber share a visit, even before a socket exists.
export function useTimelineVisit(store: Store, id: string | null) {
  const [visit, setVisit] = useState<SessionTimeline>();
  useLayoutEffect(() => {
    if (!id) return;
    const view = currentTimeline(store, id) ?? new SessionTimeline(store, id);
    const release = view.retain();
    setVisit(view);
    return release;
  }, [store, id]);
  return visit?.id === id && !visit.controller.signal.aborted ? visit : undefined;
}

async function readLatestWindow(
  store: Store,
  client: NonNullable<ReturnType<typeof getWebSocketClient>>,
  id: string,
  signal: AbortSignal,
) {
  const state = store.getState();
  const cursor = state.userSettings.unreadDivider
    ? state.taskSessions.items[id]?.last_read_message_id
    : undefined;
  const response = await client.request<TimelineWindow | { messages: Message[] }>(
    "message.list",
    {
      session_id: id,
      projection: "timeline_v1",
      limit: cursor ? 50 : 20,
      sort: "desc",
      include_turns: true,
    },
    SESSION_ENTRY_REQUEST_TIMEOUT_MS,
    signal,
  );
  if ("messages" in response) throw new LegacyHistory("Legacy history response");
  if (response.projection !== "timeline_v1") throw new Error("Unexpected history projection");
  return response;
}

export function useSessionTimeline(id: string | null, enabled: boolean) {
  const store = useAppStoreApi();
  const connected = useAppStore((s) => s.connection.status === "connected");
  const data = useAppStore((s) => (id ? s.messages.timelineBySession?.[id] : undefined));
  const [status, setStatus] = useState<{
    id: string;
    legacy?: boolean;
    error?: unknown;
    pending?: boolean;
  }>();
  const legacy = status?.id === id && status?.legacy === true;
  const view = useTimelineVisit(store, enabled && !legacy ? id : null);
  const [retry, setRetry] = useState(0);
  const retryHistory = useCallback(() => setRetry((v) => v + 1), []);
  useEffect(() => {
    view?.connectionChanged(connected);
  }, [view, connected]);
  useEffect(() => {
    const client = getWebSocketClient();
    if (!id || !view || !connected || !client) return;
    const subscription = client.subscribeSessionWithReady(id);
    const { signal } = view.controller;
    let attached = true;
    setStatus({ id, pending: true });
    const read = (request: AbortSignal) => readLatestWindow(store, client, id, request);
    const load = async () => {
      await subscription.ready;
      if (attached && !signal.aborted) await view.refresh(read);
    };
    void load().then(
      () => {
        if (attached && !signal.aborted) setStatus({ id });
      },
      (error) => {
        if (attached && !signal.aborted)
          setStatus(error instanceof LegacyHistory ? { id, legacy: true } : { id, error });
      },
    );
    const recover = client.registerCoreSessionRecovery(id, async () => {
      if (signal.aborted) return false;
      if (attached) setStatus({ id, pending: true });
      try {
        await subscription.ready;
        if (signal.aborted) return false;
        await view.refresh(read);
        return !signal.aborted;
      } finally {
        if (attached && !signal.aborted) setStatus({ id });
      }
    });
    return () => {
      attached = false;
      recover();
      subscription.unsubscribe();
    };
  }, [store, id, view, connected, retry]);
  const state = status?.id === id ? status : undefined;
  return {
    data,
    legacy: state?.legacy ?? false,
    pending: enabled && connected && isReading(state, data),
    error: state?.error ?? data?.error,
    retryHistory,
  };
}

// Entry and reopen count as in flight before the effect has announced the read.
function isReading(
  status: { pending?: boolean; error?: unknown } | undefined,
  data: SessionTimelineState | undefined,
) {
  if (!status) return true;
  return !status.error && (!!status.pending || !!data?.inactive);
}
