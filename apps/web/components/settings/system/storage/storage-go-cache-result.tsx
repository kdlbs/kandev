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
  policy_changed: "system:storageHistoryPolicyChanged",
  cancelled: "system:storageHistoryCancelled",
  other: "system:storageHistoryOtherError",
  unknown: "system:storageHistoryUnknownError",
};

const FAILURE_CATEGORIES: ReadonlySet<StorageHistoryIssueCategory> = new Set([
  "unreadable",
  "delete_failed",
  "other",
  "unknown",
]);

type GoCacheOutcome = NonNullable<ReturnType<typeof storageGoCacheResultSummary>>;

export function StorageGoCacheResult({
  result,
  message,
  busyPolicyEnabled,
  zeroComparison,
  testId = "storage-go-cache-result",
}: {
  result: Record<string, unknown>;
  message?: string;
  busyPolicyEnabled: boolean;
  zeroComparison?: StorageGoCacheZeroComparison | null;
  testId?: string;
}) {
  const { t } = useTranslation();
  const cleanup = storageGoCacheResultSummary(result, message);
  if (!cleanup) return null;
  return (
    <div className="min-w-0 space-y-2 text-sm" data-testid={testId}>
      <PrimaryGoCacheFacts cleanup={cleanup} />
      {zeroComparison && (
        <div className="text-muted-foreground" data-testid="storage-go-cache-measured-trigger">
          {t("system:storageGoCacheMeasuredTrigger", {
            size: formatGigabytes(zeroComparison.bytesBefore),
            trigger: formatGigabytes(zeroComparison.triggerBytes),
          })}
        </div>
      )}
      {cleanup.canContinue && (
        <div data-testid="storage-go-cache-can-continue">
          {t("system:storageGoCacheCanContinue")}
        </div>
      )}
      <GoCacheExplanations cleanup={cleanup} />
      <GoCacheKeptFacts cleanup={cleanup} />
      {busyPolicyEnabled && <div>{t("system:storageGoCacheBusyPolicySnapshot")}</div>}
    </div>
  );
}

/** Go-cache lines of the review result, which states the freed size itself. */
export function StorageGoCacheReviewFacts({
  cleanup,
  triggerBytes,
}: {
  cleanup: GoCacheOutcome;
  triggerBytes: number | null;
}) {
  return (
    <div className="min-w-0 space-y-1 text-sm" data-testid="storage-go-cache-result">
      <GoCacheExplanations cleanup={cleanup} />
      <ReviewRemaining cleanup={cleanup} triggerBytes={triggerBytes} />
      <GoCacheKeptFacts cleanup={cleanup} />
    </div>
  );
}

function ReviewRemaining({
  cleanup,
  triggerBytes,
}: {
  cleanup: GoCacheOutcome;
  triggerBytes: number | null;
}) {
  const { t } = useTranslation();
  if (cleanup.skipped) return null;
  if (cleanup.bytesAfter === null) {
    // Nothing removed and nothing measured leaves no size worth stating.
    if (cleanup.reclaimedBytes === 0) return null;
    return (
      <div className="text-muted-foreground" data-testid="storage-go-cache-remaining">
        {t("system:storageGoCacheRemainingUnknownFact")}
      </div>
    );
  }
  return (
    <div className="text-muted-foreground" data-testid="storage-go-cache-remaining">
      {t("system:storageReviewGoRemaining", { size: formatGigabytes(cleanup.bytesAfter) })}
      {triggerBytes !== null &&
        ` ${t("system:storageReviewGoTrigger", { size: formatGigabytes(triggerBytes) })}`}
    </div>
  );
}

function PrimaryGoCacheFacts({ cleanup }: { cleanup: GoCacheOutcome }) {
  const { t } = useTranslation();
  if (cleanup.skipped) return <div>{t("system:storageGoCacheSkippedResult")}</div>;
  return (
    <div className="flex flex-col gap-1 sm:flex-row sm:flex-wrap sm:gap-x-6">
      <div data-testid="storage-go-cache-removed">
        {t("system:storageGoCacheRemovedFact", { size: formatGigabytes(cleanup.reclaimedBytes) })}
      </div>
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

function GoCacheKeptFacts({ cleanup }: { cleanup: GoCacheOutcome }) {
  const { t } = useTranslation();
  return (
    <>
      {cleanup.canContinueKnown && !cleanup.canContinue && (
        <div className="text-muted-foreground" data-testid="storage-go-cache-no-continue">
          {t("system:storageGoCacheNoMoreToClean")}
        </div>
      )}
      {cleanup.skippedChangedCount > 0 && (
        <div className="text-muted-foreground" data-testid="storage-go-cache-changed-count">
          {t("system:storageGoCacheChangedFiles", { count: cleanup.skippedChangedCount })}
        </div>
      )}
      {cleanup.hotProtected && (
        <div className="text-muted-foreground" data-testid="storage-go-cache-hot-protected">
          {t("system:storageGoCacheHotProtected")}
        </div>
      )}
    </>
  );
}

/** The kept-file facts already say this, with a count or a cause. */
function statedByKeptFacts(cleanup: GoCacheOutcome, category: StorageHistoryIssueCategory) {
  if (category === "entries_changed") return cleanup.skippedChangedCount > 0;
  return category === "entries_preserved" && cleanup.hotProtected;
}

function GoCacheExplanations({ cleanup }: { cleanup: GoCacheOutcome }) {
  const { t } = useTranslation();
  const categories = cleanup.issueCategories.filter(
    (category) => !statedByKeptFacts(cleanup, category),
  );
  return (
    <>
      {categories.map((category) => (
        <div
          className={FAILURE_CATEGORIES.has(category) ? "text-amber-600" : undefined}
          key={category}
          data-testid="storage-go-cache-explanation"
        >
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
