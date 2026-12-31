import type { RenderItem } from "@/hooks/use-processed-messages";
import type { Message } from "@/lib/types/http";

function collectChildIds(message: Message, children: Map<string, Message[]>, seen: Set<string>) {
  const callId = message.metadata?.tool_call_id;
  if (message.type !== "tool_call" || typeof callId !== "string" || seen.has(callId)) return [];
  seen.add(callId);
  const ids: string[] = [];
  for (const child of children.get(callId) ?? []) {
    ids.push(child.id, ...collectChildIds(child, children, seen));
  }
  return ids;
}

/**
 * IDs of the messages a transcript row stands for, so navigation to a hidden
 * message lands on its row. `path` is the located target's ancestry, outermost first.
 */
export function rowMemberIds(
  item: RenderItem,
  children: Map<string, Message[]>,
  path?: readonly string[],
): string | undefined {
  if (item.type === "turn_group") return item.messages.map((message) => message.id).join(" ");
  if (item.type !== "message") return undefined;
  const { message } = item;
  const ids = new Set(collectChildIds(message, children, new Set()));
  const position = path?.indexOf(message.id) ?? -1;
  if (path && position >= 0) for (const id of path.slice(position + 1)) ids.add(id);
  return ids.size > 0 ? [...ids].join(" ") : undefined;
}
