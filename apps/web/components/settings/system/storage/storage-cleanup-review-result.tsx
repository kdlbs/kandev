import { Button } from "@kandev/ui/button";
import { Spinner } from "@kandev/ui/spinner";
import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { StorageBusyState } from "@/hooks/domains/system/use-storage-maintenance";
import { formatGigabytes } from "./storage-units";
import { StorageGoCacheResult } from "./storage-go-cache-result";
import {
  StorageRunTechnicalDetails,
  TemporaryArtifactRunResult,
} from "./storage-run-result-details";
import { storageGoCacheResultSummary } from "./storage-run-summary";
import type { StorageReviewOutcome } from "./storage-review-options";

const ACTION_BUTTON_CLASS =
  "h-7 min-h-7 max-md:h-11 max-md:min-h-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11";

function reviewOutcomeMessageKey(outcome: Exclude<StorageReviewOutcome, null>): string {
  switch (outcome) {
    case "succeeded":
      return "system:storageReviewSucceededOutcome";
    case "incomplete":
      return "system:storageReviewIncompleteOutcome";
    case "partial":
      return "system:storageReviewPartialOutcome";
    case "failed":
      return "system:storageReviewFailedOutcome";
    case "cancelled":
      return "system:storageHistoryCancelled";
    case "skipped_busy":
      return "system:storageOutcomeSkipped";
    case "unavailable":
      return "system:storageReviewUnavailableOutcome";
  }
}

export function ReviewOutcomeResult({
  outcome,
  result,
  message,
  settingsSnapshot,
  busyPolicyEnabled,
  headingRef,
}: {
  outcome: Exclude<StorageReviewOutcome, null>;
  result: Record<string, unknown> | null;
  message: string;
  settingsSnapshot?: unknown;
  busyPolicyEnabled: boolean;
  headingRef: React.RefObject<HTMLHeadingElement | null>;
}) {
  const { t } = useTranslation();
  const cleanup = result ? storageGoCacheResultSummary(result, message) : null;
  return (
    <div
      className="min-h-0 flex-1 space-y-3 overflow-y-auto p-4"
      data-testid="storage-review-result"
      data-status={outcome}
      aria-live="polite"
    >
      <h3 ref={headingRef} tabIndex={-1} className="text-sm font-semibold">
        {t("system:storageReviewResultTitle")}
      </h3>
      <p className="flex items-start gap-1.5 text-sm" data-testid="storage-review-outcome">
        {outcome === "failed" || outcome === "partial" || outcome === "incomplete" ? (
          <IconAlertTriangle className="mt-0.5 size-4 shrink-0 text-amber-600" aria-hidden="true" />
        ) : null}
        <span>{t(reviewOutcomeMessageKey(outcome))}</span>
      </p>
      {cleanup && cleanup.reclaimedBytes > 0 && (
        <p className="text-lg font-semibold" data-testid="storage-review-freed">
          {t("system:storageReviewFreedBytes", { size: formatGigabytes(cleanup.reclaimedBytes) })}
        </p>
      )}
      {result ? (
        <div className="space-y-2">
          <StorageGoCacheResult
            result={result}
            message={message}
            busyPolicyEnabled={busyPolicyEnabled}
            zeroComparison={null}
            showRemovedFact={false}
            showContinueHint={false}
          />
          <TemporaryArtifactRunResult result={result} />
          <StorageRunTechnicalDetails
            message={message}
            result={result}
            settingsSnapshot={settingsSnapshot}
          />
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">
          {t("system:storageReviewUnavailableOutcome")}
        </p>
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
        variant="destructive"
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
