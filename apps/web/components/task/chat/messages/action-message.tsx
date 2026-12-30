"use client";

import { useState, memo, type ReactElement } from "react";
import { useSessionComposerRecovery } from "../session-recovery-context";
import { useAppStore } from "@/components/state-provider";
import { Trans, useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import {
  useActionMessageSession,
  useAgentBootOutcomeAfterMessage,
  useRunningNoticeResolved,
} from "./action-message-state";
import type { Message, TaskSessionState } from "@/lib/types/http";
import type { MessageAction } from "@/components/task/chat/types";
import { ActionMessageDetails, type ActionMeta } from "./action-message-details";
import { ManagedRuntimeStartupRecoveryMessage } from "./managed-runtime-startup-recovery-message";
import { ManagedRuntimeNpmRecoveryMessage } from "./managed-runtime-npm-recovery-message";
import { CodexPolicyWarningMessage } from "./codex-policy-warning-message";
import { formatDateTime } from "@/lib/i18n/formats";
import { TransientRetryNotice } from "./transient-retry-notice";
import { storeFailureStoppedNotice } from "./store-failure-notice";
import { ActionButtons } from "./action-message-actions";
import { SessionRecoveryActionButtons, sessionRecoveryAction } from "./action-message-recovery";
import { RecoveryHistory, resolveRecoveryHistoryState } from "./action-message-recovery-history";
import { readableFailureSummary } from "./action-message-utils";
import {
  isCurrentRecoveryMessage,
  isSessionActive,
  currentSessionRecoveryError,
  shouldShowRecoveryActions,
} from "./action-message-recovery-model";
import { GitPushErrorDismissAction } from "./git-push-error-dismiss-button";
import { TurnErrorActions } from "./turn-error-actions";
import { useTaskStatusSummary } from "@/hooks/domains/task/use-task-status-summary";
import { statusSummaryTurnError } from "@/lib/task-status-summary";
import {
  interruptionRecoveryKey,
  retainedTurnAttemptsKey,
  retainedTurnRecoveryKey,
  retryNoticeVisible,
} from "./interruption-recovery-feedback";
import { formatEnvironmentLabel } from "@/lib/environment-label";
import type { TFunction } from "i18next";

export const ActionMessage = memo(function ActionMessage({ comment }: { comment: Message }) {
  const owner = useSessionComposerRecovery(comment.session_id);
  const metadata = comment.metadata as ActionMeta | undefined;
  const runningNoticeResolved = useRunningNoticeResolved(
    comment,
    metadata?.action_visibility === "running" && comment.type === "status",
  );
  const sessionMetadata = useAppStore((state) =>
    comment.session_id ? state.taskSessions.items[comment.session_id]?.metadata : undefined,
  );
  if (runningNoticeResolved) return null;
  const ownerMessageId = owner?.model?.messageId;
  if (ownerMessageId && ownerMessageId === comment.id) return null;
  const historyState = resolveRecoveryHistoryState(
    comment,
    metadata,
    ownerMessageId,
    sessionMetadata,
  );
  if (historyState) {
    return <RecoveryHistory comment={comment} metadata={metadata} />;
  }
  return <ActionMessageControls comment={comment} />;
});

const ActionMessageControls = memo(function ActionMessageControls({
  comment,
}: {
  comment: Message;
}) {
  // Session state is read from the store so a transition re-renders only dependent cards.
  const { t } = useTranslation();
  const { sessionState, sessionError, sessionMetadata, activeTurnId } = useActionMessageSession(
    comment.session_id,
  );
  const metadata = comment.metadata as ActionMeta | undefined;
  const message = comment.content || t("task:anErrorOccurred");
  const isRecoveryMessage = metadata?.recovery_actions === true;
  const messageRecoveryStamp = metadata?.recovery_stamp ?? metadata?.error_stamp;
  // The recovery acknowledgment lives here, on the message row that stays
  // mounted, not on SettledFailureMessage: a successful resume drives the
  // session through STARTING/RUNNING (which unmounts the card via
  // isSessionActive) and back to WAITING_FOR_INPUT once the agent is idle.
  // Local state on the card would reset on that remount and the recovery banner
  // would reappear until the next user message.
  const [recoveryRequested, setRecoveryRequested] = useState(false);
  // Durable counterpart to the click acknowledgment: the transcript itself
  // records that the agent booted again after this failure. It survives a
  // reload or task switch and also covers auto-resume-on-open, where the card
  // would otherwise linger until the next prompt flipped the session to RUNNING.
  const {
    agentRebooted,
    agentBootFailed,
    recoveryResolved: recoveryResolvedDurably,
  } = useAgentBootOutcomeAfterMessage(comment, isRecoveryMessage, sessionMetadata);
  // The click acknowledgment only covers the wait for that outcome. A recovery
  // that came back failed — a failed boot row, or a session driven to FAILED —
  // must surface its card again, buttons included, or the retry is unreachable.
  const recoveryFailedAgain = agentBootFailed || sessionState === "FAILED";
  const currentRecoveryError = currentSessionRecoveryError(sessionMetadata ?? null);
  const isCurrentRecovery = isCurrentRecoveryMessage(
    isRecoveryMessage,
    messageRecoveryStamp,
    currentRecoveryError,
    comment,
    sessionMetadata,
  );
  const recoveryActionsVisible = shouldShowRecoveryActions({
    isRecoveryMessage,
    isCurrentRecovery,
    recoveryResolvedDurably,
    agentRebooted,
    recoveryRequested,
    recoveryFailedAgain,
    sessionState,
  });

  if (metadata?.action_visibility === "running") {
    if (sessionState === "RUNNING" && comment.turn_id && activeTurnId === comment.turn_id) {
      return (
        <RunningActionNotice
          actions={metadata.actions}
          message={message}
          taskId={comment.task_id}
        />
      );
    }
    // A terminal error may have been persisted with the old running metadata
    // shape. Let it use the settled renderer instead of hiding the diagnostic.
    if (comment.type !== "error") {
      return null;
    }
  }

  return (
    <SettledActionMessage
      metadata={metadata}
      message={message}
      sessionError={sessionError}
      sessionState={sessionState}
      taskId={comment.task_id}
      sessionId={comment.session_id}
      comment={comment}
      recoveryActionsVisible={recoveryActionsVisible}
      onRecoveryRequested={() => setRecoveryRequested(true)}
    />
  );
});

function SettledActionMessage({
  metadata,
  message,
  sessionError,
  sessionState,
  taskId,
  sessionId,
  comment,
  recoveryActionsVisible,
  onRecoveryRequested,
}: {
  metadata: ActionMeta | undefined;
  message: string;
  sessionError?: string;
  sessionState?: TaskSessionState;
  taskId?: string;
  sessionId?: string;
  comment: Message;
  recoveryActionsVisible: boolean;
  onRecoveryRequested: () => void;
}) {
  const isRetainedTurnFailure =
    metadata?.variant === "error" &&
    metadata.failure_scope === "turn" &&
    metadata.runtime_retained === true;
  if (metadata?.retrying) {
    return retryNoticeVisible(sessionState, metadata) ? (
      <TransientRetryNotice metadata={metadata} taskId={taskId} comment={comment} />
    ) : null;
  }
  if (
    isSessionActive(sessionState) &&
    metadata?.recovery_actions !== true &&
    !isRetainedTurnFailure
  ) {
    return null;
  }

  return (
    <SettledFailureMessage
      metadata={metadata}
      message={message}
      sessionError={sessionError}
      taskId={taskId}
      sessionId={sessionId}
      comment={comment}
      recoveryActionsVisible={recoveryActionsVisible}
      onRecoveryRequested={onRecoveryRequested}
    />
  );
}

function SettledFailureMessage({
  metadata,
  message,
  sessionError,
  taskId,
  sessionId,
  comment,
  recoveryActionsVisible,
  onRecoveryRequested,
}: {
  metadata: ActionMeta | undefined;
  message: string;
  sessionError?: string;
  taskId?: string;
  sessionId?: string;
  comment: Message;
  recoveryActionsVisible: boolean;
  onRecoveryRequested: () => void;
}) {
  const { t } = useTranslation();
  const executionEnvironmentLabel = useAppStore((state) => {
    const session = comment.session_id ? state.taskSessions.items[comment.session_id] : undefined;
    return formatEnvironmentLabel(session?.executor_name, session?.executor_profile_name);
  });
  const safeMessage = safeFailureMessage(metadata, message, t);
  const needsDetails = safeMessage === null;
  const renderedMetadata = settledFailureMetadata(metadata, recoveryActionsVisible);
  const statusSummary = useTaskStatusSummary(comment.task_id ?? null, undefined);
  const turnError = statusSummaryTurnError(statusSummary);
  const { dismissStamp: dismissTurnErrorStamp, isHistorical: isHistoricalTurnError } =
    resolveTurnErrorDisplay(metadata, comment, turnError);
  const extraActions = settledFailureExtraActions(dismissTurnErrorStamp, comment);
  const actionControls = renderSettledActionButtons({
    actions: renderedMetadata?.actions,
    taskId,
    sessionId,
    extraContent: extraActions,
    isRecoveryMessage: metadata?.recovery_actions === true,
    errorStamp: metadata?.error_stamp ?? metadata?.recovery_stamp,
    metadata,
    onRecoveryRequested,
  });
  const specialRecovery = renderSpecialRecovery({
    metadata: renderedMetadata,
    message,
    sessionError,
    taskId,
    comment,
    onRecoveryRequested,
  });
  if (specialRecovery) return specialRecovery;

  const details = (
    <ActionMessageDetails
      metadata={failureDetailsMetadata(renderedMetadata, needsDetails, message)}
      executionHostGuidance={metadata?.is_auth_error === true}
      executionEnvironmentLabel={executionEnvironmentLabel}
    />
  );
  if (renderedMetadata?.failure_kind === "provider_quota_limited") {
    return (
      <ProviderQuotaRecovery
        metadata={renderedMetadata}
        isHistorical={isHistoricalTurnError}
        actionControls={actionControls}
        details={details}
        feedback={<RetainedTurnRecoveryFeedback metadata={metadata} />}
      />
    );
  }
  if (metadata?.codex_policy_warning === true) {
    return (
      <CodexPolicyWarningMessage
        isHistorical={isHistoricalTurnError}
        actionControls={actionControls}
        details={details}
        feedback={<RetainedTurnRecoveryFeedback metadata={metadata} />}
        taskId={comment.task_id}
      />
    );
  }

  const { iconClass, textClass } = turnErrorToneClasses(isHistoricalTurnError, metadata?.variant);
  return (
    <div className="w-full" data-testid="session-recovery-action-message">
      <div className="flex items-start gap-3 w-full rounded px-2 py-1 -mx-2">
        <div className="flex-shrink-0 mt-0.5">
          <IconAlertTriangle className={cn("h-4 w-4", iconClass)} />
        </div>
        <div className="flex-1 min-w-0 pt-0.5">
          <div className={cn("text-xs wrap-anywhere", textClass)}>
            {needsDetails ? t("task:anErrorOccurred") : safeMessage}
          </div>
          <RetainedTurnRecoveryFeedback metadata={metadata} />
          {actionControls}
          {details}
        </div>
      </div>
    </div>
  );
}

function safeFailureMessage(
  metadata: ActionMeta | undefined,
  message: string,
  t: TFunction,
): string | null {
  if (metadata?.failure_kind !== "provider_interrupted") return readableFailureSummary(message);
  return t(interruptionRecoveryKey(metadata), { count: metadata.attempts_started });
}

function settledFailureMetadata(metadata: ActionMeta | undefined, recoveryActionsVisible: boolean) {
  const isRetainedTurnFailure =
    metadata?.variant === "error" &&
    metadata.failure_scope === "turn" &&
    metadata.runtime_retained === true;
  if (isRetainedTurnFailure || !recoveryActionsVisible) {
    return withoutRecoveryActions(metadata);
  }
  return metadata;
}

function RetainedTurnRecoveryFeedback({ metadata }: { metadata: ActionMeta | undefined }) {
  const { t } = useTranslation();
  const recoveryMetadata = metadata ?? {};
  const key = retainedTurnRecoveryKey(recoveryMetadata);
  const attemptsKey = retainedTurnAttemptsKey(recoveryMetadata);
  if (!key) return null;
  return (
    <div data-testid="retained-turn-recovery-feedback">
      <p className="mt-1 text-xs text-muted-foreground">
        {t(key, { count: metadata?.attempts_started })}
      </p>
      {attemptsKey && (
        <p
          className="mt-1 text-xs text-muted-foreground"
          data-testid="retained-turn-recovery-attempts"
        >
          {t(attemptsKey, { count: metadata?.attempts_started })}
        </p>
      )}
    </div>
  );
}

function settledFailureExtraActions(
  dismissTurnErrorStamp: string | undefined,
  comment: Message,
): ReactElement {
  return (
    <>
      {dismissTurnErrorStamp && comment.task_id && comment.session_id && (
        <TurnErrorActions
          taskId={comment.task_id}
          sessionId={comment.session_id}
          stamp={dismissTurnErrorStamp}
        />
      )}
      <GitPushErrorDismissAction message={comment} />
    </>
  );
}

function failureDetailsMetadata(
  metadata: ActionMeta | undefined,
  needsDetails: boolean,
  message: string,
) {
  return needsDetails ? { ...metadata, error_output: metadata?.error_output || message } : metadata;
}

function withoutRecoveryActions(metadata: ActionMeta | undefined): ActionMeta | undefined {
  if (!metadata) return undefined;
  return { ...metadata, actions: undefined };
}

function renderSettledActionButtons({
  actions,
  taskId,
  sessionId,
  extraContent,
  isRecoveryMessage,
  errorStamp,
  metadata,
  onRecoveryRequested,
}: {
  actions?: MessageAction[];
  taskId?: string;
  sessionId?: string;
  extraContent?: ReactElement;
  isRecoveryMessage: boolean;
  errorStamp?: string;
  metadata: ActionMeta | undefined;
  onRecoveryRequested: () => void;
}): ReactElement | null {
  if (!actions || actions.length === 0) return extraContent ?? null;
  const hasSessionRecoveryAction = actions.some((action) => sessionRecoveryAction(action));
  if (hasSessionRecoveryAction && taskId && sessionId) {
    return (
      <>
        <SessionRecoveryActionButtons
          actions={actions}
          taskId={taskId}
          sessionId={sessionId}
          errorStamp={errorStamp}
          workspaceRestorable={metadata?.workspace_restorable}
          onRecoveryRequested={onRecoveryRequested}
        />
        {extraContent}
      </>
    );
  }
  return (
    <ActionButtons
      actions={actions}
      taskId={taskId}
      onRecoveryRequested={isRecoveryMessage ? onRecoveryRequested : undefined}
      extraContent={extraContent}
    />
  );
}

function renderSpecialRecovery({
  metadata,
  message,
  sessionError,
  taskId,
  comment,
  onRecoveryRequested,
}: {
  metadata: ActionMeta | undefined;
  message: string;
  sessionError?: string;
  taskId?: string;
  comment: Message;
  onRecoveryRequested: () => void;
}): ReactElement | null {
  const storeFailure = storeFailureStoppedNotice({ metadata, taskId, comment });
  if (storeFailure) return storeFailure;
  if (metadata?.failure_kind === "missing_pr_branch") {
    return (
      <MissingBranchRecovery
        metadata={metadata}
        taskId={taskId}
        fallbackMessage={message}
        technicalDetails={sessionError}
      />
    );
  }
  if (
    metadata?.failure_kind === "managed_runtime_npm_resolution" ||
    metadata?.failure_kind === "managed_runtime_npm_policy"
  ) {
    return (
      <ManagedRuntimeNpmRecoveryMessage
        metadata={metadata}
        taskId={taskId}
        onRecoveryRequested={onRecoveryRequested}
      />
    );
  }
  if (metadata?.failure_kind === "managed_runtime_startup") {
    return (
      <ManagedRuntimeStartupRecoveryMessage
        metadata={metadata}
        taskId={taskId}
        onRecoveryRequested={onRecoveryRequested}
      />
    );
  }
  return null;
}

function ProviderQuotaRecovery({
  metadata,
  isHistorical,
  actionControls,
  details,
  feedback,
}: {
  metadata: ActionMeta;
  isHistorical: boolean;
  actionControls?: ReactElement | null;
  details: ReactElement;
  feedback: ReactElement;
}) {
  const { t } = useTranslation();
  const provider = metadata.provider_name?.trim() || t("chat:providerQuotaProviderFallback");
  const model = metadata.model_id?.trim();
  const resetDate = metadata.reset_at ? new Date(metadata.reset_at) : undefined;
  const resetAt = resetDate && !Number.isNaN(resetDate.getTime()) ? formatDateTime(resetDate) : "";

  return (
    <section
      data-testid="provider-quota-recovery"
      role="alert"
      className={cn(
        "w-full min-w-0 rounded-md border p-3 sm:p-4",
        isHistorical ? "border-border/60" : "border-amber-500/25 bg-amber-500/[0.06]",
      )}
    >
      <div className="flex min-w-0 items-start gap-3">
        <IconAlertTriangle
          className={cn(
            "mt-0.5 h-4 w-4 flex-shrink-0",
            isHistorical ? "text-muted-foreground/60" : "text-amber-500",
          )}
          aria-hidden="true"
        />
        <div className="min-w-0 flex-1">
          <h3
            className={cn(
              "text-sm font-medium",
              isHistorical ? "text-muted-foreground" : "text-foreground",
            )}
          >
            {t("chat:providerQuotaTitle", { provider })}
          </h3>
          <div className="mt-1 space-y-1 text-xs leading-relaxed text-muted-foreground">
            {model && <p>{t("chat:providerQuotaModel", { model })}</p>}
            <p>
              {resetAt
                ? t("chat:providerQuotaReset", { resetAt })
                : t("chat:providerQuotaResetUnknown")}
            </p>
          </div>
          {feedback}
          {actionControls}
          {details}
        </div>
      </div>
    </section>
  );
}

function RunningActionNotice({
  actions,
  message,
  taskId,
}: {
  actions?: MessageAction[];
  message: string;
  taskId?: string;
}) {
  return (
    <div
      data-testid="running-action-notice"
      className="flex min-w-0 items-center gap-2 py-1 text-muted-foreground"
    >
      <span className="min-w-0 flex-1 truncate text-xs">{message}</span>
      {actions && actions.length > 0 && <ActionButtons actions={actions} taskId={taskId} compact />}
    </div>
  );
}
function MissingBranchRecovery({
  metadata,
  taskId,
  fallbackMessage,
  technicalDetails,
}: {
  metadata: ActionMeta;
  taskId?: string;
  fallbackMessage: string;
  technicalDetails?: string;
}) {
  const { t } = useTranslation();
  const branch = metadata.missing_branch?.trim();
  return (
    <section
      data-testid="missing-branch-recovery"
      role="alert"
      className="w-full min-w-0 rounded-md border border-amber-500/25 bg-amber-500/[0.06] p-3 sm:p-4"
    >
      <div className="flex min-w-0 items-start gap-3">
        <IconAlertTriangle
          className="mt-0.5 h-4 w-4 flex-shrink-0 text-amber-500"
          aria-hidden="true"
        />
        <div className="min-w-0 flex-1">
          <h3 className="text-sm font-medium text-foreground">
            {t("task:branchIsNoLongerAvailable")}
          </h3>
          <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
            {branch ? (
              <Trans i18nKey="task:thisTaskPointsToBranch" values={{ branch }}>
                This task points to <code className="break-all text-foreground">{branch}</code>, but
                that branch could not be found on the remote repository. It may have been merged or
                deleted.
              </Trans>
            ) : (
              fallbackMessage
            )}
          </p>
          <ActionMessageDetails metadata={metadata} technicalDetails={technicalDetails} />
          {metadata.actions && metadata.actions.length > 0 && (
            <ActionButtons actions={metadata.actions} taskId={taskId} />
          )}
        </div>
      </div>
    </section>
  );
}

// resolveTurnErrorDisplay separates the current failed-turn alert from a
// readable historical row. Only the current attention owns a dismissal control.
function resolveTurnErrorDisplay(
  metadata: ActionMeta | undefined,
  comment: Message,
  turnError: ReturnType<typeof statusSummaryTurnError>,
) {
  const retained =
    metadata?.variant === "error" &&
    metadata.failure_scope === "turn" &&
    metadata.runtime_retained === true;
  const current =
    retained &&
    turnError?.message_id === comment.id &&
    turnError?.session_id === comment.session_id;
  return {
    dismissStamp: current ? turnError?.stamp : undefined,
    isHistorical: retained && !current,
  };
}

function turnErrorToneClasses(isHistorical: boolean, variant: string | undefined) {
  if (isHistorical) {
    return { iconClass: "text-muted-foreground/60", textClass: "text-muted-foreground" };
  }
  if (variant === "warning") {
    return { iconClass: "text-amber-500", textClass: "text-amber-600 dark:text-amber-400" };
  }
  return { iconClass: "text-red-500", textClass: "text-red-600 dark:text-red-400" };
}
