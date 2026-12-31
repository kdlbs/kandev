import { ApiError } from "@/lib/api/client";
import { fetchCardState, postCardValue } from "./chat-card-api";
import type { ChatCardState } from "./chat-card-types";

type RemoveBody = { workspaceId: string; id: string; revision: number; requestId: string };
type RemoveAttempt = { state?: ChatCardState; error?: unknown; forbidden?: boolean };
export type RemoveResult = { state: ChatCardState | null; forbidden: boolean };

function isForbidden(error: unknown): boolean {
  return error instanceof ApiError && error.status === 403;
}

async function readState(workspaceId: string): Promise<ChatCardState | null> {
  try {
    return await fetchCardState(workspaceId);
  } catch {
    return null;
  }
}

function shouldRetryRemove(state: ChatCardState | null, id: string, revision: number): boolean {
  if (!state) return true;
  if (state.cards) {
    const card = state.cards.find((entry) => entry.id === id);
    if (!card) return false;
    return card.revision === revision;
  }
  return state.revision === revision;
}

async function postRemoveOnce(body: RemoveBody): Promise<RemoveAttempt> {
  try {
    return { state: await postCardValue<ChatCardState>("remove", body) };
  } catch (error) {
    if (isForbidden(error)) return { forbidden: true };
    return { error };
  }
}

export async function requestRemove(workspaceId: string, body: RemoveBody): Promise<RemoveResult> {
  const first = await postRemoveOnce(body);
  if (first.forbidden) return { state: null, forbidden: true };
  if (first.state) return { state: first.state, forbidden: false };
  const after = await readState(workspaceId);
  if (after && !shouldRetryRemove(after, body.id, body.revision)) {
    return { state: after, forbidden: false };
  }
  const second = await postRemoveOnce(body);
  if (second.forbidden) return { state: null, forbidden: true };
  if (second.state) return { state: second.state, forbidden: false };
  return { state: await readState(workspaceId), forbidden: false };
}
