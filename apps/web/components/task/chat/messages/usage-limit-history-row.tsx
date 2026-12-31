"use client";

import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconClock } from "@tabler/icons-react";
import {
  formatSessionErrorDetails,
  sanitizeSessionErrorDetails,
  type SessionErrorDetailsField,
} from "@/lib/session-error-details";
import type { Message } from "@/lib/types/http";
import { canContinueAfterRecovery } from "@/hooks/processed-message-filtering";
import type { ActionMeta } from "./action-message-details";
import { TurnErrorActions } from "./turn-error-actions";

export function UsageLimitHistoryRow({
  comment,
  metadata,
  status,
  messages,
  detailFields,
}: {
  comment: Message;
  metadata: ActionMeta | undefined;
  status: "resolved" | "dismissed" | null;
  messages: readonly Message[] | undefined;
  detailFields: readonly SessionErrorDetailsField[];
}) {
  const { t } = useTranslation();
  const detailsId = useId();
  const [detailsExpanded, setDetailsExpanded] = useState(false);
  const provider = metadata?.provider_name || t("chat:providerQuotaProviderFallback");
  const errorStamp = metadata?.recovery_stamp ?? metadata?.error_stamp;
  const continuation = usageLimitContinuation(status, errorStamp, comment, messages);
  const detailText = usageLimitDetailsText(metadata, detailFields, t);

  return (
    <div
      className="w-full min-w-0 py-2 text-xs text-muted-foreground"
      data-testid="session-recovery-history"
      data-row-kind="usage-limit"
    >
      <div className="flex min-w-0 flex-wrap items-center gap-x-3 md:flex-nowrap">
        <div className="flex min-w-0 flex-1 items-start gap-2 max-md:basis-full">
          <IconClock className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
          <p className="wrap-anywhere" data-testid="usage-limit-history-sentence">
            {t("chat:usageLimitHistorySentence", { provider })}
          </p>
        </div>
        <div className="flex min-w-0 flex-wrap items-center gap-x-3 max-md:w-full max-md:pl-6 md:max-w-1/2 md:justify-end md:text-right">
          {detailText && (
            <button
              type="button"
              aria-expanded={detailsExpanded}
              aria-controls={detailsId}
              data-testid="usage-limit-history-details-summary"
              className="min-h-7 shrink-0 cursor-pointer whitespace-nowrap text-xs text-muted-foreground underline-offset-4 hover:underline max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
              onClick={() => setDetailsExpanded((open) => !open)}
            >
              {detailsExpanded ? t("task:hideDetails") : t("task:showDetails")}
            </button>
          )}
          {continuation && (
            <TurnErrorActions
              taskId={continuation.taskId}
              sessionId={continuation.sessionId}
              stamp={continuation.stamp}
              showDismiss={false}
              className="contents"
            />
          )}
        </div>
      </div>
      {detailText && detailsExpanded && (
        <div id={detailsId} className="mt-2 ml-6 min-w-0" data-testid="usage-limit-history-details">
          <pre className="w-full min-w-0 whitespace-pre-wrap wrap-anywhere border-l-2 border-border pl-3 font-mono text-[11px] leading-relaxed">
            {detailText}
          </pre>
        </div>
      )}
    </div>
  );
}

function usageLimitContinuation(
  status: "resolved" | "dismissed" | null,
  stamp: string | undefined,
  comment: Message,
  messages: readonly Message[] | undefined,
) {
  if (
    status !== "resolved" ||
    !stamp ||
    !comment.task_id ||
    !comment.session_id ||
    !canContinueAfterRecovery(messages, comment)
  ) {
    return null;
  }
  return { taskId: comment.task_id, sessionId: comment.session_id, stamp };
}

function usageLimitDetailsText(
  metadata: ActionMeta | undefined,
  detailFields: readonly SessionErrorDetailsField[],
  translate: ReturnType<typeof useTranslation>["t"],
): string {
  const providerMessage = sanitizeSessionErrorDetails(metadata?.error_output, 4096);
  const model = metadata?.model_id
    ? sanitizeSessionErrorDetails(
        translate("chat:providerQuotaModel", { model: metadata.model_id }),
        1024,
      )
    : "";
  const identifiers = formatSessionErrorDetails("", detailFields, 4096);
  return [providerMessage, model, identifiers].filter(Boolean).join("\n").slice(0, 4096);
}
