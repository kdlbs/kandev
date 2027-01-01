import { fetchJson } from "../client";

export type ChatMessage = {
  id: string;
  author_type: string;
  author_id?: string;
  body: string;
  created_at: string;
};
export type ChatDelivery = {
  status: string;
  outcome?: string;
  run_id?: string;
  retry_at?: string;
  error?: string;
  activity?: { kind: "thinking" | "message" | "tool_call" | "tool_execute"; at: string };
};
export type ChatHistory = {
  messages: ChatMessage[];
  before: string;
  delivery: Record<string, ChatDelivery>;
  can_reply?: boolean;
};

export function isOwnChatMessage(
  message: Pick<ChatMessage, "author_type" | "author_id">,
  currentUserId: string,
) {
  return (
    message.author_type === "user" && Boolean(currentUserId) && message.author_id === currentUserId
  );
}

export type ChatSubmission =
  | { submission_id: string; body: string; project_id?: string }
  | { retry_id: string };

export function agentChatPath(workspaceId: string, agentId: string) {
  return `/api/v1/office/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}/chat`;
}

export function readAgentChat(path: string, before?: string, signal?: AbortSignal) {
  return fetchJson<ChatHistory>(before ? `${path}?before=${encodeURIComponent(before)}` : path, {
    cache: "no-store",
    init: { signal },
  });
}

export function sendAgentChat(path: string, message: ChatSubmission) {
  return fetchJson<{ message_id: string }>(path, {
    init: { method: "POST", body: JSON.stringify(message) },
  });
}

export function readChatProjectAccess(path: string, signal: AbortSignal) {
  return fetchJson<{ project_ids: string[] }>(path, { cache: "no-store", init: { signal } });
}

export function setChatProjectAccess(path: string, id: string, enabled: boolean) {
  return fetchJson<void>(path + "/" + encodeURIComponent(id), {
    init: { method: "PUT", body: JSON.stringify({ enabled }) },
  });
}
