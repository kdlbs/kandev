import { useAppStore } from "@/components/state-provider";
import { useSession } from "@/hooks/domains/session/use-session";
import { useTask } from "@/hooks/use-task";
import type { TaskSession } from "@/lib/types/http";
import { isSessionWorking } from "@/lib/session-working";
import { deriveSessionInputMode } from "./session-input-mode";

export function deriveSessionFlags(session: TaskSession | null | undefined) {
  const state = session?.state;
  const errorMessage = session?.error_message;
  const isStarting = state === "STARTING";
  // Every RUNNING turn queues composer input; concurrent handoff and steering
  // experiments are withdrawn, so legacy activity fields never open a direct path.
  const inputMode = deriveSessionInputMode(session);
  const isAgentBusy = inputMode === "queue";
  // `isWorking` drives the spinner/affordance: any live turn (generating OR
  // background-idle) plus STARTING — it must stay up through (b).
  const isWorking = isSessionWorking(session);
  const isFailed = state === "FAILED" || state === "CANCELLED";
  const isCompleted = state === "COMPLETED";
  const needsRecovery = state === "WAITING_FOR_INPUT" && !!errorMessage;
  return {
    inputMode,
    isStarting,
    isWorking,
    isAgentBusy,
    isFailed,
    isCompleted,
    needsRecovery,
  };
}

type UseSessionStateOptions = {
  taskIdHint?: string | null;
  detailActive?: boolean;
};

export function useSessionState(sessionId: string | null, options: UseSessionStateOptions = {}) {
  const { taskIdHint = null } = options;
  const detailActive = options.detailActive ?? true;
  const activeTaskId = useAppStore((state) => state.tasks.activeTaskId);
  const activeSessionId = useAppStore((state) => state.tasks.activeSessionId);

  // Validate that active session belongs to the active task before using it.
  // This prevents showing messages from an unrelated session when navigating
  // to a task that has no sessions yet (activeSessionId may still hold the
  // old session from the previous task).
  const activeSessionData = useAppStore((state) =>
    activeSessionId ? (state.taskSessions.items[activeSessionId] ?? null) : null,
  );
  const validatedActiveSessionId =
    activeSessionData && activeSessionData.task_id === activeTaskId ? activeSessionId : null;

  const resolvedSessionId = sessionId ?? validatedActiveSessionId;

  const { session } = useSession(resolvedSessionId, { detailActive });
  const taskId = session?.task_id ?? taskIdHint ?? null;
  const task = useTask(taskId, detailActive);
  const prepareStatus = useAppStore((state) =>
    resolvedSessionId ? state.prepareProgress.bySessionId[resolvedSessionId]?.status : undefined,
  );

  const taskDescription = task?.description ?? null;
  const flags = deriveSessionFlags(session);
  const isPreparingEnvironment = prepareStatus === "preparing";

  return {
    resolvedSessionId,
    session,
    task,
    taskId,
    taskDescription,
    ...flags,
    isStarting: flags.isStarting || isPreparingEnvironment,
    isWorking: flags.isWorking || isPreparingEnvironment,
    // Exposed separately so consumers that gate on "is the executor still
    // bootstrapping" (e.g. the chat input "agent is still being set up"
    // tooltip) can distinguish a brief STARTING transition — which every
    // session passes through, including local quick-chat — from an active
    // Docker / Sprites prepare-environment phase.
    isPreparingEnvironment,
  };
}
