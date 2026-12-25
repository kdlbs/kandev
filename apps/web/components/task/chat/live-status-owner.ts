import type { ReactNode } from "react";
import { useAppStore } from "@/components/state-provider";
import { isBackgroundTool } from "@/hooks/chat-activity";
import type { RenderItem } from "@/hooks/use-processed-messages";
import type { TaskSessionState } from "@/lib/types/http";
import { isForegroundRunning } from "./messages/agent-status";

function isForegroundGroupOfTurn(item: RenderItem | undefined, turnId: string | null) {
  return (
    item?.type === "turn_group" &&
    !item.activityChip &&
    turnId !== null &&
    item.turnId === turnId &&
    !item.messages.some(isBackgroundTool)
  );
}

/**
 * Whether the last transcript row shows the live status instead of AgentStatus.
 * Ignores call status, which changes on every call and would add and remove a row.
 */
export function useTailOwnsLiveStatus({
  items,
  sessionId,
  sessionState,
  isWorking,
  activeTurnId,
  pendingOpeningMessage,
}: {
  items: RenderItem[];
  sessionId: string | null;
  sessionState?: TaskSessionState;
  isWorking: boolean;
  activeTurnId: string | null;
  pendingOpeningMessage?: ReactNode;
}): boolean {
  const hasBackgroundWork = useAppStore((state) =>
    sessionId ? state.taskSessions.items[sessionId]?.foreground_activity === "background" : false,
  );
  return (
    !pendingOpeningMessage &&
    isForegroundRunning(sessionState, isWorking, hasBackgroundWork) &&
    isForegroundGroupOfTurn(items.at(-1), activeTurnId)
  );
}
