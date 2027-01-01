import type { SubagentTaskPayload, ToolCallMetadata } from "@/components/task/chat/types";
import type { Message } from "@/lib/types/http";
import type { SubagentRun } from "@/lib/types/subagent-run";
import { firstResultLine } from "@/components/task/chat/subagents/agent-row-text";

export function nonEmpty(value: string | null | undefined): string | undefined {
  if (!value) return undefined;
  return value.trim() ? value : undefined;
}

export function firstNonEmpty(...values: Array<string | null | undefined>): string | undefined {
  for (const value of values) {
    const found = nonEmpty(value);
    if (found) return found;
  }
  return undefined;
}

function orDefault(value: string | undefined, fallback: string): string {
  return nonEmpty(value) ?? fallback;
}

export function subagentRunFromMessage(
  comment: Message,
  taskInput: SubagentTaskPayload | undefined,
): SubagentRun {
  const metadata: ToolCallMetadata = (comment.metadata as ToolCallMetadata | undefined) ?? {};
  const task: SubagentTaskPayload = taskInput ?? {};
  const result = task.result_text;
  return {
    tool_call_id: orDefault(metadata.tool_call_id, comment.id),
    parent_tool_call_id: metadata.parent_tool_call_id,
    source_message_id: comment.id,
    turn_id: nonEmpty(comment.turn_id),
    title: firstNonEmpty(task.description, comment.content),
    subagent_type: nonEmpty(task.subagent_type),
    model: nonEmpty(task.model),
    total_tokens: task.total_tokens,
    tool_use_count: task.tool_use_count,
    duration_ms: task.duration_ms,
    agent_id: nonEmpty(task.agent_id),
    child_session_id: nonEmpty(task.child_session_id),
    tool_status: metadata.status,
    agent_status: task.status,
    is_async: Boolean(task.is_async) || task.status === "async_launched",
    observed_at: comment.created_at,
    updated_at: orDefault(comment.updated_at, comment.created_at),
    result_preview: firstResultLine(result) || undefined,
    has_details: Boolean(task.prompt || result),
  };
}
