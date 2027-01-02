import { Button } from "@kandev/ui/button";
import { Spinner } from "@kandev/ui/spinner";
import { useTranslation } from "react-i18next";
import type { StorageBusyState } from "@/hooks/domains/system/use-storage-maintenance";
import { formatNumber } from "@/lib/i18n/formats";
import { formatGigabytes } from "./storage-units";
import { StorageGoCacheReviewFacts } from "./storage-go-cache-result";
import {
  StorageRunTechnicalDetails,
  TemporaryArtifactRunResult,
  hasTemporaryArtifactResult,
} from "./storage-run-result-details";
import { storageFreedBytes, storageGoCacheResultSummary } from "./storage-run-summary";
import type { StorageReviewOutcome } from "./storage-review-options";

const ACTION_BUTTON_CLASS =
  "h-7 min-h-7 max-md:h-11 max-md:min-h-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11";

const PROVIDER_LABEL_KEYS: Readonly<Record<string, string>> = {
  workspaces: "system:storageOrphanWorkspaces",
  workspace_dependencies: "system:storageWorkspaceDependencies",
  kandev_containers: "system:storageKandevContainers",
  docker_build_cache: "system:storageDockerBuildCache",
  docker_unused_images: "system:storageUnusedDockerImages",
  quarantine: "system:storageQuarantine",
  archived_managed_branches: "system:storageArchivedManagedBranches",
  prompt_attachments: "system:storagePromptAttachments",
};

const COUNT_LABEL_KEYS: Readonly<Record<string, string>> = {
  removed: "system:storageReviewCountRemoved",
  deleted: "system:storageReviewCountDeleted",
  quarantined: "system:storageReviewCountQuarantined",
  kept: "system:storageReviewCountKept",
  failed: "system:storageReviewCountFailed",
};

type ProviderResultFact = {
  name: string;
  bytes: number | null;
  quarantined: boolean;
  counts: Array<{ label: string; value: number }>;
};

function recordValue(value: unknown): Record<string, unknown> | null {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : null;
}

function otherProviderResultFacts(result: Record<string, unknown>): ProviderResultFact[] {
  const outer = recordValue(result.result) ?? result;
  return Object.entries(outer)
    .filter(
      ([name]) =>
        ![
          "go_cache",
          "temporary_artifacts",
          "skipped_providers",
          "busy_resources",
          "run_id",
          "state",
        ].includes(name),
    )
    .flatMap(([name, value]) => {
      const provider = recordValue(value);
      const cleanup = recordValue(provider?.result) ?? provider;
      if (!cleanup) return [];
      const byteFields =
        name === "workspaces"
          ? ["quarantined_bytes", "reclaimed_bytes"]
          : ["reclaimed_bytes", "quarantined_bytes", "deleted_bytes", "bytes_reclaimed"];
      const bytes = byteFields
        .map((field) => cleanup[field])
        .find(
          (candidate) =>
            typeof candidate === "number" && Number.isFinite(candidate) && candidate >= 0,
        );
      const counts = Object.entries(COUNT_LABEL_KEYS).flatMap(([field, label]) => {
        const candidate = cleanup[field];
        return typeof candidate === "number" && Number.isFinite(candidate) && candidate >= 0
          ? [{ label, value: candidate }]
          : [];
      });
      if (bytes === undefined && counts.length === 0) return [];
      return [
        {
          name,
          bytes: typeof bytes === "number" ? bytes : null,
          quarantined: name === "workspaces",
          counts,
        },
      ];
    });
}

function OtherProviderReviewResults({ result }: { result: Record<string, unknown> }) {
  const { t } = useTranslation();
  const facts = otherProviderResultFacts(result);
  if (facts.length === 0) return null;
  return (
    <div className="space-y-1 text-sm" data-testid="storage-review-provider-results">
      {facts.map((fact) => {
        const provider = t(PROVIDER_LABEL_KEYS[fact.name] ?? fact.name, {
          defaultValue: fact.name,
        });
        return (
          <div key={fact.name} data-testid={`storage-review-provider-result-${fact.name}`}>
            {fact.bytes !== null && !fact.quarantined && (
              <p>
                {t("system:storageReviewProviderFreedBytes", {
                  provider,
                  size: formatGigabytes(fact.bytes),
                })}
              </p>
            )}
            {fact.bytes !== null && fact.quarantined && (
              <>
                <p>
                  {t("system:storageReviewProviderQuarantinedBytes", {
                    provider,
                    size: formatGigabytes(fact.bytes),
                  })}
                </p>
                <p className="text-muted-foreground">
                  {t("system:storageTemporaryArtifactsFreedAfterDelete")}
                </p>
              </>
            )}
            {fact.counts.length > 0 && (
              <p>
                {t("system:storageReviewProviderCounts", {
                  provider,
                  facts: fact.counts
                    .map(({ label, value }) => t(label, { value: formatNumber(value) }))
                    .join(", "),
                })}
              </p>
            )}
          </div>
        );
      })}
    </div>
  );
}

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
  const cleanup = result ? storageGoCacheResultSummary(result, message) : null;
  const freedBytes = result ? storageFreedBytes(result) : 0;
  const hasOtherProviderResults =
    result !== null &&
    (otherProviderResultFacts(result).length > 0 || hasTemporaryArtifactResult(result));
  const showZeroFreed =
    cleanup?.reclaimedBytes === 0 &&
    freedBytes === 0 &&
    !hasOtherProviderResults &&
    !cleanup.skipped &&
    (outcome === "succeeded" || outcome === "incomplete");
  return (
    <div
      className="min-h-0 flex-1 space-y-2 overflow-y-auto p-4"
      data-testid="storage-review-result"
      data-status={outcome}
      aria-live="polite"
    >
      <ReviewOutcomeDetails
        outcome={outcome}
        result={result}
        message={message}
        settingsSnapshot={settingsSnapshot}
        busyPolicyEnabled={busyPolicyEnabled}
        canContinue={canContinue}
        cleanup={cleanup}
        freedBytes={freedBytes}
        showZeroFreed={showZeroFreed}
      />
    </div>
  );
}

function ReviewOutcomeDetails({
  outcome,
  result,
  message,
  settingsSnapshot,
  busyPolicyEnabled,
  canContinue,
  cleanup,
  freedBytes,
  showZeroFreed,
}: {
  outcome: Exclude<StorageReviewOutcome, null>;
  result: Record<string, unknown> | null;
  message: string;
  settingsSnapshot?: unknown;
  busyPolicyEnabled: boolean;
  canContinue: boolean;
  cleanup: ReturnType<typeof storageGoCacheResultSummary> | null;
  freedBytes: number;
  showZeroFreed: boolean;
}) {
  const { t } = useTranslation();
  return (
    <>
      {(freedBytes > 0 || showZeroFreed) && (
        <p className="text-lg font-semibold" data-testid="storage-review-freed">
          {t("system:storageReviewFreedBytes", { size: formatGigabytes(freedBytes) })}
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
      {outcome === "failed" && !result && message && (
        <p
          className="break-words text-sm text-destructive"
          data-testid="storage-review-failure-message"
        >
          {message}
        </p>
      )}
      {busyPolicyEnabled && (
        <p className="text-sm text-muted-foreground">
          {t("system:storageGoCacheBusyPolicySnapshot")}
        </p>
      )}
      {result && <TemporaryArtifactRunResult result={result} />}
      {result && <OtherProviderReviewResults result={result} />}
      {(result || message) && (
        <StorageRunTechnicalDetails
          message={message}
          result={result ?? {}}
          settingsSnapshot={settingsSnapshot}
        />
      )}
    </>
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
