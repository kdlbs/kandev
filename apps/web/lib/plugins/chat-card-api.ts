import { fetchJson, fetchResponse } from "@/lib/api/client";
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

export async function postCardData(
  workspaceId: string,
  id: string,
  key: string,
  value: unknown,
  signal?: AbortSignal,
): Promise<void> {
  await fetchResponse(cardUrl("data"), {
    init: {
      method: "POST",
      body: JSON.stringify({ workspaceId, id, key, value }),
      keepalive: true,
      ...(signal ? { signal } : {}),
    },
  });
}
