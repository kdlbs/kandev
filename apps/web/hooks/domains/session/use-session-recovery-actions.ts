import { claimSessionRecovery, usePendingSessionRecovery } from "./session-recovery-pending";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { readAgentDeliveryRecovery } from "@/lib/session-agent-delivery-recovery";
import { isProviderRestoredResumeEligible } from "./session-recovery-eligibility";
import {
  beginSessionRecoveryGuidanceOperation,
  clearSessionRecoveryGuidance,
  matchesContinuationDetailsToIdentity,
  publishSessionRecoveryGuidance,
} from "@/lib/session/session-recovery-guidance";
import {
  deliveryRecoveryRequestIdentity,
  canResumeDeliveryBlock,
  isDeliveryRecoveryResultCurrent,
  hasPersistedDeliveryResumeInProgress,
  persistedDeliveryRecoveryNotice,
} from "./session-delivery-recovery-view";
import {
  recoveryFailureCauses,
  branchRecoveryDetails,
  contextContinuationDetails,
  getWorkspaceRecoveryStatus,
  recoveryInspectionBusyDetails,
  recoveryInspectionBusyMessage,
  requestSessionRecover,
  restoreSessionWorkspace,
  sessionDeliveryRecoveryMessage,
  sessionRecoveryGuardDetails,
  type BranchRecoveryDetails,
  type SessionRecoveryAction,
  type SessionDeliveryRecoveryResponse,
  type SessionRecoveryGuardDetails,
} from "@/lib/services/session-recovery-service";
import { combineRecoveryErrors, guardOrFallbackError } from "./session-recovery-action-errors";
import type { SessionRecoveryNoticeKind } from "./use-session-resumption";
import { useSessionRecoveryGuidance } from "./use-session-recovery-guidance";
import {
  useRecoveryOperationFence,
  recoveryFailureAssociation,
  currentRecoveryValue,
  isOlderWorkspaceRecoveryProjection,
  workspaceRecoveryMatchesFailure,
  type RecoveryOperation,
  type SessionRecoveryBusyAction,
  type WorkspaceRecoveryStatusCheck,
  type ManualSessionRecoveryFailure,
} from "./session-recovery-operation-fence";

export type {
  SessionRecoveryBusyAction,
  WorkspaceRecoveryStatusCheck,
  ManualSessionRecoveryFailure,
} from "./session-recovery-operation-fence";
const FAILED_TO_RESUME_MESSAGE_KEY = "task:failedToResumeSession";

type SessionRecoveryActionsOptions = {
  taskId: string;
  sessionId: string;
  errorStamp?: string | null;
  onDeliveryReconciled?: () => void;
};

type WorkspaceRecoveryStatusRead = {
  resolved: boolean;
  projection: import("@/lib/types/http").WorkspaceRecoveryProjection | null;
};

/** Owns shared manual recovery state while a failed session remains visible. */
// eslint-disable-next-line complexity, max-lines-per-function -- The mounted session owns one operation-fenced recovery state machine.
export function useSessionRecoveryActions({
  taskId,
  sessionId,
  errorStamp,
  onDeliveryReconciled,
}: SessionRecoveryActionsOptions) {
  const { t } = useTranslation();
  const providerRestoredResumeEligible = useAppStore((state) =>
    isProviderRestoredResumeEligible(state, taskId, sessionId),
  );
  const taskEnvironmentId = useAppStore(
    (state) =>
      state.taskSessions.items[sessionId]?.task_environment_id ??
      state.taskSessions.items[sessionId]?.environment_id,
  );
  const workspaceRecovery = useAppStore((state) => {
    const session = state.taskSessions.items[sessionId];
    const projection = session?.workspace_recovery;
    const selectedEnvironmentId = session?.task_environment_id ?? session?.environment_id;
    if (
      !session ||
      session.task_id !== taskId ||
      projection?.task_id !== taskId ||
      !selectedEnvironmentId ||
      projection.environment_id !== selectedEnvironmentId
    ) {
      return null;
    }
    return projection;
  });
  const workspaceRecoveryRepositoryName = useAppStore((state) => {
    const repositoryId = state.taskSessions.items[sessionId]?.workspace_recovery?.repository_id;
    if (!repositoryId) return null;
    return (
      Object.values(state.repositories?.itemsByWorkspaceId ?? {})
        .flat()
        .find((repository) => repository.id === repositoryId)?.name ?? null
    );
  });
  const setWorkspaceRecoveryProjection = useAppStore(
    (state) => state.setWorkspaceRecoveryProjection,
  );
  const pendingKey = `${taskId}\u0000${sessionId}`;
  const selectedSession = useAppStore((state) => state.taskSessions.items[sessionId]);
  const persistedDeliveryRecovery = readAgentDeliveryRecovery(selectedSession?.metadata);
  const recoveryRevision = persistedDeliveryRecovery?.revision;
  const deliveryRecoveryBlock = selectedSession?.session_recovery_blocks?.find(
    (block) => block.consumer_reference === "agent_delivery",
  );
  const persistedResumeInProgress = hasPersistedDeliveryResumeInProgress(
    selectedSession,
    taskId,
    sessionId,
  );
  const sharedBusyAction = usePendingSessionRecovery(pendingKey);
  const sessionKey = pendingKey;
  const deliveryRecoveryKey = deliveryRecoveryRequestIdentity(
    persistedDeliveryRecovery,
    deliveryRecoveryBlock,
  );
  const requestKey = `${taskId}\u0000${sessionId}\u0000${deliveryRecoveryKey ?? errorStamp ?? ""}`;
  const requestKeyRef = useRef(requestKey);
  requestKeyRef.current = requestKey;
  const {
    owner,
    identityRef: guidanceIdentityRef,
    entry: continuationGuidance,
  } = useSessionRecoveryGuidance(taskId, sessionId, selectedSession, errorStamp);
  const { beginOperation, isCurrentOperation, isCurrentSession, matchesLatestErrorStamp } =
    useRecoveryOperationFence(requestKey, sessionKey, errorStamp);
  const [busyAction, setBusyAction] = useState<SessionRecoveryBusyAction>(null);
  const [resumeError, setResumeError] = useState<Error | null>(null);
  const [restoreError, setRestoreError] = useState<Error | null>(null);
  const [branchDetails, setBranchDetails] = useState<BranchRecoveryDetails | null>(null);
  const [guardDetails, setGuardDetails] = useState<SessionRecoveryGuardDetails | null>(null);
  const [managedCloneRecoveryStamp, setManagedCloneRecoveryStamp] = useState<string | null>(null);
  const [lastFailedAction, setLastFailedAction] = useState<SessionRecoveryAction | null>(null);
  const [recoveryNotice, setRecoveryNotice] = useState<string | null>(null);
  const [deliveryRecoveryResult, setDeliveryRecoveryResult] =
    useState<SessionDeliveryRecoveryResponse | null>(null);
  const [deliveryRecoveryNotice, setDeliveryRecoveryNotice] = useState<string | null>(null);
  const [recoveryNoticeKind, setRecoveryNoticeKind] = useState<SessionRecoveryNoticeKind | null>(
    null,
  );
  const [manualRecoveryFailure, setManualRecoveryFailure] =
    useState<ManualSessionRecoveryFailure | null>(null);
  const [localResultRequestKey, setLocalResultRequestKey] = useState<string | null>(null);
  const [workspaceRecoveryStatusCheck, setWorkspaceRecoveryStatusCheck] =
    useState<WorkspaceRecoveryStatusCheck>("idle");

  useEffect(() => {
    setBusyAction(null);
    setResumeError(null);
    setRestoreError(null);
    setBranchDetails(null);
    setGuardDetails(null);
    setManagedCloneRecoveryStamp(null);
    setLastFailedAction(null);
    setRecoveryNotice(null);
    setDeliveryRecoveryNotice(null);
    setDeliveryRecoveryResult(null);
    setRecoveryNoticeKind(null);
    setManualRecoveryFailure(null);
    setLocalResultRequestKey(null);
    setWorkspaceRecoveryStatusCheck("idle");
  }, [requestKey]);

  const localResultIsCurrent = localResultRequestKey === requestKey;
  const deliveryResultIsCurrent = isDeliveryRecoveryResultCurrent(
    localResultIsCurrent,
    deliveryRecoveryResult,
    recoveryRevision,
  );
  const recoveryError = localResultIsCurrent
    ? combineRecoveryErrors(resumeError, restoreError, t)
    : null;
  const deliveryRecoveryPersistentNotice = persistedDeliveryRecoveryNotice(
    persistedDeliveryRecovery,
    deliveryRecoveryBlock,
    t,
  );

  const reconcileWorkspaceRecoveryStatus = useCallback(
    async (operation: RecoveryOperation): Promise<WorkspaceRecoveryStatusRead> => {
      setWorkspaceRecoveryStatusCheck("checking");
      try {
        const projection = await getWorkspaceRecoveryStatus(
          taskId,
          sessionId,
          t("task:workspaceRecoveryStatusUnavailable"),
        );
        if (!isCurrentOperation(operation)) return { resolved: false, projection: null };
        const matchesBinding =
          projection?.task_id === taskId &&
          Boolean(projection.session_id) &&
          Boolean(taskEnvironmentId) &&
          projection.environment_id === taskEnvironmentId;
        if (
          projection &&
          (!matchesBinding || isOlderWorkspaceRecoveryProjection(projection, workspaceRecovery))
        ) {
          setWorkspaceRecoveryStatusCheck("unresolved");
          return { resolved: false, projection: null };
        }
        const current = matchesBinding ? projection : null;
        if (current) setWorkspaceRecoveryProjection([sessionId], current);
        setWorkspaceRecoveryStatusCheck("idle");
        return { resolved: true, projection: current };
      } catch {
        if (isCurrentOperation(operation)) setWorkspaceRecoveryStatusCheck("unresolved");
        return { resolved: false, projection: null };
      }
    },
    [
      isCurrentOperation,
      sessionId,
      setWorkspaceRecoveryProjection,
      t,
      taskEnvironmentId,
      taskId,
      workspaceRecovery,
    ],
  );

  useEffect(() => {
    if (workspaceRecovery) setWorkspaceRecoveryStatusCheck("idle");
  }, [workspaceRecovery]);

  const checkWorkspaceRecoveryStatus = useCallback(() => {
    const operation = beginOperation();
    return reconcileWorkspaceRecoveryStatus(operation);
  }, [beginOperation, reconcileWorkspaceRecoveryStatus]);

  const handleRecoveryFailure = useCallback(
    (
      cause: unknown,
      operation: RecoveryOperation,
      action: SessionRecoveryAction,
      guidanceOperation: ReturnType<typeof beginSessionRecoveryGuidanceOperation>,
    ) => {
      const currentIdentity = guidanceIdentityRef.current;
      const continuationDetails = contextContinuationDetails(cause, {
        sessionId,
        generation: currentIdentity.generation,
        blockId: currentIdentity.blockId,
        incarnationId: currentIdentity.incarnationId,
      });
      const continuationMatchesCurrent = matchesContinuationDetailsToIdentity(
        continuationDetails,
        currentIdentity,
      );
      const association = recoveryFailureAssociation({
        cause,
        continuationMatchesCurrent,
        continuationRequestKey: requestKeyRef.current,
        operation,
        errorStamp,
        taskId,
        sessionId,
        isCurrentOperation,
        isCurrentSession,
        matchesLatestErrorStamp,
      });
      if (!association) return;
      if (recoveryInspectionBusyDetails(cause)) {
        setLocalResultRequestKey(association.requestKey);
        setResumeError(null);
        setRestoreError(null);
        setBranchDetails(null);
        setGuardDetails(null);
        setLastFailedAction("resume");
        setRecoveryNotice(recoveryInspectionBusyMessage(t));
        setRecoveryNoticeKind("inspection_busy");
        setManualRecoveryFailure(null);
        return;
      }
      const guard = sessionRecoveryGuardDetails(cause);
      const { managedClone, errorStamp: associatedStamp, requestKey } = association;
      setLocalResultRequestKey(requestKey);
      if (managedClone?.kind === "managed_clone_relocation_required") {
        setManagedCloneRecoveryStamp(managedClone.error_stamp ?? errorStamp ?? null);
      } else if (managedClone?.kind === "managed_clone_relocation_stale") {
        setManagedCloneRecoveryStamp(null);
      }
      setResumeError(guardOrFallbackError(cause, guard, t, t(FAILED_TO_RESUME_MESSAGE_KEY)));
      setRestoreError(null);
      setBranchDetails(guard ? null : branchRecoveryDetails(cause));
      setGuardDetails(guard);
      if (continuationDetails) {
        publishSessionRecoveryGuidance(owner, guidanceOperation, cause, currentIdentity);
      }
      setLastFailedAction(action);
      setRecoveryNotice(null);
      setRecoveryNoticeKind(null);
      setManualRecoveryFailure({
        operation:
          action === "fresh_start" || action === "runtime_retry" ? "fresh_start" : "resume",
        causes: recoveryFailureCauses(cause, sessionId),
        sessionId,
        errorStamp: associatedStamp,
        requestKey,
        operationId: operation.operationId,
      });
    },
    [
      errorStamp,
      isCurrentOperation,
      isCurrentSession,
      matchesLatestErrorStamp,
      owner,
      sessionId,
      taskId,
      t,
    ],
  );

  const requestRecovery = useCallback(
    (action: SessionRecoveryAction) => {
      const request = {
        taskId,
        sessionId,
        action,
        failureMessage: t(FAILED_TO_RESUME_MESSAGE_KEY),
      };
      if (action === "relocate_and_resume") {
        return requestSessionRecover({
          ...request,
          errorStamp: managedCloneRecoveryStamp ?? errorStamp,
        });
      }
      if (action === "resume" && providerRestoredResumeEligible) {
        return requestSessionRecover({ ...request, settingsPolicy: "provider_restored" });
      }
      return requestSessionRecover(request);
    },
    [errorStamp, managedCloneRecoveryStamp, providerRestoredResumeEligible, sessionId, taskId, t],
  );

  const clearRecoveryResult = useCallback(
    (
      operation: RecoveryOperation,
      guidanceOperation: ReturnType<typeof beginSessionRecoveryGuidanceOperation>,
    ) => {
      setLocalResultRequestKey(operation.requestKey);
      setResumeError(null);
      setRestoreError(null);
      setBranchDetails(null);
      setGuardDetails(null);
      setManagedCloneRecoveryStamp(null);
      setLastFailedAction(null);
      setRecoveryNotice(null);
      setRecoveryNoticeKind(null);
      setManualRecoveryFailure(null);
      clearSessionRecoveryGuidance(owner, guidanceOperation, guidanceIdentityRef.current);
    },
    [owner],
  );

  const clearInspectionContentionNotice = useCallback(() => {
    if (recoveryNoticeKind !== "inspection_busy") return;
    setLocalResultRequestKey(requestKey);
    setRecoveryNotice(null);
    setRecoveryNoticeKind(null);
    setLastFailedAction(null);
  }, [recoveryNoticeKind, requestKey]);

  const reconcileFailedRelocation = useCallback(
    async (
      operation: RecoveryOperation,
      guidanceOperation: ReturnType<typeof beginSessionRecoveryGuidanceOperation>,
    ): Promise<boolean> => {
      const status = await reconcileWorkspaceRecoveryStatus(operation);
      if (!status.resolved) return true;
      const projection = status.projection;
      const currentErrorStamp = managedCloneRecoveryStamp ?? errorStamp;
      if (
        !projection ||
        projection.session_id !== sessionId ||
        !currentErrorStamp ||
        projection.error_stamp !== currentErrorStamp ||
        (!projection.runner_live &&
          projection.state !== "interrupted" &&
          !projection.workspace_complete)
      ) {
        return false;
      }
      if (isCurrentOperation(operation)) clearRecoveryResult(operation, guidanceOperation);
      return true;
    },
    [
      clearRecoveryResult,
      errorStamp,
      isCurrentOperation,
      managedCloneRecoveryStamp,
      reconcileWorkspaceRecoveryStatus,
      sessionId,
    ],
  );

  const handleRecover = useCallback(
    async (action: SessionRecoveryAction) => {
      const release = claimSessionRecovery(pendingKey, action);
      if (!release) return false;
      const operation = beginOperation();
      const guidanceOperation = beginSessionRecoveryGuidanceOperation(
        owner,
        guidanceIdentityRef.current,
      );
      setWorkspaceRecoveryStatusCheck("idle");
      setBusyAction(action);
      try {
        const result = await requestRecovery(action);
        if (
          action !== "retry_connection" ||
          !result ||
          ["attached", "settled", "continued"].includes(result.outcome)
        ) {
          clearSessionRecoveryGuidance(owner, guidanceOperation);
        }
        if (!isCurrentOperation(operation)) return false;
        if (action === "retry_connection" && result) {
          setLocalResultRequestKey(operation.requestKey);
          setDeliveryRecoveryNotice(sessionDeliveryRecoveryMessage(result, t));
          setDeliveryRecoveryResult(result);
          onDeliveryReconciled?.();
        } else {
          setDeliveryRecoveryNotice(null);
          setDeliveryRecoveryResult(null);
          clearRecoveryResult(operation, guidanceOperation);
        }
      } catch (cause) {
        if (
          action === "relocate_and_resume" &&
          (await reconcileFailedRelocation(operation, guidanceOperation))
        )
          return false;
        handleRecoveryFailure(cause, operation, action, guidanceOperation);
        return false;
      } finally {
        release();
        if (isCurrentOperation(operation)) setBusyAction(null);
      }
      return true;
    },
    [
      beginOperation,
      clearRecoveryResult,
      handleRecoveryFailure,
      isCurrentOperation,
      owner,
      pendingKey,
      reconcileFailedRelocation,
      requestRecovery,
      onDeliveryReconciled,
      t,
    ],
  );

  const handleRestore = useCallback(async () => {
    const release = claimSessionRecovery(pendingKey, "restore");
    if (!release) return;
    const operation = beginOperation();
    const guidanceOperation = beginSessionRecoveryGuidanceOperation(
      owner,
      guidanceIdentityRef.current,
    );
    setBusyAction("restore");
    setRestoreError(null);
    try {
      await restoreSessionWorkspace(taskId, sessionId, t("task:failedToRestoreWorkspace"));
      if (!isCurrentOperation(operation)) return;
      setLocalResultRequestKey(operation.requestKey);
      setWorkspaceRecoveryStatusCheck("idle");
      setResumeError(null);
      setRestoreError(null);
      setBranchDetails(null);
      setGuardDetails(null);
      clearSessionRecoveryGuidance(owner, guidanceOperation, guidanceIdentityRef.current);
      setManagedCloneRecoveryStamp(null);
      setLastFailedAction(null);
      setRecoveryNotice(t("task:resumeFailedWorkspaceReadOnly"));
      setRecoveryNoticeKind("workspace_read_only");
      setManualRecoveryFailure(null);
    } catch (cause) {
      const association = recoveryFailureAssociation({
        cause,
        operation,
        errorStamp,
        taskId,
        sessionId,
        isCurrentOperation,
        isCurrentSession,
        matchesLatestErrorStamp,
      });
      if (!association) return;
      const { managedClone, errorStamp: associatedStamp, requestKey } = association;
      setLocalResultRequestKey(requestKey);
      if (recoveryInspectionBusyDetails(cause)) {
        setResumeError(null);
        setRestoreError(null);
        setBranchDetails(null);
        setGuardDetails(null);
        setLastFailedAction("resume");
        setRecoveryNotice(recoveryInspectionBusyMessage(t));
        setRecoveryNoticeKind("inspection_busy");
        setManualRecoveryFailure(null);
        return;
      }
      const guard = sessionRecoveryGuardDetails(cause);
      if (managedClone?.kind === "managed_clone_relocation_required") {
        setManagedCloneRecoveryStamp(managedClone.error_stamp ?? null);
      } else if (managedClone?.kind === "managed_clone_relocation_stale") {
        setManagedCloneRecoveryStamp(null);
      }
      setRestoreError(guardOrFallbackError(cause, guard, t, t("task:failedToRestoreWorkspace")));
      setGuardDetails(guard ?? guardDetails);
      setRecoveryNotice(null);
      setRecoveryNoticeKind(null);
      setManualRecoveryFailure({
        operation: "restore_workspace",
        sessionId,
        errorStamp: associatedStamp,
        requestKey,
        operationId: operation.operationId,
      });
    } finally {
      release();
      if (isCurrentOperation(operation)) setBusyAction(null);
    }
  }, [
    beginOperation,
    errorStamp,
    guardDetails,
    isCurrentOperation,
    isCurrentSession,
    matchesLatestErrorStamp,
    owner,
    pendingKey,
    sessionId,
    taskId,
    t,
  ]);

  const handleRetry = useCallback(() => {
    return handleRecover(lastFailedAction ?? "resume");
  }, [handleRecover, lastFailedAction]);

  const handleNewBranch = useCallback(() => handleRecover("resume_new_branch"), [handleRecover]);

  const handleManagedCloneRelocation = useCallback(() => {
    return handleRecover("relocate_and_resume");
  }, [handleRecover]);

  const handleContinueFromHistory = useCallback(
    () => handleRecover("continue_from_history"),
    [handleRecover],
  );

  return {
    busyAction: sharedBusyAction ?? busyAction ?? (persistedResumeInProgress ? "resume" : null),
    resumeAvailable:
      selectedSession?.state !== "FAILED" ||
      Boolean(
        selectedSession?.agent_execution_id || selectedSession?.metadata?.agent_start_attempt_id,
      ),
    deliveryResumeAvailable: canResumeDeliveryBlock(
      persistedDeliveryRecovery,
      deliveryRecoveryBlock,
    ),
    deliveryHistoryGap:
      persistedDeliveryRecovery?.reconstruction?.processIdentityKnown &&
      (persistedDeliveryRecovery.phase === "uncertain" ||
        persistedDeliveryRecovery.phase === "reconnecting")
        ? persistedDeliveryRecovery.historyGap
        : undefined,
    recoveryError,
    branchDetails: currentRecoveryValue(localResultIsCurrent, branchDetails),
    guardDetails: currentRecoveryValue(localResultIsCurrent, guardDetails),
    managedCloneRecoveryStamp: currentRecoveryValue(
      localResultIsCurrent,
      managedCloneRecoveryStamp,
    ),
    continuationDetails: continuationGuidance?.details ?? null,
    workspaceRecovery,
    workspaceRecoveryMatchesCurrentFailure: workspaceRecoveryMatchesFailure(
      workspaceRecovery,
      sessionId,
      errorStamp,
    ),
    workspaceRecoveryRepositoryName,
    workspaceRecoveryStatusCheck,
    checkWorkspaceRecoveryStatus,
    lastFailedAction: currentRecoveryValue(localResultIsCurrent, lastFailedAction),
    recoveryNotice: currentRecoveryValue(localResultIsCurrent, recoveryNotice),
    deliveryRecoveryNotice:
      currentRecoveryValue(deliveryResultIsCurrent, deliveryRecoveryNotice) ??
      deliveryRecoveryPersistentNotice,
    recoveryNoticeKind: currentRecoveryValue(localResultIsCurrent, recoveryNoticeKind),
    clearInspectionContentionNotice,
    manualRecoveryFailure: currentRecoveryValue(localResultIsCurrent, manualRecoveryFailure),
    providerRestoredResumeEligible,
    handleRecover,
    handleRestore,
    handleRetry,
    handleNewBranch,
    handleManagedCloneRelocation,
    handleContinueFromHistory,
  };
}

export type { SessionRecoveryActions } from "./session-recovery-operation-fence";
