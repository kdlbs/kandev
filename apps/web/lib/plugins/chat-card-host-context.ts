import type { CardHostContext } from "./card-host";
import { createSavedWriteQueue, type SavedWriteQueue } from "./card-saved";
import { postCardData, postCardSend } from "./chat-card-api";
import { normalizeCardEntries } from "./chat-card-types";
import type { Session } from "./chat-card-session";
import type { SavedCardValueChange } from "./chat-card-saved-state";

type CardLoad = { digest: string; data?: string; selection?: number; changed?: number };

type ContextHost = {
  subscribeSaved(listener: () => void): () => void;
  applySavedValue(session: Session, change: SavedCardValueChange): void;
};

const writersBySession = new WeakMap<Session, Map<string, SavedWriteQueue>>();

function cardEntry(session: Session, cardId: string) {
  return normalizeCardEntries(session.state).find((entry) => entry.id === cardId);
}

function abilities(data: string | undefined): Set<string> {
  return new Set((data ?? "").split(/\s+/).filter(Boolean));
}

function savedSnapshot(session: Session, cardId: string, key: string): string {
  if (session.state === null) return JSON.stringify([false, false, null, 0, 0, 0, ""]);
  const entry = cardEntry(session, cardId);
  const saved = entry?.saved ?? {};
  const hasValue = Object.prototype.hasOwnProperty.call(saved, key);
  return JSON.stringify([
    true,
    hasValue,
    saved[key] ?? null,
    entry?.savedRevisions?.[key] ?? 0,
    entry?.revision ?? 0,
    entry?.changed ?? 0,
    entry?.card?.digest ?? "",
  ]);
}

function scopedCardLoad(
  session: Session,
  cardId: string,
  load: CardLoad,
  scope?: { selection: number; changed: number; digest: string },
): CardLoad {
  const entry = cardEntry(session, cardId);
  return {
    ...load,
    selection: scope?.selection ?? entry?.revision ?? load.selection ?? 0,
    changed: scope?.changed ?? entry?.changed ?? load.changed ?? 0,
    digest: scope?.digest ?? load.digest,
  };
}

function isLiveScope(
  session: Session,
  cardId: string,
  load: CardLoad,
  isLive: () => boolean,
): boolean {
  const entry = cardEntry(session, cardId);
  return Boolean(
    isLive() &&
    entry !== undefined &&
    entry.revision === load.selection &&
    (entry.changed ?? 0) === load.changed &&
    entry.card?.digest === load.digest,
  );
}

function savedWriter(
  session: Session,
  cardId: string,
  load: CardLoad,
  isLive: () => boolean,
  host: ContextHost,
): SavedWriteQueue {
  let writers = writersBySession.get(session);
  if (!writers) {
    writers = new Map();
    writersBySession.set(session, writers);
  }
  const selection = load.selection ?? 0;
  const changed = load.changed ?? 0;
  const writerKey = `${cardId}\u0000${load.digest}\u0000${selection}\u0000${changed}`;
  let writer = writers.get(writerKey);
  if (writer) return writer;
  writer = createSavedWriteQueue(async (key, value, options) => {
    const result = await postCardData({
      workspaceId: session.workspaceId,
      id: cardId,
      key,
      digest: load.digest,
      value,
      baseRevision: options.baseRevision,
      selection,
      changed,
      requestId: options.requestId,
      signal: options.signal,
    });
    if (isLive()) {
      host.applySavedValue(session, {
        cardId,
        key,
        value: result.value,
        revision: result.revision,
        selection,
        changed,
        digest: load.digest,
      });
    }
    return result;
  });
  writers.set(writerKey, writer);
  return writer;
}

export function flushChatCardSavedWrites(
  session: Session,
  cardId: string,
): Promise<void> | undefined {
  const writers = writersBySession.get(session);
  if (!writers) return undefined;
  const cardWriters = [...writers.entries()]
    .filter(([key]) => key.startsWith(`${cardId}\u0000`))
    .map(([, writer]) => writer);
  if (cardWriters.every((writer) => writer.isIdle())) return undefined;
  return Promise.all(cardWriters.map((writer) => writer.flush())).then(() => undefined);
}

export function buildChatCardHostContext(
  session: Session,
  cardId: string,
  load: CardLoad,
  host: ContextHost,
): CardHostContext {
  const isLive = () => {
    if (session.state === null) return false;
    const entry = cardEntry(session, cardId);
    return Boolean(entry?.card && !entry.pending && entry.card.digest === load.digest);
  };
  const currentAbilities = () => abilities(cardEntry(session, cardId)?.card?.data);

  return {
    workspaceId: session.workspaceId,
    cardId,
    data: load.data,
    isLive,
    canReadTasks: () => isLive() && currentAbilities().has("tasks"),
    canWriteTasks: () => isLive() && currentAbilities().has("tasks.write"),
    canSendToChat: () => isLive() && currentAbilities().has("chat.send"),
    sendToChat: (input) => {
      if (!isLive() || !currentAbilities().has("chat.send")) {
        return Promise.reject(new Error("Card cannot send messages"));
      }
      return postCardSend({
        workspaceId: session.workspaceId,
        id: cardId,
        digest: load.digest,
        text: input.text,
      });
    },
    getSavedSnapshot: (key) => savedSnapshot(session, cardId, key),
    subscribeSaved: host.subscribeSaved,
    writeSaved: (key, value, options) => {
      const scopedLoad = scopedCardLoad(session, cardId, load, options?.scope);
      const scopedIsLive = () => isLiveScope(session, cardId, scopedLoad, isLive);
      if (!scopedIsLive()) return Promise.reject(new Error("Card is not live"));
      return savedWriter(session, cardId, scopedLoad, scopedIsLive, host)(key, value, options);
    },
    flushSaved: (key, options) => flushCardWriters(session, cardId, key, options),
  };
}

function flushCardWriters(
  session: Session,
  cardId: string,
  key?: string,
  options?: { interrupt?: boolean },
) {
  const writers = writersBySession.get(session);
  if (!writers) return Promise.resolve();
  const cardWriters = [...writers.entries()]
    .filter(([writerKey]) => writerKey.startsWith(`${cardId}\u0000`))
    .map(([, writer]) => writer)
    .filter((writer) => !writer.isIdle(key));
  return Promise.all(cardWriters.map((writer) => writer.flush(key, options))).then(() => undefined);
}
