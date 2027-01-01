import type { CardHostContext } from "./card-host";
import { createSavedWriteQueue, type SavedWriteQueue } from "./card-saved";
import { postCardData } from "./chat-card-api";
import { normalizeCardEntries } from "./chat-card-types";
import type { Session } from "./chat-card-session";

type CardLoad = { digest: string; data?: string };

type ContextHost = {
  subscribeSaved(listener: () => void): () => void;
  applySavedValue(
    session: Session,
    cardId: string,
    key: string,
    value: unknown,
    revision: number,
  ): void;
};

const writersBySession = new WeakMap<Session, Map<string, SavedWriteQueue>>();

function cardEntry(session: Session, cardId: string) {
  return normalizeCardEntries(session.state).find((entry) => entry.id === cardId);
}

function abilities(data: string | undefined): Set<string> {
  return new Set((data ?? "").split(/\s+/).filter(Boolean));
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
  const writerKey = `${cardId}\u0000${load.digest}`;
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
      signal: options.signal,
    });
    if (isLive()) host.applySavedValue(session, cardId, key, result.value, result.revision);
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
    getSavedSnapshot: (key) => {
      if (session.state === null) return JSON.stringify([false, false]);
      const saved = cardEntry(session, cardId)?.saved;
      const hasValue = saved ? Object.prototype.hasOwnProperty.call(saved, key) : false;
      const revision = cardEntry(session, cardId)?.savedRevisions?.[key] ?? 0;
      return JSON.stringify([true, hasValue, hasValue ? saved?.[key] : null, revision]);
    },
    subscribeSaved: host.subscribeSaved,
    writeSaved: (key, value, options) => {
      if (!isLive()) return Promise.reject(new Error("Card is not live"));
      return savedWriter(session, cardId, load, isLive, host)(key, value, options);
    },
    flushSaved: (key, options) =>
      savedWriter(session, cardId, load, isLive, host).flush(key, options),
  };
}
