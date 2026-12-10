import { useTranslation } from "react-i18next";
import {
  ARCHIVED_DATA_TARGETS,
  type ArchivedDataOperation,
  type ArchivedDataPolicy,
  type ArchivedDataRetentionStatus,
  type ArchivedDataTargetName,
  type ArchivedDataTargetResult,
} from "@/lib/types/archived-data-retention";
import { formatBytes } from "@/lib/utils/format-bytes";
import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";
import { RetentionSkippedItems, retentionDate, skippedTotal } from "./retention-shared";
import { archivedTargetCopy } from "./archived-data-retention-fields";

const dayMilliseconds = 24 * 60 * 60 * 1000;

// Every target is reported on its own, so one target's effect is never read as
// another's. An analysis reduces nothing: its bytes are an estimate.
function IncludedTargetResult({
  name,
  operation,
  result,
  estimate,
}: {
  name: ArchivedDataTargetName;
  operation: ArchivedDataOperation;
  result: ArchivedDataTargetResult;
  estimate: boolean;
}) {
  const { t } = useTranslation();
  const skipped = skippedTotal(result.skipped);
  const complete = result.complete ?? operation.state === "succeeded";
  const summary = estimate
    ? t("system:archivedData.targetEstimated", {
        count: result.eligible,
        size: formatBytes(result.bytes),
      })
    : t("system:archivedData.targetRemoved", {
        count: result.reduced,
        size: formatBytes(result.bytes),
      });
  return (
    <div className="space-y-0.5">
      {!complete && <p className="text-sm">{t("system:archivedData.targetIncomplete")}</p>}
      {result.rows === 0 && complete ? (
        <p className="text-sm">{t("system:archivedData.targetEmpty")}</p>
      ) : (
        <p className="text-sm">{summary}</p>
      )}
      <p className="text-xs text-muted-foreground">
        {t("system:archivedData.targetScanned", {
          rows: result.rows,
          eligible: result.eligible,
          before: formatBytes(result.total_bytes),
        })}{" "}
        {t("system:archivedData.targetCutoff", {
          cutoff: retentionDate(operation.cutoffs?.[name]),
        })}
      </p>
      {result.oversized > 0 && (
        <p className="text-xs text-muted-foreground">
          {t("system:archivedData.targetOversized", { count: result.oversized })}
        </p>
      )}
      {skipped > 0 && (
        <>
          <p className="text-xs text-muted-foreground">
            {t("system:archivedData.skipped", { count: skipped })}
          </p>
          <RetentionSkippedItems
            skipped={result.skipped}
            labelKey="system:archivedData.skipReason"
          />
        </>
      )}
    </div>
  );
}

function TargetResult({
  name,
  operation,
}: {
  name: ArchivedDataTargetName;
  operation: ArchivedDataOperation;
}) {
  const { t } = useTranslation();
  const result = operation.results?.[name];
  const included = operation.targets?.includes(name);
  return (
    <div className="space-y-0.5" data-testid={`archived-data-result-${name}`}>
      <p className="text-sm font-medium">{t(archivedTargetCopy[name].label)}</p>
      {!included || !result ? (
        <p className="text-xs text-muted-foreground">{t("system:archivedData.targetOff")}</p>
      ) : (
        <IncludedTargetResult
          name={name}
          operation={operation}
          result={result}
          estimate={operation.kind === "analysis"}
        />
      )}
    </div>
  );
}

function OperationResult({ operation }: { operation: ArchivedDataOperation }) {
  const { t } = useTranslation();
  if (operation.kind === "backup")
    return <p className="text-sm">{t("system:archivedData.preparing")}</p>;
  return (
    <div className="space-y-2 break-words text-sm">
      <p className="text-xs text-muted-foreground">
        {t(`system:archivedData.${operation.kind}`)}: {t(`system:archivedData.${operation.state}`)}
        {operation.finished_at && <> · {retentionDate(operation.finished_at)}</>}
      </p>
      {ARCHIVED_DATA_TARGETS.map((name) => (
        <TargetResult key={name} name={name} operation={operation} />
      ))}
      <details className="text-xs text-muted-foreground">
        <summary className="cursor-pointer py-2 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11">
          {t(
            operation.kind === "analysis"
              ? "system:archivedData.analysisDetails"
              : "system:archivedData.runDetails",
          )}
        </summary>
        <p className="text-xs text-muted-foreground">
          {t("system:archivedData.windowStart", {
            start: retentionDate(operation.started_at),
            end: retentionDate(operation.finished_at) || t("system:archivedData.running"),
          })}
        </p>
      </details>
      {operation.state === "partial" && <p>{t("system:archivedData.partialHelp")}</p>}
      {operation.error && (
        <p className="text-destructive">{t("system:archivedData.operationFailed")}</p>
      )}
    </div>
  );
}

// An estimate is stale once a day has passed, the saved policy moved, or a draft
// window differs from the window the estimate measured.
function analysisIsStale(
  operation: ArchivedDataOperation | undefined,
  status: ArchivedDataRetentionStatus,
  draft: ArchivedDataPolicy | null,
) {
  if (!operation) return false;
  if (operation.policy_revision !== status.policy.revision) return true;
  const finished = parseTurnTimestamp(operation.finished_at);
  const nanosecondsPerMillisecond = BigInt(1_000_000);
  const dayNanoseconds = BigInt(dayMilliseconds) * nanosecondsPerMillisecond;
  if (
    finished === null ||
    BigInt(Date.now()) * nanosecondsPerMillisecond - finished > dayNanoseconds
  )
    return true;
  if (!draft) return true;
  const started = parseTurnTimestamp(operation.started_at);
  return ARCHIVED_DATA_TARGETS.some((name) => {
    const cutoff = parseTurnTimestamp(operation.cutoffs?.[name]);
    if (cutoff === null || started === null) return true;
    const days = Math.round(Number(started - cutoff) / Number(dayNanoseconds));
    return days !== draft[name].age.days;
  });
}

export function ArchivedDataAnalysis({
  status,
  draft,
}: {
  status: ArchivedDataRetentionStatus;
  draft: ArchivedDataPolicy | null;
}) {
  const { t } = useTranslation();
  const analysis = status.last_analysis;
  const stale = analysisIsStale(analysis, status, draft);
  return (
    <div className="space-y-3" data-testid="archived-data-results">
      <div data-testid="archived-data-estimate">
        {!analysis ? (
          <p className="text-sm">{t("system:archivedData.notAnalyzed")}</p>
        ) : (
          <>
            {stale && <p className="text-sm text-amber-600">{t("system:archivedData.stale")}</p>}
            <OperationResult operation={analysis} />
          </>
        )}
      </div>
      {status.operation?.state === "running" && <OperationResult operation={status.operation} />}
    </div>
  );
}

export function ArchivedDataRetentionResults({ status }: { status: ArchivedDataRetentionStatus }) {
  const { t } = useTranslation();
  return (
    <div className="space-y-3">
      <div className="space-y-2" data-testid="archived-data-last-run">
        <p className="text-sm font-medium">{t("system:archivedData.lastCleanup")}</p>
        {status.last_run ? (
          <OperationResult operation={status.last_run} />
        ) : (
          <p className="text-sm">{t("system:archivedData.never")}</p>
        )}
      </div>
      <p className="text-sm">
        {t("system:archivedData.nextCheck")}:{" "}
        {status.active
          ? retentionDate(status.next_due_at) || t("system:archivedData.pending")
          : t("system:archivedData.disabled")}
      </p>
    </div>
  );
}
