import { normalizeCardEntries, type ChatCardState } from "./chat-card-types";

export function syncRemovedPages(
  removedPages: Record<string, number>,
  previous: ChatCardState | null,
  next: ChatCardState,
): void {
  const before = new Map(normalizeCardEntries(previous).map((entry) => [entry.id, entry] as const));
  const entries = normalizeCardEntries(next);
  const nextById = new Map(entries.map((entry) => [entry.id, entry] as const));
  for (const id of Object.keys(removedPages)) {
    const entry = nextById.get(id);
    if (!entry || entry.page || entry.revision !== removedPages[id]) delete removedPages[id];
  }
  if (!previous) return;
  for (const entry of entries) {
    if (entry.page) {
      delete removedPages[entry.id];
      continue;
    }
    if (before.get(entry.id)?.page) removedPages[entry.id] = entry.revision;
  }
}
