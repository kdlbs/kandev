import { ApiError } from "@/lib/api/client";
import { fetchCardState, postCardValue } from "./chat-card-api";
import type { ChatCardState } from "./chat-card-types";

export type PageBody = {
  workspaceId: string;
  id: string;
  revision: number;
  requestId: string;
  page: boolean;
};
export type PageResult = { state: ChatCardState | null; forbidden: boolean };

function isForbidden(error: unknown): boolean {
  return error instanceof ApiError && error.status === 403;
}

async function postOnce(body: PageBody): Promise<{ state?: ChatCardState; forbidden?: boolean }> {
  try {
    return { state: await postCardValue<ChatCardState>("page", body) };
  } catch (error) {
    return isForbidden(error) ? { forbidden: true } : {};
  }
}

async function readState(workspaceId: string): Promise<ChatCardState | null> {
  try {
    return await fetchCardState(workspaceId);
  } catch {
    return null;
  }
}

function shouldRetry(state: ChatCardState | null, body: PageBody): boolean {
  if (!state) return true;
  if (!state.cards) return state.revision === body.revision;
  const entry = state.cards.find((card) => card.id === body.id);
  return Boolean(entry && entry.revision === body.revision && entry.page !== body.page);
}

export async function requestPage(workspaceId: string, body: PageBody): Promise<PageResult> {
  const first = await postOnce(body);
  if (first.forbidden) return { state: null, forbidden: true };
  if (first.state) return { state: first.state, forbidden: false };
  const after = await readState(workspaceId);
  if (after && !shouldRetry(after, body)) return { state: after, forbidden: false };
  const second = await postOnce(body);
  if (second.forbidden) return { state: null, forbidden: true };
  if (second.state) return { state: second.state, forbidden: false };
  return { state: await readState(workspaceId), forbidden: false };
}
