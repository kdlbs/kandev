import { useMemo } from "react";
import { useAppStore } from "@/components/state-provider";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import { readReplyOutcome } from "@/lib/ws/handlers/empty-turn-notice";

export function useConfigurationFeedbackMessages(sessionId: string | null, taskId: string | null) {
  const rows = useAppStore((state) =>
    sessionId ? state.configurationFeedback.bySessionId[sessionId] : undefined,
  );
  return useMemo(() => {
    if (!sessionId || !taskId || !rows?.length) return undefined;
    return rows.map(
      (row): Message => ({
        id: row.id,
        session_id: toSessionId(sessionId),
        task_id: toTaskId(taskId),
        author_type: "agent",
        type: "status",
        created_at: row.createdAt,
        content: "",
        metadata: { configuration_picker_feedback: true },
      }),
    );
  }, [rows, sessionId, taskId]);
}

export function useTurnReplyOutcomes(
  turns:
    | Array<{ id: string; metadata?: Record<string, unknown>; completed_at?: string }>
    | undefined,
) {
  return useMemo(() => {
    if (!turns?.length) return undefined;
    const outcomes = turns.flatMap((turn) => {
      const replyOutcome = readReplyOutcome(turn.metadata);
      return replyOutcome
        ? [{ turnId: turn.id, replyOutcome, completedAt: turn.completed_at }]
        : [];
    });
    return outcomes.length > 0 ? outcomes : undefined;
  }, [turns]);
}
