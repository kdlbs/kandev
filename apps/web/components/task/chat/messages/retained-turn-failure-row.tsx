"use client";

import { useId, useState, type ReactElement } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import type { Message } from "@/lib/types/http";
import { formatSessionErrorDetails } from "@/lib/session-error-details";
import { retainedTurnAttemptsKey, retainedTurnRecoveryKey } from "./interruption-recovery-feedback";
import { providerErrorDetails, type ActionMeta } from "./action-message-details";
import { TurnErrorActions } from "./turn-error-actions";

/** One quiet transcript row for a retained failed turn in a usable session. */
export function RetainedTurnFailureRow({
  comment,
  metadata,
  message,
  isHistorical,
  dismissStamp,
}: {
  comment: Message;
  metadata: ActionMeta | undefined;
  message: string;
  isHistorical: boolean;
  dismissStamp: string | undefined;
}) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const detailsId = useId();
  const fields = providerErrorDetails(metadata?.provider_error, t);
  const originalFailure = formatSessionErrorDetails(
    metadata?.error_output || comment.content || message,
    fields,
    4097,
  );
  const showDetails = expanded ? t("task:hideDetails") : t("task:showDetails");
  const canDismiss = Boolean(dismissStamp && comment.task_id && comment.session_id);
  return (
    <div
      className="w-full min-w-0"
      data-testid="session-recovery-action-message"
      data-row-kind="retained-turn-failure"
    >
      <div className="flex min-w-0 flex-col gap-2 md:flex-row md:items-center md:gap-3">
        <div className="flex min-w-0 flex-1 items-start gap-2">
          <IconAlertTriangle
            className={cn(
              "mt-0.5 h-4 w-4 flex-shrink-0",
              isHistorical ? "text-muted-foreground" : "text-amber-600 dark:text-amber-400",
            )}
            aria-hidden="true"
          />
          <div className="min-w-0 flex-1">
            <p
              className={cn(
                "wrap-anywhere text-xs",
                isHistorical ? "text-muted-foreground" : "text-foreground",
              )}
              data-testid="retained-turn-failure-sentence"
            >
              {t("chat:retainedTurnFailureSentence")}
            </p>
            <RetainedTurnRecoveryFeedback metadata={metadata} />
          </div>
        </div>
        <div className="flex min-w-0 flex-wrap items-center gap-2 max-md:w-full md:shrink-0">
          <button
            type="button"
            aria-expanded={expanded}
            aria-controls={detailsId}
            data-testid="turn-error-details-toggle"
            className="min-h-7 shrink-0 cursor-pointer whitespace-nowrap text-xs text-muted-foreground underline-offset-4 hover:underline max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            onClick={() => setExpanded((open) => !open)}
          >
            {showDetails}
          </button>
          {canDismiss && comment.task_id && comment.session_id && dismissStamp && (
            <TurnErrorActions
              taskId={comment.task_id}
              sessionId={comment.session_id}
              stamp={dismissStamp}
              className="flex min-w-0 flex-wrap items-center gap-2"
            />
          )}
        </div>
      </div>
      {expanded && (
        <div id={detailsId} className="mt-2 ml-6 min-w-0">
          <pre
            className="w-full min-w-0 whitespace-pre-wrap wrap-anywhere border-l-2 border-border pl-3 font-mono text-[11px] leading-relaxed text-muted-foreground"
            data-testid="retained-turn-failure-details"
          >
            {originalFailure}
          </pre>
        </div>
      )}
    </div>
  );
}

export function isRetainedTurnFailure(metadata: ActionMeta | undefined) {
  return (
    metadata?.variant === "error" &&
    metadata.failure_scope === "turn" &&
    metadata.runtime_retained === true
  );
}

export function RetainedTurnRecoveryFeedback({ metadata }: { metadata: ActionMeta | undefined }) {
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

export function SettledFailureRow({
  metadata,
  renderedMetadata,
  comment,
  message,
  needsDetails,
  safeMessage,
  isHistorical,
  dismissStamp,
  actionControls,
  details,
}: {
  metadata: ActionMeta | undefined;
  renderedMetadata: ActionMeta | undefined;
  comment: Message;
  message: string;
  needsDetails: boolean;
  safeMessage: string | null;
  isHistorical: boolean;
  dismissStamp: string | undefined;
  actionControls: ReactElement | null;
  details: ReactElement;
}) {
  const { t } = useTranslation();
  if (isRetainedTurnFailure(metadata)) {
    return (
      <RetainedTurnFailureRow
        comment={comment}
        metadata={renderedMetadata}
        message={message}
        isHistorical={isHistorical}
        dismissStamp={dismissStamp}
      />
    );
  }
  const { iconClass, textClass } = turnErrorToneClasses(isHistorical, metadata?.variant);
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

function turnErrorToneClasses(isHistorical: boolean, variant: string | undefined) {
  if (isHistorical) {
    return { iconClass: "text-muted-foreground/60", textClass: "text-muted-foreground" };
  }
  if (variant === "warning") {
    return { iconClass: "text-amber-500", textClass: "text-amber-600 dark:text-amber-400" };
  }
  return { iconClass: "text-red-500", textClass: "text-red-600 dark:text-red-400" };
}
