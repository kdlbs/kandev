import { requestCardApproval } from "./chat-card-approval";
import { normalizeCardEntries, type ChatCardEntry, type ChatCardState } from "./chat-card-types";
import type { Session } from "./chat-card-session";

export type ApprovalMutationHost = {
  isCurrentToken: (session: Session, token: number) => boolean;
  publishSession: (session: Session) => void;
  loseAccess: (session: Session) => void;
  applyMutationReply: (session: Session, state: ChatCardState) => void;
  maybeStartTrial: (session: Session, state: ChatCardState) => void;
  refresh: () => void;
};

function approvalTarget(session: Session | null, id?: string): ChatCardEntry | null {
  if (!session) return null;
  const entries = normalizeCardEntries(session.state);
  const pendingMatches = entries.filter((entry) => entry.pending?.needsApproval);
  if (id) return pendingMatches.find((entry) => entry.id === id) ?? null;
  if (entries.length > 1) return null;
  return pendingMatches[0] ?? null;
}

export async function answerChatCard(
  session: Session | null,
  decision: "allow" | "decline",
  id: string | undefined,
  host: ApprovalMutationHost,
): Promise<void> {
  const pending = approvalTarget(session, id)?.pending;
  if (!session || !session.connected || !pending?.needsApproval || session.answering) return;
  session.answering = true;
  host.publishSession(session);
  const token = session.token;
  const result = await requestCardApproval(decision, session.workspaceId, pending.operation);
  if (!host.isCurrentToken(session, token)) return;
  session.answering = false;
  if (result.forbidden) {
    host.loseAccess(session);
    return;
  }
  const next = result.state;
  if (!next) {
    host.publishSession(session);
    host.refresh();
    return;
  }
  host.applyMutationReply(session, next);
  host.publishSession(session);
  host.maybeStartTrial(session, next);
}
