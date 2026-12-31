import { mergeRuntimeStorageHealth } from "@/lib/session-delivery-storage";
import { mergeRecoverySummary } from "@/lib/session-recovery-summary";
import type { TaskSession, WorkspaceRecoveryProjection } from "@/lib/types/http";
import { mergePendingActionProjection } from "./task-session-projection-actions";
import { getAgentGoal, isAgentGoalSnapshotNewer, mergeAgentGoalMetadata } from "@/lib/agent-goal";
import {
  readAgentDeliveryRecovery,
  type AgentDeliveryRecovery,
} from "@/lib/session-agent-delivery-recovery";
import {
  mergeCompactionCountValue,
  mergeCompactionReportingValue,
} from "@/lib/state/slices/session-runtime/context-window";
import { parseTurnTimestamp } from "./turn-actions";
import { mergeCopilotManagedPluginsWarningAt } from "@/lib/copilot-managed-plugins-warning";
import { mergeSessionNotices } from "@/lib/session-notices";

// i18n-exempt: stable backend failure code, not user-facing copy.
const DURABLE_DELIVERY_UNCERTAIN = "DURABLE_DELIVERY_UNCERTAIN";

function asMetadataRecord(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function hasACPAttachmentChanged(existing: TaskSession, incoming: TaskSession): boolean {
  const currentACP = asMetadataRecord(existing.metadata?.acp);
  const incomingACP = asMetadataRecord(incoming.metadata?.acp);
  const currentSessionID = typeof currentACP?.session_id === "string" ? currentACP.session_id : "";
  const incomingSessionID =
    typeof incomingACP?.session_id === "string" ? incomingACP.session_id : "";
  return (
    currentSessionID !== "" && incomingSessionID !== "" && currentSessionID !== incomingSessionID
  );
}

function goalReconciliationForAttachment(
  metadata: Record<string, unknown> | undefined,
  revision: number,
) {
  const goal = getAgentGoal(metadata);
  return {
    revision,
    cleared: goal === null,
    watermark: goal ? { createdAt: goal.createdAt, updatedAt: goal.updatedAt } : null,
  };
}

function mergeGoalReconciliation(
  existing: TaskSession,
  incoming: TaskSession,
  mergedMetadata: TaskSession["metadata"],
  attachmentChanged: boolean,
) {
  if (incoming.goal_reconciliation) return incoming.goal_reconciliation;
  if (!attachmentChanged) {
    const reconciliation = existing.goal_reconciliation;
    const incomingUpdatedAt = readGoalSnapshotUpdatedAt(incoming);
    if (
      reconciliation &&
      !reconciliation.cleared &&
      hasIncomingGoalClear(incoming) &&
      incomingUpdatedAt &&
      isAgentGoalSnapshotNewer(incomingUpdatedAt, reconciliation)
    ) {
      return {
        ...reconciliation,
        revision: reconciliation.revision + 1,
        cleared: true,
        sourceUpdatedAt: incomingUpdatedAt,
      };
    }
    return reconciliation;
  }
  const mergedACP = asMetadataRecord(mergedMetadata?.acp);
  const mergedMeta = asMetadataRecord(mergedACP?.meta);
  return goalReconciliationForAttachment(
    mergedMeta,
    (existing.goal_reconciliation?.revision ?? 0) + 1,
  );
}

function readACPUpdatedAt(value: unknown): string | undefined {
  const record = asMetadataRecord(value);
  return typeof record?.updated_at === "string" ? record.updated_at : undefined;
}

function readGoalSnapshotUpdatedAt(session: TaskSession): string | undefined {
  const candidates = [readACPUpdatedAt(session.metadata?.acp), session.updated_at];
  let newest: string | undefined;
  let newestTime: bigint | null = null;
  for (const candidate of candidates) {
    const candidateTime = parseTurnTimestamp(candidate);
    if (candidateTime === null || (newestTime !== null && candidateTime <= newestTime)) continue;
    newest = candidate;
    newestTime = candidateTime;
  }
  return newest;
}

function hasIncomingGoalClear(session: TaskSession): boolean {
  const acp = asMetadataRecord(session.metadata?.acp);
  const meta = asMetadataRecord(acp?.meta);
  return meta?.goal === null && Object.prototype.hasOwnProperty.call(meta ?? {}, "goal");
}

function matchesDurableDeliveryUncertainty(
  error: unknown,
  recovery: AgentDeliveryRecovery,
): boolean {
  const record = asMetadataRecord(error);
  if (record?.code === "delivery_history_gap" && recovery.historyGap) {
    const gap = recovery.historyGap;
    // i18n-exempt: exact persisted backend error identity, never rendered as copy.
    const expected = `delivery_history_gap: stream ${recovery.streamId}, missing event range ${gap.firstSequence}..${gap.lastSequence}`;
    return record.details === expected;
  }
  if (record?.code !== DURABLE_DELIVERY_UNCERTAIN) return false;
  const agentExecutionID = readDeliveryErrorExecutionID(record);
  const submissionID = readDeliveryErrorSubmissionID(record);
  return agentExecutionID === recovery.agentExecutionId && submissionID === recovery.submissionId;
}

function readDeliveryErrorExecutionID(error: Record<string, unknown>): string {
  if (typeof error.agent_execution_id === "string" && error.agent_execution_id.length > 0) {
    return error.agent_execution_id;
  }
  if (typeof error.execution_id === "string" && error.execution_id.length > 0) {
    return error.execution_id;
  }
  return "";
}

function readDeliveryErrorSubmissionID(error: Record<string, unknown>): string {
  const hasStructuredSubmissionID =
    Object.prototype.hasOwnProperty.call(error, "delivery_submission_id") ||
    Object.prototype.hasOwnProperty.call(error, "deliverySubmissionId");
  if (hasStructuredSubmissionID) {
    const value = error.delivery_submission_id ?? error.deliverySubmissionId;
    return typeof value === "string" ? value : "";
  }
  return typeof error.details === "string" ? error.details : "";
}

function mergeDeliveryRecoveryMetadata(
  current: Record<string, unknown>,
  incoming: Record<string, unknown>,
  next: Record<string, unknown>,
): void {
  if (!Object.prototype.hasOwnProperty.call(incoming, "agent_delivery_recovery")) return;
  const currentRecovery = readAgentDeliveryRecovery(current);
  const incomingRecovery = readAgentDeliveryRecovery(incoming);
  const incomingRecoveryIsCurrent =
    incomingRecovery !== null &&
    (!currentRecovery || incomingRecovery.revision >= currentRecovery.revision);
  const incomingRecoveryIsNewer =
    incomingRecovery !== null &&
    (!currentRecovery || incomingRecovery.revision > currentRecovery.revision);

  if (
    incomingRecoveryIsNewer &&
    incomingRecovery.phase === "restored" &&
    !Object.prototype.hasOwnProperty.call(incoming, "last_agent_error") &&
    matchesDurableDeliveryUncertainty(current.last_agent_error, incomingRecovery)
  ) {
    delete next.last_agent_error;
  }

  if (!currentRecovery || incomingRecoveryIsCurrent) return;

  // Keep the legacy error paired with the revisioned recovery snapshot.
  next.agent_delivery_recovery = current.agent_delivery_recovery;
  if (Object.prototype.hasOwnProperty.call(current, "last_agent_error")) {
    next.last_agent_error = current.last_agent_error;
  } else {
    delete next.last_agent_error;
  }
}

function mergeSessionMetadata(
  existing: TaskSession,
  incoming: TaskSession,
): TaskSession["metadata"] {
  if (incoming.metadata == null) return existing.metadata;
  const current = existing.metadata ?? {};
  const next = { ...current, ...incoming.metadata };
  const compactionCount = mergeCompactionCountValue(
    current.context_compaction_count,
    incoming.metadata.context_compaction_count,
  );
  if (compactionCount !== undefined) next.context_compaction_count = compactionCount;
  const compactionReporting = mergeCompactionReportingValue(
    current.context_compaction_reporting,
    incoming.metadata.context_compaction_reporting,
  );
  if (compactionReporting) next.context_compaction_reporting = compactionReporting;
  const history = asMetadataRecord(current.agent_delivery_history_gaps);
  if (history)
    next.agent_delivery_history_gaps = {
      ...asMetadataRecord(incoming.metadata.agent_delivery_history_gaps),
      ...history,
    };
  mergeDeliveryRecoveryMetadata(current, incoming.metadata, next);
  const currentACP = asMetadataRecord(current.acp);
  const incomingACP = asMetadataRecord(incoming.metadata.acp);
  if (!currentACP && !incomingACP) return next;

  const currentACPRecord = currentACP ?? {};
  const incomingACPRecord = incomingACP ?? {};
  const attachmentChanged = hasACPAttachmentChanged(existing, incoming);
  const mergedACP = { ...currentACPRecord, ...incomingACPRecord };
  if (incoming.goal_reconciliation) {
    mergedACP.meta = incomingACPRecord.meta;
  } else if (incomingACPRecord.meta !== undefined || attachmentChanged) {
    const currentMeta = asMetadataRecord(currentACPRecord.meta);
    const incomingMeta = asMetadataRecord(incomingACPRecord.meta);
    mergedACP.meta = mergeAgentGoalMetadata(currentMeta, incomingMeta, {
      attachmentChanged,
      source: "hydration",
      reconciliation: existing.goal_reconciliation,
      snapshotUpdatedAt: readGoalSnapshotUpdatedAt(incoming),
    });
  } else if (currentACPRecord.meta !== undefined) {
    mergedACP.meta = currentACPRecord.meta;
  }
  next.acp = mergedACP;
  return next;
}

/** Merge the runtime cancellation projection using its process-local revision. */
function mergeCancellationProjection(
  existing: TaskSession,
  incoming: TaskSession,
): Pick<TaskSession, "cancellation_pending" | "cancellation_revision"> {
  const incomingRevision = incoming.cancellation_revision;
  const existingRevision = existing.cancellation_revision;
  const incomingIsCurrent =
    incomingRevision !== undefined &&
    (existingRevision === undefined || incomingRevision >= existingRevision);

  if (incomingIsCurrent) {
    return {
      cancellation_pending: incoming.cancellation_pending ?? existing.cancellation_pending,
      cancellation_revision: incomingRevision,
    };
  }

  if (incomingRevision === undefined && existingRevision === undefined) {
    return {
      cancellation_pending: incoming.cancellation_pending ?? existing.cancellation_pending,
      cancellation_revision: existingRevision,
    };
  }

  return {
    cancellation_pending: existing.cancellation_pending,
    cancellation_revision: existingRevision,
  };
}

/**
 * Merge the session-level parked-on-background-work projection using the
 * (parked_epoch, revision) lexicographic discard rule (spec D1): a lower
 * epoch is always stale (the process that produced it has since restarted),
 * and within one epoch a lower revision is a reordered/replayed WS delivery.
 * Mirrors mergeCancellationProjection's revision-only comparison, extended
 * with the epoch tie-break cancellation doesn't need.
 */
function mergeParkedProjection(
  existing: TaskSession,
  incoming: TaskSession,
): Pick<
  TaskSession,
  "command_wait" | "parked_on_background_work" | "parked_on_process" | "revision" | "parked_epoch"
> {
  const incomingEpoch = incoming.parked_epoch;
  const existingEpoch = existing.parked_epoch;
  const incomingRevision = incoming.revision;
  const existingRevision = existing.revision;

  const incomingIsCurrent =
    incomingEpoch !== undefined &&
    incomingRevision !== undefined &&
    (existingEpoch === undefined ||
      existingRevision === undefined ||
      incomingEpoch > existingEpoch ||
      (incomingEpoch === existingEpoch && incomingRevision >= existingRevision));

  const bothUnversioned =
    incomingEpoch === undefined &&
    incomingRevision === undefined &&
    existingEpoch === undefined &&
    existingRevision === undefined;

  if (incomingIsCurrent || bothUnversioned) {
    return {
      ...parkedDetails(existing, incoming),
      parked_on_background_work:
        incoming.parked_on_background_work ?? existing.parked_on_background_work,
      revision: incomingRevision,
      parked_epoch: incomingEpoch,
    };
  }

  return {
    command_wait: existing.command_wait,
    parked_on_process: existing.parked_on_process,
    parked_on_background_work: existing.parked_on_background_work,
    revision: existingRevision,
    parked_epoch: existingEpoch,
  };
}

function mergeAgentWorkspacePath(
  existing: TaskSession,
  incoming: TaskSession,
): TaskSession["agent_workspace_path"] {
  if (incoming.agent_workspace_path === undefined) return existing.agent_workspace_path;
  return incoming.agent_workspace_path;
}

function mergeOptionalSessionProjections(
  merged: TaskSession,
  existing: TaskSession,
  incoming: TaskSession,
): void {
  const runtimeStorageHealth = mergeRuntimeStorageHealth(
    existing.runtime_storage_health,
    incoming.runtime_storage_health,
  );
  if (runtimeStorageHealth) merged.runtime_storage_health = runtimeStorageHealth;
  else delete merged.runtime_storage_health;
  const recoverySummary = mergeRecoverySummary(
    existing.recovery_summary,
    incoming.recovery_summary,
  );
  if (recoverySummary !== undefined) merged.recovery_summary = recoverySummary;
  else delete merged.recovery_summary;
}

/** Merge an incoming session update with an existing session, preserving nullable fields. */
export function mergeTaskSession(existing: TaskSession, incoming: TaskSession): TaskSession {
  const cancellation = mergeCancellationProjection(existing, incoming);
  const parked = mergeParkedProjection(existing, incoming);
  const incomingRouteGeneration = incoming.route_generation;
  const existingRouteGeneration = existing.route_generation;
  const routeIsStale =
    existingRouteGeneration !== undefined &&
    (incomingRouteGeneration === undefined || incomingRouteGeneration < existingRouteGeneration);
  const pendingAction = mergePendingActionProjection(existing, incoming);
  const attachmentChanged = hasACPAttachmentChanged(existing, incoming);
  const merged = { ...existing, ...incoming };
  mergeOptionalSessionProjections(merged, existing, incoming);
  merged.workspace_recovery = mergeWorkspaceRecoveryProjection(
    existing.workspace_recovery,
    incoming.workspace_recovery,
    merged.task_environment_id,
  );
  merged.metadata = mergeSessionMetadata(existing, incoming);
  const goalReconciliation = mergeGoalReconciliation(
    existing,
    incoming,
    merged.metadata,
    attachmentChanged,
  );
  if (goalReconciliation) merged.goal_reconciliation = goalReconciliation;
  // A backend session update never carries the frontend-only projection owner.
  // Its absence is the revocation signal for an optimistic resume rollback.
  if (incoming.resume_projection_id === undefined) delete merged.resume_projection_id;
  return {
    ...merged,
    ...cancellation,
    ...parked,
    ...(routeIsStale
      ? {
          execution_profile_id: existing.execution_profile_id,
          route_generation: existing.route_generation,
          route_state: existing.route_state,
          route_reason: existing.route_reason,
          route_error_code: existing.route_error_code,
          route_error_class: existing.route_error_class,
          route_catalogue_version: existing.route_catalogue_version,
          route_retry_ordinal: existing.route_retry_ordinal,
          route_deadline: existing.route_deadline,
          route_pending_outcome: existing.route_pending_outcome,
          downstream_acp_session_id: existing.downstream_acp_session_id,
        }
      : {}),
    ...pendingAction,
    agent_profile_snapshot: incoming.agent_profile_snapshot ?? existing.agent_profile_snapshot,
    worktree_id: incoming.worktree_id ?? existing.worktree_id,
    worktree_path: incoming.worktree_path ?? existing.worktree_path,
    worktree_branch: incoming.worktree_branch ?? existing.worktree_branch,
    workspace_path: incoming.workspace_path ?? existing.workspace_path,
    // Omission means "no update"; an authoritative null clears the base.
    agent_workspace_path: mergeAgentWorkspacePath(existing, incoming),
    repository_id: incoming.repository_id ?? existing.repository_id,
    base_branch: incoming.base_branch ?? existing.base_branch,
    task_environment_id: incoming.task_environment_id ?? existing.task_environment_id,
    copilot_managed_plugins_warning_at: mergeCopilotManagedPluginsWarningAt(
      existing.copilot_managed_plugins_warning_at,
      incoming.copilot_managed_plugins_warning_at,
    ),
    session_notices: mergeSessionNotices(existing.session_notices, incoming.session_notices),
    route_events: incoming.route_events ?? existing.route_events,
  };
}

function compareDecimalIdentity(left: string, right: string): number | undefined {
  if (!/^\d+$/.test(left) || !/^\d+$/.test(right)) return undefined;
  const normalizedLeft = left.replace(/^0+(?=\d)/, "");
  const normalizedRight = right.replace(/^0+(?=\d)/, "");
  if (normalizedLeft.length !== normalizedRight.length) {
    return normalizedLeft.length < normalizedRight.length ? -1 : 1;
  }
  if (normalizedLeft === normalizedRight) return 0;
  return normalizedLeft < normalizedRight ? -1 : 1;
}

function projectionForIdentityOrder(
  existing: WorkspaceRecoveryProjection,
  incoming: WorkspaceRecoveryProjection,
  order: number | undefined,
): WorkspaceRecoveryProjection | undefined {
  if (order === undefined || order === 0) return undefined;
  return order > 0 ? incoming : existing;
}

function sameRecoveryProjection(
  left: WorkspaceRecoveryProjection,
  right: WorkspaceRecoveryProjection,
): boolean {
  return (
    Object.keys(left).length === Object.keys(right).length &&
    Object.keys(left).every(
      (key) =>
        left[key as keyof WorkspaceRecoveryProjection] ===
        right[key as keyof WorkspaceRecoveryProjection],
    )
  );
}

/** Merge an environment operation while preserving its generation and revision fences. */
export function mergeWorkspaceRecoveryProjection(
  existing: TaskSession["workspace_recovery"],
  incoming: TaskSession["workspace_recovery"],
  expectedEnvironmentId?: string,
): TaskSession["workspace_recovery"] {
  if (incoming === undefined) return existing;
  if (incoming === null) return null;
  if (expectedEnvironmentId && incoming.environment_id !== expectedEnvironmentId) {
    return existing?.environment_id === expectedEnvironmentId ? existing : null;
  }
  if (!existing) return incoming;
  if (existing.environment_id !== incoming.environment_id) return incoming;

  const newerGeneration = projectionForIdentityOrder(
    existing,
    incoming,
    compareDecimalIdentity(incoming.ownership_generation, existing.ownership_generation),
  );
  if (newerGeneration) return newerGeneration;
  const newerRevision = projectionForIdentityOrder(
    existing,
    incoming,
    compareDecimalIdentity(incoming.revision, existing.revision),
  );
  if (newerRevision) return newerRevision;
  if (
    existing.operation_id !== incoming.operation_id ||
    existing.attempt_id !== incoming.attempt_id
  ) {
    return existing;
  }
  return sameRecoveryProjection(existing, incoming) ? existing : incoming;
}

type ParkedDetails = Pick<
  TaskSession,
  "command_wait" | "parked_on_background_work" | "parked_on_process"
>;

export function parkedDetails(existing: ParkedDetails, incoming: ParkedDetails) {
  if (incoming.parked_on_background_work === undefined)
    return { command_wait: existing.command_wait, parked_on_process: existing.parked_on_process };
  return {
    command_wait: incoming.command_wait ?? null,
    parked_on_process: incoming.parked_on_process ?? false,
  };
}
