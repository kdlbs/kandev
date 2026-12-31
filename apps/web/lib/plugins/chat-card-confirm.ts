import { ApiError } from "@/lib/api/client";
import { fetchCardState, postCardValue } from "./chat-card-api";
import type { ChatCardState } from "./chat-card-types";

type Settled = { state?: ChatCardState; error?: unknown };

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

function isCommittedState(state: ChatCardState | null, operation: string): state is ChatCardState {
  if (!state || state.pending || state.last?.operation !== operation) return false;
  return state.last.status === "applied" || state.last.status === "restored";
}

async function postConfirmOnce(
  body: Record<string, unknown>,
  signal: AbortSignal,
): Promise<Settled> {
  try {
    return { state: await postCardValue<ChatCardState>("confirm", body, signal) };
  } catch (error) {
    if (isForbidden(error)) throw error;
    return { error };
  }
}

export class TrialConfirmError extends Error {
  constructor(
    cause: unknown,
    readonly state: ChatCardState | null,
  ) {
    super(cause instanceof Error ? cause.message : String(cause), { cause });
    this.name = "TrialConfirmError";
  }
}

/** Confirms a claimed trial, reading state before retrying a lost reply. */
export async function confirmTrialChange(
  workspaceId: string,
  operation: string,
  handle: string,
  signal: AbortSignal,
): Promise<ChatCardState> {
  const body = { workspaceId, operation, handle };
  const first = await postConfirmOnce(body, signal);
  if (first.state) return first.state;
  const state = await readState(workspaceId);
  if (isCommittedState(state, operation)) return state;
  if (state && state.pending?.operation !== operation)
    throw new TrialConfirmError(first.error, state);
  const second = await postConfirmOnce(body, signal);
  if (second.state) return second.state;
  const after = await readState(workspaceId);
  if (isCommittedState(after, operation)) return after;
  throw new TrialConfirmError(second.error, after ?? state);
}
