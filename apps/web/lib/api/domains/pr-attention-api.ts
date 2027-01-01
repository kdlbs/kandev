import { fetchJson, type ApiRequestOptions } from "../client";
import type { PRAttentionPage } from "@/lib/types/pr-attention";
const BASE = "/api/v1/github/inbox-attention";
export function listPRAttention(workspaceId: string, cursor?: string, options?: ApiRequestOptions) {
  const query = new URLSearchParams({ workspace_id: workspaceId });
  if (cursor) query.set("cursor", cursor);
  return fetchJson<PRAttentionPage>(`${BASE}?${query}`, options);
}
export function listHiddenPRAttention(
  workspaceId: string,
  cursor?: string,
  options?: ApiRequestOptions,
) {
  const query = new URLSearchParams({ workspace_id: workspaceId, view: "hidden" });
  if (cursor) query.set("cursor", cursor);
  return fetchJson<PRAttentionPage>(`${BASE}?${query}`, options);
}
export function refreshPRAttention(workspaceId: string, signal: AbortSignal) {
  return fetchJson<Record<string, never>>(
    `${BASE}/refresh?workspace_id=${encodeURIComponent(workspaceId)}`,
    {
      init: { method: "POST", signal },
    },
  );
}
