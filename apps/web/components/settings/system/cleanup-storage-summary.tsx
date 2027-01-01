"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Skeleton } from "@kandev/ui/skeleton";
import { IconAlertTriangle, IconInfoCircle, IconRefresh } from "@tabler/icons-react";
import type { DatabaseCleanupStatus, CleanupSourceStatus } from "@/lib/types/database-cleanup";
import type { DatabaseStatsQueryResult } from "@/hooks/domains/system/use-database-stats";
import type { useDatabaseSizeWarning } from "@/hooks/domains/system/use-database-size-warning";
import { formatDateTime } from "@/lib/i18n/formats";
import { formatBytes } from "@/lib/utils/format-bytes";
import { settingsActionClassName } from "@/components/settings/settings-control";

type SizeWarning = ReturnType<typeof useDatabaseSizeWarning>;

const UNAVAILABLE_KEY = "system:databaseCleanup.unavailable";
const LOADING_KEY = "system:databaseCleanup.loadingSizes";
const ACTION_CLASS = settingsActionClassName("cursor-pointer");

function sourceByKey(
  status: DatabaseCleanupStatus | null,
  key: string,
): CleanupSourceStatus | undefined {
  return status?.storage.sources?.find((source) => source.key === key);
}

function timestampText(iso: string | undefined, fallback: string): string {
  if (!iso) return fallback;
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return formatDateTime(date, { dateStyle: "short", timeStyle: "short" });
}

function fallbackDatabaseSource(
  status: DatabaseCleanupStatus | null,
  stats: DatabaseStatsQueryResult,
): CleanupSourceStatus | undefined {
  if (sourceByKey(status, "database") || !stats.database) return undefined;
  const database = stats.database;
  return {
    key: "database",
    status: "measured",
    size_bytes: database.size_bytes,
    measured_at: database.sampled_at ?? database.metadata_measured_at ?? undefined,
  };
}

function tileValue(
  source: CleanupSourceStatus | undefined,
  loading: boolean,
  t: (key: string) => string,
): string {
  if (!source) return loading ? t(LOADING_KEY) : t(UNAVAILABLE_KEY);
  if (source.status === "unavailable") return t(UNAVAILABLE_KEY);
  if (source.status === "not_applicable") return t("system:databaseCleanup.notApplicable");
  if (source.size_bytes === undefined) return t(UNAVAILABLE_KEY);
  return formatBytes(source.size_bytes);
}

function StorageValue({
  testKey,
  label,
  source,
  loading,
}: {
  testKey: string;
  label: string;
  source: CleanupSourceStatus | undefined;
  loading: boolean;
}) {
  const { t } = useTranslation();
  return (
    <span
      className="flex min-w-0 flex-col sm:flex-row sm:items-baseline sm:gap-2"
      data-testid={`database-cleanup-tile-${testKey}`}
    >
      <span className="text-xs text-muted-foreground sm:text-sm">{label}</span>
      {loading && !source ? (
        <Skeleton className="h-5 w-16" />
      ) : (
        <span
          className="break-words text-sm tabular-nums"
          data-testid={`database-cleanup-value-${testKey}`}
        >
          {tileValue(source, loading, t)}
        </span>
      )}
    </span>
  );
}

function GrowthLine({ status }: { status: DatabaseCleanupStatus | null }) {
  const { t } = useTranslation();
  const growth = status?.storage.growth;
  if (!growth || !growth.to_day) return null;
  let text = t("system:databaseCleanup.growthSame", {
    from: growth.from_day,
    days: growth.days,
  });
  if (growth.delta_bytes !== 0) {
    const values = {
      size: formatBytes(Math.abs(growth.delta_bytes)),
      from: growth.from_day,
      days: growth.days,
    };
    text =
      growth.delta_bytes > 0
        ? t("system:databaseCleanup.growthUp", values)
        : t("system:databaseCleanup.growthDown", values);
  }
  return (
    <p className="text-xs text-muted-foreground" data-testid="database-cleanup-growth">
      {text}
    </p>
  );
}

function storageUpdatedAt(
  status: DatabaseCleanupStatus | null,
  stats: DatabaseStatsQueryResult,
): string | undefined {
  const databaseSource = sourceByKey(status, "database") ?? fallbackDatabaseSource(status, stats);
  return (
    status?.storage.sampled_at ??
    databaseSource?.measured_at ??
    status?.storage.database?.sampled_at ??
    stats.database?.sampled_at ??
    stats.database?.metadata_measured_at ??
    undefined
  );
}

/** Storage facts that only appear in the database details dialog. */
export function CleanupStorageExtras({
  status,
  stats,
}: {
  status: DatabaseCleanupStatus | null;
  stats: DatabaseStatsQueryResult;
}) {
  const { t } = useTranslation();
  const updatedAt = storageUpdatedAt(status, stats);
  const reusable = status?.storage.reusable_bytes;
  const recovery = sourceByKey(status, "recovery");
  return (
    <div className="space-y-1 text-xs text-muted-foreground" data-testid="database-cleanup-extras">
      <p data-testid="database-cleanup-updated">
        {updatedAt
          ? t("system:databaseCleanup.updated", {
              at: timestampText(updatedAt, t("system:databaseCleanup.updatedUnknown")),
            })
          : t("system:databaseCleanup.updatedUnknown")}
      </p>
      <p className="flex flex-wrap gap-x-4">
        <span>
          {t("system:databaseCleanup.reusable")}:{" "}
          <span data-testid="database-cleanup-value-reusable">
            {reusable === undefined ? t(UNAVAILABLE_KEY) : formatBytes(reusable)}
          </span>
        </span>
        <span>
          {t("system:databaseCleanup.recovery")}:{" "}
          <span data-testid="database-cleanup-value-recovery">{tileValue(recovery, false, t)}</span>
        </span>
      </p>
      <GrowthLine status={status} />
      <p className="break-words">{t("system:databaseCleanup.backupsNote")}</p>
    </div>
  );
}

function warningSample(status: DatabaseCleanupStatus | null, stats: DatabaseStatsQueryResult) {
  const database = status?.storage.database ?? stats.database ?? null;
  const source = sourceByKey(status, "database") ?? fallbackDatabaseSource(status, stats);
  const size = database?.size_bytes ?? source?.size_bytes;
  const measured = source?.status === "measured" && size !== undefined;
  const stale = Boolean(database?.metadata_stale || stats.database?.metadata_stale);
  return { measured, size, stale };
}

function thresholdReached(warning: SizeWarning, sample: ReturnType<typeof warningSample>): boolean {
  if (warning.thresholdBytes === null || !sample.measured) return false;
  if (sample.size === undefined) return false;
  return sample.size >= warning.thresholdBytes;
}

function warningStatus(
  status: DatabaseCleanupStatus | null,
  stats: DatabaseStatsQueryResult,
  warning: SizeWarning,
) {
  const sample = warningSample(status, stats);
  const active = thresholdReached(warning, sample);
  return { active, stale: active && sample.stale, measured: sample.measured };
}

function WarningButtons({
  warning,
  onOpenDetails,
}: {
  warning: SizeWarning;
  onOpenDetails: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap gap-2">
      <Button
        size="sm"
        variant="outline"
        className={ACTION_CLASS}
        onClick={onOpenDetails}
        data-testid="database-cleanup-size-warning-edit"
      >
        {t("common:edit")}
      </Button>
      <Button
        size="sm"
        variant="ghost"
        className={ACTION_CLASS}
        onClick={() => warning.clearThreshold()}
        data-testid="database-cleanup-size-warning-disable"
      >
        {t("system:databaseCleanup.disable")}
      </Button>
    </div>
  );
}

function ActiveWarning({
  warning,
  stale,
  onOpenDetails,
}: {
  warning: SizeWarning;
  stale: boolean;
  onOpenDetails: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      role="alert"
      className="space-y-2 rounded-md border border-amber-500/50 bg-amber-500/10 px-3 py-2"
      data-testid="database-cleanup-size-warning-active"
    >
      <div className="flex items-start gap-2">
        <IconAlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-amber-600" />
        <div className="min-w-0 space-y-1">
          <p className="break-words text-sm">
            {t("system:databaseCleanup.sizeWarningActive", { gib: warning.thresholdGiB })}
          </p>
          {stale && (
            <p
              className="text-xs text-muted-foreground"
              data-testid="database-cleanup-size-warning-stale"
            >
              {t("system:databaseCleanup.sizeWarningStale")}
            </p>
          )}
        </div>
      </div>
      <WarningButtons warning={warning} onOpenDetails={onOpenDetails} />
    </div>
  );
}

function StorageNotices({
  status,
  offline,
  error,
  onRefresh,
}: {
  status: DatabaseCleanupStatus | null;
  offline: boolean;
  error: string | null;
  onRefresh: () => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <>
      {status !== null && !status.supported && (
        <p
          role="status"
          className="rounded-md border px-3 py-2 text-sm text-muted-foreground"
          data-testid="database-cleanup-unsupported"
        >
          {t("system:databaseCleanup.unsupported")}
        </p>
      )}
      {offline && (
        <p
          role="status"
          className="flex items-center gap-2 rounded-md border px-3 py-2 text-sm"
          data-testid="database-cleanup-offline"
        >
          <IconRefresh className="h-4 w-4" /> {t("system:databaseCleanup.offline")}
        </p>
      )}
      {error && !offline && (
        <div
          role="alert"
          className="flex flex-wrap items-center gap-2 rounded-md border border-destructive/40 px-3 py-2 text-sm text-destructive"
          data-testid="database-cleanup-storage-error"
        >
          <span className="min-w-0 break-words">{t("system:databaseCleanup.storageError")}</span>
          <Button
            size="sm"
            variant="outline"
            className={ACTION_CLASS}
            onClick={() => void onRefresh()}
            data-testid="database-cleanup-storage-retry"
          >
            {t("system:databaseCleanup.retry")}
          </Button>
        </div>
      )}
    </>
  );
}

export type CleanupStorageSummaryProps = {
  status: DatabaseCleanupStatus | null;
  stats: DatabaseStatsQueryResult;
  warning: SizeWarning;
  loading: boolean;
  offline: boolean;
  error: string | null;
  onRefresh: () => Promise<void>;
  onOpenDetails: () => void;
  onManageBackups: () => void;
};

export function CleanupStorageSummary({
  status,
  stats,
  warning,
  loading,
  offline,
  error,
  onRefresh,
  onOpenDetails,
  onManageBackups,
}: CleanupStorageSummaryProps) {
  const { t } = useTranslation();
  const loadingValues = loading && !status;
  const warningState = warningStatus(status, stats, warning);
  return (
    <section
      className="min-w-0 space-y-3"
      aria-labelledby="database-cleanup-heading"
      data-testid="database-cleanup-storage"
    >
      <h3 id="database-cleanup-heading" className="sr-only">
        {t("system:databaseCleanup.title")}
      </h3>
      <StorageNotices status={status} offline={offline} error={error} onRefresh={onRefresh} />
      <div
        className="flex min-w-0 flex-wrap items-center gap-x-6 gap-y-2"
        data-testid="database-cleanup-storage-values"
      >
        <StorageValue
          testKey="database"
          label={t("system:databaseCleanup.database")}
          source={sourceByKey(status, "database") ?? fallbackDatabaseSource(status, stats)}
          loading={loadingValues}
        />
        <button
          type="button"
          className="min-h-7 cursor-pointer rounded-sm text-left underline-offset-4 hover:underline max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          onClick={onManageBackups}
          title={t("system:databaseCleanup.manageBackups")}
          data-testid="database-cleanup-manage-backups"
        >
          <StorageValue
            testKey="backups"
            label={t("system:databaseCleanup.backups")}
            source={sourceByKey(status, "backups")}
            loading={loadingValues}
          />
        </button>
        <Button
          size="sm"
          variant="ghost"
          className={`${ACTION_CLASS} ml-auto`}
          onClick={onOpenDetails}
          data-testid="database-cleanup-details-button"
        >
          <IconInfoCircle className="mr-1 h-3.5 w-3.5" />
          {t("system:databaseCleanup.details")}
        </Button>
      </div>
      {warningState.active && (
        <ActiveWarning warning={warning} stale={warningState.stale} onOpenDetails={onOpenDetails} />
      )}
    </section>
  );
}
