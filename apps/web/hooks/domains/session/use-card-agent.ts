import { useMemo } from "react";
import { useAppStore } from "@/components/state-provider";
import type { SubagentTaskPayload } from "@/components/task/chat/types";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { Message } from "@/lib/types/http";
import { subagentRunFromMessage } from "@/lib/subagents/subagent-run-from-message";
import { buildAgentViews, isTurnOpen, type AgentView } from "@/lib/subagents/subagent-views";

const EMPTY_WORKLOADS: WorkloadRunObservation[] = [];

/** Describes an agent from its launch card, for a launch that the roster does not list. */
export function useCardAgent(sessionId: string, card: Message | null): AgentView | null {
  const workloads = useAppStore(
    (state) => state.backgroundWork.workloadsBySessionId[sessionId] ?? EMPTY_WORKLOADS,
  );
  const turnActive = useAppStore((state) => isTurnOpen(state.taskSessions.items[sessionId]));
  const activeTurnId = useAppStore((state) => state.turns.activeBySession[sessionId]);
  return useMemo(() => {
    if (!card) return null;
    const metadata = card.metadata as
      | { normalized?: { subagent_task?: SubagentTaskPayload } }
      | undefined;
    const run = subagentRunFromMessage(card, metadata?.normalized?.subagent_task);
    const views = buildAgentViews({ runs: [run], workloads, turnActive, activeTurnId });
    return views.find((view) => view.id === run.tool_call_id) ?? null;
  }, [activeTurnId, card, turnActive, workloads]);
}
