import { isRemoteExecutionRuntime } from "@/lib/remote-runtime";
import type {
  TaskSession,
  OfflineCancellationSupport,
  OutputRecovery,
  RecoveryConnection,
  RecoveryEstimate,
  RecoveryHistoryIntegrity,
  RecoveryReason,
  RecoverySafeAction,
  RecoveryStage,
  RecoverySummary,
  RecoveryTurnDisposition,
  WorkspaceLifetime,
} from "@/lib/types/http";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";

const WORKSPACE_LIFETIMES: ReadonlySet<string> = new Set<WorkspaceLifetime>([
  "resource",
  "persistent_volume",
  "ephemeral",
  "unknown",
]);

const OUTPUT_RECOVERIES: ReadonlySet<string> = new Set<OutputRecovery>([
  "journaled",
  "limited",
  "unavailable",
  "unknown",
]);

const CANCELLATION_SUPPORTS: ReadonlySet<string> = new Set<OfflineCancellationSupport>([
  "supported",
  "unsupported",
  "unknown",
]);

const RECOVERY_CONNECTIONS: ReadonlySet<string> = new Set<RecoveryConnection>([
  "connected",
  "disconnected",
  "preparing",
  "reconnecting",
  "catching_up",
  "stopped",
  "unknown",
]);

const HISTORY_INTEGRITIES: ReadonlySet<string> = new Set<RecoveryHistoryIntegrity>([
  "verified",
  "incomplete",
  "unverified",
  "unknown",
]);

const TURN_DISPOSITIONS: ReadonlySet<string> = new Set<RecoveryTurnDisposition>([
  "running",
  "completed",
  "paused",
  "failed",
  "stopped",
  "unknown",
]);

const SAFE_ACTIONS: ReadonlySet<string> = new Set<RecoverySafeAction>([
  "none",
  "resume",
  "start_fresh",
  "storage",
]);

export const RECOVERY_STAGES: ReadonlySet<string> = new Set<RecoveryStage>([
  "checking",
  "waking",
  "attaching",
  "verifying",
  "replaying",
]);

export const RECOVERY_REASONS: ReadonlySet<string> = new Set<RecoveryReason>([
  "provider_asleep",
  "provider_missing",
  "controller_unavailable",
  "provider_timeout",
  "provider_auth",
  "owner_mismatch",
  "missing_submission",
  "replay_gap",
  "provider_unavailable",
  "recovery_blocked",
]);

function readOptionalEnum<T extends string>(
  value: unknown,
  allowed: ReadonlySet<string>,
): T | undefined {
  return typeof value === "string" && allowed.has(value) ? (value as T) : undefined;
}

function readOptionalTimestamp(value: unknown): string | undefined {
  return typeof value === "string" && parseStrictRfc3339Timestamp(value) !== null
    ? value
    : undefined;
}

function readEnum<T extends string>(value: unknown, allowed: ReadonlySet<string>): T | null {
  return typeof value === "string" && allowed.has(value) ? (value as T) : null;
}

function readNonEmptyString(value: unknown): string | null {
  return typeof value === "string" && value.trim().length > 0 ? value : null;
}

function readPositiveInteger(value: unknown): number | null {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 1 ? value : null;
}

export function isCompactConnectedSummary(summary: RecoverySummary | null): boolean {
  return Boolean(
    summary &&
    summary.connection === "connected" &&
    summary.history_integrity === "verified" &&
    summary.output_recovery === "journaled" &&
    !summary.send_blocked &&
    !summary.workspace_lost,
  );
}

export function hasRecoveryWarning(summary: RecoverySummary | null): boolean {
  return Boolean(
    summary &&
    (summary.workspace_lost ||
      summary.send_blocked ||
      summary.output_recovery === "unavailable" ||
      summary.output_recovery === "limited" ||
      summary.history_integrity === "incomplete" ||
      summary.history_integrity === "unverified" ||
      summary.connection === "disconnected"),
  );
}

function readBudgetMinutes(value: unknown): number | undefined {
  if (value === undefined || value === null) return undefined;
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 1 || value > 1440) {
    return undefined;
  }
  return value;
}

function readSyncTimestamp(value: unknown): string | null | undefined {
  if (value === undefined) return undefined;
  if (value === null) return null;
  return typeof value === "string" && parseStrictRfc3339Timestamp(value) !== null ? value : null;
}

function readSummaryIdentity(record: Record<string, unknown>) {
  const taskId = readNonEmptyString(record.task_id);
  const sessionId = readNonEmptyString(record.session_id);
  const generation = readPositiveInteger(record.generation);
  const revision = readPositiveInteger(record.revision);
  if (!taskId || !sessionId || !generation || !revision) return null;
  return { taskId, sessionId, generation, revision };
}

function readSummaryEnums(record: Record<string, unknown>) {
  const workspaceLifetime = readEnum<WorkspaceLifetime>(
    record.workspace_lifetime,
    WORKSPACE_LIFETIMES,
  );
  const outputRecovery = readEnum<OutputRecovery>(record.output_recovery, OUTPUT_RECOVERIES);
  const offlineCancellation = readEnum<OfflineCancellationSupport>(
    record.offline_cancellation,
    CANCELLATION_SUPPORTS,
  );
  const connection = readEnum<RecoveryConnection>(record.connection, RECOVERY_CONNECTIONS);
  const historyIntegrity = readEnum<RecoveryHistoryIntegrity>(
    record.history_integrity,
    HISTORY_INTEGRITIES,
  );
  const turnDisposition = readEnum<RecoveryTurnDisposition>(
    record.turn_disposition,
    TURN_DISPOSITIONS,
  );
  const safeAction = readEnum<RecoverySafeAction>(record.safe_action, SAFE_ACTIONS);
  if (
    !workspaceLifetime ||
    !outputRecovery ||
    !offlineCancellation ||
    !connection ||
    !historyIntegrity ||
    !turnDisposition ||
    !safeAction
  ) {
    return null;
  }
  return {
    workspaceLifetime,
    outputRecovery,
    offlineCancellation,
    connection,
    historyIntegrity,
    turnDisposition,
    safeAction,
  };
}

/**
 * Accepts only the closed v1 recovery summary shape. Malformed or foreign
 * snapshots return null instead of becoming a guarantee.
 */
export function normalizeRecoverySummary(value: unknown): RecoverySummary | null {
  if (!value || typeof value !== "object" || Array.isArray(value)) return null;
  const record = value as Record<string, unknown>;
  const identity = readSummaryIdentity(record);
  const states = readSummaryEnums(record);
  if (!identity || !states) return null;
  const lastConfirmedSyncAt = readSyncTimestamp(record.last_confirmed_sync_at);
  return {
    task_id: identity.taskId,
    session_id: identity.sessionId,
    generation: identity.generation,
    revision: identity.revision,
    ...(readNonEmptyString(record.launch_attempt_id)
      ? { launch_attempt_id: readNonEmptyString(record.launch_attempt_id) as string }
      : {}),
    workspace_lifetime: states.workspaceLifetime,
    output_recovery: states.outputRecovery,
    offline_budget_minutes: readBudgetMinutes(record.offline_budget_minutes),
    offline_cancellation: states.offlineCancellation,
    connection: states.connection,
    ...(lastConfirmedSyncAt ? { last_confirmed_sync_at: lastConfirmedSyncAt } : {}),
    history_integrity: states.historyIntegrity,
    turn_disposition: states.turnDisposition,
    safe_action: states.safeAction,
    ...(record.workspace_lost === true ? { workspace_lost: true } : {}),
    ...(record.send_blocked === true ? { send_blocked: true } : {}),
    ...(readOptionalEnum<RecoveryStage>(record.stage, RECOVERY_STAGES)
      ? { stage: readOptionalEnum<RecoveryStage>(record.stage, RECOVERY_STAGES) as RecoveryStage }
      : {}),
    ...(readOptionalEnum<RecoveryReason>(record.reason, RECOVERY_REASONS)
      ? {
          reason: readOptionalEnum<RecoveryReason>(
            record.reason,
            RECOVERY_REASONS,
          ) as RecoveryReason,
        }
      : {}),
    ...(readOptionalTimestamp(record.last_progress_at)
      ? { last_progress_at: readOptionalTimestamp(record.last_progress_at) as string }
      : {}),
    ...(record.recheck_allowed === true ? { recheck_allowed: true } : {}),
  };
}

/** Preflight estimates use the same closed states with no private path fields. */
export function normalizeRecoveryEstimate(value: unknown): RecoveryEstimate | null {
  if (!value || typeof value !== "object" || Array.isArray(value)) return null;
  const record = value as Record<string, unknown>;
  const workspaceLifetime = readEnum<WorkspaceLifetime>(
    record.workspace_lifetime,
    WORKSPACE_LIFETIMES,
  );
  const outputRecovery = readEnum<OutputRecovery>(record.output_recovery, OUTPUT_RECOVERIES);
  const offlineCancellation = readEnum<OfflineCancellationSupport>(
    record.offline_cancellation,
    CANCELLATION_SUPPORTS,
  );
  if (!workspaceLifetime || !outputRecovery || !offlineCancellation) return null;
  return {
    workspace_lifetime: workspaceLifetime,
    output_recovery: outputRecovery,
    offline_budget_minutes: readBudgetMinutes(record.offline_budget_minutes),
    offline_cancellation: offlineCancellation,
  };
}

/** A newer backend generation always supersedes older revisions. */
export function shouldAcceptRecoverySummary(
  previous: RecoverySummary | null | undefined,
  next: RecoverySummary,
): boolean {
  if (!previous) return true;
  if (previous.task_id !== next.task_id || previous.session_id !== next.session_id) return false;
  if (next.generation !== previous.generation) return next.generation > previous.generation;
  return next.revision > previous.revision;
}

/**
 * Merge snapshots and live updates without allowing duplicates, foreign
 * sessions, or an older generation to overwrite the current authorized summary.
 */
export function mergeRecoverySummary(
  existing: RecoverySummary | null | undefined,
  incoming: RecoverySummary | null | undefined,
): RecoverySummary | null | undefined {
  if (incoming === undefined) return existing;
  if (incoming === null) return null;
  const next = normalizeRecoverySummary(incoming);
  if (!next) return existing;
  if (!existing) return next;
  if (!shouldAcceptRecoverySummary(existing, next)) return existing;
  return next;
}

export function summaryForSession(session: TaskSession): RecoverySummary | null {
  const raw = session.recovery_summary;
  if (!raw) return null;
  const normalized = normalizeRecoverySummary(raw);
  if (!normalized) return null;
  if (normalized.session_id !== session.id || normalized.task_id !== session.task_id) return null;
  return normalized;
}

export function hasRemoteRecovery(session: TaskSession | undefined) {
  if (!session) return false;
  if (session.execution_runtime) return isRemoteExecutionRuntime(session.execution_runtime);
  const summary = summaryForSession(session);
  if (!summary) return false;
  const attempt = readNonEmptyString(session.metadata?.agent_start_attempt_id);
  if (attempt) return summary.launch_attempt_id === attempt;
  return !summary.launch_attempt_id || (session.state !== "CREATED" && session.state !== "FAILED");
}
