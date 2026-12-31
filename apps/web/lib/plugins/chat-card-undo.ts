import { ApiError } from "@/lib/api/client";
import { fetchCardState, postCardValue } from "./chat-card-api";
import type { ChatCardState } from "./chat-card-types";

type UndoBody = { workspaceId: string; id?: string; revision: number; requestId: string };
type UndoAttempt = { state?: ChatCardState; error?: unknown; forbidden?: boolean };
export type UndoResult = { state: ChatCardState | null; forbidden: boolean };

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

function shouldRetryUndo(state: ChatCardState | null, id: string, revision: number): boolean {
  if (!state) return true;
  if (state.cards) {
    const card = state.cards.find((entry) => entry.id === id);
    if (!card) return false;
    return card.revision === revision;
  }
  return state.revision === revision || !state.card;
}

async function postUndoOnce(body: UndoBody): Promise<UndoAttempt> {
  try {
    return { state: await postCardValue<ChatCardState>("undo", body) };
  } catch (error) {
    if (isForbidden(error)) return { forbidden: true };
    return { error };
  }
}

export async function requestUndo(workspaceId: string, body: UndoBody): Promise<UndoResult> {
  const first = await postUndoOnce(body);
  if (first.forbidden) return { state: null, forbidden: true };
  if (first.state) return { state: first.state, forbidden: false };
  const after = await readState(workspaceId);
  if (after && !shouldRetryUndo(after, body.id ?? "", body.revision)) {
    return { state: after, forbidden: false };
  }
  const second = await postUndoOnce(body);
  if (second.forbidden) return { state: null, forbidden: true };
  if (second.state) return { state: second.state, forbidden: false };
  return { state: await readState(workspaceId), forbidden: false };
}
