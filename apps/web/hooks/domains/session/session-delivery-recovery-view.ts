import type { TFunction } from "i18next";
import type { SessionRecoveryBlockProjection, TaskSession } from "@/lib/types/http";
import type { AgentDeliveryRecovery } from "@/lib/session-agent-delivery-recovery";
import { readAgentDeliveryRecovery } from "@/lib/session-agent-delivery-recovery";
import { sessionDeliveryRecoveryReasonMessage } from "@/lib/services/session-recovery-service";

export function hasPersistedDeliveryResumeInProgress(
  session: TaskSession | undefined,
  taskId: string,
  sessionId: string,
): boolean {
  if (!hasCurrentStartingAttempt(session, taskId, sessionId)) return false;
  const recovery = readAgentDeliveryRecovery(session.metadata);
  if (!recovery || recovery.sessionId !== sessionId || !isPendingResumePhase(recovery.phase)) {
    return false;
  }

  const matchingBlock = session.session_recovery_blocks?.find((block) =>
    isMatchingDeliveryBlock(block, recovery),
  );
  return deliveryBlockKeepsResumeBusy(recovery, matchingBlock);
}

function hasCurrentStartingAttempt(
  session: TaskSession | undefined,
  taskId: string,
  sessionId: string,
): session is TaskSession {
  if (
    !session ||
    session.id !== sessionId ||
    session.task_id !== taskId ||
    session.state !== "STARTING" ||
    session.error_message?.trim()
  ) {
    return false;
  }
  const attemptId = session.metadata?.agent_start_attempt_id;
  return typeof attemptId === "string" && Boolean(attemptId.trim());
}

function isPendingResumePhase(phase: AgentDeliveryRecovery["phase"]): boolean {
  return phase === "uncertain" || phase === "reconnecting" || phase === "recovered";
}

function deliveryBlockKeepsResumeBusy(
  recovery: AgentDeliveryRecovery,
  block: SessionRecoveryBlockProjection | undefined,
): boolean {
  if (!block) return false;
  if (recovery.phase === "uncertain" || recovery.phase === "reconnecting") return true;
  return (
    recovery.phase === "recovered" &&
    block.reason === "unknown_prompt_outcome" &&
    block.delivery_submission_id === recovery.submissionId
  );
}

function isMatchingDeliveryBlock(
  block: SessionRecoveryBlockProjection,
  recovery: AgentDeliveryRecovery,
): boolean {
  return (
    block.consumer_reference === "agent_delivery" &&
    block.incarnation_id === recovery.incarnationId &&
    block.expected_generation === recovery.harnessGeneration &&
    (!block.delivery_submission_id || block.delivery_submission_id === recovery.submissionId) &&
    (!block.delivery_stream_id || block.delivery_stream_id === recovery.streamId)
  );
}

export function deliveryRecoveryRequestIdentity(
  recovery: AgentDeliveryRecovery | null,
  block: SessionRecoveryBlockProjection | undefined,
): string | null {
  if (recovery) {
    return JSON.stringify([
      recovery.revision,
      recovery.submissionId,
      recovery.streamId,
      recovery.incarnationId,
      recovery.harnessGeneration,
      recovery.promptGeneration,
      block?.id,
      block?.incarnation_id,
      block?.expected_generation,
      block?.updated_at,
    ]);
  }
  if (!block) return null;
  return `block:${block.id}:${block.incarnation_id}:${block.expected_generation}:${block.updated_at}`;
}

export function persistedDeliveryRecoveryNotice(
  recovery: AgentDeliveryRecovery | null,
  block: SessionRecoveryBlockProjection | undefined,
  t: TFunction,
): string | null {
  if (
    recovery?.historyGap &&
    (recovery.phase === "uncertain" || recovery.phase === "reconnecting")
  ) {
    return sessionDeliveryRecoveryReasonMessage("delivery_history_gap", t);
  }
  if (canResumeDeliveryBlock(recovery, block)) return t("task:deliveryRecoveryLegacyResume");
  if (block && recovery && recovery.phase !== "uncertain" && recovery.phase !== "reconnecting") {
    return sessionDeliveryRecoveryReasonMessage(block.reason, t);
  }
  if (recovery?.reconstruction) {
    return recovery.reconstruction.processIdentityKnown
      ? null
      : sessionDeliveryRecoveryReasonMessage("recovery_identity_incomplete", t);
  }
  if (block) return sessionDeliveryRecoveryReasonMessage(block.reason, t);
  return null;
}

export function isDeliveryRecoveryResultCurrent(
  localResultIsCurrent: boolean,
  result: { allowed_actions?: string[]; recovery_revision?: number } | null,
  recoveryRevision: number | undefined,
): boolean {
  if (!localResultIsCurrent) return false;
  if (!result?.allowed_actions?.length || recoveryRevision === undefined) return true;
  return result.recovery_revision === recoveryRevision;
}

export function canResumeDeliveryBlock(
  recovery: AgentDeliveryRecovery | null,
  block: SessionRecoveryBlockProjection | undefined,
): boolean {
  if (recovery?.phase === "reconnecting") return false;
  if (block?.consumer_reference !== "agent_delivery") return false;
  return true;
}
