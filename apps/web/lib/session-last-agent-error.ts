import { getLocalStorage, setLocalStorage } from "@/lib/local-storage";
import {
  normalizeTaskLaunchRecoveryActions,
  type TaskLaunchRecoveryAction,
} from "@/lib/types/task-launch-error";
import type { AgentErrorCause } from "@/lib/types/task-status-summary";
import { normalizeAgentErrorStorage, storageEvidenceToWire } from "@/lib/session-delivery-storage";

export type LastAgentError = {
  message: string;
  scope?: "session" | "task";
  occurredAt?: string;
  agentExecutionId?: string;
  executionId?: string;
  deliverySubmissionId?: string;
  phase?: string;
  attemptId?: string;
  causes?: AgentErrorCause[];
  /** Adapter-validated provider remediation URL; never derived from prose. */
  remediationUrl?: string;
  code?: string;
  details?: string;
  startupReason?: string;
  startupAttempts?: number;
  startupNpmCode?: string;
  recoveryActions?: TaskLaunchRecoveryAction[];
  taskRepositoryId?: string;
  stamp?: string;
  dismissedAt?: string;
};

// --- Agent error visibility state (localStorage, global) ---
//
// `dismissedAgentErrors` tracks explicit chat-banner dismissals and hides both
// the banner and task-row badge. `acknowledgedAgentErrors` tracks sidebar-only
// stale-error acknowledgements and hides task-row badges without hiding chat.
// Bounded growth: one entry per session that ever had an error.

const DISMISSED_AGENT_ERRORS_KEY = "kandev.dismissedAgentErrors";
const ACKNOWLEDGED_AGENT_ERRORS_KEY = "kandev.acknowledgedAgentErrors";
const unknownBootstrapClassReasons = new Set([
  "agentctl_start_rejected",
  "agentctl_unreachable",
  "passthrough_cli_unavailable",
  "remote_initial_prompt_uncertain",
  "sprite_controller_size_mismatch",
  "sprite_controller_digest_mismatch",
  "sprite_controller_probe_failed",
  "sprite_controller_cleanup_failed",
  "sprite_controller_transport_failed",
  "sprite_controller_unknown",
  "opencode_credential_inspection_failed",
  "opencode_credential_store_unresolved",
  "unclassified",
]);

export function getStoredDismissedAgentErrors(): Record<string, string> {
  return getLocalStorage<Record<string, string>>(DISMISSED_AGENT_ERRORS_KEY, {});
}

export function getStoredAcknowledgedAgentErrors(): Record<string, string> {
  return getLocalStorage<Record<string, string>>(ACKNOWLEDGED_AGENT_ERRORS_KEY, {});
}

/**
 * Merge `map` into whatever is currently in localStorage so concurrent writes
 * from other tabs (or older versions of this tab's state) are not clobbered.
 * Entries in `map` win over the on-disk values for the same session.
 */
export function setStoredDismissedAgentErrors(map: Record<string, string>): void {
  const current = getStoredDismissedAgentErrors();
  setLocalStorage(DISMISSED_AGENT_ERRORS_KEY, { ...current, ...map });
}

export function setStoredAcknowledgedAgentErrors(map: Record<string, string>): void {
  const current = getStoredAcknowledgedAgentErrors();
  setLocalStorage(ACKNOWLEDGED_AGENT_ERRORS_KEY, { ...current, ...map });
}

export function readLastAgentError(metadata: Record<string, unknown> | null | undefined) {
  return readLastAgentErrorValue(metadata, false);
}

/** Reads the durable error breadcrumb even after recovery retired its controls. */
export function readLastAgentErrorIncludingDismissed(
  metadata: Record<string, unknown> | null | undefined,
) {
  return readLastAgentErrorValue(metadata, true);
}

function readLastAgentErrorValue(
  metadata: Record<string, unknown> | null | undefined,
  includeDismissed: boolean,
): LastAgentError | null {
  if (!metadata) return null;
  const raw = metadata.last_agent_error;
  if (!raw || typeof raw !== "object") return null;
  const record = raw as Record<string, unknown>;
  const message = typeof record.message === "string" ? record.message : "";
  if (!message) return null;
  const dismissedAt = readFirstOptionalString(record, ["dismissed_at", "dismissedAt"]);
  if (dismissedAt && !includeDismissed) return null;
  return {
    message,
    ...readOptionalAgentErrorFields(record),
    ...(dismissedAt ? { dismissedAt } : {}),
  };
}

function readOptionalAgentErrorFields(
  record: Record<string, unknown>,
): Omit<LastAgentError, "message"> {
  return {
    ...readOptionalAgentErrorIdentity(record),
    ...readOptionalAgentErrorRecovery(record),
    ...readStructuredFailureMetadata(record),
  };
}

function readOptionalAgentErrorIdentity(
  record: Record<string, unknown>,
): Pick<
  LastAgentError,
  "occurredAt" | "scope" | "agentExecutionId" | "executionId" | "phase" | "attemptId"
> {
  const result: Pick<
    LastAgentError,
    "occurredAt" | "scope" | "agentExecutionId" | "executionId" | "phase" | "attemptId"
  > = {};
  const occurredAt = readFirstOptionalString(record, ["occurred_at", "occurredAt"]);
  const scope = readFirstOptionalString(record, ["scope"]);
  const agentExecutionId = readFirstOptionalString(record, [
    "agent_execution_id",
    "agentExecutionId",
  ]);
  const executionId = readFirstOptionalString(record, ["execution_id", "executionId"]);
  const phase = readFirstOptionalString(record, ["phase"]);
  const attemptId = readFirstOptionalString(record, ["attempt_id", "attemptId"]);
  if (occurredAt) result.occurredAt = occurredAt;
  if (scope === "session" || scope === "task") result.scope = scope;
  if (agentExecutionId) result.agentExecutionId = agentExecutionId;
  if (executionId) result.executionId = executionId;
  if (phase) result.phase = phase;
  if (attemptId) result.attemptId = attemptId;
  return result;
}

function readOptionalAgentErrorRecovery(
  record: Record<string, unknown>,
): Pick<
  LastAgentError,
  "causes" | "remediationUrl" | "recoveryActions" | "taskRepositoryId" | "stamp"
> {
  const result: Pick<
    LastAgentError,
    "causes" | "remediationUrl" | "recoveryActions" | "taskRepositoryId" | "stamp"
  > = {};
  const causes = readAgentErrorCauses(record.causes);
  const remediationUrl = readFirstOptionalString(record, ["remediation_url", "remediationUrl"]);
  const recoveryActions = normalizeTaskLaunchRecoveryActions(
    record.recovery_actions ?? record.recoveryActions,
  );
  const taskRepositoryId = readFirstOptionalString(record, [
    "task_repository_id",
    "taskRepositoryId",
  ]);
  const stamp = readFirstOptionalString(record, ["stamp"]);
  if (causes.length > 0) result.causes = causes;
  if (remediationUrl) result.remediationUrl = remediationUrl;
  if (recoveryActions.length > 0) result.recoveryActions = recoveryActions;
  if (taskRepositoryId) result.taskRepositoryId = taskRepositoryId;
  if (stamp) result.stamp = stamp;
  return result;
}

function readAgentErrorCauses(value: unknown): AgentErrorCause[] {
  return normalizeAgentErrorCauses(value);
}

export function normalizeAgentErrorCauses(value: unknown): AgentErrorCause[] {
  if (!Array.isArray(value)) return [];
  return value
    .filter((cause): cause is Record<string, unknown> =>
      Boolean(cause && typeof cause === "object" && !Array.isArray(cause)),
    )
    .slice(0, 2)
    .map(readAgentErrorCause)
    .filter((cause) => Boolean(cause.operation || cause.code || cause.detail));
}

function readCleanupPromptEvidence(cause: AgentErrorCause, record: Record<string, unknown>) {
  if (
    ["runtime_cleanup_failed", "native_state_missing", "native_resume_unsupported"].includes(
      cause.code ?? "",
    ) &&
    typeof record.prompt_not_sent === "boolean"
  ) {
    cause.prompt_not_sent = record.prompt_not_sent;
  }
}

function readAgentErrorCause(record: Record<string, unknown>): AgentErrorCause {
  const cause: AgentErrorCause = {
    ...(boundedString(record.operation, 64)
      ? { operation: boundedString(record.operation, 64) }
      : {}),
    ...(boundedString(record.code, 64) ? { code: boundedString(record.code, 64) } : {}),
    ...(boundedString(record.detail, 1024) ? { detail: boundedString(record.detail, 1024) } : {}),
  };
  if (cause.code === "plugin_preparation_failed") return readPluginPreparationCause(cause, record);
  if (cause.code === "process_exited") return readProcessExitCause(cause, record);
  if (cause.code === "unknown") return readUnknownBootstrapCause(cause, record);
  readCleanupPromptEvidence(cause, record);
  const storage = readStorageCauseValue(record.storage);
  if (storage) cause.storage = storage;
  return readSelectionCause(cause, record);
}

function readUnknownBootstrapCause(
  cause: AgentErrorCause,
  record: Record<string, unknown>,
): AgentErrorCause {
  const reason = boundedString(record.reason, 64);
  if (
    (cause.operation === "start" || cause.operation === "resume") &&
    reason &&
    unknownBootstrapClassReasons.has(reason)
  ) {
    cause.reason = reason;
  }
  return cause;
}

function readPluginPreparationCause(
  cause: AgentErrorCause,
  record: Record<string, unknown>,
): AgentErrorCause {
  // i18n-exempt: mirrors the safe persisted backend detail; the UI renders localized guidance.
  cause.detail = "The selected Copilot plugins could not be prepared.";
  const reason = typeof record.reason === "string" ? record.reason : "";
  if (!isKnownPluginPreparationReason(reason)) return cause;
  cause.reason = reason;
  const runtimeVersion = safeAgentErrorRuntimeVersion(record.runtime_version);
  if (runtimeVersion) cause.runtime_version = runtimeVersion;
  return cause;
}

function readProcessExitCause(
  cause: AgentErrorCause,
  record: Record<string, unknown>,
): AgentErrorCause {
  // i18n-exempt: mirrors the safe persisted backend detail; the UI renders localized guidance.
  cause.detail = "The agent exited before startup completed.";
  cause.reason =
    record.reason === "mise_config_untrusted" ? "mise_config_untrusted" : "unclassified";
  const exitCode = readProcessExitCode(record.exit_code);
  if (exitCode !== undefined) cause.exit_code = exitCode;
  return cause;
}

function readProcessExitCode(value: unknown): number | undefined {
  if (typeof value !== "number" || !Number.isInteger(value)) return undefined;
  if (value < 0 || value > 4294967295) return undefined;
  return value;
}

function readSelectionCause(
  cause: AgentErrorCause,
  record: Record<string, unknown>,
): AgentErrorCause {
  const reason = typeof record.reason === "string" ? record.reason : "";
  if (!isKnownSelectionReason(cause.code, reason)) return cause;
  cause.reason = reason;
  if (cause.code === "model_unavailable" || cause.code === "model_selection_failed") {
    const requested = safeAgentErrorSelector(record.requested_model);
    const effective = safeAgentErrorSelector(record.effective_model);
    const attempted = safeAgentErrorSelector(record.attempted_model);
    if (requested) cause.requested_model = requested;
    if (effective) cause.effective_model = effective;
    if (attempted) cause.attempted_model = attempted;
  } else if (cause.code?.startsWith("thinking_level_")) {
    cause.requested_setting = safeAgentErrorSelector(record.requested_setting);
    cause.effective_setting = safeAgentErrorSelector(record.effective_setting);
    cause.setting_config_id = safeAgentErrorSelector(record.setting_config_id);
    if (record.setting_source === "agent_profile" || record.setting_source === "session_override")
      cause.setting_source = record.setting_source;
  } else {
    const requested = safeAgentErrorSelector(record.requested_mode);
    const effective = safeAgentErrorSelector(record.effective_mode);
    if (requested) cause.requested_mode = requested;
    if (effective) cause.effective_mode = effective;
  }
  if (typeof record.prompt_not_sent === "boolean") {
    cause.prompt_not_sent = record.prompt_not_sent;
  }
  return cause;
}

function isKnownPluginPreparationReason(reason: string): boolean {
  return [
    "cli_unavailable",
    "timeout",
    "cancelled",
    "output_limit",
    "invalid_inventory",
    "legacy_errors",
    "runtime_unsupported",
    "plugin_loading_unsupported",
    "unsupported_launch_context",
    "metadata_unavailable",
    "ambiguous_identity",
    "missing_root",
    "manifest_mismatch",
    "unsafe_root",
    "builtin_not_mountable",
    "external_not_mountable",
    "unsupported_source",
    "manual_mount_conflict",
    "policy_unverified",
  ].includes(reason);
}

function safeAgentErrorRuntimeVersion(value: unknown): string | undefined {
  if (typeof value !== "string" || value.length === 0 || value.length > 256) return undefined;
  if (new TextEncoder().encode(value).length > 256) return undefined;
  const stableSemver =
    /^(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$/u;
  return stableSemver.test(value) ? value : undefined;
}

function readStorageCauseValue(value: unknown): AgentErrorCause["storage"] | undefined {
  const storage = normalizeAgentErrorStorage(value);
  return storage ? storageEvidenceToWire(storage) : undefined;
}

function boundedString(value: unknown, maxLength: number): string | undefined {
  return typeof value === "string" && value.length > 0 ? value.slice(0, maxLength) : undefined;
}

function isKnownSelectionReason(code: string | undefined, reason: string): boolean {
  switch (code) {
    case "thinking_level_unavailable":
    case "model_unavailable":
      return reason === "requested_not_advertised";
    case "model_selection_failed":
      return [
        "catalog_empty",
        "selection_unsupported",
        "application_failed",
        "selection_missing",
      ].includes(reason);
    case "thinking_level_failed":
    case "permission_mode_failed":
      return reason === "client_unavailable" || reason === "application_failed";
    case "thinking_level_unconfirmed":
    case "permission_mode_unconfirmed":
      return reason === "confirmation_missing";
    case "thinking_level_mismatch":
    case "permission_mode_mismatch":
      return reason === "effective_mismatch";
    default:
      return false;
  }
}

function safeAgentErrorSelector(value: unknown): string | undefined {
  if (typeof value !== "string" || value.length === 0 || value.length > 256) return undefined;
  if (new TextEncoder().encode(value).length > 256 || value.trim() !== value) return undefined;
  const lower = value.toLowerCase();
  if (
    /[\\=@\s\u0000-\u001f\u007f]/u.test(value) ||
    value.includes("://") ||
    value.startsWith("/") ||
    value.startsWith("~") ||
    /^(?:[a-z]:[\\/])/iu.test(value) ||
    ["token", "secret", "password", "api_key", "apikey", "bearer "].some((part) =>
      lower.includes(part),
    ) ||
    /^(?:sk-|ghp_|github_pat_|kandev_pat_)/iu.test(value)
  ) {
    return undefined;
  }
  const segments = value.split("/");
  if (
    segments.length > 3 ||
    segments.some(
      (segment) =>
        segment === "." ||
        segment === ".." ||
        segment.startsWith(".") ||
        (segment.length >= 32 && /^[A-Za-z0-9+/=_-]+$/u.test(segment)),
    )
  ) {
    return undefined;
  }
  return value;
}

function readStructuredFailureMetadata(record: Record<string, unknown>) {
  const startupAttempts = record.startup_attempts ?? record.startupAttempts;
  return {
    code: readFirstOptionalString(record, ["code", "failure_code", "failureCode"]),
    deliverySubmissionId: readFirstOptionalString(record, [
      "delivery_submission_id",
      "deliverySubmissionId",
    ]),
    details: readFirstOptionalString(record, [
      "details",
      "failure_details",
      "failureDetails",
      "error_output",
    ]),
    startupReason: readFirstOptionalString(record, ["startup_reason", "startupReason"]),
    ...(typeof startupAttempts === "number" &&
    Number.isInteger(startupAttempts) &&
    startupAttempts >= 0
      ? { startupAttempts }
      : {}),
    startupNpmCode: readFirstOptionalString(record, ["startup_npm_code", "startupNpmCode"]),
  };
}

function readFirstOptionalString(record: Record<string, unknown>, keys: string[]) {
  for (const key of keys) {
    const value = readOptionalString(record[key]);
    if (value) return value;
  }
  return undefined;
}

/**
 * Stable identifier for a specific error event. Two errors share a stamp iff
 * they have the same occurredAt timestamp and message. Used to decide whether
 * a prior dismissal still applies after a fresh failure replaces the
 * `last_agent_error` metadata.
 */
export function lastAgentErrorStamp(error: LastAgentError) {
  return error.stamp ?? `${error.occurredAt ?? ""}:${error.message}`;
}

function readOptionalString(value: unknown) {
  return typeof value === "string" && value !== "" ? value : undefined;
}
