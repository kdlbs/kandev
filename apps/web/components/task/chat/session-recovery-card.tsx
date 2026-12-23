"use client";

import { useRef, useEffect, useLayoutEffect, useState } from "react";
import Link from "@/components/routing/app-link";
import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { AntigravityLoginDialog } from "@/components/settings/antigravity-login-dialog";
import type { ActiveSessionRecovery } from "@/lib/active-session-recovery";
import type { RecoveryAuthMethod } from "./types";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { RecoveryActions } from "../recovery-actions";
import { SessionErrorDetails } from "../session-error-details";
import { useSessionProfileExists } from "./session-stopped-banner";
import { ActionButtons } from "./messages/action-message-actions";
import { ActionMessageDetails, type ActionMeta } from "./messages/action-message-details";
import { useTaskLaunchErrorContext } from "../task-launch-error-context";
import { useRecoveryChoices, useRecoveryPresentation } from "./session-recovery-model";
import { sessionRecoveryAction } from "./messages/action-message-recovery";
import { ManagedCloneRelocationConfirmation } from "./managed-clone-relocation-confirmation";
import { matchingAutomaticRecovery } from "@/lib/session-recovery-presentation";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { isLocalStorageCause, storageCauseFromError } from "@/lib/session-delivery-storage";
import { isProcessExitCause } from "./session-process-exit-recovery";
import { SessionThinkingRecovery } from "./session-thinking-recovery";
import { resolveAuthenticationRecovery } from "@/lib/session-authentication-recovery";
import { formatEnvironmentLabel } from "@/lib/environment-label";

function useRecoveryFocus(
  ref: { current: HTMLDivElement | null },
  recoveryPending: boolean,
  sessionId: string,
) {
  const focusOwnedRef = useRef(false);
  const recoveryActionActivatedRef = useRef(false);
  const recoveryPendingRef = useRef(recoveryPending);

  useLayoutEffect(() => {
    recoveryPendingRef.current = recoveryPending;
  }, [recoveryPending]);

  useEffect(() => {
    const node = ref.current;
    if (!node) return;
    const trackFocus = (event: FocusEvent) => {
      if (event.type === "focusout") {
        const next = event.relatedTarget;
        if (next instanceof Node && node.contains(next)) return;
        if ((!next || next === document.body) && recoveryPendingRef.current) return;
        focusOwnedRef.current = false;
        return;
      }
      const target = event.target;
      if (target instanceof Node && node.contains(target)) {
        focusOwnedRef.current = true;
      } else if (target !== document.body || !recoveryPendingRef.current) {
        focusOwnedRef.current = false;
      }
    };
    node.addEventListener("focusin", trackFocus);
    node.addEventListener("focusout", trackFocus);
    document.addEventListener("focusin", trackFocus, true);
    return () => {
      node.removeEventListener("focusin", trackFocus);
      node.removeEventListener("focusout", trackFocus);
      document.removeEventListener("focusin", trackFocus, true);
    };
  }, [ref]);

  useLayoutEffect(() => {
    const node = ref.current;
    return () => {
      if (
        !node ||
        (!focusOwnedRef.current &&
          !recoveryActionActivatedRef.current &&
          !node.contains(document.activeElement))
      ) {
        return;
      }
      requestAnimationFrame(() => {
        const panel = Array.from(
          document.querySelectorAll<HTMLElement>('[data-testid="session-chat"]'),
        ).find((candidate) => candidate.dataset.sessionId === sessionId);
        panel?.querySelector<HTMLElement>('[contenteditable="true"]')?.focus();
      });
    };
  }, [sessionId]);

  return (target: EventTarget | null) => {
    if (target instanceof Element && target.closest('[data-testid^="recovery-"]')) {
      recoveryActionActivatedRef.current = true;
    }
  };
}

function retryAutomaticRecovery(
  recovery: ReturnType<typeof matchingAutomaticRecovery>,
  clearNotice?: () => void,
) {
  const resume = recovery?.resumeSession();
  if (!resume) return undefined;
  return resume.then((success) => {
    if (success) clearNotice?.();
    return success;
  });
}

function automaticInspectionRetry(
  recovery: ReturnType<typeof matchingAutomaticRecovery>,
  actions: SessionRecoveryActions,
) {
  if (actions.recoveryNoticeKind != null || recovery?.noticeKind !== "inspection_busy")
    return undefined;
  return () => retryAutomaticRecovery(recovery, actions.clearInspectionContentionNotice);
}

function useRecoveryCardEnvironment(sessionId: string) {
  const profileExists = useSessionProfileExists(sessionId);
  const executorName = useAppStore((state) => state.taskSessions.items[sessionId]?.executor_name);
  const executorProfileName = useAppStore(
    (state) => state.taskSessions.items[sessionId]?.executor_profile_name,
  );
  return {
    profileExists,
    environmentLabel: formatEnvironmentLabel(executorName, executorProfileName),
  };
}

function useAutomaticRecoveryForSession(sessionId: string) {
  const context = useTaskLaunchErrorContext();
  const automaticRecovery = matchingAutomaticRecovery(
    context?.automaticRecovery,
    context?.taskId,
    sessionId,
  );
  return { context, automaticRecovery };
}

export function SessionRecoveryCard({
  model,
  actions,
  onNewSession,
}: {
  model: ActiveSessionRecovery;
  actions: SessionRecoveryActions;
  onNewSession: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [relocationConfirmationOpen, setRelocationConfirmationOpen] = useState(false);
  const { profileExists, environmentLabel } = useRecoveryCardEnvironment(model.sessionId);

  const projectionMatchesModel = workspaceRecoveryMatchesModel(model, actions.workspaceRecovery);
  const { context, automaticRecovery } = useAutomaticRecoveryForSession(model.sessionId);
  const recoveryActions = {
    ...actionsForRecoveryModel(actions, projectionMatchesModel),
    recoveryNoticeKind: actions.recoveryNoticeKind ?? automaticRecovery?.noticeKind ?? null,
  };
  const choices = useRecoveryChoices({
    model,
    actions: recoveryActions,
    profileExists,
    onNewSession,
    onRelocateRequested: () => setRelocationConfirmationOpen(true),
    onInspectionRetry: automaticInspectionRetry(automaticRecovery, actions),
  });
  const { copy, busy, busyAction, details, detailFields, failure, agentDisplayName } =
    useRecoveryPresentation(model, recoveryActions, context);
  const authentication = resolveAuthenticationRecovery(model.error?.causes, model.metadata);
  const { relevant: workspaceRecoveryRelevant, forActions: workspaceRecoveryForActions } =
    recoveryCardWorkspaceState(model, actions, projectionMatchesModel, choices);
  const markRecoveryInteraction = useRecoveryFocus(ref, busyAction !== null, model.sessionId);
  const storageCause = storageCauseFromError(model.error);
  if (projectionMatchesModel && actions.workspaceRecovery?.agent_ready) return null;

  return (
    <div
      ref={ref}
      id={`session-recovery-${model.sessionId}`}
      tabIndex={-1}
      data-testid="session-recovery-card"
      data-recovering={busyAction !== null}
      onClickCapture={(event) => markRecoveryInteraction(event.target)}
      className="max-h-[50dvh] min-h-0 min-w-0 overflow-y-auto overscroll-contain rounded-md border border-amber-500/35 bg-card"
    >
      <RecoveryCardHeader
        model={model}
        actions={actions}
        choices={choices}
        workspaceRecoveryRelevant={workspaceRecoveryRelevant}
        profileExists={profileExists}
        copy={copy}
        failure={failure}
        authenticationRequired={authentication.required}
        authenticationProviderName={agentDisplayName}
        environmentLabel={environmentLabel}
      />
      <div className="min-w-0 bg-card px-3 pb-3 md:px-4 md:pb-4">
        <StorageSettingsLink cause={storageCause} />
        <SessionThinkingRecovery sessionId={model.sessionId} error={model.error} />
        <RecoveryAuthenticationGuidance
          required={authentication.required}
          methods={authentication.methods}
          metadata={model.metadata}
          error={model.error}
          sessionId={model.sessionId}
          environmentLabel={environmentLabel}
        />
        <RecoveryActions
          actions={choices}
          busy={busy}
          busyAction={busyAction}
          preferred={preferredRecoveryAction(model, profileExists)}
          blocked={Boolean(actions.guardDetails && !actions.guardDetails.retryable)}
          workspaceRecovery={workspaceRecoveryForActions}
          workspaceRecoveryReadyApplies={projectionMatchesModel}
          workspaceRecoveryRepositoryName={actions.workspaceRecoveryRepositoryName}
          workspaceRecoveryStatusCheck={
            workspaceRecoveryRelevant ? actions.workspaceRecoveryStatusCheck : "idle"
          }
          onCheckWorkspaceRecoveryStatus={() => void actions.checkWorkspaceRecoveryStatus()}
        />
        <AdditionalActions model={model} taskId={context?.taskId} />
        <div className="mt-3 min-w-0 border-t border-border pt-1 [&_pre]:bg-muted">
          <SessionErrorDetails structuredFields={detailFields}>{details}</SessionErrorDetails>
        </div>
        <RecoveryTranscriptDetails required={authentication.required} model={model} />
      </div>
      <ManagedCloneRelocationConfirmation
        open={relocationConfirmationOpen}
        targetKey={`${model.sessionId}:${actions.managedCloneRecoveryStamp ?? model.stamp ?? ""}`}
        onOpenChange={setRelocationConfirmationOpen}
        onConfirm={() => actions.handleManagedCloneRelocation()}
        disabled={actions.busyAction !== null}
      />
    </div>
  );
}

function RecoveryAuthenticationGuidance({
  required,
  methods,
  metadata,
  error,
  sessionId,
  environmentLabel,
}: {
  required: boolean;
  methods: RecoveryAuthMethod[];
  metadata: ActiveSessionRecovery["metadata"];
  error: ActiveSessionRecovery["error"];
  sessionId: string;
  environmentLabel: string;
}) {
  const { t } = useTranslation();
  const [loginOpen, setLoginOpen] = useState(false);
  const runtimeAdapterVersion = useAppStore(
    (state) => state.taskSessions.items[sessionId]?.runtime_adapter_version,
  );
  const savedAgentName = useAppStore((state) => {
    const session = state.taskSessions.items[sessionId];
    const profileId = session?.execution_profile_id || session?.agent_profile_id;
    return state.agentProfiles.items.find((profile) => profile.id === profileId)?.agent_name;
  });
  const standaloneAntigravitySession =
    runtimeAdapterVersion?.startsWith("antigravity-standalone/") ||
    (!runtimeAdapterVersion && savedAgentName === "antigravity-acp");
  if (!required) return null;
  return (
    <>
      <ActionMessageDetails
        metadata={{
          is_auth_error: true,
          auth_methods: methods,
          remediation_url: metadata?.remediation_url ?? error?.remediationUrl,
          provider_error: metadata?.provider_error,
        }}
        allowGenericTerminal={false}
        executionHostGuidance
        executionEnvironmentLabel={environmentLabel}
      />
      {standaloneAntigravitySession && (
        <div className="mt-3">
          <Button
            className={controlSizingClassName("standard")}
            variant="outline"
            onClick={() => setLoginOpen(true)}
            data-testid="antigravity-standalone-recovery-login"
          >
            {t("agents:antigravityLoginStart")}
          </Button>
          <AntigravityLoginDialog open={loginOpen} onOpenChange={setLoginOpen} />
        </div>
      )}
    </>
  );
}

function RecoveryTranscriptDetails({
  required,
  model,
}: {
  required: boolean;
  model: ActiveSessionRecovery;
}) {
  if (required) return null;
  const { metadata, error } = model;
  let effectiveMetadata: ActionMeta | undefined = metadata
    ? {
        ...metadata,
        error_output: undefined,
        remediation_url: metadata.remediation_url ?? error?.remediationUrl,
      }
    : undefined;
  if (!effectiveMetadata && error?.remediationUrl) {
    effectiveMetadata = { remediation_url: error.remediationUrl };
  }
  return <ActionMessageDetails metadata={effectiveMetadata} />;
}
function recoveryCardWorkspaceState(
  model: ActiveSessionRecovery,
  actions: SessionRecoveryActions,
  projectionMatchesModel: boolean,
  choices: ReturnType<typeof useRecoveryChoices>,
) {
  return {
    relevant: isWorkspaceRecoveryRelevant(model, actions, projectionMatchesModel, choices),
    forActions: workspaceRecoveryForProgress(actions.workspaceRecovery, projectionMatchesModel),
  };
}

function workspaceRecoveryMatchesModel(
  model: ActiveSessionRecovery,
  projection: SessionRecoveryActions["workspaceRecovery"],
) {
  return Boolean(
    model.stamp &&
    projection?.session_id === model.sessionId &&
    projection.error_stamp === model.stamp,
  );
}

function actionsForRecoveryModel(
  actions: SessionRecoveryActions,
  projectionMatchesModel: boolean,
): SessionRecoveryActions {
  return projectionMatchesModel ? actions : { ...actions, workspaceRecovery: null };
}

function isWorkspaceRecoveryRelevant(
  model: ActiveSessionRecovery,
  actions: SessionRecoveryActions,
  projectionMatchesModel: boolean,
  choices: ReturnType<typeof useRecoveryChoices>,
) {
  return (
    model.kind === "managed_clone_relocation_required" ||
    Boolean(actions.managedCloneRecoveryStamp) ||
    projectionMatchesModel ||
    choices.some((choice) => choice.kind === "relocate_and_resume")
  );
}

function workspaceRecoveryForProgress(
  projection: SessionRecoveryActions["workspaceRecovery"],
  projectionMatchesModel: boolean,
) {
  return projectionMatchesModel || projection?.runner_live ? projection : null;
}

function RecoveryCardHeader({
  model,
  actions,
  choices,
  workspaceRecoveryRelevant,
  profileExists,
  copy,
  failure,
  authenticationRequired,
  authenticationProviderName,
  environmentLabel,
}: {
  model: ActiveSessionRecovery;
  actions: SessionRecoveryActions;
  choices: ReturnType<typeof useRecoveryChoices>;
  workspaceRecoveryRelevant: boolean;
  profileExists: boolean;
  copy: ReturnType<typeof useRecoveryPresentation>["copy"];
  failure: string;
  authenticationRequired: boolean;
  authenticationProviderName?: string;
  environmentLabel: string;
}) {
  const { t } = useTranslation();
  const explicitGuidance = hasExplicitRecoveryGuidance(actions);
  const displayedCopy = explicitGuidance ? { ...copy, prerequisite: null } : copy;
  const { summary: recoverySummary, suppressSummary: suppressRecoverySummary } = recoveryHeaderCopy(
    copy,
    actions,
    failure,
    workspaceRecoveryRelevant,
  );
  const authenticationSummary = recoveryAuthenticationSummary(
    authenticationRequired,
    authenticationProviderName,
    environmentLabel,
    t,
  );
  const { summary: statusSummary, suppressSummary } = recoveryHeaderStatus(
    actions,
    recoverySummary,
    suppressRecoverySummary,
    authenticationSummary,
  );
  return (
    <div className="flex min-w-0 gap-3 border-b border-amber-500/20 bg-amber-500/5 p-3 dark:bg-amber-500/10 md:p-4">
      <IconAlertTriangle
        className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
        aria-hidden="true"
      />
      <div className="min-w-0 flex-1">
        <h3
          className="text-sm font-medium"
          aria-live={suppressSummary ? "polite" : undefined}
          aria-atomic={suppressSummary ? "true" : undefined}
        >
          {copy.title}
        </h3>
        {!suppressSummary && (
          <p
            data-failed={Boolean(actions.recoveryError)}
            data-testid={actions.recoveryError ? "session-recovery-error" : undefined}
            role={actions.recoveryError || actions.recoveryNotice ? "status" : undefined}
            className="mt-1 wrap-anywhere text-sm text-muted-foreground data-[failed=true]:text-destructive"
          >
            {statusSummary}
          </p>
        )}
        <RecoveryStatusNotices copy={displayedCopy} />
        {model.kind === "provider_quota_limited" && model.metadata?.model_id && (
          <p className="mt-1 text-xs text-muted-foreground">
            {t("chat:providerQuotaModel", { model: model.metadata.model_id })}
          </p>
        )}
        {!profileExists && choices.length > 0 && (
          <p className="mt-1 text-xs text-muted-foreground">
            {t("task:agentProfileNoLongerExists")}
          </p>
        )}
      </div>
    </div>
  );
}

function recoveryAuthenticationSummary(
  required: boolean,
  providerName: string | undefined,
  environmentLabel: string,
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (!required) return undefined;
  if (environmentLabel) {
    if (!providerName) {
      return t("task:authenticationRequiredOnEnvironment", { environment: environmentLabel });
    }
    return t("task:authenticationRequiredForProviderOnEnvironment", {
      provider: providerName,
      environment: environmentLabel,
    });
  }
  if (!providerName) return t("task:authenticationRequiredOnExecutionHost");
  return t("task:authenticationRequiredForProvider", { provider: providerName });
}

function recoveryHeaderStatus(
  actions: SessionRecoveryActions,
  recoverySummary: string,
  suppressRecoverySummary: boolean,
  authenticationSummary: string | undefined,
) {
  const recoveryOutcomeAvailable = Boolean(
    actions.recoveryError ||
    actions.recoveryNotice ||
    actions.branchDetails ||
    actions.guardDetails,
  );
  if (recoveryOutcomeAvailable) {
    return { summary: recoverySummary, suppressSummary: suppressRecoverySummary };
  }
  if (authenticationSummary) {
    return { summary: authenticationSummary, suppressSummary: false };
  }
  return { summary: recoverySummary, suppressSummary: suppressRecoverySummary };
}

function RecoveryStatusNotices({
  copy,
}: {
  copy: ReturnType<typeof useRecoveryPresentation>["copy"];
}) {
  const { t } = useTranslation();
  return (
    <>
      {copy.noPromptSent ? (
        <p
          className="mt-1 break-words text-xs text-muted-foreground"
          data-testid="session-bootstrap-no-prompt"
        >
          {t("task:sessionBootstrapNoPromptSent")}
        </p>
      ) : null}
      {copy.workspaceStatus ? (
        <p
          className="mt-1 break-words text-xs text-muted-foreground"
          data-testid="session-recovery-workspace-status"
        >
          {copy.workspaceStatus}
        </p>
      ) : null}
      {copy.prerequisite ? (
        <p
          className="mt-1 break-words text-xs text-muted-foreground"
          data-testid="session-recovery-prerequisite"
        >
          {copy.prerequisite}
        </p>
      ) : null}
      {copy.freshStartWarning ? (
        <p
          className="mt-1 break-words text-xs text-muted-foreground"
          data-testid="session-recovery-fresh-start-warning"
        >
          {t("task:sessionRecoveryFreshStartWarning")}
        </p>
      ) : null}
    </>
  );
}

function recoveryHeaderCopy(
  copy: ReturnType<typeof useRecoveryPresentation>["copy"],
  actions: SessionRecoveryActions,
  failure: string,
  workspaceRecoveryRelevant: boolean,
) {
  if ((actions.workspaceRecoveryStatusCheck ?? "idle") !== "idle") {
    return { summary: "", suppressSummary: true };
  }
  if (actions.workspaceRecovery && workspaceRecoveryRelevant) {
    return { summary: "", suppressSummary: true };
  }
  const hasDistinctGuidance = Boolean(
    actions.recoveryError || actions.branchDetails || actions.guardDetails,
  );
  const hasExplicitGuidance = hasExplicitRecoveryGuidance(actions);
  let summary = actions.recoveryNotice ?? copy.summary;
  if (hasDistinctGuidance) summary = failure;
  if (
    copy.hasTypedSelectionCause ||
    copy.hasTypedCleanupCause ||
    (!hasExplicitGuidance && copy.hasTypedProcessCause)
  )
    summary = copy.summary;
  return {
    summary,
    suppressSummary: !copy.showSummary && !hasDistinctGuidance,
  };
}

function hasExplicitRecoveryGuidance(actions: SessionRecoveryActions) {
  if (actions.branchDetails || actions.guardDetails) return true;
  if (actions.recoveryNoticeKind === "inspection_busy") return true;
  const manual = actions.manualRecoveryFailure;
  return Boolean(manual && !manual.causes?.some(isProcessExitCause));
}

function StorageSettingsLink({ cause }: { cause: ReturnType<typeof storageCauseFromError> }) {
  const { t } = useTranslation();
  if (!cause || !isLocalStorageCause(cause)) return null;
  return (
    <Link
      href="/settings/system/storage"
      data-testid="recovery-storage-settings-link"
      className={controlSizingClassName(
        "standard",
        "mt-2 inline-flex w-full cursor-pointer items-center justify-center rounded border border-border px-3 text-sm font-medium hover:bg-muted hover:underline focus-visible:ring-2 focus-visible:ring-ring md:w-auto",
      )}
    >
      {t("task:storageOpenSettings")}
    </Link>
  );
}

function AdditionalActions({ model, taskId }: { model: ActiveSessionRecovery; taskId?: string }) {
  if (model.kind !== "missing_pr_branch") return null;
  const actions =
    model.metadata?.actions?.filter(
      (action) =>
        !sessionRecoveryAction(action) &&
        action.type !== "archive_task" &&
        action.type !== "delete_task",
    ) ?? [];
  return <ActionButtons taskId={taskId} actions={actions} />;
}

function preferredRecoveryAction(model: ActiveSessionRecovery, profileExists: boolean) {
  if (!profileExists) return "fresh_start";
  return model.metadata?.actions?.map(sessionRecoveryAction).find((kind) => kind !== null);
}
