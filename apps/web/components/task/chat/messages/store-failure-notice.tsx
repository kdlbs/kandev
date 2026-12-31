"use client";

import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconLoader2, IconPlayerPause } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useAppStore } from "@/components/state-provider";
import { useContinueTurnError } from "@/hooks/use-continue-turn-error";
import { useTaskTurnError } from "@/hooks/use-task-turn-error";
import { useTaskStatusSummary } from "@/hooks/domains/task/use-task-status-summary";
import { statusSummaryTurnError } from "@/lib/task-status-summary";
import { timelineMessages } from "@/lib/state/slices/session/timeline";
import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import type { Message } from "@/lib/types/http";
import type { ActionMeta } from "./action-message-details";
import { ActionButtons } from "./action-message-actions";
import { STORAGE_FAILURE_CODE } from "./interruption-recovery-feedback";

const TOUCH_TARGET_SIZING = controlSizingClassName(
  "standard",
  "max-md:min-h-12 [@media(pointer:coarse)]:min-h-12",
);

export type StoreFailureState = "retrying" | "stopped";

export function isStoreFailureRetryMetadata(metadata: ActionMeta | null | undefined): boolean {
  return metadata?.retrying === true && metadata.failure_code === STORAGE_FAILURE_CODE;
}

export function isStoreFailureStoppedMetadata(metadata: ActionMeta | null | undefined): boolean {
  return (
    metadata?.failure_code === STORAGE_FAILURE_CODE &&
    metadata.variant === "error" &&
    metadata.failure_scope === "turn" &&
    metadata.runtime_retained === true &&
    metadata.recovery_actions !== true
  );
}

export function storageFailureRowKind(metadata: ActionMeta | null | undefined) {
  if (isStoreFailureRetryMetadata(metadata)) return "retrying";
  if (isStoreFailureStoppedMetadata(metadata)) return "stopped";
  return null;
}

export function isStorageFailureRowMessage(message: Message): boolean {
  return (
    message.type === "status" &&
    storageFailureRowKind(message.metadata as ActionMeta | undefined) !== null
  );
}

function storageFailureRowFreshness(message: Message): bigint | null {
  return parseTurnTimestamp(message.updated_at ?? message.created_at ?? "");
}

export function latestStorageFailureRowId(
  messages: readonly Message[] | undefined,
): string | undefined {
  let latestId: string | undefined;
  let latestTime: bigint | null = null;
  let latestIndex = -1;
  (messages ?? []).forEach((message, index) => {
    if (!isStorageFailureRowMessage(message)) return;
    const time = storageFailureRowFreshness(message);
    const newer =
      latestId === undefined || (time !== null && (latestTime === null || time > latestTime));
    const sameTimeLater = time === latestTime && index > latestIndex;
    if (newer || sameTimeLater) {
      latestId = message.id;
      latestTime = time;
      latestIndex = index;
    }
  });
  return latestId;
}

function useIsLatestStorageFailureRow(
  sessionId: string | undefined,
  messageId: string | undefined,
): boolean {
  return useAppStore((state) => {
    if (!sessionId || !messageId) return true;
    const messages =
      timelineMessages(state.messages, sessionId) ?? state.messages.bySession[sessionId] ?? [];
    const latest = latestStorageFailureRowId(messages);
    return latest === undefined || latest === messageId;
  });
}

function storageFailureDiagnostic(metadata: ActionMeta, fallback: string | undefined): string {
  const providerMessage = metadata.provider_error?.message?.trim();
  if (providerMessage) return providerMessage;
  const errorOutput = metadata.error_output?.trim();
  if (errorOutput) return errorOutput;
  return fallback?.trim() ?? "";
}

export function storeFailureStoppedNotice({
  metadata,
  taskId,
  comment,
}: {
  metadata: ActionMeta | undefined;
  taskId?: string;
  comment: Message;
}) {
  if (!metadata || !isStoreFailureStoppedMetadata(metadata)) return null;
  return (
    <StoreFailureNotice
      state="stopped"
      metadata={metadata}
      taskId={taskId}
      sessionId={comment.session_id}
      messageId={comment.id}
      diagnosticFallback={comment.content}
    />
  );
}

export function StoreFailureNotice({
  state,
  metadata,
  taskId,
  sessionId,
  messageId,
  stamp,
  diagnosticFallback,
}: {
  state: StoreFailureState;
  metadata: ActionMeta;
  taskId?: string;
  sessionId?: string;
  messageId?: string;
  stamp?: string;
  diagnosticFallback?: string;
}) {
  const latest = useIsLatestStorageFailureRow(sessionId, messageId);
  if (!latest) return null;
  if (state === "retrying") {
    return <StoreFailureRetryingRow metadata={metadata} taskId={taskId} />;
  }
  return (
    <StoreFailureStoppedRow
      metadata={metadata}
      taskId={taskId}
      sessionId={sessionId}
      messageId={messageId}
      stamp={stamp}
      diagnosticFallback={diagnosticFallback}
    />
  );
}

function StoreFailureRetryingRow({ metadata, taskId }: { metadata: ActionMeta; taskId?: string }) {
  const { t } = useTranslation();
  // The row already reads as one quiet status, so Cancel drops its icon and takes the row's tone.
  const actions = (metadata.actions ?? []).map((action) => ({ ...action, icon: undefined }));
  return (
    <section
      data-testid="store-failure-notice"
      data-state="retrying"
      role="status"
      aria-live="polite"
      className="flex w-full min-w-0 items-center gap-2 rounded-md border border-amber-500/25 bg-amber-500/[0.06] px-2 py-1.5 sm:gap-3 sm:px-3"
    >
      <IconLoader2
        data-testid="store-failure-spinner"
        className="h-4 w-4 flex-shrink-0 animate-spin text-amber-500"
        aria-hidden="true"
      />
      <span className="min-w-0 flex-1 text-xs font-medium text-amber-600 wrap-anywhere dark:text-amber-400">
        {t("chat:storeFailureReconnecting")}
      </span>
      {actions.length > 0 && (
        <div className="shrink-0 [&_button]:text-amber-600 [&_button:hover]:bg-amber-500/10 [&_button:hover]:text-amber-600 dark:[&_button]:text-amber-400 dark:[&_button:hover]:bg-amber-500/10 dark:[&_button:hover]:text-amber-400">
          <ActionButtons
            actions={actions}
            taskId={taskId}
            compact
            labelOverride={t("common:cancel")}
          />
        </div>
      )}
    </section>
  );
}

function StoreFailureStoppedRow({
  metadata,
  taskId,
  sessionId,
  messageId,
  stamp,
  diagnosticFallback,
}: {
  metadata: ActionMeta;
  taskId?: string;
  sessionId?: string;
  messageId?: string;
  stamp?: string;
  diagnosticFallback?: string;
}) {
  const { t } = useTranslation();
  const [detailsOpen, setDetailsOpen] = useState(false);
  const [copyStatus, setCopyStatus] = useState<"copied" | "failed" | null>(null);
  const diagnostic = storageFailureDiagnostic(metadata, diagnosticFallback);
  const summary = useTaskStatusSummary(taskId ?? null, undefined);
  const turnError = statusSummaryTurnError(summary);
  const derivedStamp =
    turnError && turnError.message_id === messageId && turnError.session_id === sessionId
      ? turnError.stamp
      : undefined;
  const effectiveStamp = stamp ?? derivedStamp;
  const { available, pending, outcome, continueTurn } = useContinueTurnError({
    taskId,
    sessionId,
    stamp: effectiveStamp,
  });
  const { dismiss, pendingStamp } = useTaskTurnError();
  const dismissing = Boolean(effectiveStamp && pendingStamp === effectiveStamp);
  const busy = pending || dismissing;
  const detailsId = messageId ? `store-failure-details-${messageId}` : undefined;
  const copy = useCallback(async () => {
    if (!diagnostic) return;
    setCopyStatus((await copyToClipboard(diagnostic)) ? "copied" : "failed");
  }, [diagnostic]);
  return (
    <section
      data-testid="store-failure-notice"
      data-state="stopped"
      className="w-full min-w-0 rounded-md border border-amber-500/25 bg-amber-500/[0.06] px-2 py-1.5 sm:px-3"
    >
      <StoreFailureStoppedHeader
        detailsOpen={detailsOpen}
        detailsId={detailsId}
        onToggleDetails={() => setDetailsOpen((value) => !value)}
        available={available}
        busy={busy}
        onContinue={() => void continueTurn()}
      />
      {outcome === "failed" && (
        <p
          role="alert"
          data-testid="store-failure-continue-error"
          className="mt-1 text-xs text-destructive wrap-anywhere"
        >
          {t("task:failedToContinueTurnError")}
        </p>
      )}
      {detailsOpen && (
        <StoreFailureStoppedDetails
          detailsId={detailsId}
          diagnostic={diagnostic}
          canDismiss={Boolean(effectiveStamp && taskId)}
          busy={busy}
          copyStatus={copyStatus}
          onCopy={() => void copy()}
          onDismiss={() => void dismiss(taskId!, effectiveStamp!)}
        />
      )}
    </section>
  );
}

function StoreFailureStoppedHeader({
  detailsOpen,
  detailsId,
  onToggleDetails,
  available,
  busy,
  onContinue,
}: {
  detailsOpen: boolean;
  detailsId?: string;
  onToggleDetails: () => void;
  available: boolean;
  busy: boolean;
  onContinue: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
      <IconPlayerPause
        data-testid="store-failure-paused-icon"
        className="h-4 w-4 flex-shrink-0 text-amber-500"
        aria-hidden="true"
      />
      <span
        data-testid="store-failure-paused-message"
        className="min-w-0 flex-1 text-xs font-medium text-amber-600 wrap-anywhere dark:text-amber-400"
      >
        {t("chat:storeFailurePaused")}
      </span>
      <div className="flex min-w-0 flex-wrap items-center gap-1 sm:shrink-0">
        <button
          type="button"
          data-testid="store-failure-details-toggle"
          aria-expanded={detailsOpen}
          aria-controls={detailsOpen ? detailsId : undefined}
          onClick={onToggleDetails}
          className="inline-flex h-6 min-h-6 shrink-0 cursor-pointer items-center gap-1 rounded px-1 text-xs text-amber-600 hover:bg-amber-500/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring max-md:h-auto max-md:min-h-11 [@media(pointer:coarse)]:h-auto [@media(pointer:coarse)]:min-h-11 dark:text-amber-400"
        >
          {t("task:details")}
          <IconChevronDown
            className={`h-3.5 w-3.5 transition-transform ${detailsOpen ? "rotate-180" : ""}`}
            aria-hidden="true"
          />
        </button>
        {available && (
          <Button
            variant="outline"
            size="default"
            disabled={busy}
            onClick={onContinue}
            data-testid="store-failure-continue-button"
            className={`whitespace-normal break-words border-amber-500/40 bg-amber-500/15 text-amber-700 hover:bg-amber-500/25 hover:text-amber-700 dark:bg-amber-500/15 dark:text-amber-400 dark:hover:bg-amber-500/25 dark:hover:text-amber-400 ${TOUCH_TARGET_SIZING}`}
          >
            {t("common:continue")}
          </Button>
        )}
      </div>
    </div>
  );
}

function StoreFailureStoppedDetails({
  detailsId,
  diagnostic,
  canDismiss,
  busy,
  copyStatus,
  onCopy,
  onDismiss,
}: {
  detailsId?: string;
  diagnostic: string;
  canDismiss: boolean;
  busy: boolean;
  copyStatus: "copied" | "failed" | null;
  onCopy: () => void;
  onDismiss: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div data-testid="store-failure-details" id={detailsId} className="mt-2 min-w-0">
      <pre
        data-testid="store-failure-diagnostic"
        className="w-full min-w-0 whitespace-pre-wrap wrap-anywhere rounded bg-muted/50 p-2 font-mono text-[11px] leading-relaxed"
      >
        {diagnostic}
      </pre>
      <div className="mt-2 flex min-w-0 flex-wrap items-center gap-2">
        <Button
          type="button"
          variant="outline"
          size="default"
          disabled={!diagnostic}
          onClick={onCopy}
          data-testid="store-failure-copy-button"
          className={TOUCH_TARGET_SIZING}
        >
          {t("task:copy")}
        </Button>
        {canDismiss && (
          <Button
            type="button"
            variant="outline"
            size="default"
            disabled={busy}
            onClick={onDismiss}
            data-testid="store-failure-dismiss-button"
            className={TOUCH_TARGET_SIZING}
          >
            {t("task:dismiss")}
          </Button>
        )}
        <span role="status" aria-live="polite" className="text-xs text-muted-foreground">
          {copyStatus === "copied" ? t("task:recoveryDetailsCopied") : null}
          {copyStatus === "failed" ? t("task:recoveryDetailsCopyFailed") : null}
        </span>
      </div>
    </div>
  );
}
