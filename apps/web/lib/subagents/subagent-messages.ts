import type { Message } from "@/lib/types/http";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";

function messageTimestamp(value: string | undefined): bigint | null {
  return parseStrictRfc3339Timestamp(value);
}

function chooseNewerMessage(existing: Message, incoming: Message): Message {
  const existingTime = messageTimestamp(existing.updated_at);
  const incomingTime = messageTimestamp(incoming.updated_at);
  if (incomingTime === null && existingTime !== null) return existing;
  if (incomingTime === null || existingTime === null) return incoming;
  return incomingTime >= existingTime ? incoming : existing;
}

function compareMessageOrder(left: Message, right: Message): number {
  const leftTime = messageTimestamp(left.created_at);
  const rightTime = messageTimestamp(right.created_at);
  if (leftTime !== null && rightTime !== null && leftTime !== rightTime) {
    return leftTime < rightTime ? -1 : 1;
  }
  if (left.created_at !== right.created_at) {
    return left.created_at < right.created_at ? -1 : 1;
  }
  if (left.id === right.id) return 0;
  return left.id < right.id ? -1 : 1;
}

export function mergeMessageLists(
  base: readonly Message[],
  incoming: readonly Message[],
): Message[] {
  const byId = new Map<string, Message>();
  for (const message of base) byId.set(message.id, message);
  for (const message of incoming) {
    const existing = byId.get(message.id);
    byId.set(message.id, existing ? chooseNewerMessage(existing, message) : message);
  }
  return [...byId.values()].sort(compareMessageOrder);
}

export function mergeSessionChildMessages(
  sessionMessages: readonly Message[],
  callId: string | null,
): Message[] {
  if (!callId) return [];
  return sessionMessages.filter((message) => message.metadata?.parent_tool_call_id === callId);
}
