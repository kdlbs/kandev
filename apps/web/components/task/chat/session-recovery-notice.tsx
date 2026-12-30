"use client";

import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import type { ActiveSessionRecovery } from "@/lib/active-session-recovery";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import type { TaskSession, WorkspaceRecoveryProjection } from "@/lib/types/http";
import type { RecoveryChoice } from "../recovery-actions";
import { pendingRecoveryLabel } from "../recovery-actions";
import { WorkspaceRecoveryProgress } from "../workspace-recovery-progress";
import { SessionErrorDetails } from "../session-error-details";
import { useSetupRecoveryProfileId } from "../environment-setup/setup-recovery-action";
import { executorProfileSettingsPath } from "@/lib/settings/executor-settings-routes";
import { RemediationLink } from "../remediation-link";
import { ActionButtons } from "./messages/action-message-actions";
import { ActionMessageDetails, type ActionMeta } from "./messages/action-message-details";
import { sessionRecoveryAction } from "./messages/action-message-recovery";
import { SessionThinkingRecovery } from "./session-thinking-recovery";
import { RecoveryAuthenticationGuidance } from "./recovery-authentication-guidance";
import { RecoveryHandoff, useSessionTaskId } from "./recovery-handoff";
import {
  NoticeChoiceButton,
  RecoveryNotice,
  noticeSlots,
  type NoticeChoice,
} from "./recovery-notice";
import {
  recoveryNoticeActions,
  type NoticeCause,
  type NoticePlacement,
} from "./recovery-notice-actions";
import {
  dynamicRouteBusyLabel,
  dynamicRouteCopy,
  DynamicRouteTechnicalDetails,
} from "./dynamic-route-recovery";
import type { RouteAction } from "./use-dynamic-route-actions";
import type { ProviderQuotaOutcome } from "./provider-quota-outcome";
import { isManagedRuntimeFailure } from "./session-recovery-model-helpers";
import {
  hasExplicitRecoveryGuidance,
  recoveryAuthenticationSummary,
  recoveryHeaderCopy,
  recoveryHeaderStatus,
  type RecoveryCopy,
} from "./session-recovery-card-header";
import { isLocalStorageCause, storageCauseFromError } from "@/lib/session-delivery-storage";
import { sanitizeSessionErrorDetails } from "@/lib/session-error-details";
import type { useRecoveryPresentation } from "./session-recovery-model";
import type { resolveAuthenticationRecovery } from "@/lib/session-authentication-recovery";

/** The dynamic route that the card owns, with its actions. */
export type RouteNotice = {
  session: TaskSession;
  pendingAction: RouteAction | null;
  choices: NoticeChoice[];
};

export type SessionRecoveryNoticeProps = {
  model: ActiveSessionRecovery;
  actions: SessionRecoveryActions;
  choices: RecoveryChoice[];
  presentation: ReturnType<typeof useRecoveryPresentation>;
  profileExists: boolean;
  authentication: ReturnType<typeof resolveAuthenticationRecovery>;
  environmentLabel: string;
  taskId?: string;
  workspace: {
    relevant: boolean;
    projectionMatchesModel: boolean;
    forActions: WorkspaceRecoveryProjection | null | undefined;
  };
  route: RouteNotice | null;
  outcome: ProviderQuotaOutcome | null;
  onSelectHandoffProfile: (profileId: string) => void;
};

/** One notice for every stopped-session cause: the state, a reason and the placed actions. */
export function SessionRecoveryNotice(props: SessionRecoveryNoticeProps) {
  const { t } = useTranslation();
  const { model, actions, presentation, route, workspace, authentication, outcome } = props;
  const { copy, failure, busy, busyAction, details, detailFields } = presentation;
  const storageCause = storageCauseFromError(model.error);
  const refused = Boolean(actions.guardDetails && !actions.guardDetails.retryable);
  const controlsBlocked = recoveryControlsBlocked(workspace, actions);
  const handoffTaskId = useSessionTaskId(model.sessionId) ?? props.taskId;
  const setupProfileId = useSetupRecoveryProfileId(props.taskId);
  const reason = recoveryReason({
    copy,
    actions,
    failure,
    workspaceRelevant: workspace.relevant,
    authenticationRequired: authentication.required,
    providerName: presentation.agentDisplayName,
    environmentLabel: props.environmentLabel,
    t,
  });
  const cause = noticeCause({
    model,
    actions,
    choices: props.choices,
    authenticationRequired: authentication.required,
    storageCause,
    routePending: Boolean(route),
  });
  const routeCopy = routeCopyFor(route, cause, reason.text, t);
  const heading = noticeHeading(actions, outcome, routeCopy, copy.title, reason.text);
  const busyNow = noticeIsBusy(busy, route, controlsBlocked);
  const busyLabel = noticeBusyLabel(route, busy, busyAction, t);
  const { choices, placement, slots } = placeNoticeActions({
    props,
    cause,
    route,
    storageCause,
    refused,
    busyNow,
    handoffTaskId,
    t,
  });
  const setupAction = setupProfileId ? setupProfileChoice(setupProfileId, t) : null;
  const setupSlot = setupAction ? (
    <NoticeChoiceButton choice={setupAction} primary recommended={false} disabled={false} />
  ) : null;
  return (
    <RecoveryNotice
      testId="session-recovery-notice"
      icon={
        <IconAlertTriangle
          className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
          aria-hidden="true"
        />
      }
      title={heading.title}
      reason={busyLabel ? null : heading.reason}
      reasonTestId={noticeReasonTestId(actions)}
      reasonAnnounced={Boolean(actions.recoveryError || actions.recoveryNotice)}
      titleLive={heading.titleLive}
      busy={busyNow}
      busyLabel={busyLabel}
      meta={<NoticeMeta props={props} copy={copy} choices={choices} placement={placement} />}
      body={<NoticeBody props={props} choices={choices} />}
      main={setupSlot ?? slots.main}
      second={setupSlot ? null : slots.second}
      menu={setupSlot ? null : slots.menu}
      menuTestId="recovery-notice-more-actions"
      details={
        <NoticeDetails
          route={route}
          originalCause={heading.attempt ? copy : null}
          detailFields={detailFields}
          details={details}
          authenticationRequired={authentication.required}
          model={model}
        />
      }
      detailsTestId="recovery-technical-details"
    />
  );
}

function setupProfileChoice(profileId: string, t: TFunction): NoticeChoice {
  return {
    kind: "setup_profile",
    label: t("task:environmentSetupOpenProfile"),
    href: executorProfileSettingsPath(profileId),
    testId: "setup-recovery-open-profile",
  };
}

function routeCopyFor(
  route: RouteNotice | null,
  cause: NoticeCause,
  baseReason: string | null,
  t: TFunction,
) {
  return route && ROUTE_TITLE_CAUSES.has(cause)
    ? dynamicRouteCopy(route.session, baseReason, t)
    : null;
}

function noticeHeading(
  actions: SessionRecoveryActions,
  outcome: ProviderQuotaOutcome | null,
  routeCopy: { title: string; reason: string | null } | null,
  baseTitle: string,
  baseReason: string | null,
) {
  const attempt = actions.recoveryError ? outcome : null;
  let reason = baseReason;
  if (attempt) reason = attempt.reason ?? baseReason;
  else if (routeCopy) reason = routeCopy.reason;
  return {
    attempt,
    title: attempt?.title ?? routeCopy?.title ?? baseTitle,
    reason,
    titleLive: titleIsLive(attempt, reason === null),
  };
}

function titleIsLive(attempt: ProviderQuotaOutcome | null, suppressed: boolean) {
  if (attempt) return Boolean(attempt.title && !attempt.reason);
  return suppressed;
}

function noticeReasonTestId(actions: SessionRecoveryActions) {
  return actions.recoveryError ? "session-recovery-error" : undefined;
}

function noticeIsBusy(busy: boolean, route: RouteNotice | null, controlsBlocked: boolean) {
  return busy || route?.pendingAction != null || controlsBlocked;
}

function NoticeDetails({
  route,
  originalCause,
  detailFields,
  details,
  authenticationRequired,
  model,
}: {
  route: RouteNotice | null;
  originalCause: RecoveryCopy | null;
  detailFields: React.ComponentProps<typeof SessionErrorDetails>["structuredFields"];
  details: string;
  authenticationRequired: boolean;
  model: ActiveSessionRecovery;
}) {
  return (
    <>
      {route && <DynamicRouteTechnicalDetails session={route.session} />}
      {originalCause && <OriginalRecoveryCause copy={originalCause} />}
      <RecoveryErrorDetails fields={detailFields}>{details}</RecoveryErrorDetails>
      <RecoveryTranscriptDetails required={authenticationRequired} model={model} />
    </>
  );
}

/** Chooses the choices and their slots for the cause; disabled choices stay visible. */
function placeNoticeActions({
  props,
  cause,
  route,
  storageCause,
  refused,
  busyNow,
  handoffTaskId,
  t,
}: {
  props: SessionRecoveryNoticeProps;
  cause: NoticeCause;
  route: RouteNotice | null;
  storageCause: ReturnType<typeof storageCauseFromError>;
  refused: boolean;
  busyNow: boolean;
  handoffTaskId: string | undefined;
  t: TFunction;
}) {
  const { model } = props;
  const choices = noticeChoices({
    route,
    storageCause,
    choices: props.choices,
    disabled: refused,
    t,
  });
  const placement = recoveryNoticeActions(choices, {
    cause,
    handoffPossible: Boolean(handoffTaskId),
    preferred: preferredRecoveryAction(model, props.profileExists),
    routePending: Boolean(route),
  });
  const slots = noticeSlots(placement, busyNow, (mode) =>
    handoffTaskId ? (
      <RecoveryHandoff
        mode={mode}
        taskId={handoffTaskId}
        sessionId={model.sessionId}
        disabled={busyNow}
        primary={false}
        testId="recovery-use-another-agent"
        onSelectProfile={props.onSelectHandoffProfile}
      />
    ) : null,
  );
  return { choices, placement, slots };
}

/** A route wait or retry label takes precedence over the generic busy label. */
function noticeBusyLabel(
  route: RouteNotice | null,
  busy: boolean,
  busyAction: Parameters<typeof presentationBusyLabel>[0],
  t: TFunction,
) {
  const routeLabel = route ? dynamicRouteBusyLabel(route.pendingAction, t) : null;
  return routeLabel ?? (busy ? presentationBusyLabel(busyAction, t) : null);
}

/** Causes whose title and body come from the route rather than the cause. */
const ROUTE_TITLE_CAUSES: ReadonlySet<NoticeCause> = new Set(["generic", "other", "route"]);

function recoveryReason({
  copy,
  actions,
  failure,
  workspaceRelevant,
  authenticationRequired,
  providerName,
  environmentLabel,
  t,
}: {
  copy: RecoveryCopy;
  actions: SessionRecoveryActions;
  failure: string;
  workspaceRelevant: boolean;
  authenticationRequired: boolean;
  providerName: string | undefined;
  environmentLabel: string;
  t: TFunction;
}) {
  const header = recoveryHeaderCopy(copy, actions, failure, workspaceRelevant);
  const authenticationSummary = recoveryAuthenticationSummary(
    authenticationRequired,
    providerName,
    environmentLabel,
    t,
  );
  const status = recoveryHeaderStatus(
    actions,
    header.summary,
    header.suppressSummary,
    authenticationSummary,
  );
  return {
    text: status.suppressSummary ? null : status.summary,
    suppressed: status.suppressSummary,
  };
}

function recoveryControlsBlocked(
  workspace: { relevant: boolean; forActions: WorkspaceRecoveryProjection | null | undefined },
  actions: SessionRecoveryActions,
) {
  const inProgress = Boolean(workspace.forActions?.runner_live);
  const statusCheck = workspace.relevant ? actions.workspaceRecoveryStatusCheck : "idle";
  return inProgress || (statusCheck ?? "idle") !== "idle";
}

function noticeCause(input: {
  model: ActiveSessionRecovery;
  actions: SessionRecoveryActions;
  choices: RecoveryChoice[];
  authenticationRequired: boolean;
  storageCause: ReturnType<typeof storageCauseFromError>;
  routePending: boolean;
}): NoticeCause {
  const { model, actions } = input;
  if (
    model.kind === "managed_clone_relocation_required" ||
    Boolean(actions.managedCloneRecoveryStamp) ||
    input.choices.some((choice) => choice.kind === "relocate_and_resume")
  ) {
    return "relocation";
  }
  if (input.authenticationRequired) return "authentication";
  if (input.storageCause) {
    return isLocalStorageCause(input.storageCause) ? "storage_local" : "storage_other";
  }
  if (isManagedRuntimeFailure(model.kind)) return "runtime";
  if (input.routePending) return "route";
  const stopped = model.kind === "generic" || model.kind === "provider_interrupted";
  if (stopped && !actions.branchDetails && !actions.guardDetails) return "generic";
  return "other";
}

function noticeChoices({
  route,
  storageCause,
  choices,
  disabled,
  t,
}: {
  route: RouteNotice | null;
  storageCause: ReturnType<typeof storageCauseFromError>;
  choices: RecoveryChoice[];
  disabled: boolean;
  t: TFunction;
}): NoticeChoice[] {
  const storage: NoticeChoice[] =
    storageCause && isLocalStorageCause(storageCause)
      ? [
          {
            kind: "storage_settings",
            label: t("task:storageOpenSettings"),
            href: "/settings/system/storage",
            testId: "recovery-storage-settings-link",
          },
        ]
      : [];
  return [
    ...(route?.choices ?? []),
    ...storage,
    ...choices.map((choice) => ({ ...choice, disabled: choice.disabled || disabled })),
  ];
}

function presentationBusyLabel(
  busyAction: Parameters<typeof pendingRecoveryLabel>[0] | null,
  t: TFunction,
) {
  return busyAction ? pendingRecoveryLabel(busyAction, t) : t("task:workflowMovePreviewChecking");
}

function NoticeMeta({
  props,
  copy,
  choices,
  placement,
}: {
  props: SessionRecoveryNoticeProps;
  copy: RecoveryCopy;
  choices: NoticeChoice[];
  placement: NoticePlacement<NoticeChoice>;
}) {
  const { t } = useTranslation();
  const { actions, profileExists } = props;
  const explicitGuidance = hasExplicitRecoveryGuidance(actions);
  const displayedCopy = explicitGuidance ? { ...copy, prerequisite: null } : copy;
  const visibleDisclosures = [placement.main, placement.second].flatMap((choice) =>
    choice?.disclosure ? [choice.disclosure] : [],
  );
  return (
    <>
      <RecoveryStatusLines copy={displayedCopy} />
      {visibleDisclosures.map((disclosure) => (
        <p
          key={disclosure}
          data-testid="provider-restored-resume-disclosure"
          className="mt-2 max-w-prose break-words text-xs text-muted-foreground"
        >
          {disclosure}
        </p>
      ))}
      {!profileExists && choices.length > 0 && (
        <p className="mt-1 text-xs text-muted-foreground">{t("task:agentProfileNoLongerExists")}</p>
      )}
    </>
  );
}

function NoticeBody({
  props,
  choices,
}: {
  props: SessionRecoveryNoticeProps;
  choices: NoticeChoice[];
}) {
  const { model, actions, authentication, workspace } = props;
  const warnings = [
    ...new Set(
      choices.flatMap((choice) =>
        choice.tooltip ? [sanitizeSessionErrorDetails(choice.tooltip)] : [],
      ),
    ),
  ].filter(Boolean);
  return (
    <>
      {!authentication.required && (
        <RemediationLink url={model.metadata?.remediation_url ?? model.error?.remediationUrl} />
      )}
      <SessionThinkingRecovery sessionId={model.sessionId} error={model.error} />
      <RecoveryAuthenticationGuidance
        required={authentication.required}
        methods={authentication.methods}
        metadata={model.metadata}
        error={model.error}
        sessionId={model.sessionId}
        environmentLabel={props.environmentLabel}
      />
      <WorkspaceRecoveryProgress
        projection={workspace.forActions}
        repositoryName={actions.workspaceRecoveryRepositoryName}
        statusCheck={workspace.relevant ? actions.workspaceRecoveryStatusCheck : "idle"}
        onCheckStatus={() => void actions.checkWorkspaceRecoveryStatus()}
      />
      <AdditionalActions model={model} taskId={props.taskId} />
      {warnings.length > 0 && (
        <p className="mt-2 wrap-anywhere text-xs text-muted-foreground">{warnings.join(" ")}</p>
      )}
    </>
  );
}

function RecoveryStatusLines({ copy }: { copy: RecoveryCopy }) {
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

function OriginalRecoveryCause({ copy }: { copy: RecoveryCopy }) {
  return (
    <div
      className="mb-2 min-w-0 space-y-1 text-muted-foreground"
      data-testid="session-recovery-original-cause"
    >
      <p className="wrap-anywhere font-medium text-foreground">{copy.title}</p>
      {copy.summary && <p className="wrap-anywhere">{copy.summary}</p>}
    </div>
  );
}

function RecoveryErrorDetails({
  fields,
  children,
}: {
  fields: React.ComponentProps<typeof SessionErrorDetails>["structuredFields"];
  children: React.ComponentProps<typeof SessionErrorDetails>["children"];
}) {
  return (
    <div className="min-w-0 [&_pre]:bg-muted">
      <SessionErrorDetails structuredFields={fields} defaultOpen>
        {children}
      </SessionErrorDetails>
    </div>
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
  const { metadata } = model;
  // The remediation link renders in the notice body, so details omit it.
  const effectiveMetadata: ActionMeta | undefined = metadata
    ? { ...metadata, error_output: undefined, remediation_url: undefined }
    : undefined;
  return <ActionMessageDetails metadata={effectiveMetadata} />;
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
