"use client";

import { useCallback } from "react";
import { IconAlertCircle, IconX } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { RemediationLink } from "@/components/task/remediation-link";
import { dismissLastAgentError } from "@/lib/api/domains/session-api";
import {
  type LastAgentError,
  lastAgentErrorStamp,
  readLastAgentError,
} from "@/lib/session-last-agent-error";
import { useSessionComposerRecovery } from "./session-recovery-context";

/** Keeps the session's last agent error visible until dismissed. */
export function LastAgentErrorNotice({
  sessionId,
  error,
}: {
  sessionId: string | null;
  error: LastAgentError | null;
}) {
  const { t } = useTranslation();
  const composerOwner = useSessionComposerRecovery(sessionId);
  const stamp = error ? lastAgentErrorStamp(error) : "";
  const dismissedStamp = useAppStore((state) =>
    sessionId ? state.dismissedAgentErrors[sessionId] : undefined,
  );
  const dismissAgentError = useAppStore((state) => state.dismissAgentError);
  const setTaskSession = useAppStore((state) => state.setTaskSession);
  const store = useAppStoreApi();

  const dismiss = useCallback(() => {
    if (!sessionId || !stamp) return;
    void dismissLastAgentError(sessionId, stamp)
      .then((resp) => {
        const current = readLastAgentError(
          store.getState().taskSessions.items[sessionId]?.metadata,
        );
        if (current && lastAgentErrorStamp(current) !== stamp) return;
        dismissAgentError(sessionId, stamp);
        setTaskSession(resp.session);
      })
      .catch((err: unknown) => {
        console.error("Failed to dismiss last agent error", err);
      });
  }, [dismissAgentError, sessionId, stamp, setTaskSession, store]);

  const ownedByRecoveryCard = Boolean(
    composerOwner?.model && (!composerOwner.model.stamp || composerOwner.model.stamp === stamp),
  );
  if (
    !error ||
    dismissedStamp === stamp ||
    composerOwner?.bootstrapSetupError ||
    ownedByRecoveryCard
  ) {
    return null;
  }

  return (
    <div
      data-testid="last-agent-error-notice"
      className="mb-3 rounded-md border border-destructive/25 bg-destructive/10 text-destructive"
      role="alert"
    >
      <div className="flex items-start gap-2 px-3 py-2">
        <IconAlertCircle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
        <div className="min-w-0 flex-1">
          <div className="text-xs font-medium">{t("task:previousAgentError")}</div>
          <pre className="mt-1 max-h-40 overflow-y-auto whitespace-pre-wrap break-words text-[11px] leading-relaxed text-destructive/85">
            {error.message}
          </pre>
          {error.details && (
            <details className="mt-2 min-w-0 text-[11px]" data-testid="last-agent-error-details">
              <summary className="cursor-pointer font-medium">{t("task:technicalDetails")}</summary>
              <pre className="mt-1 max-h-40 overflow-y-auto whitespace-pre-wrap break-words leading-relaxed text-destructive/85">
                {error.details}
              </pre>
            </details>
          )}
          {error.remediationUrl && (
            <div className="mt-1">
              <RemediationLink url={error.remediationUrl} className="text-destructive/85" />
            </div>
          )}
        </div>
        <button
          type="button"
          className="inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded hover:bg-destructive/10 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
          aria-label={t("task:hidePreviousAgentError")}
          onClick={dismiss}
        >
          <IconX className="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      </div>
    </div>
  );
}
