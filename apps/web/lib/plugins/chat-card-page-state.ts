import { normalizeCardEntries, type ChatCardState } from "./chat-card-types";

export function syncRemovedPages(
  removedPages: Record<string, boolean>,
  previous: ChatCardState | null,
  next: ChatCardState,
): void {
  const before = new Map(normalizeCardEntries(previous).map((entry) => [entry.id, entry] as const));
  const entries = normalizeCardEntries(next);
  const nextIds = new Set(entries.map((entry) => entry.id));
  for (const id of Object.keys(removedPages)) {
    if (!nextIds.has(id)) delete removedPages[id];
  }
  if (!previous) return;
  for (const entry of entries) {
    if (entry.page) {
      delete removedPages[entry.id];
      continue;
    }
    if (before.get(entry.id)?.page) removedPages[entry.id] = true;
  }
}
