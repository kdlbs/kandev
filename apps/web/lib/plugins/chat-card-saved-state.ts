import { normalizeCardEntries, type ChatCardState } from "./chat-card-types";
import type { Session } from "./chat-card-session";

type SavedStateHost = { publishSession(session: Session): void };
export type SavedCardValueChange = {
  cardId: string;
  key: string;
  value: unknown;
  revision: number;
  selection: number;
  changed: number;
  digest: string;
};

export function applySavedCardValue(
  session: Session,
  change: SavedCardValueChange,
  host: SavedStateHost,
): void {
  const { cardId, key, value, revision, selection, changed, digest } = change;
  const state = session.state;
  if (!state) return;
  const entries = normalizeCardEntries(state);
  const current = entries.find((entry) => entry.id === cardId);
  if (
    !current?.card ||
    current.pending ||
    current.revision !== selection ||
    (current.changed ?? 0) !== changed ||
    current.card.digest !== digest
  )
    return;
  if ((current.savedRevisions?.[key] ?? 0) > revision) return;
  const saved = { ...current.saved };
  if (value === null) delete saved[key];
  else saved[key] = value;
  const savedRevisions = { ...current.savedRevisions, [key]: revision };
  const cards = entries.map((entry) =>
    entry.id === cardId ? { ...entry, saved, savedRevisions } : entry,
  );
  session.state = { ...state, cards } satisfies ChatCardState;
  session.stateRequest += 1;
  if (session.refreshing) session.refreshQueued = true;
  host.publishSession(session);
}
