import { fetchJson } from "../client";

export type ChatMessage = { id: string; author_type: string; body: string; created_at: string };
export type ChatDelivery = {
  status: string;
  run_id?: string;
  retry_at?: string;
  error?: string;
  activity?: { kind: "thinking" | "message" | "tool_call" | "tool_execute"; at: string };
};
export type ChatHistory = {
  messages: ChatMessage[];
  before: string;
  delivery: Record<string, ChatDelivery>;
};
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
