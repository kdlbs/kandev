import { useTranslation } from "react-i18next";
import {
  storageGoCacheResultSummary,
  type StorageGoCacheZeroComparison,
  type StorageHistoryIssueCategory,
} from "./storage-run-summary";
import { formatGigabytes } from "./storage-units";

const ISSUE_EXPLANATION_KEYS: Record<StorageHistoryIssueCategory, string> = {
  entries_changed: "system:storageHistoryEntriesChanged",
  entries_preserved: "system:storageHistoryEntriesPreserved",
  unreadable: "system:storageHistoryUnreadable",
  delete_failed: "system:storageHistoryDeleteFailed",
  boundary_preserved: "system:storageHistoryBoundaryPreserved",
  entry_limit: "system:storageHistoryEntryLimit",
  deadline: "system:storageHistoryDeadline",
  cancelled: "system:storageHistoryCancelled",
  other: "system:storageHistoryOtherError",
  unknown: "system:storageHistoryUnknownError",
};

export function StorageGoCacheResult({
  result,
  message,
  busyPolicyEnabled,
  zeroComparison,
  showRemovedFact = true,
  showContinueHint = true,
  testId = "storage-go-cache-result",
}: {
  result: Record<string, unknown>;
  message?: string;
  busyPolicyEnabled: boolean;
  zeroComparison?: StorageGoCacheZeroComparison | null;
  showRemovedFact?: boolean;
  showContinueHint?: boolean;
  testId?: string;
}) {
  const cleanup = storageGoCacheResultSummary(result, message);
  if (!cleanup) return null;
  return (
    <div className="min-w-0 space-y-2 text-sm" data-testid={testId}>
      <PrimaryGoCacheFacts cleanup={cleanup} showRemovedFact={showRemovedFact} />
      <AdditionalGoCacheFacts
        cleanup={cleanup}
        zeroComparison={zeroComparison}
        busyPolicyEnabled={busyPolicyEnabled}
        showContinueHint={showContinueHint}
      />
      <GoCacheExplanations cleanup={cleanup} />
    </div>
  );
}

function PrimaryGoCacheFacts({
  cleanup,
  showRemovedFact,
}: {
  cleanup: NonNullable<ReturnType<typeof storageGoCacheResultSummary>>;
  showRemovedFact: boolean;
}) {
  const { t } = useTranslation();
  if (cleanup.skipped) return <div>{t("system:storageGoCacheSkippedResult")}</div>;
  return (
    <div className="flex flex-col gap-1 sm:flex-row sm:flex-wrap sm:gap-x-6">
      {showRemovedFact && (
        <div data-testid="storage-go-cache-removed">
          {t("system:storageGoCacheRemovedFact", {
            size: formatGigabytes(cleanup.reclaimedBytes),
          })}
        </div>
      )}
      <div className="text-muted-foreground" data-testid="storage-go-cache-remaining">
        {cleanup.bytesAfter === null
          ? t("system:storageGoCacheRemainingUnknownFact")
          : t("system:storageGoCacheRemainingFact", {
              size: formatGigabytes(cleanup.bytesAfter),
            })}
      </div>
    </div>
  );
}

function AdditionalGoCacheFacts({
  cleanup,
  zeroComparison,
  busyPolicyEnabled,
  showContinueHint,
}: {
  cleanup: NonNullable<ReturnType<typeof storageGoCacheResultSummary>>;
  zeroComparison?: StorageGoCacheZeroComparison | null;
  busyPolicyEnabled: boolean;
  showContinueHint: boolean;
}) {
  const { t } = useTranslation();
  return (
    <>
      {zeroComparison && (
        <div className="text-muted-foreground" data-testid="storage-go-cache-measured-trigger">
          {t("system:storageGoCacheMeasuredTrigger", {
            size: formatGigabytes(zeroComparison.bytesBefore),
            trigger: formatGigabytes(zeroComparison.triggerBytes),
          })}
        </div>
      )}
      {busyPolicyEnabled && <div>{t("system:storageGoCacheBusyPolicySnapshot")}</div>}
      {cleanup.canContinue && showContinueHint && (
        <div data-testid="storage-go-cache-can-continue">
          {t("system:storageGoCacheCanContinue")}
        </div>
      )}
      {cleanup.canContinueKnown && !cleanup.canContinue && (
        <div data-testid="storage-go-cache-no-continue">
          {t("system:storageGoCacheNoMoreToClean")}
        </div>
      )}
      {cleanup.skippedChangedCount > 0 && (
        <div data-testid="storage-go-cache-changed-count">
          {t("system:storageGoCacheChangedFiles", { count: cleanup.skippedChangedCount })}
        </div>
      )}
      {cleanup.hotProtected && (
        <div data-testid="storage-go-cache-hot-protected">
          {t("system:storageGoCacheHotProtected")}
        </div>
      )}
    </>
  );
}

function GoCacheExplanations({
  cleanup,
}: {
  cleanup: NonNullable<ReturnType<typeof storageGoCacheResultSummary>>;
}) {
  const { t } = useTranslation();
  return (
    <>
      {cleanup.issueCategories.map((category) => (
        <div className="text-amber-600" key={category} data-testid="storage-go-cache-explanation">
          {t(ISSUE_EXPLANATION_KEYS[category])}
        </div>
      ))}
      {cleanup.partial && cleanup.issueCategories.length === 0 && (
        <div className="text-amber-600" data-testid="storage-go-cache-partial-explanation">
          {t("system:storageGoCachePartialResult")}
        </div>
      )}
      {cleanup.otherProvidersSkipped && (
        <div className="text-amber-600">{t("system:storageOtherCleanupSkippedBusy")}</div>
      )}
    </>
  );
}
