import { decideResumeAction } from "./session-resumption-status";
/* eslint-disable max-lines -- session resumption coordinates one guarded lifecycle. */

import { remoteExecutorStatusResource } from "./remote-executor-status-resource";
import { spriteState } from "./sprite-status";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  isWebSocketRequestTimeoutError,
  SESSION_ENTRY_REQUEST_TIMEOUT_MS,
  SESSION_ENTRY_RETRY_DELAY_MS,
} from "@/lib/ws/client";
import { generateUUID } from "@/lib/uuid";
import {
  isActiveStartupRecovery,
  readStartupRecovery,
  startupRecoveryPhase,
} from "@/lib/startup-recovery";
import { getWebSocketClient } from "@/lib/ws/connection";
import { launchSession } from "@/lib/services/session-launch-service";
import { buildRestoreWorkspaceRequest } from "@/lib/services/session-launch-helpers";
import { readLastAgentErrorIncludingDismissed } from "@/lib/session-last-agent-error";
import { useSessionRecoveryFeedback } from "./use-session-recovery-feedback";
import {
  clearArchiveRecovery,
  isTaskArchivedConflict,
  markSessionStarting,
  resumeViaLaunch,
  resumeWithSilentFallback,
  TASK_ARCHIVED_KIND,
} from "./use-session-resumption-operations";
import type {
  ResumptionState,
  ResumeStateSetter,
  SessionLike,
  SessionRecoveryFailure,
  SessionRecoveryNoticeKind,
  SessionStatus,
  TaskArchiveState,
} from "./use-session-resumption-operations";
import {
  buildGuardedSetters,
  isCurrentRequest,
  type SessionRequestIdentity,
} from "./use-session-resumption-request-guard";
import { refreshStatusAfterGuardRefusal } from "./session-guard-refusal-status";
import {
  recoveryInspectionBusyDetails,
  recoveryInspectionBusyMessage,
  resolveRequestErrorMessage,
  resumeSession as requestSessionResume,
  sessionRecoveryGuardDetails,
} from "@/lib/services/session-recovery-service";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type TaskSessionState,
} from "@/lib/types/http";
import { t } from "@/lib/i18n";
import {
  useWorkspaceRestoration,
  type WorkspaceRestorationResult,
} from "./use-workspace-restoration";

export type {
  ResumptionState,
  ResumeStateSetter,
  ResumeStartingProjection,
  SessionLike,
  SessionRecoveryFailure,
  SessionRecoveryNoticeKind,
  SessionStatus,
  TaskArchiveState,
} from "./use-session-resumption-operations";
export { markSessionStarting, resumeWithSilentFallback } from "./use-session-resumption-operations";
export { decideResumeAction } from "./session-resumption-status";

type CheckAndResumeParams = {
  taskId: string;
  sessionId: string;
  session: SessionLike;
  setSessionStatus: (s: SessionStatus) => void;
  setters: ResumeStateSetter;
  /** True when the prevent-auto-start-on-open preference gates open-time resumes. */
  preventAutoStart: boolean;
  taskArchiveState: TaskArchiveState;
  canContinue: () => boolean;
  startupOpenIntent?: string;
};

const TERMINAL_STATES = new Set<TaskSessionState>(["FAILED", "CANCELLED", "COMPLETED"]);
const MAX_SESSION_STATUS_ATTEMPTS = 2;

function sessionStatusFailure(
  error: unknown,
): Extract<SessionRecoveryFailure, { outcome: "status_unavailable" }> {
  return {
    outcome: "status_unavailable",
    kind: isWebSocketRequestTimeoutError(error) ? "timeout" : "request",
    statusError: error instanceof Error && error.message ? error.message : t("common:unknownError"),
  };
}

function clearResumptionNotice(setters: ResumeStateSetter): void {
  setters.setNotice?.(null);
  setters.setNoticeKind?.(null);
}

function clearResumptionNoticeUnlessInspectionBusy(
  setters: ResumeStateSetter,
  noticeKind: SessionRecoveryNoticeKind | null,
): void {
  if (noticeKind === "inspection_busy") return;
  clearResumptionNotice(setters);
}

function useResumptionAttemptState() {
  const [resumptionState, setResumptionStateRaw] = useState<ResumptionState>("idle");
  const recoveryAttemptIdRef = useRef(0);
  const recoveryAttemptActiveRef = useRef(false);
  const setResumptionState = useCallback((nextState: ResumptionState) => {
    const startsRecoveryAttempt = nextState === "checking" || nextState === "resuming";
    if (startsRecoveryAttempt) {
      if (!recoveryAttemptActiveRef.current) {
        recoveryAttemptIdRef.current += 1;
        recoveryAttemptActiveRef.current = true;
      }
    } else {
      recoveryAttemptActiveRef.current = false;
    }
    setResumptionStateRaw(nextState);
  }, []);
  return { resumptionState, recoveryAttemptIdRef, setResumptionState };
}

/** Apply permanent outcomes returned inside an otherwise successful status response. */
function applyStatusResponseOutcome(status: SessionStatus, setters: ResumeStateSetter): boolean {
  if (status.error) {
    setters.setRecoveryFailure?.(null);
    setters.setResumptionState("error");
    setters.setError(status.error);
    clearResumptionNotice(setters);
    return true;
  }
  if (status.resume_reason === TASK_ARCHIVED_KIND) {
    clearArchiveRecovery(setters);
    return true;
  }
  return false;
}

function hasActiveAgentStartAttempt(session: SessionLike): boolean {
  if (session?.state !== "STARTING" || session.error_message?.trim()) return false;
  const attemptID = session.metadata?.agent_start_attempt_id;
  if (typeof attemptID !== "string" || !attemptID.trim()) return false;
  if (session.session_recovery_blocks?.length) return false;
  const recovery = session.metadata?.agent_delivery_recovery;
  if (!recovery || typeof recovery !== "object" || Array.isArray(recovery)) return true;
  const phase = (recovery as Record<string, unknown>).phase;
  return phase !== "reconnecting" && phase !== "uncertain";
}

type LiveSessionLike = (SessionLike & { state?: string }) | null;

/**
 * Monotonic status-hydration guard: a `task.session.status` response must not
 * downgrade a live STARTING/RUNNING/WAITING_FOR_INPUT session state (a stale
 * response can race a newer `session.state_changed` WS event and leave the UI
 * showing a stopped session while the agent runs — WAITING_FOR_INPUT means the
 * agent is alive and awaiting the next prompt, so an older response claiming
 * otherwise must not overwrite it), and must not overwrite a live TERMINAL
 * state (FAILED/CANCELLED/COMPLETED — which determines the recovery
 * affordances the UI shows) with an older or timestamp-less response. In both
 * cases the incoming status is accepted only when its timestamp is newer than
 * the live session's.
 */
function shouldApplyStatusState(status: SessionStatus, live: LiveSessionLike): boolean {
  if (!status.state) return false;
  const liveState = live?.state;
  const liveIsProtected =
    liveState === "STARTING" ||
    liveState === "RUNNING" ||
    liveState === "WAITING_FOR_INPUT" ||
    TERMINAL_STATES.has(liveState as TaskSessionState);
  if (!liveIsProtected) return true;
  const liveUpdated = live?.updated_at ? Date.parse(live.updated_at) : Number.NaN;
  const incomingUpdated = status.updated_at ? Date.parse(status.updated_at) : Number.NaN;
  return (
    Number.isFinite(liveUpdated) &&
    Number.isFinite(incomingUpdated) &&
    incomingUpdated > liveUpdated
  );
}

/**
 * Apply session status fields to local state (guarded by
 * `shouldApplyStatusState` against stale downgrades).
 */
function applyStatusToState(
  status: SessionStatus,
  taskId: string,
  sessionId: string,
  session: SessionLike,
  setters: ResumeStateSetter,
): void {
  setters.setWorktreePath(status.worktree_path ?? null);
  setters.setWorktreeBranch(status.worktree_branch ?? null);
  if (!status.state) return;
  const live = setters.getLiveSession?.(sessionId) ?? session;
  if (!shouldApplyStatusState(status, live)) {
    return; // stale or non-terminal status must not downgrade a running session
  }
  setters.setTaskSession({
    id: toSessionId(sessionId),
    task_id: toTaskId(taskId),
    state: status.state as TaskSessionState,
    started_at: session?.started_at ?? "",
    updated_at: status.updated_at ?? session?.updated_at ?? "",
  });
}

type RefreshSessionStatusParams = {
  client: NonNullable<ReturnType<typeof getWebSocketClient>>;
  taskId: string;
  sessionId: string;
  session: SessionLike;
  setSessionStatus: (status: SessionStatus) => void;
  setters: ResumeStateSetter;
  canContinue: () => boolean;
};

function waitForSessionStatusRetry(canContinue: () => boolean): Promise<boolean> {
  return new Promise((resolve) => {
    const timer = window.setTimeout(() => resolve(canContinue()), SESSION_ENTRY_RETRY_DELAY_MS);
    if (!canContinue()) {
      window.clearTimeout(timer);
      resolve(false);
    }
  });
}

async function requestSessionStatusWithRetry({
  client,
  taskId,
  sessionId,
  canContinue,
}: Omit<
  RefreshSessionStatusParams,
  "session" | "setSessionStatus" | "setters"
>): Promise<SessionStatus | null> {
  for (let attempt = 0; attempt < MAX_SESSION_STATUS_ATTEMPTS; attempt += 1) {
    if (!canContinue()) return null;
    try {
      return await client.request<SessionStatus>(
        "task.session.status",
        { task_id: taskId, session_id: sessionId },
        SESSION_ENTRY_REQUEST_TIMEOUT_MS,
      );
    } catch (error) {
      const canRetry =
        isWebSocketRequestTimeoutError(error) && attempt + 1 < MAX_SESSION_STATUS_ATTEMPTS;
      if (!canRetry || !(await waitForSessionStatusRetry(canContinue))) throw error;
    }
  }
  return null;
}

async function refreshSessionStatus({
  client,
  taskId,
  sessionId,
  session,
  setSessionStatus,
  setters,
  canContinue,
}: RefreshSessionStatusParams): Promise<SessionStatus | null> {
  if (!canContinue()) return null;
  try {
    const status = await requestSessionStatusWithRetry({
      client,
      taskId,
      sessionId,
      canContinue,
    });
    if (!status || !canContinue()) return null;
    if (applyStatusResponseOutcome(status, setters)) return null;
    setSessionStatus(status);
    applyStatusToState(status, taskId, sessionId, session, setters);
    // A status response confirming the agent is running must clear any
    // stale resume-skipped marker (a delayed response can otherwise leave
    // a Start button beside a running agent).
    if (status.is_agent_running || status.state === "RUNNING") {
      setters.setResumeSkipped?.(sessionId, false);
    }
    if (status.is_agent_running && setters.setAgentctlReady) {
      setters.setAgentctlReady(sessionId);
    }
    return status;
  } catch (err) {
    if (isTaskArchivedConflict(err) || !canContinue()) {
      clearArchiveRecovery(setters);
      return null;
    }
    setters.setResumptionState("error");
    setters.setError(null);
    clearResumptionNotice(setters);
    setters.setRecoveryFailure?.(sessionStatusFailure(err));
    return null;
  }
}

/**
 * Record the resume-skipped marker only while the live session row is not
 * STARTING/RUNNING (checked here with typed live-store access so a stale
 * status can never leave a Start button beside a running agent).
 */
function recordResumeSkipIfStopped(setters: ResumeStateSetter, sessionId: string): void {
  const liveState = setters.getLiveSession?.(sessionId)?.state;
  if (liveState !== "STARTING" && liveState !== "RUNNING") {
    setters.setResumeSkipped?.(sessionId, true);
  }
}

function isSettledLiveSession(status: SessionStatus): boolean {
  return (
    status.is_agent_running &&
    (status.state === "WAITING_FOR_INPUT" ||
      status.state === "IDLE" ||
      status.state === "COMPLETED")
  );
}

function sendSessionFocus(
  client: ReturnType<typeof getWebSocketClient>,
  taskId: string,
  sessionId: string,
): void {
  if (!client) return;
  try {
    void Promise.resolve(
      client.request(
        "session.launch",
        {
          task_id: taskId,
          session_id: sessionId,
          intent: "resume",
          activation_source: "session_focus",
        },
        SESSION_ENTRY_REQUEST_TIMEOUT_MS,
      ),
    ).catch(() => undefined);
  } catch {
    // Focus is a best-effort signal. It must not replace session recovery UI.
  }
}

function refreshSettledFocus(
  status: SessionStatus,
  setters: ResumeStateSetter,
  client: ReturnType<typeof getWebSocketClient>,
  taskId: string,
  sessionId: string,
) {
  if (!isSettledLiveSession(status)) return;
  if (isSpriteSession(status)) setters.setError(null);
  sendSessionFocus(client, taskId, sessionId);
}

type VisibleRestartParams = {
  requested: { current: string | null };
  key: string;
  session: SessionLike;
  taskId: string;
  sessionId: string;
  preventAutoStart: boolean;
};

function prioritizeVisibleRestart({
  requested,
  key,
  session,
  taskId,
  sessionId,
  preventAutoStart,
}: VisibleRestartParams): void {
  if (
    requested.current === key ||
    document.visibilityState !== "visible" ||
    !session?.session_recovery_blocks?.some(
      (block) => block.consumer_reference === "agent_delivery",
    )
  )
    return;
  // The workspace idle policy suspends only settled states. A restart-priority
  // focus on one of them can resume the parked agent, so the preference must
  // gate it. Other states cannot be idle-suspended and keep their recovery.
  if (preventAutoStart && canBeIdleSuspended(session?.state)) return;
  requested.current = key;
  sendSessionFocus(getWebSocketClient(), taskId, sessionId);
}

const IDLE_SUSPENDABLE_SESSION_STATES = new Set<TaskSessionState>([
  "WAITING_FOR_INPUT",
  "IDLE",
  "COMPLETED",
]);

function canBeIdleSuspended(state: string | undefined): boolean {
  if (state === undefined) return true;
  return IDLE_SUSPENDABLE_SESSION_STATES.has(state as TaskSessionState);
}

type ResumeActionParams = {
  status: SessionStatus;
  taskId: string;
  sessionId: string;
  session: SessionLike;
  setters: ResumeStateSetter;
  preventAutoStart: boolean;
  canContinue: () => boolean;
  startupOpenIntent?: string;
};

function isSpriteSession(status: SessionStatus) {
  return status.executor_type === "sprites" || status.runtime === "sprites";
}

function spriteFocusAllowed(status: SessionStatus, preventAutoStart: boolean) {
  return (
    !preventAutoStart &&
    status.auto_resume_allowed !== false &&
    document.visibilityState === "visible" &&
    document.hasFocus() &&
    (status.state === "WAITING_FOR_INPUT" || status.state === "IDLE") &&
    status.is_resumable &&
    status.needs_resume &&
    ["standby", "sleeping", "running", "disconnected"].includes(spriteState(status))
  );
}

function needsSpriteFocus(status: SessionStatus) {
  return (
    isSpriteSession(status) &&
    !status.is_agent_running &&
    !status.is_idle_suspended &&
    !status.needs_workspace_restore &&
    (status.state === "WAITING_FOR_INPUT" ||
      status.state === "IDLE" ||
      status.remote_state !== "running" ||
      !!status.remote_status_error)
  );
}

function spriteRecoveryBlocked(status: SessionStatus) {
  return (
    isSpriteSession(status) &&
    !status.is_agent_running &&
    ["stopped", "unknown"].includes(spriteState(status))
  );
}

function shouldDeferSpriteRecovery(status: SessionStatus, preventAutoStart: boolean) {
  return (
    spriteRecoveryBlocked(status) ||
    (needsSpriteFocus(status) && !spriteFocusAllowed(status, preventAutoStart))
  );
}

async function performResumeAction({
  status,
  taskId,
  sessionId,
  session,
  setters,
  preventAutoStart,
  startupOpenIntent,
  canContinue,
}: ResumeActionParams): Promise<boolean> {
  if (shouldDeferSpriteRecovery(status, preventAutoStart)) {
    if (preventAutoStart) recordResumeSkipIfStopped(setters, sessionId);
    setters.setResumptionState("idle");
    return false;
  }
  if (needsSpriteFocus(status)) {
    return resumeWithSilentFallback(taskId, sessionId, session, setters, {
      canContinue,
      activationSource: "session_focus",
      allowWorkspaceFallback: false,
    });
  }
  if (status.is_idle_suspended && !status.is_agent_running) {
    if (preventAutoStart) {
      recordResumeSkipIfStopped(setters, sessionId);
      setters.setResumptionState("idle");
      return false;
    }
    if (status.auto_resume_allowed === false || document.visibilityState !== "visible") {
      setters.setResumptionState("idle");
      return false;
    }
    return resumeWithSilentFallback(taskId, sessionId, session, setters, {
      canContinue,
      activationSource: "session_focus",
    });
  }
  switch (decideResumeAction(status, preventAutoStart)) {
    case "running":
      setters.setResumptionState("running");
      setters.setResumeSkipped?.(sessionId, false);
      return false;
    case "skip":
      recordResumeSkipIfStopped(setters, sessionId);
      setters.setResumptionState("idle");
      return false;
    case "resume":
      return resumeWithSilentFallback(taskId, sessionId, session, setters, {
        canContinue,
        startupOpenIntent,
      });
    case "restore":
      return resumeViaLaunch(
        (taskId, sessionId) => buildRestoreWorkspaceRequest(taskId, sessionId, "session_open"),
        {
          taskId,
          sessionId,
          session,
          setters,
          canContinue,
        },
      );
    default:
      setters.setResumptionState("idle");
      return false;
  }
}

type ProcessResumeStatusParams = {
  status: SessionStatus;
  taskId: string;
  sessionId: string;
  session: SessionLike;
  setters: ResumeStateSetter;
  preventAutoStart: boolean;
  canContinue: () => boolean;
  startupOpenIntent?: string;
};

type StartupRoundOutcome = { handled: false } | { handled: true; resumed: boolean };

/** Drops the row of a round whose backend is gone. */
function releaseOrphanedRound(
  { status, taskId, sessionId, setters }: ProcessResumeStatusParams,
  currentSession: SessionLike,
): void {
  setters.setTaskSession({
    id: toSessionId(sessionId),
    task_id: toTaskId(taskId),
    state: status.state as TaskSessionState,
    started_at: currentSession?.started_at ?? "",
    updated_at: status.updated_at ?? currentSession?.updated_at ?? "",
    metadata: { ...currentSession?.metadata, startup_recovery: null },
  });
}

/** Shows the wait, unless the round's terminal update already arrived. */
function awaitStartupRound(session: SessionLike, setters: ResumeStateSetter): void {
  // "restored" is settled too, and only the raw phase reports it.
  const phase = startupRecoveryPhase(session?.metadata);
  if (!phase || phase === "resuming" || phase === "retrying") {
    setters.setResumptionState("resuming");
  }
}

/** Joins, releases or restarts a backend startup round before ordinary recovery. */
async function processStartupRound(
  params: ProcessResumeStatusParams,
  currentSession: SessionLike,
): Promise<StartupRoundOutcome> {
  const { status, taskId, sessionId, setters, startupOpenIntent } = params;
  if (status.startup_recovery_active) {
    awaitStartupRound(currentSession, setters);
    return { handled: true, resumed: false };
  }
  const saved = readStartupRecovery(currentSession?.metadata);
  const orphaned = status.startup_recovery_active === false && isActiveStartupRecovery(saved);
  if (orphaned) releaseOrphanedRound(params, currentSession);
  if ((orphaned && !startupOpenIntent) || saved?.phase === "cancelled") {
    setters.setResumptionState("idle");
    return { handled: true, resumed: false };
  }
  const restartable = saved?.phase === "exhausted" || orphaned;
  const allowed = !params.preventAutoStart && status.auto_resume_allowed !== false;
  if (!restartable || !startupOpenIntent || !allowed) return { handled: false };
  const resumed = await resumeWithSilentFallback(taskId, sessionId, currentSession, setters, {
    canContinue: params.canContinue,
    startupOpenIntent,
    allowWorkspaceFallback: false,
  });
  return { handled: true, resumed };
}

async function processResumeStatus(params: ProcessResumeStatusParams): Promise<boolean> {
  const {
    status,
    taskId,
    sessionId,
    session,
    setters,
    preventAutoStart,
    startupOpenIntent,
    canContinue,
  } = params;
  if (applyStatusResponseOutcome(status, setters)) return false;
  const currentSession = setters.getLiveSession?.(sessionId) ?? session;
  const round = await processStartupRound(params, currentSession);
  if (round.handled) return round.resumed;
  if (hasPersistedBootstrapFailure(currentSession) || hasActiveAgentStartAttempt(currentSession)) {
    setters.setResumptionState("idle");
    return false;
  }
  applyStatusToState(status, taskId, sessionId, session, setters);
  if (status.is_agent_running && setters.setAgentctlReady) {
    setters.setAgentctlReady(sessionId);
  }
  return performResumeAction({
    status,
    taskId,
    sessionId,
    session,
    setters,
    preventAutoStart,
    startupOpenIntent,
    canContinue,
  });
}

function hasPersistedBootstrapFailure(session: SessionLike): boolean {
  if (session?.state !== "FAILED") return false;
  const lastError = readLastAgentErrorIncludingDismissed(session.metadata);
  return lastError?.scope === "session" && lastError.phase === "bootstrap";
}

async function resumeAndRefresh(params: RefreshSessionStatusParams & ResumeActionParams) {
  if ((await processResumeStatus(params)) && params.canContinue()) {
    await refreshSessionStatus(params);
  }
}

// eslint-disable-next-line complexity -- status, restore, archive, and stale-request outcomes share one guarded transition.
async function checkAndResume({
  taskId,
  sessionId,
  session,
  setSessionStatus,
  setters,
  preventAutoStart,
  startupOpenIntent,
  taskArchiveState,
  canContinue,
}: CheckAndResumeParams): Promise<void> {
  const client = getWebSocketClient();
  if (!client) return;
  if (taskArchiveState !== false || !canContinue()) return;
  setters.setResumptionState("checking");
  setters.setError(null);
  setters.setNotice?.(null);
  setters.setNoticeKind?.(null);
  setters.setRecoveryFailure?.(null);
  let status: SessionStatus | null;
  try {
    status = await requestSessionStatusWithRetry({
      client,
      taskId,
      sessionId,
      canContinue,
    });
  } catch (err) {
    if (isTaskArchivedConflict(err) || !canContinue()) {
      clearArchiveRecovery(setters);
      return;
    }
    setters.setResumptionState("error");
    setters.setError(null);
    setters.setNotice?.(null);
    setters.setNoticeKind?.(null);
    setters.setRecoveryFailure?.(sessionStatusFailure(err));
    return;
  }
  if (!status || !canContinue()) return;
  if (applyStatusResponseOutcome(status, setters)) return;
  try {
    setSessionStatus(status);
    await resumeAndRefresh({
      client,
      status,
      taskId,
      sessionId,
      session,
      setters,
      preventAutoStart,
      startupOpenIntent,
      canContinue,
      setSessionStatus,
    });
    if (
      !status.is_idle_suspended &&
      isSettledLiveSession(status) &&
      document.visibilityState === "visible" &&
      canContinue()
    ) {
      sendSessionFocus(client, taskId, sessionId);
    }
  } catch (err) {
    if (isTaskArchivedConflict(err) || !canContinue()) {
      clearArchiveRecovery(setters);
      return;
    }
    setters.setResumptionState("error");
    setters.setRecoveryFailure?.(null);
    setters.setError(err instanceof Error ? err.message : t("common:unknownError"));
    setters.setNotice?.(null);
    setters.setNoticeKind?.(null);
  }
}

/** Ends the resuming state when the backend round settles. */
function useStartupRoundSettlement(
  sessionId: string | null,
  phase: string | null,
  setResumptionState: ResumeStateSetter["setResumptionState"],
): void {
  const previous = useRef<{ sessionId: string | null; active: boolean }>({
    sessionId,
    active: false,
  });
  useEffect(() => {
    const active = phase === "resuming" || phase === "retrying";
    const settled = previous.current.sessionId === sessionId && previous.current.active && !active;
    previous.current = { sessionId, active };
    if (settled) setResumptionState(phase === "restored" ? "resumed" : "idle");
  }, [phase, sessionId, setResumptionState]);
}

interface UseSessionResumptionReturn {
  requestIdentity: import("@/lib/session-recovery-presentation").SessionRecoveryOwner["requestIdentity"];
  resumptionState: ResumptionState;
  sessionStatus: SessionStatus | null;
  error: string | null;
  notice: string | null;
  noticeKind: SessionRecoveryNoticeKind | null;
  recoveryFailure: SessionRecoveryFailure | null;
  recoveryAttemptId: number;
  taskSessionState: TaskSessionState | null;
  worktreePath: string | null;
  worktreeBranch: string | null;
  resumeSession: () => Promise<boolean>;
  retrySessionStatus: () => Promise<void>;
  workspaceRestoration: WorkspaceRestorationResult;
}

/**
 * Hook for handling session resumption on page reload.
 * When a sessionId is provided (from URL), it checks the session status
 * and automatically resumes if needed.
 */
type SessionResetAndCheckResult = {
  committedRequest: SessionRequestIdentity;
  sessionStatus: SessionStatus | null;
  captureRequest: () => SessionRequestIdentity;
  buildGuardedSettersFor: (capturedRequest: SessionRequestIdentity) => ResumeStateSetter;
  retryStatus: () => Promise<void>;
};

type ResetAndCheckParams = {
  taskId: string | null;
  sessionId: string | null;
  connectionStatus: string;
  session: SessionLike;
  setters: ResumeStateSetter;
  preventAutoStart: boolean;
  preventAutoResume?: boolean;
  taskArchiveState: TaskArchiveState;
  skipAutomaticRecovery: boolean;
};

const getSessionRequestKey = (
  taskId: string | null,
  sessionId: string | null,
  taskArchiveState: TaskArchiveState,
) => JSON.stringify([taskId, sessionId, taskArchiveState]);

/** Extracted effects: reset state on session/task change, auto-check/resume, and remote retry. */
// eslint-disable-next-line max-lines-per-function -- one hook owns the request identity and lifecycle effects.
function useSessionResetAndCheck({
  taskId,
  sessionId,
  connectionStatus,
  session,
  setters,
  preventAutoStart,
  preventAutoResume,
  taskArchiveState,
  skipAutomaticRecovery: skipByPolicy,
}: ResetAndCheckParams): SessionResetAndCheckResult {
  // An in-flight resume can itself enter STARTING. Suppress duplicate launches
  // without invalidating that request or its workspace fallback.
  const knownStartupRound = isActiveStartupRecovery(readStartupRecovery(session?.metadata));
  const skipAutomaticRecovery =
    skipByPolicy || (hasActiveAgentStartAttempt(session) && !knownStartupRound);
  const requestKey = getSessionRequestKey(taskId, sessionId, taskArchiveState);
  const [sessionStatusState, setSessionStatus] = useState<{
    requestKey: string;
    status: SessionStatus | null;
  }>({ requestKey, status: null });
  const sessionStatus =
    sessionStatusState.requestKey === requestKey ? sessionStatusState.status : null;
  useEffect(() => {
    if (
      taskId &&
      sessionId &&
      sessionStatus?.session_id === sessionId &&
      isSpriteSession(sessionStatus)
    ) {
      remoteExecutorStatusResource.publishSpriteStatus(taskId, sessionId, sessionStatus);
    }
  }, [sessionStatus, sessionId, taskId]);
  const hasAttemptedResume = useRef(false);
  const previousOpen = useRef<string | null>(null);
  const remoteStatusRetryCount = useRef(0);
  const requestGenerationRef = useRef(0);
  const startupRecoveryInFlightRef = useRef(new Map<string, Promise<void>>());
  const focusRequestInFlightRef = useRef<SessionRequestIdentity | null>(null);
  const restartPriorityRequestRef = useRef<string | null>(null);
  const lastFocusRequestAtRef = useRef(0);
  const [committedRequest, setCommittedRequest] = useState<SessionRequestIdentity>({
    key: requestKey,
    generation: 0,
  });
  const activeRequestRef = useRef<SessionRequestIdentity>(committedRequest);

  // Publish the new identity during commit so callbacks from the previous
  // request are rejected before passive effects or queued promise handlers run.
  useLayoutEffect(() => {
    requestGenerationRef.current += 1;
    activeRequestRef.current = {
      key: requestKey,
      generation: requestGenerationRef.current,
    };
    setCommittedRequest(activeRequestRef.current);
  }, [requestKey, preventAutoResume, skipByPolicy]);

  // Reset all local state when session or task changes to prevent stale data
  // from a previous session leaking into the new one (e.g. topbar branch).
  useEffect(() => {
    hasAttemptedResume.current = false;
    remoteStatusRetryCount.current = 0;
    setters.setResumptionState("idle");
    setters.setError(null);
    setters.setNotice?.(null);
    setters.setNoticeKind?.(null);
    setters.setRecoveryFailure?.(null);
    setters.setWorktreePath(null);
    setters.setWorktreeBranch(null);
  }, [sessionId, taskId, taskArchiveState, preventAutoResume]); // eslint-disable-line react-hooks/exhaustive-deps -- intentional reset on dep change

  // Check session status and auto-resume if needed
  useEffect(() => {
    if (
      skipAutomaticRecovery ||
      !taskId ||
      !sessionId ||
      connectionStatus !== "connected" ||
      taskArchiveState !== false ||
      preventAutoResume
    )
      return;
    const capturedRequest = activeRequestRef.current;
    prioritizeVisibleRestart({
      requested: restartPriorityRequestRef,
      key: JSON.stringify([capturedRequest.key, capturedRequest.generation]),
      session,
      taskId,
      sessionId,
      preventAutoStart,
    });
    if (hasAttemptedResume.current) return;
    hasAttemptedResume.current = true;
    const navigation = performance.getEntriesByType("navigation")[0] as
      | PerformanceNavigationTiming
      | undefined;
    const deliberateOpen = previousOpen.current !== null || navigation?.type === "navigate";
    previousOpen.current = requestKey;
    const guardedSetters = buildGuardedSetters(activeRequestRef, capturedRequest, setters);
    const canContinue = () => isCurrentRequest(activeRequestRef.current, capturedRequest);
    const recoveryKey = JSON.stringify([capturedRequest.key, capturedRequest.generation]);
    const promise = checkAndResume({
      startupOpenIntent: deliberateOpen ? generateUUID() : undefined,
      taskId,
      sessionId,
      session,
      preventAutoStart,
      taskArchiveState,
      canContinue,
      setSessionStatus: (s) => {
        if (isCurrentRequest(activeRequestRef.current, capturedRequest)) {
          setSessionStatus({ requestKey: capturedRequest.key, status: s });
        }
      },
      setters: guardedSetters,
    });
    startupRecoveryInFlightRef.current.set(recoveryKey, promise);
    const clearIfCurrent = () => {
      if (startupRecoveryInFlightRef.current.get(recoveryKey) === promise) {
        startupRecoveryInFlightRef.current.delete(recoveryKey);
      }
    };
    void promise.then(clearIfCurrent, clearIfCurrent);
  }, [
    taskId,
    sessionId,
    connectionStatus,
    session,
    preventAutoStart,
    preventAutoResume,
    taskArchiveState,
    skipAutomaticRecovery,
  ]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (
      skipAutomaticRecovery ||
      !taskId ||
      !sessionId ||
      connectionStatus !== "connected" ||
      taskArchiveState !== false ||
      preventAutoResume
    ) {
      return;
    }
    const capturedRequest = activeRequestRef.current;
    const guardedSetters = buildGuardedSetters(activeRequestRef, capturedRequest, setters);
    const canContinue = () => isCurrentRequest(activeRequestRef.current, capturedRequest);
    const handleVisibleFocus = async () => {
      if (
        document.visibilityState !== "visible" ||
        focusRequestInFlightRef.current === capturedRequest ||
        !canContinue()
      ) {
        return;
      }
      const now = Date.now();
      if (now - lastFocusRequestAtRef.current < 500) return;
      lastFocusRequestAtRef.current = now;
      focusRequestInFlightRef.current = capturedRequest;
      try {
        const recoveryKey = JSON.stringify([capturedRequest.key, capturedRequest.generation]);
        prioritizeVisibleRestart({
          requested: restartPriorityRequestRef,
          key: recoveryKey,
          session,
          taskId,
          sessionId,
          preventAutoStart,
        });
        const startupRecovery = startupRecoveryInFlightRef.current.get(recoveryKey);
        if (startupRecovery) {
          await startupRecovery;
          return;
        }
        const client = getWebSocketClient();
        if (!client) return;
        const status = await requestSessionStatusWithRetry({
          client,
          taskId,
          sessionId,
          canContinue,
        });
        if (!status || !canContinue() || applyStatusResponseOutcome(status, guardedSetters)) return;
        setSessionStatus({ requestKey: capturedRequest.key, status });
        if (status.is_idle_suspended || needsSpriteFocus(status)) {
          await resumeAndRefresh({
            client,
            status,
            taskId,
            sessionId,
            session,
            setters: guardedSetters,
            preventAutoStart,
            canContinue,
            setSessionStatus: (next) => {
              if (canContinue())
                setSessionStatus({ requestKey: capturedRequest.key, status: next });
            },
          });
          return;
        }
        applyStatusToState(status, taskId, sessionId, session, guardedSetters);
        refreshSettledFocus(status, guardedSetters, client, taskId, sessionId);
      } catch {
        // Browser focus is a best-effort recovery signal; explicit retry keeps
        // using the existing session recovery UI.
      } finally {
        if (focusRequestInFlightRef.current === capturedRequest)
          focusRequestInFlightRef.current = null;
      }
    };
    const onWindowFocus = () => void handleVisibleFocus();
    const onVisibilityChange = () => {
      if (document.visibilityState === "visible") void handleVisibleFocus();
    };
    window.addEventListener("focus", onWindowFocus);
    document.addEventListener("visibilitychange", onVisibilityChange);
    return () => {
      window.removeEventListener("focus", onWindowFocus);
      document.removeEventListener("visibilitychange", onVisibilityChange);
    };
  }, [
    connectionStatus,
    preventAutoStart,
    preventAutoResume,
    skipAutomaticRecovery,
    session,
    sessionId,
    setters,
    taskArchiveState,
    taskId,
  ]); // eslint-disable-line react-hooks/exhaustive-deps

  // Freshly created remote sessions may return status before runtime metadata is available.
  // Retry a few times so topbar/tooltips can show remote details without manual refresh.
  useEffect(() => {
    if (
      skipAutomaticRecovery ||
      !taskId ||
      !sessionId ||
      connectionStatus !== "connected" ||
      taskArchiveState !== false
    )
      return;
    if (!sessionStatus?.is_remote_executor) return;
    if (sessionStatus.remote_checked_at || sessionStatus.remote_status_error) return;
    if (remoteStatusRetryCount.current >= 3) return;
    const capturedRequest = activeRequestRef.current;

    const timer = window.setTimeout(async () => {
      if (!isCurrentRequest(activeRequestRef.current, capturedRequest)) return;
      const client = getWebSocketClient();
      if (!client) return;
      remoteStatusRetryCount.current += 1;
      try {
        const nextStatus = await client.request<SessionStatus>(
          "task.session.status",
          {
            task_id: taskId,
            session_id: sessionId,
          },
          SESSION_ENTRY_REQUEST_TIMEOUT_MS,
        );
        if (isCurrentRequest(activeRequestRef.current, capturedRequest)) {
          setSessionStatus({ requestKey: capturedRequest.key, status: nextStatus });
        }
      } catch {
        // Best-effort refresh only.
      }
    }, 1500);

    return () => window.clearTimeout(timer);
  }, [taskId, sessionId, connectionStatus, sessionStatus, taskArchiveState, skipAutomaticRecovery]);

  const allowFocusRetry = !skipAutomaticRecovery && !preventAutoResume;
  const refreshForRetry = useCallback(async () => {
    if (!taskId || !sessionId || connectionStatus !== "connected" || taskArchiveState !== false) {
      return;
    }
    const capturedRequest = activeRequestRef.current;
    const guardedSetters = buildGuardedSetters(activeRequestRef, capturedRequest, setters);
    const canContinue = () => isCurrentRequest(activeRequestRef.current, capturedRequest);
    guardedSetters.setResumptionState("checking");
    guardedSetters.setError(null);
    clearResumptionNotice(guardedSetters);
    guardedSetters.setRecoveryFailure?.(null);
    const client = getWebSocketClient();
    if (!client) return;
    const request: RefreshSessionStatusParams = {
      client,
      taskId,
      sessionId,
      session,
      setSessionStatus: (nextStatus) => {
        if (canContinue()) {
          setSessionStatus({ requestKey: capturedRequest.key, status: nextStatus });
        }
      },
      setters: guardedSetters,
      canContinue,
    };
    const status = await refreshSessionStatus(request);
    if (!status || !canContinue()) return;
    if (
      allowFocusRetry &&
      needsSpriteFocus(status) &&
      spriteFocusAllowed(status, preventAutoStart)
    ) {
      return resumeAndRefresh({ ...request, status, preventAutoStart });
    }
    guardedSetters.setError(null);
    clearResumptionNotice(guardedSetters);
    guardedSetters.setRecoveryFailure?.(null);
    guardedSetters.setResumptionState(
      status.is_agent_running || status.state === "RUNNING" ? "running" : "idle",
    );
  }, [
    connectionStatus,
    session,
    sessionId,
    setters,
    taskArchiveState,
    taskId,
    preventAutoStart,
    allowFocusRetry,
  ]);

  const retryStatus = useCallback(async () => {
    const current = activeRequestRef.current;
    if (focusRequestInFlightRef.current === current) return;
    focusRequestInFlightRef.current = current;
    try {
      await refreshForRetry();
    } finally {
      if (focusRequestInFlightRef.current === current) focusRequestInFlightRef.current = null;
    }
  }, [refreshForRetry]);

  return {
    sessionStatus,
    committedRequest,
    captureRequest: () => activeRequestRef.current,
    buildGuardedSettersFor: (capturedRequest) =>
      buildGuardedSetters(activeRequestRef, capturedRequest, setters),
    retryStatus,
  };
}

type ManualResumeResponse = Awaited<ReturnType<typeof launchSession>>;

function isManualResumeWaitingResponse(response: ManualResumeResponse): boolean {
  return (
    response.activation_disposition === "queued" || response.activation_disposition === "suppressed"
  );
}

function applyManualResumeFailure(
  response: ManualResumeResponse,
  setters: ResumeStateSetter,
): false {
  setters.setResumptionState("error");
  setters.setRecoveryFailure?.(null);
  setters.setNotice?.(null);
  setters.setNoticeKind?.(null);
  setters.setError(response.error ?? t("task:failedToResumeSession"));
  return false;
}

function applyManualResumeWaiting(setters: ResumeStateSetter): false {
  setters.setResumptionState("idle");
  setters.setRecoveryFailure?.(null);
  setters.setError(null);
  setters.setNotice?.(null);
  setters.setNoticeKind?.(null);
  return false;
}

function applyManualResumeSuccess(
  response: ManualResumeResponse,
  taskId: string,
  sessionId: string,
  session: SessionLike,
  setters: ResumeStateSetter,
): true {
  setters.setResumptionState("resumed");
  setters.setNotice?.(null);
  setters.setNoticeKind?.(null);
  if (response.state) {
    setters.setTaskSession({
      id: toSessionId(sessionId),
      task_id: toTaskId(taskId),
      state: response.state as TaskSessionState,
      started_at: session?.started_at ?? "",
      updated_at: session?.updated_at ?? "",
    });
  }
  // A STARTING response keeps the resume-skipped marker until a later RUNNING
  // event confirms that the agent is active.
  if (response.state === "RUNNING") setters.setResumeSkipped?.(sessionId, false);
  if (response.worktree_path) setters.setWorktreePath(response.worktree_path);
  if (response.worktree_branch) setters.setWorktreeBranch(response.worktree_branch);
  return true;
}

function applyManualResumeResponse(
  response: ManualResumeResponse,
  taskId: string,
  sessionId: string,
  session: SessionLike,
  setters: ResumeStateSetter,
): boolean {
  if (!response.success) return applyManualResumeFailure(response, setters);
  if (response.activation_disposition === "restoring") {
    awaitStartupRound(setters.getLiveSession?.(sessionId) ?? session, setters);
    return false;
  }
  if (isManualResumeWaitingResponse(response)) return applyManualResumeWaiting(setters);
  return applyManualResumeSuccess(response, taskId, sessionId, session, setters);
}

function handleManualResumeError(
  error: unknown,
  setters: ResumeStateSetter,
  canContinue: () => boolean,
): boolean {
  if (isTaskArchivedConflict(error)) {
    clearArchiveRecovery(setters);
    return false;
  }
  if (!canContinue()) return false;
  setters.setResumptionState("error");
  setters.setRecoveryFailure?.(null);
  if (recoveryInspectionBusyDetails(error)) {
    setters.setError(null);
    setters.setNotice?.(recoveryInspectionBusyMessage((key) => t(key)));
    setters.setNoticeKind?.("inspection_busy");
    return false;
  }
  setters.setNotice?.(null);
  setters.setNoticeKind?.(null);
  setters.setError(resolveRequestErrorMessage(error, t));
  return false;
}

type ManualResumeParams = {
  taskId: string | null;
  sessionId: string | null;
  taskArchiveState: TaskArchiveState;
  session: SessionLike;
  captureRequest: () => SessionRequestIdentity;
  buildGuardedSettersFor: (capturedRequest: SessionRequestIdentity) => ResumeStateSetter;
  noticeKind: SessionRecoveryNoticeKind | null;
};

async function handleRetryableManualGuardRefusal(input: {
  error: unknown;
  taskId: string;
  sessionId: string;
  session: SessionLike;
  setters: ResumeStateSetter;
  startingProjection: ReturnType<typeof markSessionStarting>;
  canContinue: () => boolean;
}): Promise<boolean> {
  const guard = sessionRecoveryGuardDetails(input.error);
  if (guard?.kind !== "session_recovery_in_progress" || !guard.retryable) return false;
  if (!input.canContinue()) return false;
  input.setters.setResumptionState("idle");
  input.setters.setError(null);
  input.setters.setNotice?.(null);
  input.setters.setNoticeKind?.(null);
  input.setters.setRecoveryFailure?.(null);
  input.startingProjection?.rollback();
  await refreshStatusAfterGuardRefusal(
    input.taskId,
    input.sessionId,
    input.session,
    input.setters,
    input.canContinue,
  );
  return true;
}

function useManualResumeSession({
  taskId,
  sessionId,
  taskArchiveState,
  session,
  captureRequest,
  buildGuardedSettersFor,
  noticeKind,
}: ManualResumeParams): () => Promise<boolean> {
  return useCallback(async (): Promise<boolean> => {
    if (!taskId || !sessionId || taskArchiveState !== false) return false;
    const capturedRequest = captureRequest();
    const canContinue = () => isCurrentRequest(captureRequest(), capturedRequest);
    const guardedSetters = buildGuardedSettersFor(capturedRequest);
    if (!canContinue()) return false;
    const startingProjection = markSessionStarting(taskId, sessionId, session, guardedSetters);
    guardedSetters.setResumptionState("resuming");
    guardedSetters.setError(null);
    clearResumptionNoticeUnlessInspectionBusy(guardedSetters, noticeKind);
    guardedSetters.setRecoveryFailure?.(null);
    try {
      const response = await requestSessionResume(
        taskId,
        sessionId,
        t("task:failedToResumeSession"),
      );
      if (!canContinue()) {
        startingProjection?.rollback();
        return false;
      }
      const resumed = applyManualResumeResponse(
        response,
        taskId,
        sessionId,
        session,
        guardedSetters,
      );
      // A restoring answer leaves the round's own updates in charge of the state.
      if (!resumed && response.activation_disposition !== "restoring") {
        startingProjection?.rollback();
      }
      return resumed;
    } catch (error) {
      const guardHandled = await handleRetryableManualGuardRefusal({
        error,
        taskId,
        sessionId,
        session,
        setters: guardedSetters,
        startingProjection,
        canContinue,
      });
      if (guardHandled) return false;
      const handled = handleManualResumeError(error, guardedSetters, canContinue);
      if (!handled) startingProjection?.rollback();
      return handled;
    }
  }, [
    taskId,
    sessionId,
    taskArchiveState,
    session,
    captureRequest,
    buildGuardedSettersFor,
    noticeKind,
  ]);
}

export type SessionResumptionOptions = {
  onTaskArchiveConflict?: () => void;
  skipAutomaticRecovery?: boolean;
  preventAutoResume?: boolean;
};

export function useSessionResumption(
  taskId: string | null,
  sessionId: string | null,
  taskArchiveState: TaskArchiveState = false,
  options: SessionResumptionOptions = {},
): UseSessionResumptionReturn {
  const { resumptionState, recoveryAttemptIdRef, setResumptionState } = useResumptionAttemptState();
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [noticeKind, setNoticeKind] = useState<SessionRecoveryNoticeKind | null>(null);
  const [recoveryFailure, setRecoveryFailure] = useState<SessionRecoveryFailure | null>(null);
  const [worktreePath, setWorktreePath] = useState<string | null>(null);
  const [worktreeBranch, setWorktreeBranch] = useState<string | null>(null);
  const connectionStatus = useAppStore((state) => state.connection.status);
  const preventAutoStartAgentOnOpen = useAppStore(
    (state) => state.userSettings.preventAutoStartAgentOnOpen,
  );
  const session = useAppStore((state) =>
    sessionId ? (state.taskSessions.items[sessionId] ?? null) : null,
  );
  const setTaskSession = useAppStore((state) => state.setTaskSession);
  const setSessionAgentctlStatus = useAppStore((state) => state.setSessionAgentctlStatus);
  const setResumeSkipped = useAppStore((state) => state.setResumeSkipped);
  const storeApi = useAppStoreApi();
  const workspaceRestoration = useWorkspaceRestoration(taskId, sessionId);

  const setters: ResumeStateSetter = {
    setResumptionState,
    setError,
    setNotice,
    setNoticeKind,
    setWorktreePath,
    setWorktreeBranch,
    setTaskSession,
    setTaskSessionUnscoped: setTaskSession,
    setAgentctlReady: (sid: string) => setSessionAgentctlStatus(sid, { status: "ready" }),
    setResumeSkipped,
    getLiveSession: (sid: string) => storeApi.getState().taskSessions.items[sid] ?? null,
    setRecoveryFailure,
    workspaceRestoration: workspaceRestoration.callbacks ?? undefined,
    onTaskArchiveConflict: options.onTaskArchiveConflict,
  };

  const { sessionStatus, committedRequest, captureRequest, buildGuardedSettersFor, retryStatus } =
    useSessionResetAndCheck({
      taskId,
      sessionId,
      connectionStatus,
      session,
      setters,
      preventAutoStart: preventAutoStartAgentOnOpen,
      preventAutoResume: options.preventAutoResume,
      taskArchiveState,
      skipAutomaticRecovery: options.skipAutomaticRecovery ?? false,
    });

  useSessionRecoveryFeedback({
    sessionId,
    sessionState: session?.state,
    keepProgress:
      resumptionState === "resuming" && !!sessionStatus && needsSpriteFocus(sessionStatus),
    error,
    notice,
    noticeKind,
    setters,
  });

  useStartupRoundSettlement(sessionId, startupRecoveryPhase(session?.metadata), setResumptionState);

  const resumeSession = useManualResumeSession({
    taskId,
    sessionId,
    taskArchiveState,
    session,
    captureRequest,
    buildGuardedSettersFor,
    noticeKind,
  });

  const request = committedRequest;
  const ownsFeedback = request.key === getSessionRequestKey(taskId, sessionId, taskArchiveState);
  return {
    requestIdentity:
      ownsFeedback && taskId && sessionId
        ? {
            taskId,
            sessionId,
            generation: request.generation,
            attemptId: recoveryAttemptIdRef.current,
          }
        : null,
    resumptionState,
    sessionStatus,
    error,
    notice,
    noticeKind,
    recoveryFailure,
    recoveryAttemptId: recoveryAttemptIdRef.current,
    taskSessionState: session?.state ?? null,
    worktreePath,
    worktreeBranch,
    resumeSession,
    retrySessionStatus: retryStatus,
    workspaceRestoration,
  };
}
