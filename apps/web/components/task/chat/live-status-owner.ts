import type { ReactNode } from "react";
import { useAppStore } from "@/components/state-provider";
import type { ToolCallMetadata } from "@/components/task/chat/types";
import { describeActivity, isBackgroundTool } from "@/hooks/chat-activity";
import type { RenderItem } from "@/hooks/use-processed-messages";
import type { TaskSessionState } from "@/lib/types/http";
import { isForegroundRunning } from "./messages/agent-status";
import { isSubagentEffectivelyActive } from "./messages/tool-subagent-message";

function isForegroundGroupOfTurn(item: RenderItem | undefined, turnId: string | null) {
  return (
    item?.type === "turn_group" &&
    !item.activityChip &&
    turnId !== null &&
    item.turnId === turnId &&
    !item.messages.some(isBackgroundTool)
  );
}

function isRunningForegroundGroup(item: RenderItem, turnId: string | null) {
  if (item.type !== "turn_group" || !isForegroundGroupOfTurn(item, turnId)) return false;
  if (item.projected) return item.projected.running;
  const { running, latest } = describeActivity(item.messages);
  const metadata = latest?.metadata as ToolCallMetadata | undefined;
  return running || isSubagentEffectivelyActive(metadata, true);
}

/**
 * The active foreground group owns the live status when it has a running
 * operation, or when it is the transcript tail between operations.
 */
export function useLiveStatusOwner({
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
}): string | null {
  const hasBackgroundWork = useAppStore((state) =>
    sessionId ? state.taskSessions.items[sessionId]?.foreground_activity === "background" : false,
  );
  if (pendingOpeningMessage || !isForegroundRunning(sessionState, isWorking, hasBackgroundWork))
    return null;

  const runningGroup = items.findLast((item) => isRunningForegroundGroup(item, activeTurnId));
  if (runningGroup?.type === "turn_group") return runningGroup.id;

  const tail = items.at(-1);
  return tail?.type === "turn_group" && isForegroundGroupOfTurn(tail, activeTurnId)
    ? tail.id
    : null;
}
