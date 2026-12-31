import { normalizeCardEntries, type ChatCardState } from "./chat-card-types";
import type { Session } from "./chat-card-session";

type SavedStateHost = { publishSession(session: Session): void };

export function applySavedCardValue(
  session: Session,
  cardId: string,
  key: string,
  value: unknown,
  host: SavedStateHost,
): void {
  const state = session.state;
  if (!state) return;
  const entries = normalizeCardEntries(state);
  const current = entries.find((entry) => entry.id === cardId);
  if (!current?.card || current.pending) return;
  const saved = { ...current.saved, [key]: value };
  const cards = entries.map((entry) => (entry.id === cardId ? { ...entry, saved } : entry));
  session.state = { ...state, cards } satisfies ChatCardState;
  session.stateRequest += 1;
  if (session.refreshing) session.refreshQueued = true;
  host.publishSession(session);
}
