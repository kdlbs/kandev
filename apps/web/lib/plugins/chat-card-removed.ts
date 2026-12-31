import { normalizeCardEntries, type ChatCardEntry, type ChatCardState } from "./chat-card-types";
import type { Session } from "./chat-card-session";
import { syncRemovedPages } from "./chat-card-page-state";

function isRemovedEntry(entry: ChatCardEntry): boolean {
  return !entry.card && !entry.pending && entry.last?.status === "removed";
}

function sameRemoved(before: ChatCardEntry | undefined, entry: ChatCardEntry): boolean {
  return Boolean(
    before &&
    !before.card &&
    !before.pending &&
    before.last?.status === "removed" &&
    before.last.operation === entry.last?.operation,
  );
}

export function syncRemovedState(
  session: Session,
  previous: ChatCardState | null,
  next: ChatCardState,
): void {
  syncRemovedPages(session.removedPages, previous, next);
  const previousEntries = new Map(
    normalizeCardEntries(previous).map((entry) => [entry.id, entry] as const),
  );
  const entries = normalizeCardEntries(next);
  const nextIds = new Set(entries.map((entry) => entry.id));
  for (const id of Object.keys(session.removedOperations)) {
    if (!nextIds.has(id)) delete session.removedOperations[id];
  }
  if (!previous) return;
  for (const entry of entries) {
    if (!entry.id) {
      if (entries.length === 1 && isRemovedEntry(entry)) {
        if (!sameRemoved(previousEntries.get(entry.id), entry)) {
          session.removedOperations[entry.id] = entry.last?.operation;
        }
      } else {
        delete session.removedOperations[entry.id];
      }
      continue;
    }
    if (!isRemovedEntry(entry)) {
      delete session.removedOperations[entry.id];
      continue;
    }
    if (!sameRemoved(previousEntries.get(entry.id), entry)) {
      session.removedOperations[entry.id] = entry.last?.operation;
    }
  }
}
