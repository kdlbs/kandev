import type { TFunction } from "i18next";
import type { ManualSessionRecoveryFailure } from "./session-recovery-operation-fence";
import type { SessionRecoveryAction } from "@/lib/services/session-recovery-service";
import {
  branchRecoveryDetails,
  recoveryFailureCauses,
  sessionRecoveryGuardDetails,
  type ManagedCloneRelocationRecoveryDetails,
  type SessionRecoveryGuardDetails,
} from "@/lib/services/session-recovery-service";
import { guardOrFallbackError } from "./session-recovery-action-errors";

export type GuardRefusalState = {
  guard: SessionRecoveryGuardDetails | null;
  correlatedActiveGuard: boolean;
  requestFreshStatus: boolean;
};

export function resolveGuardRefusalState(
  cause: unknown,
  activeRecoveryChecking: boolean,
): GuardRefusalState {
  const guard = sessionRecoveryGuardDetails(cause);
  const retryableInProgress = guard?.kind === "session_recovery_in_progress" && guard.retryable;
  return {
    guard,
    correlatedActiveGuard: retryableInProgress && activeRecoveryChecking,
    requestFreshStatus: retryableInProgress,
  };
}

export function nextManagedCloneStamp(
  managedClone: ManagedCloneRelocationRecoveryDetails | null,
  errorStamp?: string | null,
): string | null | undefined {
  if (managedClone?.kind === "managed_clone_relocation_required") {
    return managedClone.error_stamp ?? errorStamp ?? null;
  }
  if (managedClone?.kind === "managed_clone_relocation_stale") return null;
  return undefined;
}

export function recoveryFailureResumeError(
  cause: unknown,
  guardState: GuardRefusalState,
  t: TFunction,
  fallback: string,
): Error | null {
  if (guardState.correlatedActiveGuard) return null;
  return guardOrFallbackError(cause, guardState.guard, t, fallback);
}

export function recoveryFailureBranches(cause: unknown, guardState: GuardRefusalState) {
  return guardState.guard ? null : branchRecoveryDetails(cause);
}

export function recoveryFailureManualEntry(input: {
  cause: unknown;
  sessionId: string;
  errorStamp: string | null;
  requestKey: string;
  operationId: number;
  action: SessionRecoveryAction;
  guardState: GuardRefusalState;
}): ManualSessionRecoveryFailure | null {
  if (input.guardState.correlatedActiveGuard) return null;
  const operation =
    input.action === "fresh_start" || input.action === "runtime_retry" ? "fresh_start" : "resume";
  return {
    operation,
    causes: recoveryFailureCauses(input.cause, input.sessionId),
    sessionId: input.sessionId,
    errorStamp: input.errorStamp,
    requestKey: input.requestKey,
    operationId: input.operationId,
  };
}
