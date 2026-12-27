import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type SessionId,
  type TaskId,
  type TaskSessionState,
  type SessionRecoveryBlockProjection,
} from "@/lib/types/http";
import { SESSION_ENTRY_REQUEST_TIMEOUT_MS } from "@/lib/ws/client";
import { getWebSocketClient } from "@/lib/ws/connection";
import { t } from "@/lib/i18n";
import {
  sessionRecoveryGuardMessage,
  type SessionRecoveryGuardDetails,
} from "@/lib/services/session-recovery-service";

type GuardRefusalStatus = {
  state?: string;
  updated_at?: string;
  worktree_path?: string;
  worktree_branch?: string;
  is_agent_running?: boolean;
};

type GuardRefusalSession = {
  started_at?: string;
  updated_at?: string;
} | null;

type GuardRefusalErrorSetters = {
  setResumptionState: (s: "error") => void;
  setError: (e: string | null) => void;
  setNotice?: (notice: string | null) => void;
  setNoticeKind?: (
    kind: "workspace_read_only" | "inspection_busy" | "sprite_pending" | null,
  ) => void;
};

type GuardRefusalStatusSetters = {
  setTaskSession: (s: {
    id: SessionId;
    task_id: TaskId;
    state: TaskSessionState;
    started_at: string;
    updated_at: string;
    queue_incarnation_id?: string;
    resume_projection_id?: string;
    session_recovery_blocks?: SessionRecoveryBlockProjection[];
  }) => void;
  setWorktreePath: (p: string | null) => void;
  setWorktreeBranch: (p: string | null) => void;
  setAgentctlReady?: (sessionId: string) => void;
};

export async function refreshStatusAfterGuardRefusal(
  taskId: string,
  sessionId: string,
  session: GuardRefusalSession,
  setters: GuardRefusalStatusSetters,
  canContinue: () => boolean,
): Promise<void> {
  const client = getWebSocketClient();
  if (!client) return;
  try {
    const status = await client.request<GuardRefusalStatus>(
      "task.session.status",
      { task_id: taskId, session_id: sessionId },
      SESSION_ENTRY_REQUEST_TIMEOUT_MS,
    );
    if (!status || !canContinue()) return;
    if (status.state) {
      setters.setTaskSession({
        id: toSessionId(sessionId),
        task_id: toTaskId(taskId),
        state: status.state as TaskSessionState,
        started_at: session?.started_at ?? "",
        updated_at: status.updated_at ?? session?.updated_at ?? "",
      });
    }
    setters.setWorktreePath(status.worktree_path ?? null);
    setters.setWorktreeBranch(status.worktree_branch ?? null);
    if (status.is_agent_running && setters.setAgentctlReady) {
      setters.setAgentctlReady(sessionId);
    }
  } catch {
    // Fresh status is best effort and must not become a terminal launch error.
  }
}

export function finishGuardedResumeError(
  setters: GuardRefusalErrorSetters,
  details: SessionRecoveryGuardDetails,
): false {
  setters.setResumptionState("error");
  setters.setNotice?.(null);
  setters.setNoticeKind?.(null);
  setters.setError(sessionRecoveryGuardMessage(details, t));
  return false;
}
