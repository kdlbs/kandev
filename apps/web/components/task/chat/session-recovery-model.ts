import { useTranslation } from "react-i18next";
import type { ActiveSessionRecovery } from "@/lib/active-session-recovery";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import type { RecoveryChoice } from "../recovery-actions";
import { sanitizeSessionErrorDetails } from "@/lib/session-error-details";
import {
  isManagedRuntimeFailure,
  isManagedRuntimeRecovery,
  sessionRecoveryFailureCopy,
} from "./session-recovery-model-helpers";
import { formatDateTime } from "@/lib/i18n/formats";
import type { TaskLaunchErrorContextValue } from "../task-launch-error-context";
import {
  buildRecoveryCardModel,
  automaticRecoveryCauses,
} from "./session-bootstrap-recovery-model";
import { causeLabel, operationLabel } from "./session-bootstrap-cause-labels";
import {
  isSessionRecoveryBusy,
  matchingAutomaticRecovery,
  type SessionRecoveryOwner,
} from "@/lib/session-recovery-presentation";
import {
  addHistoryContinuationChoice,
  sessionRecoveryAction,
} from "./messages/action-message-recovery";
import { isProcessExitCause } from "./session-process-exit-recovery";
import { interruptionRecoveryKey } from "./messages/interruption-recovery-feedback";
import { managedRuntimeStartupCopy } from "./managed-runtime-startup-copy";
import { useOptionalAppStore } from "@/components/state-provider";
import { storageCauseFromError } from "@/lib/session-delivery-storage";
import { storageFailureCopy, storageRecoveryDetailFields } from "./session-storage-recovery";
import { resolveAuthenticationRecovery } from "@/lib/session-authentication-recovery";
import { createRecoveryChoice } from "./session-recovery-choice";

type RecoveryCopy = { title: string; summary: string; showSummary: boolean };

function managedRuntimeFailureCopy(
  model: ActiveSessionRecovery,
  t: ReturnType<typeof useTranslation>["t"],
): RecoveryCopy | null {
  switch (model.kind) {
    case "managed_runtime_npm_resolution":
      return {
        title: t("chat:managedRuntimeNpmTitle"),
        summary: t("chat:managedRuntimeNpmBody"),
        showSummary: true,
      };
    case "managed_runtime_npm_policy":
      return {
        title: t("chat:managedRuntimeNpmPolicyTitle"),
        summary: t("chat:managedRuntimeNpmPolicyBody"),
        showSummary: true,
      };
    case "managed_runtime_startup": {
      const startupCopy = managedRuntimeStartupCopy(
        {
          startup_reason: model.metadata?.startup_reason ?? model.error?.startupReason,
          startup_attempts: model.metadata?.startup_attempts ?? model.error?.startupAttempts,
          startup_npm_code: model.metadata?.startup_npm_code ?? model.error?.startupNpmCode,
        },
        t,
      );
      return { ...startupCopy, showSummary: true };
    }
    default:
      return null;
  }
}

export function recoveryCopy(
  model: ActiveSessionRecovery,
  t: ReturnType<typeof useTranslation>["t"],
) {
  const storageCause = storageCauseFromError(model.error);
  if (storageCause) return storageFailureCopy(storageCause, model.error, t);
  if (model.kind === "delivery_history_gap")
    return {
      title: t("task:deliveryHistoryGapTitle"),
      summary: t("task:deliveryHistoryGapBody"),
      showSummary: true,
    };
  if (model.kind === "recovery_inspection_busy")
    return {
      title: t("task:launchNeedsAttention"),
      summary: model.summary ?? t("task:workspaceRecoveryInspectionBusy"),
      showSummary: true,
    };
  if (model.kind === "provider_interrupted")
    return {
      title: t("task:sessionRecoveryFailed"),
      summary: t(interruptionRecoveryKey(model.metadata ?? {}), {
        count: model.metadata?.attempts_started,
      }),
      showSummary: true,
    };
  const earlyCopy = requestLocalOrManagedRuntimeCopy(model, t);
  if (earlyCopy) return earlyCopy;
  if (model.kind === "provider_quota_limited") return providerQuotaRecoveryCopy(model, t);
  if (model.kind === "managed_clone_relocation_required")
    return {
      title: t("task:managedCloneRelocationTitle"),
      summary: t("task:managedCloneRelocationBody"),
      showSummary: true,
    };
  const summary = model.summary?.trim();
  const safe = summary && summary.length <= 240 && sanitizeSessionErrorDetails(summary) === summary;
  return {
    title: t("task:sessionRecoveryFailed"),
    summary: safe ? summary : t("task:agentHasStopped"),
    showSummary: true,
  };
}

function requestLocalOrManagedRuntimeCopy(
  model: ActiveSessionRecovery,
  t: ReturnType<typeof useTranslation>["t"],
): RecoveryCopy | null {
  if (model.kind === "session_restore_required" && model.requestLocal) {
    return {
      title: t("task:sessionRecoveryFailed"),
      summary: t("task:sessionRecoveryFailedDetail"),
      showSummary: true,
    };
  }
  return managedRuntimeFailureCopy(model, t);
}

function providerQuotaRecoveryCopy(
  model: ActiveSessionRecovery,
  t: ReturnType<typeof useTranslation>["t"],
) {
  const reset = model.metadata?.reset_at ? new Date(model.metadata.reset_at) : null;
  return {
    title: t("chat:providerQuotaTitle", {
      provider: model.metadata?.provider_name || t("chat:providerQuotaProviderFallback"),
    }),
    summary:
      reset && !Number.isNaN(reset.getTime())
        ? t("chat:providerQuotaReset", { resetAt: formatDateTime(reset) })
        : t("chat:providerQuotaResetUnknown"),
    showSummary: true,
  };
}

type RecoveryChoiceOptions = {
  model: ActiveSessionRecovery;
  actions: SessionRecoveryActions;
  profileExists: boolean;
  onNewSession: () => void;
  onRelocateRequested: () => void;
  onInspectionRetry?: () => Promise<boolean> | undefined;
};

export function useRecoveryChoices({
  model,
  actions,
  profileExists,
  onNewSession,
  onRelocateRequested,
  onInspectionRetry,
}: RecoveryChoiceOptions) {
  const { t } = useTranslation();
  const authenticationRequired = resolveAuthenticationRecovery(
    model.error?.causes,
    model.metadata,
  ).required;
  const nativeIdentity = useCurrentNativeIdentity(model.sessionId);
  const supplied = model.metadata?.actions
    ?.map(sessionRecoveryAction)
    .filter((kind) => kind !== null);
  const managedCloneRelocation =
    model.kind === "managed_clone_relocation_required" ||
    Boolean(actions.managedCloneRecoveryStamp) ||
    actions.workspaceRecovery?.kind === "managed_clone_relocation";
  const kinds = recoveryChoiceKinds(
    model,
    supplied,
    managedCloneRelocation,
    authenticationRequired,
    nativeIdentity,
  );
  const canResume = actions.resumeAvailable !== false || nativeIdentity === true;
  const availableKinds = canResume ? kinds : kinds.filter((kind) => kind !== "resume");
  const inspectionBusy =
    model.kind === "recovery_inspection_busy" || actions.recoveryNoticeKind === "inspection_busy";
  if (inspectionBusy) {
    let kind: (typeof availableKinds)[number] | undefined;
    if (authenticationRequired) kind = availableKinds.find((candidate) => candidate === "resume");
    else if (canResume) kind = "resume";
    if (!kind) return [];
    return [
      createRecoveryChoice({
        kind,
        model,
        actions,
        profileExists,
        onNewSession,
        onRelocateRequested,
        onInspectionRetry,
        inspectionBusy,
        authenticationRequired,
        t,
      }),
    ];
  }
  const choices: RecoveryChoice[] = availableKinds.map((kind) =>
    createRecoveryChoice({
      kind,
      model,
      actions,
      profileExists,
      onNewSession,
      onRelocateRequested,
      onInspectionRetry,
      inspectionBusy,
      authenticationRequired,
      t,
    }),
  );
  appendAdditionalRecoveryChoices(choices, model, actions, managedCloneRelocation, t);
  return actions.guardDetails ? choices.filter((choice) => choice.kind !== "restore") : choices;
}

function recoveryChoiceKinds(
  model: ActiveSessionRecovery,
  supplied: NonNullable<ReturnType<typeof sessionRecoveryAction>>[] | undefined,
  managedCloneRelocation: boolean,
  authenticationRequired: boolean,
  nativeIdentity: boolean | undefined,
) {
  if (managedCloneRelocation) return ["relocate_and_resume"] as const;
  if (authenticationRequired)
    return authenticationRecoveryActionKinds(model, supplied, nativeIdentity);
  return recoveryActionKinds(model, supplied, managedCloneRelocation);
}

function appendAdditionalRecoveryChoices(
  choices: RecoveryChoice[],
  model: ActiveSessionRecovery,
  actions: SessionRecoveryActions,
  managedCloneRelocation: boolean,
  t: ReturnType<typeof useTranslation>["t"],
) {
  appendReadOnlyRestoreChoice(choices, model, actions, managedCloneRelocation, t);
  if (actions.branchDetails && !choices.some((action) => action.kind === "resume_new_branch")) {
    choices.push({
      kind: "resume_new_branch",
      label: t("task:continueOnNewBranch"),
      testId: "recovery-new-branch-button",
      onClick: () => void actions.handleNewBranch(),
    });
  }
  addHistoryContinuationChoice(
    choices,
    historyContinuationAvailable(actions, managedCloneRelocation),
    () => void actions.handleContinueFromHistory(),
    t("task:continueFromHistory"),
    { disclosure: t("task:continueFromHistoryDisclosure") },
  );
}

function appendReadOnlyRestoreChoice(
  choices: RecoveryChoice[],
  model: ActiveSessionRecovery,
  actions: SessionRecoveryActions,
  managedCloneRelocation: boolean,
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (model.metadata?.workspace_restorable === false) return;
  const restoreAllowed =
    !managedCloneRelocation &&
    !isManagedRuntimeFailure(model.kind) &&
    (actions.recoveryError || isBootstrapRecovery(model));
  if (!restoreAllowed) return;
  choices.push({
    kind: "restore",
    label: t("task:restoreReadOnlyWorkspace"),
    testId: "recovery-restore-workspace-button",
    onClick: () => void actions.handleRestore(),
  });
}

function authenticationRecoveryActionKinds(
  model: ActiveSessionRecovery,
  supplied: NonNullable<ReturnType<typeof sessionRecoveryAction>>[] | undefined,
  nativeIdentity: boolean | undefined,
) {
  const resumeEligibility = authenticationResumeEligibility(model, nativeIdentity);
  const eligible = supplied?.filter((kind) => {
    if (kind === "resume") return resumeEligibility !== false;
    if (kind === "fresh_start") return resumeEligibility === false;
    return true;
  });
  if (eligible?.length) return eligible;
  if (resumeEligibility === true) return ["resume"] as const;
  if (resumeEligibility === false) return ["fresh_start"] as const;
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

function useCurrentNativeIdentity(sessionId: string) {
  return useOptionalAppStore((state) => {
    const session = state.taskSessions.items[sessionId];
    if (!session || session.id !== sessionId) return undefined;
    return Boolean(
      session.downstream_acp_session_id?.trim() || hasNativeACPIdentity(session.metadata),
    );
  }, undefined);
}

function hasNativeACPIdentity(metadata: unknown) {
  if (!isRecord(metadata) || !isRecord(metadata.acp)) return false;
  return typeof metadata.acp.session_id === "string" && metadata.acp.session_id.trim().length > 0;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

function historyContinuationAvailable(
  actions: SessionRecoveryActions,
  managedCloneRelocation: boolean,
) {
  return !managedCloneRelocation && Boolean(actions.continuationDetails);
}

function recoveryActionKinds(
  model: ActiveSessionRecovery,
  supplied: NonNullable<ReturnType<typeof sessionRecoveryAction>>[] | undefined,
  managedCloneRelocation: boolean,
) {
  if (managedCloneRelocation) return ["relocate_and_resume"] as const;
  if (model.kind === "provider_quota_limited" && !supplied) return ["resume"] as const;
  if (isManagedRuntimeFailure(model.kind)) return ["runtime_retry"] as const;
  if (model.kind === "missing_pr_branch" && !supplied) return [] as const;
  return supplied ?? (["resume", "fresh_start"] as const);
}

export function useRecoveryPresentation(
  model: ActiveSessionRecovery,
  actions: SessionRecoveryActions,
  context: TaskLaunchErrorContextValue | null,
) {
  const { t } = useTranslation();
  const agentDisplayName = useRecoveryAgentDisplayName(model.sessionId);
  const automatic = matchingAutomaticRecovery(
    context?.automaticRecovery,
    context?.taskId,
    model.sessionId,
  );
  const managedCloneRelocation = isManagedCloneRelocation(model, actions);
  const bootstrap = buildRecoveryBootstrap({
    model,
    actions,
    automatic,
    t,
    agentDisplayName,
    managedCloneRelocation,
  });
  const copy = recoveryPresentationCopy(model, bootstrap, managedCloneRelocation, t);
  const workspaceCopy =
    model.metadata?.workspace_restorable === false
      ? { ...copy, prerequisite: t("task:workspaceRestoreUnavailable") }
      : copy;
  const { busy, busyAction } = recoveryPresentationBusy(model, automatic, actions);
  const causes = recoveryPresentationCauses(model, bootstrap, automatic, t);
  const details = recoveryPresentationDetails(model, bootstrap, causes, actions, t);
  const detailFields = [
    ...(bootstrap?.detailFields ?? []),
    ...storageRecoveryDetailFields(storageCauseFromError(model.error), t),
  ];
  const operation = actions.manualRecoveryFailure?.operation;
  const showRelocationGuidance =
    managedCloneRelocation && operation === "resume" && !actions.guardDetails;
  const failure = showRelocationGuidance
    ? copy.summary
    : sessionRecoveryFailureCopy(
        {
          operation,
          branchUnavailable: Boolean(actions.branchDetails),
          guardedError: actions.guardDetails ? actions.recoveryError?.message : null,
        },
        t,
      );
  return {
    copy: withAutomaticNotice(workspaceCopy, automatic, actions),
    agentDisplayName,
    busy,
    busyAction,
    details,
    detailFields,
    failure,
  };
}

function useRecoveryAgentDisplayName(sessionId: string) {
  return useOptionalAppStore((state) => {
    const session = state.taskSessions.items[sessionId];
    const profileId = session?.execution_profile_id || session?.agent_profile_id;
    const profile = profileId
      ? state.agentProfiles.items.find((candidate) => candidate.id === profileId)
      : undefined;
    return profile
      ? state.availableAgents.items.find((agent) => agent.name === profile.agent_name)?.display_name
      : undefined;
  }, undefined);
}

function isManagedCloneRelocation(model: ActiveSessionRecovery, actions: SessionRecoveryActions) {
  return (
    model.kind === "managed_clone_relocation_required" ||
    Boolean(actions.managedCloneRecoveryStamp) ||
    actions.workspaceRecovery?.kind === "managed_clone_relocation"
  );
}

function buildRecoveryBootstrap({
  model,
  actions,
  automatic,
  t,
  agentDisplayName,
  managedCloneRelocation,
}: {
  model: ActiveSessionRecovery;
  actions: SessionRecoveryActions;
  automatic: SessionRecoveryOwner | null;
  t: ReturnType<typeof useTranslation>["t"];
  agentDisplayName?: string;
  managedCloneRelocation: boolean;
}) {
  return managedCloneRelocation
    ? null
    : buildBootstrapRecoveryModel(model, actions, automatic, t, agentDisplayName);
}

function recoveryPresentationBusy(
  model: ActiveSessionRecovery,
  automatic: SessionRecoveryOwner | null,
  actions: SessionRecoveryActions,
) {
  return {
    busy:
      Boolean(model.loading) ||
      isSessionRecoveryBusy(automatic?.resumptionState ?? "idle") ||
      actions.busyAction !== null,
    busyAction: automatic?.resumptionState === "resuming" ? "resume" : actions.busyAction,
  };
}

function recoveryPresentationCauses(
  model: ActiveSessionRecovery,
  bootstrap: ReturnType<typeof buildRecoveryCardModel> | null,
  automatic: SessionRecoveryOwner | null,
  t: ReturnType<typeof useTranslation>["t"],
) {
  return (
    bootstrap?.causes ?? [...(model.error?.causes ?? []), ...automaticRecoveryCauses(automatic, t)]
  );
}

function withAutomaticNotice(
  copy: ReturnType<typeof recoveryPresentationCopy>,
  automatic: SessionRecoveryOwner | null,
  actions: SessionRecoveryActions,
) {
  const notice = actions.recoveryNotice ?? automatic?.notice;
  const noticeKind = actions.recoveryNotice ? actions.recoveryNoticeKind : automatic?.noticeKind;
  return notice &&
    !actions.recoveryError &&
    !copy.hasTypedSelectionCause &&
    (!copy.hasTypedProcessCause || noticeKind === "inspection_busy") &&
    (!copy.hasTypedCleanupCause || noticeKind === "inspection_busy")
    ? { ...copy, summary: notice }
    : copy;
}

function buildBootstrapRecoveryModel(
  model: ActiveSessionRecovery,
  actions: SessionRecoveryActions,
  automatic: SessionRecoveryOwner | null | undefined,
  t: ReturnType<typeof useTranslation>["t"],
  agentDisplayName?: string,
) {
  if (!isBootstrapRecovery(model)) return null;
  return buildRecoveryCardModel({
    error: {
      session_id: model.sessionId,
      stamp: model.stamp ?? "",
      occurred_at: model.error?.occurredAt ?? "",
      preview: model.summary ?? "",
      details: model.details,
      phase: model.error?.phase,
      execution_id: model.error?.executionId ?? model.error?.agentExecutionId,
      attempt_id: model.error?.attemptId,
      causes: model.error?.causes,
    },
    automaticRecovery: automatic,
    manualFailure: actions.manualRecoveryFailure,
    manualError: actions.recoveryError,
    recoveryNotice: actions.recoveryNotice,
    recoveryNoticeKind: actions.recoveryNoticeKind,
    translate: t,
    agentDisplayName,
  });
}

function recoveryPresentationCopy(
  model: ActiveSessionRecovery,
  bootstrap: ReturnType<typeof buildRecoveryCardModel> | null,
  managedCloneRelocation: boolean,
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (managedCloneRelocation)
    return {
      ...recoveryCopy({ ...model, kind: "managed_clone_relocation_required" }, t),
      hasTypedSelectionCause: false,
      hasTypedCleanupCause: false,
      hasTypedProcessCause: false,
      prerequisite: null,
      noPromptSent: false,
      freshStartWarning: false,
      workspaceStatus: null,
    };
  const managedRuntimeProcess =
    bootstrap?.primaryCause?.code === "process_exited" &&
    isManagedRuntimeRecovery(model) &&
    bootstrap.primaryCause.reason !== "mise_config_untrusted";
  if (managedRuntimeProcess) {
    return {
      ...recoveryCopy(model, t),
      hasTypedSelectionCause: false,
      hasTypedCleanupCause: false,
      hasTypedProcessCause: false,
      prerequisite: null,
      noPromptSent: false,
      freshStartWarning: false,
      workspaceStatus: null,
    };
  }
  if (bootstrap)
    return {
      title: t(bootstrap.titleKey),
      summary: bootstrap.summary,
      showSummary: bootstrap.showSummary,
      hasTypedSelectionCause: bootstrap.hasTypedSelectionCause,
      hasTypedCleanupCause: bootstrap.hasTypedCleanupCause,
      hasTypedProcessCause: bootstrap.hasTypedProcessCause,
      prerequisite: bootstrap.prerequisite,
      noPromptSent: bootstrap.noPromptSent,
      freshStartWarning: bootstrap.freshStartWarning,
      workspaceStatus: bootstrap.workspaceStatus,
    };
  return {
    ...recoveryCopy(model, t),
    hasTypedSelectionCause: false,
    hasTypedCleanupCause: false,
    hasTypedProcessCause: false,
    prerequisite: null,
    noPromptSent: false,
    freshStartWarning: false,
    workspaceStatus: null,
  };
}

function recoveryPresentationDetails(
  model: ActiveSessionRecovery,
  bootstrap: ReturnType<typeof buildRecoveryCardModel> | null,
  causes: NonNullable<ReturnType<typeof buildRecoveryCardModel>>["causes"],
  actions: SessionRecoveryActions,
  t: ReturnType<typeof useTranslation>["t"],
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

function isBootstrapRecovery(model: ActiveSessionRecovery) {
  return (
    model.error?.phase === "bootstrap" &&
    model.kind !== "provider_quota_limited" &&
    model.kind !== "managed_clone_relocation_required" &&
    (!isManagedRuntimeFailure(model.kind) || Boolean(model.error?.causes?.some(isProcessExitCause)))
  );
}
