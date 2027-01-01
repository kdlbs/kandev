import type { CardHostContext } from "./card-host";
import { createSavedWriteQueue, type SavedWriteQueue } from "./card-saved";
import { postCardData } from "./chat-card-api";
import { normalizeCardEntries } from "./chat-card-types";
import type { Session } from "./chat-card-session";

type CardLoad = { digest: string; data?: string };

type ContextHost = {
  subscribeSaved(listener: () => void): () => void;
  applySavedValue(session: Session, cardId: string, key: string, value: unknown): void;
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
  workspaceId: string,
  isLive: () => boolean,
  host: ContextHost,
): SavedWriteQueue {
  let writers = writersBySession.get(session);
  if (!writers) {
    writers = new Map();
    writersBySession.set(session, writers);
  }
  let writer = writers.get(cardId);
  if (writer) return writer;
  writer = createSavedWriteQueue(async (key, value, options) => {
    await postCardData(workspaceId, cardId, key, value, options?.signal);
    if (isLive()) host.applySavedValue(session, cardId, key, value);
  });
  writers.set(cardId, writer);
  return writer;
}

export function flushChatCardSavedWrites(
  session: Session,
  cardId: string,
): Promise<void> | undefined {
  const writer = writersBySession.get(session)?.get(cardId);
  return writer && !writer.isIdle() ? writer.flush() : undefined;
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
      return JSON.stringify([true, hasValue, hasValue ? saved?.[key] : null]);
    },
    subscribeSaved: host.subscribeSaved,
    writeSaved: (key, value) => {
      if (!isLive()) return Promise.reject(new Error("Card is not live"));
      return savedWriter(session, cardId, session.workspaceId, isLive, host)(key, value);
    },
    flushSaved: (key, options) =>
      savedWriter(session, cardId, session.workspaceId, isLive, host).flush(key, options),
  };
}
