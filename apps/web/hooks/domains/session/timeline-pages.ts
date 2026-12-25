import {
  compareMessageTimestamps,
  isIncomingMessageAtLeastAsFresh,
} from "@/lib/state/slices/session/message-timestamp";
import type { TimelineRow, TimelineWindow } from "@/lib/types/session-timeline";
import type { Message } from "@/lib/types/http";

/** Writes that arrived while a page was in flight; null marks a deletion. */
export type Journal = Map<string, Message | null>;

export function joinRows(older: TimelineRow[], newer: TimelineRow[]) {
  const ids = new Set(newer.map((row) => row.id));
  return [...older.filter((row) => !ids.has(row.id)), ...newer];
}

export function combineCoverage(older: TimelineWindow, newer: TimelineWindow) {
  const result = { ...older.timeline_coverage, ...newer.timeline_coverage };
  const last = older.rows.at(-1);
  const first = newer.rows[0];
  if (last?.turn_id && last.turn_id === first?.turn_id) {
    const a = older.timeline_coverage?.[last.turn_id];
    const b = newer.timeline_coverage?.[last.turn_id];
    if (a && b)
      result[last.turn_id] = {
        ...b,
        first: a.first,
        start_complete: a.start_complete,
        contiguous: a.contiguous && b.contiguous,
      };
  }
  return result;
}

export function isStale(existing: TimelineRow | undefined, message: Message | null) {
  // A local settlement keeps the server timestamp, so an equal one still applies.
  return (
    existing?.type === "message" &&
    message &&
    !isIncomingMessageAtLeastAsFresh(existing.message, message) &&
    compareMessageTimestamps(existing.message.updated_at, message.updated_at) !== 0
  );
}

// A page requested before a delete or update must not undo it.
export function settleRows(rows: TimelineRow[], journal: Journal): TimelineRow[] {
  return rows.flatMap((row) => {
    const change = journal.get(row.id);
    if (change === null) return [];
    if (!change || row.type !== "message" || isStale(row, change)) return [row];
    return [{ ...row, message: change }];
  });
}

// `before` names the oldest message of the contiguous window; a targeted read can
// leave older, disconnected rows ahead of it.
export function insertBefore(rows: TimelineRow[], page: TimelineRow[], before: string) {
  const at = rows.findIndex((row) => row.id === before || row.id === `turn-group-${before}`);
  if (at < 0) return joinRows(page, rows);
  return joinRows(rows.slice(0, at), joinRows(page, rows.slice(at)));
}

export function prependPage(older: TimelineWindow, newer: TimelineWindow): TimelineWindow {
  return {
    ...older,
    rows: joinRows(older.rows, newer.rows),
    turns: [...(older.turns ?? []), ...(newer.turns ?? [])],
    timeline_coverage: combineCoverage(older, newer),
  };
}

// A fast turn can outgrow the newest window between reads, leaving rows that no page covers.
export async function bridgeGap(
  previous: TimelineWindow | undefined,
  next: TimelineWindow,
  readBefore: (before: string) => Promise<TimelineWindow>,
) {
  if (!previous?.rows.length || previous.inactive) return next;
  const known = new Set(previous.rows.map((row) => row.id));
  let window = next;
  for (let n = 0; n < 10 && window.has_more && window.before; n++) {
    if (known.has(window.rows[0]?.id)) break;
    const page = await readBefore(window.before);
    if (!page.rows.length) break;
    window = {
      ...prependPage(page, window),
      // The newest read owns pending state and the active turn.
      pending_actions: next.pending_actions,
      context: next.context,
      active_turn_id: next.active_turn_id,
    };
  }
  return window;
}

/** Keeps the older rows already loaded when a newest-window read replaces the tail. */
export function mergeLatest(previous: TimelineWindow | undefined, next: TimelineWindow) {
  if (!previous || !next.has_more) return next;
  const first = previous.rows.findIndex((row) => row.id === next.rows[0]?.id);
  if (first <= 0) return next;
  const retained = previous.rows.slice(0, first);
  return {
    ...next,
    rows: joinRows(retained, next.rows),
    before: previous.before,
    has_more: previous.has_more,
    timeline_coverage: retainedCoverage(previous, next, retained),
  };
}

// The newest window can start mid-turn while the retained rows still hold that turn's prompt.
function retainedCoverage(previous: TimelineWindow, next: TimelineWindow, retained: TimelineRow[]) {
  const result = { ...previous.timeline_coverage, ...next.timeline_coverage };
  const turn = next.rows[0].turn_id;
  const start = retained.find((row) => row.turn_id === turn);
  const held = previous.timeline_coverage?.[turn];
  const latest = next.timeline_coverage?.[turn];
  if (!start || !latest) return result;
  const prompted = start.type === "message" && start.message.author_type === "user";
  if (held?.start_complete || prompted)
    result[turn] = { ...latest, first: held?.first ?? start.id, start_complete: true };
  return result;
}
