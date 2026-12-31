import type { TFunction } from "i18next";
import type { ManualSessionRecoveryFailure } from "@/hooks/domains/session/use-session-recovery-actions";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import type { ActiveSessionRecovery } from "@/lib/active-session-recovery";
import { sanitizeSessionErrorDetails } from "@/lib/session-error-details";
import { sessionRecoveryFailureLabel } from "./session-recovery-failure-label";
import { sessionRecoveryAction } from "./messages/action-message-recovery";
import { storageCauseFromError } from "@/lib/session-delivery-storage";
import { resolveAuthenticationRecovery } from "@/lib/session-authentication-recovery";
import {
  storageRecoveryDetailFields,
  storageRecoveryDetailsNote,
} from "./session-storage-recovery";
import { providerErrorDetails } from "./messages/action-message-details";
import { causeLabel, operationLabel } from "./session-bootstrap-cause-labels";
import type { RecoveryCardModel } from "./session-bootstrap-recovery-model";

export function sessionRecoveryFailureCopy(
  input: {
    operation?: ManualSessionRecoveryFailure["operation"];
    branchUnavailable: boolean;
    guardedError?: string | null;
  },
  t: TFunction,
) {
  let failure = sessionRecoveryFailureLabel(input.operation, t);
  if (input.branchUnavailable) failure = t("task:branchIsNoLongerAvailable");
  if (input.guardedError) failure = sanitizeSessionErrorDetails(input.guardedError, 240) || failure;
  return failure;
}

export function isManagedRuntimeFailure(kind: string) {
  return (
    kind === "managed_runtime_npm_resolution" ||
    kind === "managed_runtime_npm_policy" ||
    kind === "managed_runtime_startup"
  );
}

export function isManagedRuntimeRecovery(model: ActiveSessionRecovery) {
  if (isManagedRuntimeFailure(model.kind)) return true;
  return Boolean(
    model.metadata?.actions?.some((action) => sessionRecoveryAction(action) === "runtime_retry"),
  );
}

function managedRuntimePolicyDetails(model: ActiveSessionRecovery, t: TFunction) {
  return model.kind === "managed_runtime_npm_policy"
    ? t("chat:managedRuntimeNpmPolicyDetails")
    : null;
}

export function recoveryPresentationDiagnostics({
  model,
  bootstrap,
  causes,
  actions,
  t,
}: {
  model: ActiveSessionRecovery;
  bootstrap: RecoveryCardModel | null;
  causes: RecoveryCardModel["causes"];
  actions: SessionRecoveryActions;
  t: TFunction;
}) {
  const storageCause = storageCauseFromError(model.error);
  const authentication = resolveAuthenticationRecovery(model.error?.causes, model.metadata);
  const details = [
    recoveryPresentationDetails(model, bootstrap, causes, actions, t),
    storageRecoveryDetailsNote(storageCause, t),
    managedRuntimePolicyDetails(model, t),
  ]
    .filter(Boolean)
    .join("\n\n");
  const detailFields = [
    ...(bootstrap?.detailFields ?? []),
    ...storageRecoveryDetailFields(storageCause, t, model.error?.occurredAt),
    ...(authentication.required ? providerErrorDetails(model.metadata?.provider_error, t) : []),
  ];
  return { details, detailFields };
}

function recoveryPresentationDetails(
  model: ActiveSessionRecovery,
  bootstrap: RecoveryCardModel | null,
  causes: RecoveryCardModel["causes"],
  actions: SessionRecoveryActions,
  t: TFunction,
) {
  if (
    bootstrap?.hasTypedSelectionCause ||
    bootstrap?.hasTypedCleanupCause ||
    bootstrap?.hasTypedProcessCause
  )
    return "";
  const manualFailure = actions.manualRecoveryFailure;
  const ownsManualFailure =
    !manualFailure ||
    (manualFailure.sessionId === model.sessionId && manualFailure.errorStamp === model.stamp);
  return [
    model.details,
    ...causes.map((cause) =>
      [operationLabel(cause.operation, t), causeLabel(cause.code, t), cause.detail]
        .filter(Boolean)
        .join("\n"),
    ),
    ownsManualFailure ? actions.recoveryError?.message : null,
  ]
    .filter(Boolean)
    .join("\n\n");
}
