import type { Message } from "@/lib/types/http";
import type { RenderItem } from "./use-processed-messages";

function itemCreatedAt(item: RenderItem): string | undefined {
  if (item.type === "message") return item.message.created_at;
  if (item.type === "turn_group") return item.messages[item.messages.length - 1]?.created_at;
  return undefined;
}

export function insertionIndexAtTime(items: RenderItem[], occurredAt?: string): number {
  if (items.length === 0) return 0;
  const targetTime = occurredAt ? Date.parse(occurredAt) : Number.NaN;
  if (Number.isNaN(targetTime)) return items.length;
  let insertAt = 0;
  let sawTimestamp = false;
  for (let i = 0; i < items.length; i++) {
    const createdAt = itemCreatedAt(items[i]);
    if (!createdAt) continue;
    const itemTime = Date.parse(createdAt);
    if (Number.isNaN(itemTime)) continue;
    sawTimestamp = true;
    if (itemTime <= targetTime) insertAt = i + 1;
  }
  return sawTimestamp ? insertAt : items.length;
}

function insertionIndexForMessageTime(messages: Message[], occurredAt?: string): number {
  if (messages.length === 0) return 0;
  const targetTime = occurredAt ? Date.parse(occurredAt) : Number.NaN;
  if (Number.isNaN(targetTime)) return messages.length;
  let firstDated = 0;
  while (
    firstDated < messages.length &&
    Number.isNaN(Date.parse(messages[firstDated].created_at))
  ) {
    firstDated += 1;
  }
  let insertAt = firstDated;
  let sawTimestamp = false;
  for (let i = firstDated; i < messages.length; i++) {
    const itemTime = Date.parse(messages[i].created_at);
    if (Number.isNaN(itemTime)) continue;
    sawTimestamp = true;
    if (itemTime <= targetTime) insertAt = i + 1;
  }
  return sawTimestamp ? insertAt : messages.length;
}

/** Inserts local-only status rows into render input before activity grouping. */
export function insertLocalMessages(
  messages: Message[],
  localMessages: Message[] | undefined,
): Message[] {
  if (!localMessages?.length) return messages;
  const timeline = [...messages];
  for (const message of localMessages) {
    timeline.splice(insertionIndexForMessageTime(timeline, message.created_at), 0, message);
  }
  return timeline;
}
