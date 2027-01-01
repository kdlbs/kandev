import { fetchJson, type ApiRequestOptions } from "../client";
import type {
  InboxHiddenRequest,
  InboxPage,
  InboxUpdateItem,
  InboxUpdatesPage,
} from "@/lib/types/inbox";
import type { UnansweredClarificationPage } from "@/lib/types/clarification-inbox";

const BASE = "/api/v1/inbox";
const UNANSWERED_BASE = "/api/v1/clarification-inbox/unanswered";

export function listUnansweredClarifications(
  workspaceId: string,
  options?: ApiRequestOptions,
  cursor?: string,
): Promise<UnansweredClarificationPage> {
  const query = new URLSearchParams({ workspace_id: workspaceId });
  if (cursor) query.set("cursor", cursor);
  return fetchJson<UnansweredClarificationPage>(`${UNANSWERED_BASE}?${query}`, options);
}

export function closeUnansweredClarification(pendingId: string, options?: ApiRequestOptions) {
  return fetchJson<void>(`${UNANSWERED_BASE}/${encodeURIComponent(pendingId)}/close`, {
    ...options,
    init: { ...options?.init, method: "POST" },
  });
}

export function closeAnsweredUnansweredClarification(
  pendingId: string,
  messageId: string,
  sessionId: string,
  options?: ApiRequestOptions,
) {
  return fetchJson<void>(`${UNANSWERED_BASE}/${encodeURIComponent(pendingId)}/late-answer`, {
    ...options,
    init: {
      ...options?.init,
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ message_id: messageId, session_id: sessionId }),
    },
  });
}

export function listInbox(
  workspaceId: string,
  view: InboxPage["view"] = "needs-you",
  options?: ApiRequestOptions,
): Promise<InboxPage> {
  const query = new URLSearchParams({ workspace_id: workspaceId, view });
  return fetchJson<InboxPage>(`${BASE}?${query}`, options);
}

export function listInboxUpdates(
  workspaceId: string,
  options?: ApiRequestOptions,
): Promise<InboxUpdatesPage> {
  const query = new URLSearchParams({ workspace_id: workspaceId, view: "updates" });
  return fetchJson<InboxUpdatesPage>(`${BASE}?${query}`, options);
}

export function markInboxUpdatesRead(
  workspaceId: string,
  updates: Pick<InboxUpdateItem, "session_id" | "message_id">[],
  options?: ApiRequestOptions,
) {
  return fetchJson<void>(`${BASE}/updates/read`, {
    ...options,
    init: {
      ...options?.init,
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ workspace_id: workspaceId, updates }),
    },
  });
}

export function hideInboxItem(request: InboxHiddenRequest, options?: ApiRequestOptions) {
  return fetchJson<void>(`${BASE}/hidden`, {
    ...options,
    init: {
      ...options?.init,
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(request),
    },
  });
}

export function restoreInboxItem(
  workspaceId: string,
  kind: InboxHiddenRequest["kind"],
  key: string,
  options?: ApiRequestOptions,
) {
  const query = new URLSearchParams({ workspace_id: workspaceId, kind, key });
  return fetchJson<void>(`${BASE}/hidden?${query}`, {
    ...options,
    init: { ...options?.init, method: "DELETE" },
  });
}
