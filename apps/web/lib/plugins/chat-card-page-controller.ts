import { generateUUID } from "@/lib/utils";
import { requestPage } from "./chat-card-page";
import type { Session } from "./chat-card-session";
import { normalizeCardEntries, type ChatCardState } from "./chat-card-types";
import type { PageResult } from "./chat-card-page";

export type PageMutationHost = {
  isCurrentToken: (session: Session, token: number) => boolean;
  publishSession: (session: Session) => void;
  loseAccess: (session: Session) => void;
  applyServerState: (session: Session, state: ChatCardState) => void;
  maybeStartTrial: (session: Session, state: ChatCardState) => void;
  hasPending: (state: ChatCardState | null) => boolean;
  refresh: () => void;
};

export async function changeChatCardPage(
  session: Session | null,
  id: string,
  page: boolean,
  host: PageMutationHost,
): Promise<void> {
  const entry = normalizeCardEntries(session?.state ?? null).find((item) => item.id === id);
  if (
    !session ||
    !session.connected ||
    !entry ||
    (!entry.card && !entry.pending) ||
    Boolean(entry.page) === page ||
    session.removing ||
    session.undoing
  )
    return;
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
  if (!host.isCurrentToken(session, token)) return;
  session.removing = false;
  if (result.forbidden) {
    host.loseAccess(session);
    return;
  }
  if (!result.state) {
    host.publishSession(session);
    host.refresh();
    return;
  }
  completePageMutation(session, result, host);
}

function completePageMutation(session: Session, result: PageResult, host: PageMutationHost): void {
  const next = result.state;
  if (!next) return;
  host.applyServerState(session, next);
  host.publishSession(session);
  host.maybeStartTrial(session, next);
  if (!host.hasPending(next)) host.refresh();
}
