import { generateUUID } from "@/lib/utils";
import { requestPage } from "./chat-card-page";
import type { Session } from "./chat-card-session";
import { normalizeCardEntries, type ChatCardState } from "./chat-card-types";
import type { PageResult } from "./chat-card-page";

export type PageMutationHost = {
  isCurrentToken: (session: Session, token: number) => boolean;
  publishSession: (session: Session) => void;
  loseAccess: (session: Session) => void;
  applyMutationReply: (session: Session, state: ChatCardState) => void;
  maybeStartTrial: (session: Session, state: ChatCardState) => void;
  refresh: () => void;
};

function pageChangeAllowed(
  session: Session,
  entry: ReturnType<typeof normalizeCardEntries>[number],
  page: boolean,
) {
  return (
    session.connected &&
    Boolean(entry.card || entry.pending) &&
    Boolean(entry.page) !== page &&
    !session.removing &&
    !session.undoing &&
    !session.answering
  );
}

export async function changeChatCardPage(
  session: Session | null,
  id: string,
  page: boolean,
  host: PageMutationHost,
): Promise<boolean> {
  if (!session) return false;
  const entry = normalizeCardEntries(session.state).find((item) => item.id === id);
  if (!entry || !pageChangeAllowed(session, entry, page)) return false;
  session.removing = true;
  host.publishSession(session);
  const token = session.token;
  const result = await requestPage(session.workspaceId, {
    workspaceId: session.workspaceId,
    id: entry.id,
    revision: entry.revision,
    requestId: generateUUID(),
    page,
  });
  if (!host.isCurrentToken(session, token)) return false;
  session.removing = false;
  if (session.answering) {
    host.publishSession(session);
    return false;
  }
  if (result.forbidden) {
    host.loseAccess(session);
    return false;
  }
  if (!result.state) {
    host.publishSession(session);
    host.refresh();
    return false;
  }
  return completePageMutation(session, result, id, page, host);
}

function completePageMutation(
  session: Session,
  result: PageResult,
  id: string,
  page: boolean,
  host: PageMutationHost,
): boolean {
  const next = result.state;
  if (!next) return false;
  const entry = normalizeCardEntries(next).find((candidate) => candidate.id === id);
  host.applyMutationReply(session, next);
  host.publishSession(session);
  host.maybeStartTrial(session, next);
  return Boolean(entry && Boolean(entry.page) === page);
}
