"use client";

import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconClock } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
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
  const provider = metadata?.provider_name || t("chat:providerQuotaProviderFallback");
  const title = t("chat:providerQuotaTitle", { provider });
  const errorStamp = metadata?.recovery_stamp ?? metadata?.error_stamp;
  const canContinue =
    status === "resolved" &&
    Boolean(errorStamp && comment.session_id && comment.task_id) &&
    canContinueAfterRecovery(messages, comment);
  const detailText = usageLimitDetailsText(metadata, detailFields, t);

  return (
    <div
      className="w-full min-w-0 py-2 text-xs text-muted-foreground"
      data-testid="session-recovery-history"
      data-row-kind="usage-limit"
    >
      <div className="flex min-w-0 flex-wrap items-center gap-x-3 md:flex-nowrap">
        <div className="flex min-w-0 flex-1 items-start gap-2">
          <IconClock className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
          <p className="wrap-anywhere" data-testid="usage-limit-history-sentence">
            {title}. {t("chat:usageLimitTurnUnfinished")}
          </p>
        </div>
        {detailText && <UsageLimitHistoryDetails text={detailText} />}
        {canContinue && comment.task_id && comment.session_id && errorStamp && (
          <TurnErrorActions
            taskId={comment.task_id}
            sessionId={comment.session_id}
            stamp={errorStamp}
            showDismiss={false}
            className="flex min-w-0 flex-wrap items-center gap-2 max-md:w-full md:max-w-1/2"
          />
        )}
      </div>
    </div>
  );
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

function UsageLimitHistoryDetails({ text }: { text: string }) {
  const { t } = useTranslation();
  const detailsId = useId();
  const [expanded, setExpanded] = useState(false);
  const [copyStatus, setCopyStatus] = useState<"copied" | "failed" | null>(null);
  const copy = async () => {
    setCopyStatus((await copyToClipboard(text)) ? "copied" : "failed");
  };

  return (
    <div className="min-w-0 shrink-0">
      <button
        type="button"
        aria-expanded={expanded}
        aria-controls={detailsId}
        data-testid="usage-limit-history-details-summary"
        className="min-h-7 cursor-pointer whitespace-nowrap text-xs text-muted-foreground underline-offset-4 hover:underline max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        onClick={() => setExpanded((open) => !open)}
      >
        {expanded ? t("task:hideDetails") : t("task:showDetails")}
      </button>
      {expanded && (
        <div id={detailsId} className="mt-2 ml-6 min-w-0" data-testid="usage-limit-history-details">
          <pre className="w-full min-w-0 whitespace-pre-wrap wrap-anywhere border-l-2 border-border pl-3 font-mono text-[11px] leading-relaxed">
            {text}
          </pre>
          <div className="mt-2 flex min-w-0 flex-wrap items-center gap-2">
            <Button
              type="button"
              variant="outline"
              onClick={() => void copy()}
              className={controlSizingClassName("standard", "w-full cursor-pointer md:w-auto")}
            >
              {t("task:copyRecoveryDetails")}
            </Button>
            <span role="status" aria-live="polite">
              {copyStatus === "copied" ? t("task:recoveryDetailsCopied") : null}
              {copyStatus === "failed" ? t("task:recoveryDetailsCopyFailed") : null}
            </span>
          </div>
        </div>
      )}
    </div>
  );
}
