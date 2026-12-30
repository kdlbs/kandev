import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import type { Message } from "@/lib/types/http";
import { summaryAction, useActivityLabel } from "../messages/activity-label";

function latestTool(messages: readonly Message[] | undefined, callId: string) {
  return messages?.findLast(
    (message) =>
      message.type?.startsWith("tool_") && message.metadata?.parent_tool_call_id === callId,
  );
}

/**
 * The newest tool a running agent used. The compact timeline omits child tools,
 * so live messages come first and the server's row summary covers a fresh load.
 */
export function useAgentLatestStep(
  sessionId: string,
  callId: string,
  sourceMessageId: string | undefined,
  active: boolean,
): string | null {
  const { t } = useTranslation();
  const tool = useAppStore((state) =>
    active ? latestTool(state.messages.bySession[sessionId], callId) : undefined,
  );
  const summary = useAppStore((state) => {
    if (!active || !sourceMessageId) return undefined;
    const row = state.messages.timelineBySession?.[sessionId]?.rows.find(
      (candidate) => candidate.id === sourceMessageId,
    );
    return row?.type === "message" ? row.children?.latest_action : undefined;
  });
  const label = useActivityLabel(tool);
  if (tool) return label;
  return summary ? summaryAction(t, summary) : null;
}
