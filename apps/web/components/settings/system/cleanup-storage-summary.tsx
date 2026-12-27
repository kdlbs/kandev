"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Skeleton } from "@kandev/ui/skeleton";
import { IconAlertTriangle, IconArchive, IconInfoCircle, IconRefresh } from "@tabler/icons-react";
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

function fallbackWALSource(
  status: DatabaseCleanupStatus | null,
  stats: DatabaseStatsQueryResult,
): CleanupSourceStatus | undefined {
  if (sourceByKey(status, "wal") || !stats.database) return undefined;
  const database = stats.database;
  return {
    key: "wal",
    status: "measured",
    size_bytes: database.wal_size_bytes,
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

type StorageTileProps = {
  testKey: string;
  label: string;
  value: string;
  timestamp?: string;
  loading?: boolean;
  unavailable?: boolean;
};

function StorageTile({ testKey, label, value, timestamp, loading, unavailable }: StorageTileProps) {
  const { t } = useTranslation();
  return (
    <div
      className="min-w-0 border-l pl-3 first:border-l-0"
      data-testid={`database-cleanup-tile-${testKey}`}
    >
      <dt className="text-xs text-muted-foreground">{label}</dt>
      {loading ? (
        <dd>
          <Skeleton className="mt-1.5 h-5 w-20" />
        </dd>
      ) : (
        <dd
          className={`mt-0.5 break-words font-mono text-sm tabular-nums ${unavailable ? "text-muted-foreground" : ""}`}
          data-testid={`database-cleanup-value-${testKey}`}
        >
          {value}
        </dd>
      )}
      {timestamp && (
        <dd
          className="mt-1 break-words text-[11px] text-muted-foreground"
          data-testid={`database-cleanup-time-${testKey}`}
        >
          {t("system:databaseCleanup.measuredAt", {
            at: timestampText(timestamp, t("system:databaseCleanup.updatedUnknown")),
          })}
        </dd>
      )}
    </div>
  );
}

type StorageTileSpec = {
  value: string;
  timestamp?: string;
  loading: boolean;
  unavailable: boolean;
};

function tileSpec(
  source: CleanupSourceStatus | undefined,
  loadingTiles: boolean,
  t: (key: string) => string,
): StorageTileSpec {
  const missing = !source;
  return {
    value: tileValue(source, loadingTiles, t),
    timestamp: source?.measured_at,
    loading: loadingTiles && missing,
    unavailable: missing || source.status === "unavailable",
  };
}

function StorageTiles({
  status,
  stats,
  loading,
}: {
  status: DatabaseCleanupStatus | null;
  stats: DatabaseStatsQueryResult;
  loading: boolean;
}) {
  const { t } = useTranslation();
  const loadingTiles = loading && !status;
  const database = tileSpec(
    sourceByKey(status, "database") ?? fallbackDatabaseSource(status, stats),
    loadingTiles,
    t,
  );
  const backups = tileSpec(sourceByKey(status, "backups"), loadingTiles, t);
  const recovery = tileSpec(sourceByKey(status, "recovery"), loadingTiles, t);
  const reusableValue =
    status?.storage.reusable_bytes !== undefined
      ? formatBytes(status.storage.reusable_bytes)
      : null;
  const reusable: StorageTileSpec = {
    value: reusableValue ?? (loadingTiles ? t(LOADING_KEY) : t(UNAVAILABLE_KEY)),
    timestamp: status?.storage.sampled_at,
    loading: loadingTiles && !status,
    unavailable: reusableValue === null,
  };
  return (
    <dl
      className="grid grid-cols-2 gap-y-2 border-y py-2 lg:grid-cols-4"
      data-testid="database-cleanup-storage-values"
    >
      <StorageTile testKey="database" label={t("system:databaseCleanup.database")} {...database} />
      <StorageTile testKey="reusable" label={t("system:databaseCleanup.reusable")} {...reusable} />
      <StorageTile testKey="backups" label={t("system:databaseCleanup.backups")} {...backups} />
      <StorageTile testKey="recovery" label={t("system:databaseCleanup.recovery")} {...recovery} />
    </dl>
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

function WalLine({
  status,
  stats,
  loading,
}: {
  status: DatabaseCleanupStatus | null;
  stats: DatabaseStatsQueryResult;
  loading: boolean;
}) {
  const { t } = useTranslation();
  const walSource = sourceByKey(status, "wal") ?? fallbackWALSource(status, stats);
  if (!walSource) return null;
  return (
    <p className="text-xs text-muted-foreground" data-testid="database-cleanup-wal">
      {t("system:databaseCleanup.walSummary", {
        size: tileValue(walSource, loading && !status && !stats.database, t),
      })}
    </p>
  );
}

function BackupsManagementNote() {
  const { t } = useTranslation();
  return (
    <p className="break-words text-xs text-muted-foreground">
      {t("system:databaseCleanup.backupsNote")}
    </p>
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

function SizeWarningArea({
  status,
  stats,
  warning,
  onOpenDetails,
}: {
  status: DatabaseCleanupStatus | null;
  stats: DatabaseStatsQueryResult;
  warning: SizeWarning;
  onOpenDetails: () => void;
}) {
  const { t } = useTranslation();
  if (warning.thresholdGiB === null) {
    return (
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-xs text-muted-foreground">
          {t("system:databaseCleanup.sizeWarningTitle")}:{" "}
          {t("system:databaseCleanup.sizeWarningOff")}
        </p>
        <Button
          size="sm"
          variant="outline"
          className={ACTION_CLASS}
          onClick={onOpenDetails}
          data-testid="database-cleanup-set-size-warning"
        >
          {t("system:databaseCleanup.setSizeWarning")}
        </Button>
      </div>
    );
  }
  const state = warningStatus(status, stats, warning);
  if (state.active) {
    return <ActiveWarning warning={warning} stale={state.stale} onOpenDetails={onOpenDetails} />;
  }
  const text = state.measured
    ? t("system:databaseCleanup.sizeWarningSet", { gib: warning.thresholdGiB })
    : t("system:databaseCleanup.sizeWarningUnavailable", { gib: warning.thresholdGiB });
  return (
    <div
      className="flex flex-wrap items-center justify-between gap-2"
      data-testid="database-cleanup-size-warning-idle"
    >
      <p className="text-xs text-muted-foreground">{text}</p>
      <WarningButtons warning={warning} onOpenDetails={onOpenDetails} />
    </div>
  );
}

function StorageHeader({
  updatedAt,
  onOpenDetails,
  onManageBackups,
}: {
  updatedAt: string | undefined;
  onOpenDetails: () => void;
  onManageBackups: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
      <div className="min-w-0">
        <h3 id="database-cleanup-heading" className="text-base font-semibold">
          {t("system:databaseCleanup.title")}
        </h3>
        <p className="text-xs text-muted-foreground" data-testid="database-cleanup-updated">
          {updatedAt
            ? t("system:databaseCleanup.updated", {
                at: timestampText(updatedAt, t("system:databaseCleanup.updatedUnknown")),
              })
            : t("system:databaseCleanup.updatedUnknown")}
        </p>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          variant="outline"
          className={ACTION_CLASS}
          onClick={onOpenDetails}
          data-testid="database-cleanup-details-button"
        >
          <IconInfoCircle className="mr-1 h-3.5 w-3.5" />
          {t("system:databaseCleanup.details")}
        </Button>
        <Button
          size="sm"
          variant="outline"
          className={ACTION_CLASS}
          onClick={onManageBackups}
          data-testid="database-cleanup-manage-backups"
        >
          <IconArchive className="mr-1 h-3.5 w-3.5" />
          {t("system:databaseCleanup.manageBackups")}
        </Button>
      </div>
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
  const databaseSource = sourceByKey(status, "database") ?? fallbackDatabaseSource(status, stats);
  const updatedAt =
    status?.storage.sampled_at ??
    databaseSource?.measured_at ??
    status?.storage.database?.sampled_at ??
    stats.database?.sampled_at ??
    stats.database?.metadata_measured_at ??
    undefined;
  return (
    <section
      className="min-w-0 space-y-4"
      aria-labelledby="database-cleanup-heading"
      data-testid="database-cleanup-storage"
    >
      <StorageHeader
        updatedAt={updatedAt}
        onOpenDetails={onOpenDetails}
        onManageBackups={onManageBackups}
      />
      <StorageNotices status={status} offline={offline} error={error} onRefresh={onRefresh} />
      <StorageTiles status={status} stats={stats} loading={loading} />
      <div className="space-y-1">
        <GrowthLine status={status} />
        <WalLine status={status} stats={stats} loading={loading} />
      </div>
      <BackupsManagementNote />
      <SizeWarningArea
        status={status}
        stats={stats}
        warning={warning}
        onOpenDetails={onOpenDetails}
      />
    </section>
  );
}
