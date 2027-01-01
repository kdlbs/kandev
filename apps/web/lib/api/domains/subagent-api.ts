import { fetchJson, type ApiRequestOptions } from "../client";
import type { SubagentMessagesResponse, SubagentRunsResponse } from "@/lib/types/subagent-run";

export type SubagentMessageListParams = {
  before?: string;
  limit?: number;
};

export async function listSubagents(
  sessionId: string,
  options?: ApiRequestOptions,
): Promise<SubagentRunsResponse> {
  return fetchJson<SubagentRunsResponse>(
    `/api/v1/task-sessions/${encodeURIComponent(sessionId)}/subagents`,
    options,
  );
}

export async function listSubagentMessages(
  sessionId: string,
  callId: string,
  params?: SubagentMessageListParams,
  options?: ApiRequestOptions,
): Promise<SubagentMessagesResponse> {
  const query = new URLSearchParams();
  if (params?.before) query.set("before", params.before);
  if (params?.limit !== undefined) query.set("limit", String(params.limit));
  const suffix = query.toString();
  return fetchJson<SubagentMessagesResponse>(
    `/api/v1/task-sessions/${encodeURIComponent(sessionId)}/subagents/${encodeURIComponent(callId)}/messages${suffix ? `?${suffix}` : ""}`,
    options,
  );
}
