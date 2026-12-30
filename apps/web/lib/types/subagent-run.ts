import type { Message } from "./http";

export type SubagentRun = {
  tool_call_id: string;
  parent_tool_call_id?: string;
  source_message_id?: string;
  /** The turn that holds the launch call. */
  turn_id?: string;
  title?: string;
  subagent_type?: string;
  model?: string;
  total_tokens?: number;
  tool_use_count?: number;
  duration_ms?: number;
  agent_id?: string;
  child_session_id?: string;
  tool_status?: string;
  agent_status?: string;
  is_async: boolean;
  observed_at: string;
  settled_at?: string;
  updated_at: string;
  result_preview?: string;
  has_details: boolean;
  /** The agent has a pending request that the user must answer. */
  waiting?: boolean;
};

export type SubagentRunUpdate = SubagentRun & {
  session_id: string;
};

export type SubagentRunsResponse = {
  subagents: SubagentRun[];
};

export type SubagentMessagesResponse = {
  card?: Message;
  messages: Message[];
  total: number;
  has_more: boolean;
  cursor: string;
};
