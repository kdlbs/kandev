import { linkToTask } from "@/lib/links";
import type { ChatCardSnapshot } from "./chat-card-types";

export const FROM_CARD_PARAM = "from";
export const FROM_CARD_VALUE = "card";

export type CardOriginChat = {
  href: string;
  gone: boolean;
};

/** Returns the link to the chat that made a card, and whether that chat is known to be gone. */
export function getCardOriginChat(
  snapshot: Pick<ChatCardSnapshot, "card" | "pending" | "refresh">,
): CardOriginChat | null {
  const version = snapshot.card ?? snapshot.pending?.target;
  const taskId = version?.originTaskId?.trim();
  if (!taskId) return null;
  const sessionId = version?.originSessionId?.trim() || undefined;
  return {
    href: linkToTask(taskId, {
      sessionId,
      searchParams: new URLSearchParams({ [FROM_CARD_PARAM]: FROM_CARD_VALUE }),
    }),
    gone: snapshot.refresh?.pauseReason === "chat_gone",
  };
}
