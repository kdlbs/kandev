import { ApiError } from "@/lib/api/client";
import { postCardRefresh } from "./chat-card-api";
import {
  normalizeCardEntries,
  type ChatCardRefreshAction,
  type ChatCardState,
} from "./chat-card-types";
import type { Session } from "./chat-card-session";

export type CardRefreshMutationHost = {
  isCurrentToken: (session: Session, token: number) => boolean;
  publishSession: (session: Session) => void;
  loseAccess: (session: Session) => void;
  applyMutationReply: (session: Session, state: ChatCardState) => void;
  maybeStartTrial: (session: Session, state: ChatCardState) => void;
  refresh: () => void;
};

function isForbidden(error: unknown): boolean {
  return error instanceof ApiError && error.status === 403;
}

export async function changeChatCardRefresh(
  session: Session | null,
  id: string,
  action: ChatCardRefreshAction,
  host: CardRefreshMutationHost,
): Promise<boolean> {
  if (!session || !session.connected || session.undoing || session.removing || session.answering) {
    return false;
  }
  const entry = normalizeCardEntries(session.state).find((candidate) => candidate.id === id);
  if (!entry?.refresh) return false;

  const token = session.token;
  let next: ChatCardState;
  try {
    next = await postCardRefresh(session.workspaceId, id, action);
  } catch (error) {
    if (!host.isCurrentToken(session, token)) return false;
    if (isForbidden(error)) {
      host.loseAccess(session);
      return false;
    }
    host.publishSession(session);
    host.refresh();
    return false;
  }

  if (!host.isCurrentToken(session, token)) return false;
  host.applyMutationReply(session, next);
  host.publishSession(session);
  host.maybeStartTrial(session, next);
  return true;
}
