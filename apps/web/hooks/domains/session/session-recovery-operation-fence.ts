import type { useSessionRecoveryActions } from "./use-session-recovery-actions";
import type { SessionRecoveryNoticeKind } from "./use-session-resumption";
import { useCallback, useRef } from "react";
import {
  managedCloneRelocationRecoveryDetails,
  runtimeCleanupFailureDetails,
  sessionRecoveryFailureDetails,
  type SessionRecoveryAction,
} from "@/lib/services/session-recovery-service";
import type { WorkspaceRecoveryProjection } from "@/lib/types/http";

export type RecoveryOperation = {
  requestKey: string;
  sessionKey: string;
  operationId: number;
  recoveryStateKey: string | null;
};

/** Fences in-flight recovery calls so a stale response cannot write newer state. */
export function useRecoveryOperationFence(
  requestKey: string,
  sessionKey: string,
  errorStamp?: string | null,
  recoveryStateKey?: string | null,
) {
  const activeRequestKeyRef = useRef(requestKey);
  const activeSessionKeyRef = useRef(sessionKey);
  const latestErrorStampRef = useRef(errorStamp);
  const activeRecoveryStateKeyRef = useRef(recoveryStateKey ?? null);
  const operationGenerationRef = useRef(0);
  activeSessionKeyRef.current = sessionKey;
  latestErrorStampRef.current = errorStamp;
  activeRecoveryStateKeyRef.current = recoveryStateKey ?? null;
  if (activeRequestKeyRef.current !== requestKey) {
    activeRequestKeyRef.current = requestKey;
    operationGenerationRef.current += 1;
  }

  const beginOperation = useCallback(
    (): RecoveryOperation => ({
      requestKey,
      sessionKey,
      operationId: ++operationGenerationRef.current,
      recoveryStateKey: recoveryStateKey ?? null,
    }),
    [recoveryStateKey, requestKey, sessionKey],
  );

  const isCurrentOperation = useCallback(
    (operation: RecoveryOperation) =>
      activeRequestKeyRef.current === operation.requestKey &&
      activeSessionKeyRef.current === operation.sessionKey &&
      activeRecoveryStateKeyRef.current === operation.recoveryStateKey &&
      operationGenerationRef.current === operation.operationId,
    [],
  );

  const isCurrentRecoveryState = useCallback(
    (operation: RecoveryOperation) =>
      activeRecoveryStateKeyRef.current === operation.recoveryStateKey,
    [],
  );

  const isCurrentSession = useCallback(
    (operation: RecoveryOperation) => activeSessionKeyRef.current === operation.sessionKey,
    [],
  );

  const matchesLatestErrorStamp = useCallback(
    (stamp: string | undefined) => Boolean(stamp && latestErrorStampRef.current === stamp),
    [],
  );

  return {
    beginOperation,
    isCurrentOperation,
    isCurrentRecoveryState,
    isCurrentSession,
    matchesLatestErrorStamp,
  };
}

type RecoveryFailureAssociation = {
  managedClone: ReturnType<typeof managedCloneRelocationRecoveryDetails>;
  errorStamp: string | null;
  requestKey: string;
};

export function recoveryFailureAssociation({
  cause,
  operation,
  errorStamp,
  taskId,
  sessionId,
  isCurrentOperation,
  isCurrentRecoveryState,
  isCurrentSession,
  matchesLatestErrorStamp,
  continuationMatchesCurrent = false,
  continuationRequestKey,
}: {
  cause: unknown;
  operation: RecoveryOperation;
  errorStamp?: string | null;
  taskId: string;
  sessionId: string;
  isCurrentOperation: (operation: RecoveryOperation) => boolean;
  isCurrentRecoveryState: (operation: RecoveryOperation) => boolean;
  isCurrentSession: (operation: RecoveryOperation) => boolean;
  matchesLatestErrorStamp: (stamp: string | undefined) => boolean;
  continuationMatchesCurrent?: boolean;
  continuationRequestKey?: string;
}): RecoveryFailureAssociation | null {
  if (!isCurrentRecoveryState(operation)) return null;
  const managedClone = managedCloneRelocationRecoveryDetails(cause);
  const currentOperation = isCurrentOperation(operation);
  const responseStamp = recoveryFailureResponseStamp(cause, sessionId, managedClone);
  const isSuccessor = Boolean(
    responseStamp && isCurrentSession(operation) && matchesLatestErrorStamp(responseStamp),
  );
  const isMatchingContinuation = continuationMatchesCurrent && isCurrentSession(operation);
  if (!currentOperation && !isSuccessor && !isMatchingContinuation) return null;
  const associatedStamp = responseStamp ?? errorStamp ?? null;
  let requestKey = operation.requestKey;
  if (!currentOperation) {
    requestKey =
      isMatchingContinuation && continuationRequestKey
        ? continuationRequestKey
        : `${taskId}\u0000${sessionId}\u0000${associatedStamp ?? ""}`;
  }
  return { managedClone, errorStamp: associatedStamp, requestKey };
}

function recoveryFailureResponseStamp(
  cause: unknown,
  sessionId: string,
  managedClone: RecoveryFailureAssociation["managedClone"],
): string | undefined {
  const cleanup = runtimeCleanupFailureDetails(cause, sessionId);
  if (cleanup?.errorStamp) return cleanup.errorStamp;
  const failure = sessionRecoveryFailureDetails(cause, sessionId);
  if (failure?.error_stamp) return failure.error_stamp;
  if (managedClone?.kind === "managed_clone_relocation_required") return managedClone.error_stamp;
  return undefined;
}

function compareDecimalIdentity(left: string, right: string): number | null {
  if (!/^\d+$/.test(left) || !/^\d+$/.test(right)) return left === right ? 0 : null;
  const normalizedLeft = left.replace(/^0+(?=\d)/, "");
  const normalizedRight = right.replace(/^0+(?=\d)/, "");
  if (normalizedLeft.length !== normalizedRight.length)
    return normalizedLeft.length < normalizedRight.length ? -1 : 1;
  if (normalizedLeft === normalizedRight) return 0;
  return normalizedLeft < normalizedRight ? -1 : 1;
}

export function isOlderWorkspaceRecoveryProjection(
  incoming: WorkspaceRecoveryProjection,
  current: WorkspaceRecoveryProjection | null,
): boolean {
  if (!current || incoming.environment_id !== current.environment_id) return false;
  const generationOrder = compareDecimalIdentity(
    incoming.ownership_generation,
    current.ownership_generation,
  );
  if (generationOrder !== null && generationOrder !== 0) return generationOrder < 0;
  if (incoming.ownership_generation !== current.ownership_generation) return true;
  const revisionOrder = compareDecimalIdentity(incoming.revision, current.revision);
  const sameAttempt =
    incoming.operation_id === current.operation_id && incoming.attempt_id === current.attempt_id;
  if (!sameAttempt) return revisionOrder === null || revisionOrder <= 0;
  return revisionOrder !== null && revisionOrder < 0;
}

export function workspaceRecoveryMatchesFailure(
  recovery: WorkspaceRecoveryProjection | null | undefined,
  sessionId: string,
  errorStamp: string | null | undefined,
): boolean {
  return Boolean(
    recovery?.session_id === sessionId &&
    errorStamp &&
    recovery.error_stamp === errorStamp &&
    !recovery.workspace_complete &&
    !recovery.agent_ready,
  );
}

export function currentRecoveryValue<T>(isCurrent: boolean, value: T): T | null {
  return isCurrent ? value : null;
}

export type SessionRecoveryBusyAction = SessionRecoveryAction | "restore" | null;
export type WorkspaceRecoveryStatusCheck = "idle" | "checking" | "unresolved";

export type ManualSessionRecoveryFailure = {
  operation: "resume" | "fresh_start" | "restore_workspace";
  sessionId: string;
  errorStamp: string | null;
  requestKey: string;
  operationId: number;
  causes?: import("@/lib/types/task-status-summary").AgentErrorCause[];
};

export type SessionRecoveryActions = Omit<
  ReturnType<typeof useSessionRecoveryActions>,
  | "workspaceRecoveryMatchesCurrentFailure"
  | "recoveryNoticeKind"
  | "deliveryRecoveryNotice"
  | "deliveryHistoryGap"
  | "deliveryResumeAvailable"
  | "clearInspectionContentionNotice"
> & {
  workspaceRecoveryMatchesCurrentFailure?: boolean;
  recoveryNoticeKind?: SessionRecoveryNoticeKind | null;
  deliveryRecoveryNotice?: string | null;
  deliveryResumeAvailable?: boolean;
  deliveryHistoryGap?: import("@/lib/session-agent-delivery-recovery").AgentDeliveryHistoryGap;
  clearInspectionContentionNotice?: () => void;
};
