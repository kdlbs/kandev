import { Button } from "@kandev/ui/button";
import { Spinner } from "@kandev/ui/spinner";
import { useTranslation } from "react-i18next";
import type { StorageBusyState } from "@/hooks/domains/system/use-storage-maintenance";
import { formatGigabytes } from "./storage-units";
import { StorageGoCacheReviewFacts } from "./storage-go-cache-result";
import {
  StorageRunTechnicalDetails,
  TemporaryArtifactRunResult,
} from "./storage-run-result-details";
import { storageGoCacheResultSummary } from "./storage-run-summary";
import type { StorageReviewOutcome } from "./storage-review-options";

const ACTION_BUTTON_CLASS =
  "h-7 min-h-7 max-md:h-11 max-md:min-h-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11";

function reviewOutcomeMessageKey(
  outcome: Exclude<StorageReviewOutcome, null>,
  hasResult: boolean,
  canContinue: boolean,
): string {
  switch (outcome) {
    case "succeeded":
      return "system:storageReviewSucceededOutcome";
    case "incomplete":
      return canContinue
        ? "system:storageReviewIncompleteOutcome"
        : "system:storageReviewNotFinishedOutcome";
    case "partial":
      return "system:storageReviewPartialOutcome";
    case "failed":
      return hasResult ? "system:storageReviewNothingRemoved" : "system:storageReviewFailedOutcome";
    case "cancelled":
      return "system:storageHistoryCancelled";
    case "skipped_busy":
      return "system:storageOutcomeSkipped";
    case "unavailable":
      return "system:storageReviewUnavailableOutcome";
  }
}

function snapshotTriggerBytes(settingsSnapshot: unknown): number | null {
  const maxBytes = (settingsSnapshot as { go_cache?: { max_bytes?: unknown } } | undefined)
    ?.go_cache?.max_bytes;
  return typeof maxBytes === "number" && Number.isFinite(maxBytes) && maxBytes > 0
    ? maxBytes
    : null;
}

export function ReviewOutcomeResult({
  outcome,
  result,
  message,
  settingsSnapshot,
  busyPolicyEnabled,
  canContinue,
}: {
  outcome: Exclude<StorageReviewOutcome, null>;
  result: Record<string, unknown> | null;
  message: string;
  settingsSnapshot?: unknown;
  busyPolicyEnabled: boolean;
  canContinue: boolean;
}) {
  const { t } = useTranslation();
  const cleanup = result ? storageGoCacheResultSummary(result, message) : null;
  return (
    <div
      className="min-h-0 flex-1 space-y-2 overflow-y-auto p-4"
      data-testid="storage-review-result"
      data-status={outcome}
      aria-live="polite"
    >
      {cleanup && cleanup.reclaimedBytes > 0 && (
        <p className="text-lg font-semibold" data-testid="storage-review-freed">
          {t("system:storageReviewFreedBytes", { size: formatGigabytes(cleanup.reclaimedBytes) })}
        </p>
      )}
      <div className="space-y-1">
        <p
          className={outcome === "failed" ? "text-sm font-medium text-destructive" : "text-sm"}
          data-testid="storage-review-outcome"
        >
          {t(reviewOutcomeMessageKey(outcome, result !== null, canContinue))}
        </p>
        {cleanup && (
          <StorageGoCacheReviewFacts
            cleanup={cleanup}
            triggerBytes={snapshotTriggerBytes(settingsSnapshot)}
          />
        )}
      </div>
      {busyPolicyEnabled && (
        <p className="text-sm text-muted-foreground">
          {t("system:storageGoCacheBusyPolicySnapshot")}
        </p>
      )}
      {result && <TemporaryArtifactRunResult result={result} />}
      {(result || message) && (
        <StorageRunTechnicalDetails
          message={message}
          result={result ?? {}}
          settingsSnapshot={settingsSnapshot}
        />
      )}
    </div>
  );
}

type ReviewFooterActionsProps = {
  outcome: StorageReviewOutcome;
  outcomeCanContinue: boolean;
  pending: boolean;
  submitDisabled: boolean;
  canForce: boolean;
  busy: StorageBusyState | null;
  onClose: () => void;
  onViewHistory: () => void;
  onCancel: () => void;
  onForceConfirm: () => void;
  onContinue?: () => void;
  onConfirm: () => void;
};

export function ReviewFooterActions(props: ReviewFooterActionsProps) {
  return props.outcome ? (
    <ReviewOutcomeFooterActions
      outcome={props.outcome}
      outcomeCanContinue={props.outcomeCanContinue}
      onClose={props.onClose}
      onViewHistory={props.onViewHistory}
      onContinue={props.onContinue}
    />
  ) : (
    <ReviewPendingFooterActions
      pending={props.pending}
      submitDisabled={props.submitDisabled}
      canForce={props.canForce}
      busy={props.busy}
      onCancel={props.onCancel}
      onForceConfirm={props.onForceConfirm}
      onConfirm={props.onConfirm}
    />
  );
}

function ReviewOutcomeFooterActions({
  outcome,
  outcomeCanContinue,
  onClose,
  onViewHistory,
  onContinue,
}: Pick<
  ReviewFooterActionsProps,
  "outcome" | "outcomeCanContinue" | "onClose" | "onViewHistory" | "onContinue"
>) {
  const { t } = useTranslation();
  const historyFirst = outcome === "succeeded" || (outcome === "incomplete" && outcomeCanContinue);
  const historyButton = (
    <Button
      type="button"
      variant="outline"
      className={ACTION_BUTTON_CLASS}
      onClick={onViewHistory}
      data-testid="storage-review-view-history"
    >
      {t("system:storageReviewViewHistory")}
    </Button>
  );
  const closeButton = (
    <Button
      type="button"
      variant="outline"
      className={ACTION_BUTTON_CLASS}
      onClick={onClose}
      data-testid="storage-review-close"
    >
      {t("system:storageReviewClose")}
    </Button>
  );
  const continueButton =
    outcome === "incomplete" && outcomeCanContinue ? (
      <Button
        type="button"
        className={ACTION_BUTTON_CLASS}
        onClick={onContinue}
        data-testid="storage-review-continue"
      >
        {t("system:storageReviewContinue")}
      </Button>
    ) : null;
  return (
    <div className="flex min-w-0 justify-end gap-2">
      {historyFirst ? historyButton : closeButton}
      {historyFirst ? closeButton : historyButton}
      {continueButton}
    </div>
  );
}

function ReviewPendingFooterActions({
  pending,
  submitDisabled,
  canForce,
  busy,
  onCancel,
  onForceConfirm,
  onConfirm,
}: Pick<
  ReviewFooterActionsProps,
  "pending" | "submitDisabled" | "canForce" | "busy" | "onCancel" | "onForceConfirm" | "onConfirm"
>) {
  const { t } = useTranslation();
  return (
    <div className="flex min-w-0 justify-end gap-2">
      <Button
        type="button"
        variant="outline"
        className={ACTION_BUTTON_CLASS}
        onClick={onCancel}
        data-testid="storage-review-cancel"
      >
        {t("common:cancel")}
      </Button>
      {busy && canForce && (
        <Button
          type="button"
          variant="destructive"
          className={ACTION_BUTTON_CLASS}
          onClick={onForceConfirm}
          data-testid="storage-review-run-anyway"
        >
          {t("system:storageRunAnyway")}
        </Button>
      )}
      {!busy && (
        <>
          <Button
            type="button"
            variant="destructive"
            disabled={submitDisabled}
            className={ACTION_BUTTON_CLASS}
            onClick={onConfirm}
            data-testid="storage-review-confirm"
          >
            {pending && <Spinner className="size-4" aria-hidden="true" />}
            {t("system:storageReviewConfirm")}
          </Button>
          {pending && (
            <span role="status" className="sr-only">
              {t("system:storageCleaning")}
            </span>
          )}
        </>
      )}
    </div>
  );
}
