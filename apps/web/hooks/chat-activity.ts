import type { Message, MessageType } from "@/lib/types/http";
import {
  readMonitorView,
  isSubagentMessage,
  isContextCompactionMessage,
  isRichOutputMessage,
  type ToolCallMetadata,
} from "@/components/task/chat/types";
import { normalizeToolCallStatus } from "@/lib/utils/tool-call-status";
import type { RenderItem } from "./use-processed-messages";

const ACTIVITY_MESSAGE_TYPES: Set<MessageType> = new Set([
  "thinking",
  "tool_call",
  "tool_edit",
  "tool_read",
  "tool_execute",
  "tool_search",
]);

export function isBackgroundTool(message: Message) {
  return (
    (message.metadata as ToolCallMetadata | undefined)?.normalized?.shell_exec?.background === true
  );
}

function isActivity(message: Message) {
  const generic = (message.metadata as ToolCallMetadata | undefined)?.normalized?.generic;
  if (readMonitorView(generic)) return false;
  return (
    message.type &&
    ACTIVITY_MESSAGE_TYPES.has(message.type) &&
    !isSubagentMessage(message) &&
    !isContextCompactionMessage(message) &&
    !isRichOutputMessage(message)
  );
}

export function groupActivityMessages(messages: Message[], compact = false): RenderItem[] {
  const items: RenderItem[] = [];
  let run: Message[] = [];
  function flush() {
    const first = run[0];
    if (!first) return;
    if (compact || run.length > 1)
      items.push({
        type: "turn_group",
        id: `turn-group-${first.id}`,
        turnId: first.turn_id ?? null,
        messages: run,
      });
    else items.push({ type: "message", message: first });
    run = [];
  }
  for (const message of messages) {
    const separate = compact && isBackgroundTool(message);
    if (separate || !message.turn_id || run[0]?.turn_id !== message.turn_id) flush();
    if (
      !isActivity(message) ||
      (!compact && !message.turn_id) ||
      (compact && message.type === "thinking" && !run.length)
    ) {
      flush();
      items.push({ type: "message", message });
      continue;
    }
    run.push(message);
    if (separate) flush();
  }
  flush();
  return items;
}

export function activityStatus(message: Message) {
  const meta = message.metadata as ToolCallMetadata | undefined;
  const code = meta?.normalized?.shell_exec?.output?.exit_code;
  const status = normalizeToolCallStatus(meta?.status);
  if (status === "complete" && typeof code === "number" && code !== 0) return "error";
  return status;
}

export function describeActivity(messages: Message[]) {
  const tools = messages.filter((m) => m.type !== "thinking");
  const running = tools.findLast((m) => {
    const state = activityStatus(m);
    return state === "running" || state === "pending";
  });
  return {
    count: tools.length,
    latest: running ?? tools.at(-1),
    running: !!running,
    failed: tools.some((m) => activityStatus(m) === "error"),
    cancelled: tools.some((m) => activityStatus(m) === "cancelled"),
  };
}
