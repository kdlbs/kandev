import {
  launchSession,
  type LaunchActivationSource,
  type LaunchSessionRequest,
  type LaunchSessionResponse,
} from "@/lib/services/session-launch-service";
import {
  buildResumeRequest,
  buildRestoreWorkspaceRequest,
} from "@/lib/services/session-launch-helpers";
import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type SessionId,
  type TaskId,
  type TaskSessionState,
  type SessionRecoveryBlockProjection,
} from "@/lib/types/http";
import {
  runtimeCleanupFailureCauses,
  resolveRequestErrorMessage,
  recoveryInspectionBusyDetails,
  recoveryInspectionBusyMessage,
  sessionRecoveryGuardDetails,
  sessionRecoveryGuardMessage,
  type SessionRecoveryGuardDetails,
} from "@/lib/services/session-recovery-service";
import { isLaunchStateRegression } from "@/lib/session-state";
import { t } from "@/lib/i18n";
import { WebSocketRequestError } from "@/lib/ws/client";
import type { WorkspaceRestorationCallbacks } from "./use-workspace-restoration";
import {
  finishGuardedResumeError,
  refreshStatusAfterGuardRefusal,
} from "./session-guard-refusal-status";
import type { WorkspaceRestorationAttempt } from "@/lib/state/slices/session-runtime/workspace-restoration";

export type { SessionStatus } from "./session-resumption-status";

export type TaskArchiveState = boolean | null;

// i18n-exempt: backend conflict discriminator, not user-facing copy.
const TASK_ARCHIVED_KIND = "task_archived";

export type ResumptionState = "idle" | "checking" | "resuming" | "resumed" | "running" | "error";
export type SessionRecoveryNoticeKind =
  | "workspace_read_only"
  | "inspection_busy"
  | "sprite_pending";

export type SessionRecoveryFailure =
  | {
      outcome: "workspace_read_only";
      resumeError: string;
      resumeCauses?: import("@/lib/types/task-status-summary").AgentErrorCause[];
    }
  | {
      outcome: "recovery_failed";
      resumeError: string;
      resumeCauses?: import("@/lib/types/task-status-summary").AgentErrorCause[];
      restoreError: string;
      workspaceAttemptId?: string;
    }
  | {
      outcome: "status_unavailable";
      kind: "timeout" | "request";
      statusError: string;
    };

export type ResumeStateSetter = {
  setResumptionState: (s: ResumptionState) => void;
  setError: (e: string | null) => void;
  setNotice?: (notice: string | null) => void;
  setNoticeKind?: (kind: SessionRecoveryNoticeKind | null) => void;
  setWorktreePath: (p: string | null) => void;
  setWorktreeBranch: (p: string | null) => void;
  setTaskSession: (s: {
    id: SessionId;
    task_id: TaskId;
    state: TaskSessionState;
    started_at: string;
    updated_at: string;
    queue_incarnation_id?: string;
    agent_execution_id?: string;
    resume_projection_id?: string;
    metadata?: Record<string, unknown>;
    session_recovery_blocks?: SessionRecoveryBlockProjection[];
  }) => void;
  /** Updates the captured session row even when the active view has changed. */
  setTaskSessionUnscoped?: ResumeStateSetter["setTaskSession"];
  setAgentctlReady?: (sessionId: string) => void;
  /** Records/clears the resume-skipped marker (prevent-auto-start-on-open). */
  setResumeSkipped?: (sessionId: string, skipped: boolean) => void;
  /** Reads the session row live from the store (monotonic hydration guard). */
  getLiveSession?: (sessionId: string) => SessionLike;
  /** Retains the causes from automatic resume and workspace-restore attempts. */
  setRecoveryFailure?: (failure: SessionRecoveryFailure | null) => void;
  /** Publishes restore_workspace outcomes separately from agent recovery. */
  workspaceRestoration?: WorkspaceRestorationCallbacks;
  /** Refreshes the owning task after a typed archive conflict. */
  onTaskArchiveConflict?: () => void;
};

export type SessionLike = {
  started_at?: string;
  updated_at?: string;
  state?: string;
  metadata?: Record<string, unknown> | null;
  error_message?: string;
  queue_incarnation_id?: string;
  resume_projection_id?: string;
  session_recovery_blocks?: SessionRecoveryBlockProjection[];
} | null;

const TASK_SESSION_STATES = new Set<TaskSessionState>([
  "CREATED",
  "STARTING",
  "RUNNING",
  "IDLE",
  "WAITING_FOR_INPUT",
  "COMPLETED",
  "FAILED",
  "CANCELLED",
]);

function asTaskSessionState(state: string | undefined): TaskSessionState | null {
  return state && TASK_SESSION_STATES.has(state as TaskSessionState)
    ? (state as TaskSessionState)
    : null;
}

export type ResumeStartingProjection = {
  rollback: () => void;
};

let resumeProjectionSequence = 0;

/** Publish the persisted lifecycle state locally while the resume request is in flight. */
export function markSessionStarting(
  taskId: string,
  sessionId: string,
  session: SessionLike,
  setters: ResumeStateSetter,
): ResumeStartingProjection | null {
  const liveSession = setters.getLiveSession?.(sessionId);
  const previousSession = liveSession ?? session;
  if (
    previousSession?.state === "STARTING" ||
    isLaunchStateRegression(previousSession?.state, "STARTING")
  ) {
    return null;
  }

  // Resume targets are existing sessions. If hydration has not supplied a
  // prior state yet, FAILED is the safe recovery state after both launch
  // attempts fail; do not leave the optimistic STARTING row stranded.
  const previousState = asTaskSessionState(previousSession?.state) ?? "FAILED";
  const projectionId = `resume-projection-${++resumeProjectionSequence}`;
  const sessionIncarnationId = previousSession?.queue_incarnation_id;
  setters.setTaskSession({
    id: toSessionId(sessionId),
    task_id: toTaskId(taskId),
    state: "STARTING",
    started_at: previousSession?.started_at ?? "",
    updated_at: previousSession?.updated_at ?? "",
    ...(sessionIncarnationId ? { queue_incarnation_id: sessionIncarnationId } : {}),
    resume_projection_id: projectionId,
  });

  let rollbackAttempted = false;
  return {
    rollback: () => {
      if (rollbackAttempted) return;
      rollbackAttempted = true;
      const currentSession = setters.getLiveSession?.(sessionId);
      if (
        setters.getLiveSession &&
        (currentSession?.state !== "STARTING" ||
          currentSession.resume_projection_id !== projectionId ||
          currentSession.queue_incarnation_id !== sessionIncarnationId)
      ) {
        return;
      }
      (setters.setTaskSessionUnscoped ?? setters.setTaskSession)({
        id: toSessionId(sessionId),
        task_id: toTaskId(taskId),
        state: previousState,
        started_at: previousSession?.started_at ?? "",
        updated_at: previousSession?.updated_at ?? "",
        ...(sessionIncarnationId ? { queue_incarnation_id: sessionIncarnationId } : {}),
      });
    },
  };
}

type ResumeResponse = Omit<LaunchSessionResponse, "task_id" | "state"> & { state?: string };

type LaunchAttempt =
  | { ok: true; waiting?: boolean }
  | { ok: false; error: Error; archived?: boolean; workspaceAttemptId?: string };
type FailedLaunchAttempt = Extract<LaunchAttempt, { ok: false }>;

export function isTaskArchivedConflict(error: unknown): boolean {
  return error instanceof WebSocketRequestError && error.details?.kind === TASK_ARCHIVED_KIND;
}

export function clearArchiveRecovery(setters: ResumeStateSetter): void {
  setters.setResumptionState("idle");
  setters.setError(null);
  setters.setNotice?.(null);
  setters.setNoticeKind?.(null);
  setters.setRecoveryFailure?.(null);
  setters.onTaskArchiveConflict?.();
}

/** Apply a successful resume response to local state. */
function applyResumeResponse(
  resp: ResumeResponse,
  taskId: string,
  sessionId: string,
  session: SessionLike,
  setters: ResumeStateSetter,
): boolean {
  if (resp.success) {
    setters.setRecoveryFailure?.(null);
    setters.setResumptionState("resumed");
    setters.setNoticeKind?.(null);
    if (resp.state) {
      setters.setTaskSession({
        id: toSessionId(sessionId),
        task_id: toTaskId(taskId),
        state: resp.state as TaskSessionState,
        started_at: session?.started_at ?? "",
        updated_at: session?.updated_at ?? "",
        ...(resp.agent_execution_id ? { agent_execution_id: resp.agent_execution_id } : {}),
      });
    }
    if (resp.worktree_path) setters.setWorktreePath(resp.worktree_path);
    if (resp.worktree_branch) setters.setWorktreeBranch(resp.worktree_branch);
    return true;
  }
  setters.setRecoveryFailure?.(null);
  setters.setResumptionState("error");
  setters.setError(resp.error ?? t("task:failedToResumeSession"));
  return false;
}

type ResumeLaunchContext = {
  taskId: string;
  sessionId: string;
  session: SessionLike;
  setters: ResumeStateSetter;
  canContinue: () => boolean;
};

function beginWorkspaceRestore(
  request: LaunchSessionRequest,
  context: ResumeLaunchContext,
): WorkspaceRestorationAttempt | null {
  if (request.intent !== "restore_workspace") return null;
  return context.setters.workspaceRestoration?.begin(context.taskId, context.sessionId) ?? null;
}

function settleWorkspaceRestoreFailure(
  attempt: WorkspaceRestorationAttempt | null,
  error: unknown,
  context: ResumeLaunchContext,
): void {
  if (!attempt) return;
  context.setters.workspaceRestoration?.fail(attempt, error);
  context.setters.setResumptionState("error");
  context.setters.setError(null);
  context.setters.setNotice?.(null);
  context.setters.setNoticeKind?.(null);
  context.setters.setRecoveryFailure?.(null);
}

function isWorkspaceRestoreRequest(request: LaunchSessionRequest): boolean {
  return request.intent === "restore_workspace";
}

function getLaunchResponseError(response: ResumeResponse, request: LaunchSessionRequest): Error {
  if (response.error) return new Error(response.error);
  if (isWorkspaceRestoreRequest(request)) return new Error(t("task:failedToRestoreWorkspace"));
  return new Error(t("task:failedToResumeSession"));
}

function toLaunchError(error: unknown): Error {
  return error instanceof Error ? error : new Error(t("common:unknownError"));
}

function applyLaunchSuccess(
  response: ResumeResponse,
  request: LaunchSessionRequest,
  workspaceAttempt: WorkspaceRestorationAttempt | null,
  context: ResumeLaunchContext,
): LaunchAttempt {
  if (response.activation_disposition === "restoring") return { ok: true, waiting: true };
  if (
    response.activation_disposition === "queued" ||
    response.activation_disposition === "suppressed"
  ) {
    if (workspaceAttempt) context.setters.workspaceRestoration?.clear(workspaceAttempt);
    context.setters.setRecoveryFailure?.(null);
    context.setters.setResumptionState("idle");
    context.setters.setError(null);
    context.setters.setNotice?.(null);
    context.setters.setNoticeKind?.(null);
    return { ok: true, waiting: true };
  }
  applyResumeResponse(
    response,
    context.taskId,
    context.sessionId,
    context.session,
    context.setters,
  );
  if (!isWorkspaceRestoreRequest(request)) return { ok: true };
  // restore_workspace only admits the retained workspace. Agentctl readiness
  // is settled by the matching session.agentctl_ready event so a later health
  // failure cannot be hidden by an optimistic response.
  return { ok: true };
}

function applyLaunchFailure(
  response: ResumeResponse,
  request: LaunchSessionRequest,
  workspaceAttempt: WorkspaceRestorationAttempt | null,
  context: ResumeLaunchContext,
): LaunchAttempt {
  const error = getLaunchResponseError(response, request);
  if (isWorkspaceRestoreRequest(request)) {
    settleWorkspaceRestoreFailure(workspaceAttempt, error, context);
  }
  return {
    ok: false,
    error,
    ...(workspaceAttempt?.attemptId ? { workspaceAttemptId: workspaceAttempt.attemptId } : {}),
  };
}

function handleLaunchException(
  error: unknown,
  request: LaunchSessionRequest,
  workspaceAttempt: WorkspaceRestorationAttempt | null,
  context: ResumeLaunchContext,
): LaunchAttempt {
  const archived = isTaskArchivedConflict(error);
  if (archived) {
    if (workspaceAttempt) context.setters.workspaceRestoration?.clear(workspaceAttempt);
    return { ok: false, error: toLaunchError(error), archived: true };
  }
  if (isWorkspaceRestoreRequest(request)) {
    settleWorkspaceRestoreFailure(workspaceAttempt, error, context);
  }
  return {
    ok: false,
    error: toLaunchError(error),
    archived: false,
    ...(workspaceAttempt?.attemptId ? { workspaceAttemptId: workspaceAttempt.attemptId } : {}),
  };
}

/** Launch a session via a request builder and apply the response. */
async function resumeViaLaunch(
  buildRequest: (taskId: string, sessionId: string) => { request: LaunchSessionRequest },
  context: ResumeLaunchContext,
): Promise<boolean> {
  const { taskId, sessionId, setters, canContinue } = context;
  if (!canContinue()) return false;
  setters.setResumptionState("resuming");
  setters.setRecoveryFailure?.(null);
  const { request } = buildRequest(taskId, sessionId);
  const launchAttempt = await tryLaunch(request, context);
  if (!canContinue()) return false;
  if (launchAttempt.ok) return !launchAttempt.waiting;
  if (launchAttempt.archived) {
    clearArchiveRecovery(setters);
    return false;
  }
  if (isWorkspaceRestoreRequest(request)) return false;
  throw launchAttempt.error;
}

async function restoreAfterResumeFailure(
  context: ResumeLaunchContext,
  resumeAttempt: FailedLaunchAttempt,
): Promise<boolean> {
  const { taskId, sessionId, setters, canContinue } = context;
  if (!canContinue()) return false;
  const restoreAttempt = await tryLaunch(
    buildRestoreWorkspaceRequest(taskId, sessionId, "session_open").request,
    context,
  );
  if (!canContinue()) return false;
  const resumeCauses = runtimeCleanupFailureCauses(resumeAttempt.error, sessionId);
  if (restoreAttempt.ok) {
    if (restoreAttempt.waiting) return false;
    setters.setError(null);
    setters.setNotice?.(t("task:resumeFailedWorkspaceReadOnly"));
    setters.setNoticeKind?.("workspace_read_only");
    setters.setRecoveryFailure?.({
      outcome: "workspace_read_only",
      resumeError: resolveRequestErrorMessage(resumeAttempt.error, t),
      ...(resumeCauses.length ? { resumeCauses } : {}),
    });
    return true;
  }
  if (restoreAttempt.archived) {
    clearArchiveRecovery(setters);
    return false;
  }
  setters.setResumptionState("error");
  setters.setNotice?.(null);
  setters.setNoticeKind?.(null);
  setters.setRecoveryFailure?.({
    outcome: "recovery_failed",
    resumeError: resolveRequestErrorMessage(resumeAttempt.error, t),
    ...(resumeCauses.length ? { resumeCauses } : {}),
    restoreError: restoreAttempt.error.message,
    ...(restoreAttempt.workspaceAttemptId
      ? { workspaceAttemptId: restoreAttempt.workspaceAttemptId }
      : {}),
  });
  setters.setError(t("task:sessionRecoveryFailed"));
  return false;
}

function finishInspectionBusyResume(
  setters: ResumeStateSetter,
  startingProjection: ResumeStartingProjection | null,
): false {
  setters.setResumptionState("error");
  setters.setError(null);
  setters.setNotice?.(recoveryInspectionBusyMessage((key) => t(key)));
  setters.setNoticeKind?.("inspection_busy");
  setters.setRecoveryFailure?.(null);
  startingProjection?.rollback();
  return false;
}

async function finishGuardedResumeFailure(
  context: ResumeLaunchContext,
  details: SessionRecoveryGuardDetails,
  startingProjection: ResumeStartingProjection | null,
  allowWorkspaceFallback: boolean,
): Promise<false> {
  const { setters, canContinue } = context;
  startingProjection?.rollback();
  const retryableInProgress = details.kind === "session_recovery_in_progress" && details.retryable;
  if (!allowWorkspaceFallback) {
    if (retryableInProgress && !details.reason) {
      setters.setResumptionState("idle");
      setters.setError(null);
      setters.setNotice?.(sessionRecoveryGuardMessage(details, t));
      setters.setNoticeKind?.("sprite_pending");
      setters.setRecoveryFailure?.(null);
      await refreshStatusAfterGuardRefusal(
        context.taskId,
        context.sessionId,
        context.session,
        setters,
        canContinue,
      );
      return false;
    }
    return finishGuardedResumeError(setters, details);
  }
  if (retryableInProgress) {
    setters.setResumptionState("idle");
    setters.setNotice?.(null);
    setters.setNoticeKind?.(null);
    setters.setError(null);
    setters.setRecoveryFailure?.(null);
    await refreshStatusAfterGuardRefusal(
      context.taskId,
      context.sessionId,
      context.session,
      setters,
      canContinue,
    );
    return false;
  }
  return finishGuardedResumeError(setters, details);
}

function finishFocusFailure(
  setters: ResumeStateSetter,
  error: FailedLaunchAttempt["error"],
  startingProjection: ResumeStartingProjection | null,
): false {
  startingProjection?.rollback();
  setters.setResumptionState("error");
  setters.setError(resolveRequestErrorMessage(error, t));
  return false;
}

function finishConcurrentRunningResume(
  setters: ResumeStateSetter,
  sessionId: string,
  startingProjection: ResumeStartingProjection | null,
): true {
  startingProjection?.rollback();
  setters.setResumptionState("running");
  setters.setResumeSkipped?.(sessionId, false);
  setters.setError(null);
  setters.setRecoveryFailure?.(null);
  setters.setNotice?.(null);
  setters.setNoticeKind?.(null);
  return true;
}

type SilentResumeSettlement =
  | { settled: true; resumed: boolean }
  | { settled: false; failure: FailedLaunchAttempt };

function settleSilentResumeWithoutFallback(
  context: ResumeLaunchContext,
  startingProjection: ResumeStartingProjection | null,
  resumeAttempt: LaunchAttempt,
  priorSessionState: string | undefined,
): SilentResumeSettlement {
  const { setters } = context;
  if (resumeAttempt.ok) {
    setters.setNotice?.(null);
    setters.setNoticeKind?.(null);
    if (resumeAttempt.waiting) startingProjection?.rollback();
    return { settled: true, resumed: !resumeAttempt.waiting };
  }
  if (resumeAttempt.archived) {
    clearArchiveRecovery(setters);
    startingProjection?.rollback();
    return { settled: true, resumed: false };
  }
  const liveState = setters.getLiveSession?.(context.sessionId)?.state;
  if (priorSessionState && priorSessionState !== "RUNNING" && liveState === "RUNNING") {
    return {
      settled: true,
      resumed: finishConcurrentRunningResume(setters, context.sessionId, startingProjection),
    };
  }
  return { settled: false, failure: resumeAttempt };
}

async function finishSilentResume(
  context: ResumeLaunchContext,
  startingProjection: ResumeStartingProjection | null,
  resumeAttempt: LaunchAttempt,
  priorSessionState: string | undefined,
  allowWorkspaceFallback: boolean,
): Promise<boolean> {
  const { setters, canContinue } = context;
  if (!canContinue()) {
    startingProjection?.rollback();
    return false;
  }
  const settlement = settleSilentResumeWithoutFallback(
    context,
    startingProjection,
    resumeAttempt,
    priorSessionState,
  );
  if (settlement.settled) return settlement.resumed;
  const { failure } = settlement;
  if (recoveryInspectionBusyDetails(failure.error))
    return finishInspectionBusyResume(setters, startingProjection);
  // The startup recovery guard refuses every launch for this session, so a
  // restore_workspace fallback would fail identically. Skip it and show the
  // guard's own distinct, retryable-or-not message instead of the generic
  // "resume and restore both failed" combination.
  const resumeGuardDetails = sessionRecoveryGuardDetails(failure.error);
  if (resumeGuardDetails)
    return await finishGuardedResumeFailure(
      context,
      resumeGuardDetails,
      startingProjection,
      allowWorkspaceFallback,
    );
  if (!allowWorkspaceFallback)
    return finishFocusFailure(setters, failure.error, startingProjection);
  const restored = await restoreAfterResumeFailure(context, failure);
  if (!restored) startingProjection?.rollback();
  return restored;
}

/** Attempt resume, optionally falling back to restore_workspace after a failure. */
export async function resumeWithSilentFallback(
  taskId: string,
  sessionId: string,
  session: SessionLike,
  setters: ResumeStateSetter,
  options: {
    canContinue?: () => boolean;
    activationSource?: LaunchActivationSource;
    allowWorkspaceFallback?: boolean;
    startupOpenIntent?: string;
  } = {},
): Promise<boolean> {
  const canContinue = options.canContinue ?? (() => true);
  if (!canContinue()) return false;
  const priorSessionState = setters.getLiveSession?.(sessionId)?.state ?? session?.state;
  const startingProjection = markSessionStarting(taskId, sessionId, session, setters);
  setters.setResumptionState("resuming");
  setters.setRecoveryFailure?.(null);
  const context = { taskId, sessionId, session, setters, canContinue };
  const resumeAttempt = await tryLaunch(
    {
      ...buildResumeRequest(taskId, sessionId, {
        activationSource: options.activationSource ?? "session_open",
      }).request,
      ...(options.startupOpenIntent ? { startup_open_intent: options.startupOpenIntent } : {}),
    },
    context,
  );
  return finishSilentResume(
    context,
    startingProjection,
    resumeAttempt,
    priorSessionState,
    options.allowWorkspaceFallback !== false,
  );
}

/** Run a single launch attempt and retain its failure for the fallback notice. */
async function tryLaunch(
  request: LaunchSessionRequest,
  context: ResumeLaunchContext,
): Promise<LaunchAttempt> {
  const { canContinue, setters } = context;
  if (!canContinue()) return { ok: false, error: new Error() };
  const workspaceAttempt = beginWorkspaceRestore(request, context);
  if (isWorkspaceRestoreRequest(request) && setters.workspaceRestoration && !workspaceAttempt) {
    return { ok: false, error: new Error(t("task:workspaceRestoreInProgress")) };
  }
  try {
    const resp = await launchSession(request);
    if (!canContinue()) {
      if (workspaceAttempt) setters.workspaceRestoration?.clear(workspaceAttempt);
      return { ok: false, error: new Error() };
    }
    if (!resp.success) return applyLaunchFailure(resp, request, workspaceAttempt, context);
    return applyLaunchSuccess(resp, request, workspaceAttempt, context);
  } catch (err) {
    console.error("[tryLaunch] session launch failed", {
      intent: request.intent,
      sessionId: context.sessionId,
      err,
    });
    if (!canContinue()) {
      // A rejected stale request must not strand its pending workspace row.
      // The attempt carries its own task/session/environment/revision fence.
      if (workspaceAttempt) setters.workspaceRestoration?.clear(workspaceAttempt);
      return { ok: false, error: toLaunchError(err) };
    }
    return handleLaunchException(err, request, workspaceAttempt, context);
  }
}

export { resumeViaLaunch, TASK_ARCHIVED_KIND };
