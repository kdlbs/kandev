import { ApiError, fetchJson, fetchResponse } from "@/lib/api/client";
import type { ChatCardState } from "./chat-card-types";

const CARD_BASE = "/api/plugins/chat-card/v1";

function cardUrl(path: string, workspaceId?: string, digest?: string): string {
  const route = digest === undefined ? path : `${path}/${encodeURIComponent(digest)}`;
  if (!workspaceId) return `${CARD_BASE}/${route}`;
  return `${CARD_BASE}/${route}?workspace_id=${encodeURIComponent(workspaceId)}`;
}

export async function fetchCardState(workspaceId: string): Promise<ChatCardState> {
  const response = await fetchJson<{ value: ChatCardState }>(cardUrl("state", workspaceId), {
    cache: "no-store",
  });
  return response.value;
}

export async function fetchCardModule(
  workspaceId: string,
  digest: string,
  signal: AbortSignal,
): Promise<Response> {
  return fetchResponse(cardUrl("module", workspaceId, digest), {
    cache: "no-store",
    init: { signal },
  });
}

export async function fetchCardEntry(
  workspaceId: string,
  operation: string,
  handle: string,
  signal: AbortSignal,
): Promise<Response> {
  return fetchResponse(cardUrl("entry"), {
    init: {
      method: "POST",
      body: JSON.stringify({ workspaceId, operation, handle }),
      signal,
    },
  });
}

export async function postCardValue<T>(
  path: string,
  body: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetchJson<{ value: T }>(cardUrl(path), {
    init: { method: "POST", body: JSON.stringify(body), ...(signal ? { signal } : {}) },
  });
  return response.value;
}

export type CardDataWriteResult = { value: unknown; revision: number };
export type CardDataWriteRequest = {
  workspaceId: string;
  id: string;
  key: string;
  digest: string;
  value: unknown;
  baseRevision: number;
  signal?: AbortSignal;
};

export class CardDataWriteConflict extends Error {
  constructor(
    readonly currentValue: unknown,
    readonly revision: number,
  ) {
    super("Saved card data changed in another place");
  }
}

export async function postCardData(request: CardDataWriteRequest): Promise<CardDataWriteResult> {
  const { workspaceId, id, key, digest, value, baseRevision, signal } = request;
  try {
    const response = await fetchJson<{ value: CardDataWriteResult }>(cardUrl("data"), {
      init: {
        method: "POST",
        body: JSON.stringify({ workspaceId, id, key, digest, value, baseRevision }),
        keepalive: true,
        ...(signal ? { signal } : {}),
      },
    });
    return response.value;
  } catch (error) {
    if (
      error instanceof ApiError &&
      error.status === 409 &&
      error.body &&
      typeof error.body === "object"
    ) {
      const body = error.body as {
        values?: Record<string, { value?: unknown; revision?: unknown }>;
      };
      const current = body.values?.[key];
      if (current && typeof current.revision === "number") {
        throw new CardDataWriteConflict(current.value ?? null, current.revision);
      }
    }
    throw error;
  }
}
