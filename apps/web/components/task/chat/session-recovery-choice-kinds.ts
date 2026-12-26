import type { ActiveSessionRecovery } from "@/lib/active-session-recovery";
import { sessionRecoveryAction } from "./messages/action-message-recovery";
import { isManagedRuntimeFailure } from "./session-recovery-model-helpers";

type RecoveryActionKind = NonNullable<ReturnType<typeof sessionRecoveryAction>>;

type RecoveryChoiceKindsOptions = {
  model: ActiveSessionRecovery;
  supplied: RecoveryActionKind[] | undefined;
  managedCloneRelocation: boolean;
  authenticationRequired: boolean;
  nativeIdentity: boolean | undefined;
  allowFreshStart: boolean;
};

export function isFreshPreAttachmentBootstrapFailure(model: ActiveSessionRecovery): boolean {
  if (model.error?.phase !== "bootstrap") return false;
  const metadata = model.metadata;
  if (!metadata || metadata.has_resume_token === true) return false;
  if (metadata.workspace_restorable !== false) return false;
  const causes = model.error.causes;
  if (
    causes?.some((cause) => cause.operation === "resume" || cause.operation === "restore_workspace")
  ) {
    return false;
  }
  if (model.error.executionId || model.error.agentExecutionId) {
    // An execution id can be assigned during the initial start bootstrap
    // failure even though no prompt or provider conversation attached.
    return causes?.some((cause) => cause.operation === "start") === true;
  }
  return true;
}

export function recoveryChoiceKinds({
  model,
  supplied,
  managedCloneRelocation,
  authenticationRequired,
  nativeIdentity,
  allowFreshStart,
}: RecoveryChoiceKindsOptions) {
  if (managedCloneRelocation) return ["relocate_and_resume"] as const;
  if (authenticationRequired)
    return authenticationRecoveryActionKinds(model, supplied, nativeIdentity, allowFreshStart);
  const firstStartRetry =
    model.error?.phase === "bootstrap" &&
    nativeIdentity === false &&
    model.metadata?.has_resume_token === false &&
    supplied?.length === 1 &&
    supplied[0] === "fresh_start";
  return recoveryActionKinds(
    model,
    supplied,
    managedCloneRelocation,
    allowFreshStart || firstStartRetry,
  );
}

function authenticationRecoveryActionKinds(
  model: ActiveSessionRecovery,
  supplied: RecoveryActionKind[] | undefined,
  nativeIdentity: boolean | undefined,
  allowFreshStart: boolean,
) {
  const resumeEligibility = authenticationResumeEligibility(model, nativeIdentity);
  const safeInitialAuthenticationRestart =
    nativeIdentity === false && isInitialAuthenticationStart(model);
  const eligible = supplied?.filter((kind) => {
    if (kind === "resume") return resumeEligibility !== false;
    if (kind === "fresh_start")
      return (allowFreshStart || safeInitialAuthenticationRestart) && resumeEligibility === false;
    return true;
  });
  if (eligible?.length) return eligible;
  if (resumeEligibility === true) return ["resume"] as const;
  if (resumeEligibility === false && allowFreshStart) return ["fresh_start"] as const;
  return [] as const;
}

function authenticationResumeEligibility(
  model: ActiveSessionRecovery,
  nativeIdentity: boolean | undefined,
) {
  const tokenEvidence = model.metadata?.has_resume_token;
  if (nativeIdentity === true || tokenEvidence === true) return true;
  if (
    tokenEvidence === false ||
    (nativeIdentity === false && isInitialAuthenticationStart(model))
  ) {
    return false;
  }
  return undefined;
}

function isInitialAuthenticationStart(model: ActiveSessionRecovery) {
  return (
    model.error?.phase === "bootstrap" &&
    model.error.causes?.some(
      (cause) => cause.code === "authentication_required" && cause.operation === "start",
    ) === true
  );
}

function recoveryActionKinds(
  model: ActiveSessionRecovery,
  supplied: RecoveryActionKind[] | undefined,
  managedCloneRelocation: boolean,
  allowFreshStart: boolean,
) {
  if (managedCloneRelocation) return ["relocate_and_resume"] as const;
  if (model.kind === "provider_quota_limited" && !supplied) return ["resume"] as const;
  if (isManagedRuntimeFailure(model.kind)) return ["runtime_retry"] as const;
  if (model.kind === "missing_pr_branch" && !supplied) return [] as const;
  const kinds = supplied ?? (["resume", "fresh_start"] as const);
  return allowFreshStart ? kinds : kinds.filter((kind) => kind !== "fresh_start");
}
