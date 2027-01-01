"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { Input } from "@kandev/ui/input";
import { Spinner } from "@kandev/ui/spinner";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { IconInfoCircle, IconRefresh, IconX } from "@tabler/icons-react";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { DatabaseStatsQueryResult } from "@/hooks/domains/system/use-database-stats";
import type { useDatabaseSizeWarning } from "@/hooks/domains/system/use-database-size-warning";
import type { DatabaseCleanupStatus, CleanupSourceStatus } from "@/lib/types/database-cleanup";
import type { DatabaseStats } from "@/lib/types/system";
import { formatDateTime } from "@/lib/i18n/formats";
import { formatBytes } from "@/lib/utils/format-bytes";
import { sourceLabelKey } from "./cleanup-model";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";

export type SizeWarning = ReturnType<typeof useDatabaseSizeWarning>;
const NEVER_KEY = "system:databaseNever";
const ACTION_CLASS = settingsActionClassName("cursor-pointer");
const UNAVAILABLE_KEY = "system:databaseCleanup.unavailable";

function formatTimestamp(iso: string | null | undefined, fallback: string): string {
  if (!iso) return fallback;
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return formatDateTime(date);
}

function StatRow({
  label,
  value,
  testid,
  info,
}: {
  label: string;
  value: string;
  testid: string;
  info?: string;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex items-baseline justify-between gap-4 border-b py-1.5 last:border-b-0">
      <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
        {label}
        {info && (
          <Tooltip>
            <TooltipTrigger asChild>
              <button
                type="button"
                aria-label={t("system:databaseWhatIs", { label })}
                className="cursor-pointer text-muted-foreground/70 transition-colors hover:text-foreground"
                data-testid={`${testid}-info`}
              >
                <IconInfoCircle className="h-3 w-3" />
              </button>
            </TooltipTrigger>
            <TooltipContent className="max-w-xs">{info}</TooltipContent>
          </Tooltip>
        )}
      </span>
      <span className="break-all text-right font-mono text-sm" data-testid={testid}>
        {value}
      </span>
    </div>
  );
}

function formatDriver(driver: string): string {
  if (driver === "postgres") return "PostgreSQL";
  if (driver === "sqlite") return "SQLite";
  return driver;
}

function formatLogicalTotal(value: number | null | undefined, unavailable: string): string {
  return typeof value === "number" && Number.isFinite(value) ? formatBytes(value) : unavailable;
}

function LogicalTotals({ database }: { database: DatabaseStats }) {
  const { t } = useTranslation();
  const unavailable = t(UNAVAILABLE_KEY);
  return (
    <div className="rounded-md border px-3 py-2" data-testid="system-db-logical-totals">
      <p className="mb-1 text-xs font-medium">{t("system:databaseCleanup.logicalTotalsTitle")}</p>
      <StatRow
        label={t("system:databaseCleanup.logicalMessageContent")}
        value={formatLogicalTotal(database.message_content_bytes, unavailable)}
        testid="system-db-message-content"
      />
      <StatRow
        label={t("system:databaseCleanup.logicalMessageMetadata")}
        value={formatLogicalTotal(database.message_metadata_bytes, unavailable)}
        testid="system-db-message-metadata"
      />
      <StatRow
        label={t("system:databaseCleanup.logicalMessagePayloads")}
        value={formatLogicalTotal(database.message_payload_bytes, unavailable)}
        testid="system-db-message-payloads"
      />
      <StatRow
        label={t("system:databaseCleanup.logicalGitSnapshots")}
        value={formatLogicalTotal(database.git_snapshot_bytes, unavailable)}
        testid="system-db-git-snapshots"
      />
    </div>
  );
}

export function DatabaseStatsRows({ database }: { database: DatabaseStats }) {
  const { t } = useTranslation();
  const driver = database.driver || "sqlite";
  const isSQLite = driver === "sqlite";
  return (
    <div className="rounded-md border px-3 py-2">
      <StatRow
        label={t("system:databaseDriver")}
        value={formatDriver(driver)}
        testid="system-db-driver"
      />
      {isSQLite && (
        <StatRow label={t("system:databasePath")} value={database.path} testid="system-db-path" />
      )}
      <StatRow
        label={isSQLite ? t("system:databaseSize") : t("system:databaseSizeLong")}
        value={formatBytes(database.size_bytes)}
        testid="system-db-size"
      />
      {isSQLite && (
        <StatRow
          label={t("system:databaseWal")}
          value={formatBytes(database.wal_size_bytes)}
          testid="system-db-wal"
          info={t("system:databaseWalHelp")}
        />
      )}
      <StatRow
        label={t("system:databaseSchemaVersion")}
        value={database.schema_version || "-"}
        testid="system-db-schema-version"
      />
      {isSQLite && (
        <StatRow
          label={t("system:databaseLastBackup")}
          value={formatTimestamp(database.last_backup_at, t(NEVER_KEY))}
          testid="system-db-last-backup"
        />
      )}
    </div>
  );
}

export function LogicalStatsStatus({
  database,
  isLoading,
  retry,
}: {
  database: DatabaseStats;
  isLoading: boolean;
  retry: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const measuredAt = formatTimestamp(database.logical_stats_measured_at, t(NEVER_KEY));
  const text = {
    pending: t("system:databaseLogicalStatsPending"),
    ready: t("system:databaseLogicalStatsReady", { at: measuredAt }),
    refreshing: t("system:databaseLogicalStatsRefreshing", { at: measuredAt }),
    stale: t("system:databaseLogicalStatsStale", { at: measuredAt }),
    unavailable: t("system:databaseLogicalStatsUnavailable"),
  }[database.logical_stats_state];
  const canRetry =
    database.logical_stats_state === "stale" || database.logical_stats_state === "unavailable";
  return (
    <div className="space-y-1.5" data-testid="system-db-logical-stats">
      <div className="flex flex-wrap items-center gap-2">
        <p
          role="status"
          className="min-w-0 break-words text-xs text-muted-foreground"
          data-testid="system-db-logical-stats-status"
        >
          {text}
        </p>
        {canRetry && (
          <Button
            variant="outline"
            size="sm"
            className={ACTION_CLASS}
            disabled={isLoading}
            onClick={() => void retry()}
            data-testid="system-db-logical-stats-retry"
          >
            <IconRefresh className="mr-1 h-3.5 w-3.5" /> {t("system:databaseLogicalStatsRetry")}
          </Button>
        )}
      </div>
      {database.metadata_stale && (
        <p
          role="note"
          className="break-words text-xs text-amber-600"
          data-testid="system-db-metadata-stale"
        >
          {t("system:databaseMetadataStale", {
            at: formatTimestamp(database.metadata_measured_at, t(NEVER_KEY)),
          })}
        </p>
      )}
    </div>
  );
}

function sourceValue(
  source: CleanupSourceStatus | undefined,
  loading: boolean,
  t: (key: string) => string,
) {
  if (!source) {
    return loading ? t("system:databaseCleanup.loadingSizes") : t(UNAVAILABLE_KEY);
  }
  if (source.status === "unavailable") return t(UNAVAILABLE_KEY);
  if (source.status === "not_applicable") return t("system:databaseCleanup.notApplicable");
  if (source.size_bytes === undefined) return t(UNAVAILABLE_KEY);
  return formatBytes(source.size_bytes);
}

function SourceStatusList({ status }: { status: DatabaseCleanupStatus | null }) {
  const { t } = useTranslation();
  if (!status) return null;
  return (
    <div className="space-y-1" data-testid="database-cleanup-sources">
      {status.storage.sources.map((source) => (
        <div key={source.key} className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <span className="text-muted-foreground">{t(sourceLabelKey(source.key))}</span>
          <span className="break-words text-right">
            {sourceValue(source, false, t)}
            {source.measured_at ? ` · ${formatTimestamp(source.measured_at, "")}` : ""}
          </span>
        </div>
      ))}
    </div>
  );
}

function SizeWarningEditor({ warning }: { warning: SizeWarning }) {
  const { t } = useTranslation();
  const [value, setValue] = useState(
    warning.thresholdGiB === null ? "" : String(warning.thresholdGiB),
  );
  useEffect(() => {
    setValue(warning.thresholdGiB === null ? "" : String(warning.thresholdGiB));
  }, [warning.thresholdGiB]);
  const parsed = Number(value);
  const valid = Number.isFinite(parsed) && parsed > 0;
  return (
    <div className="space-y-2 border-t pt-3" data-testid="database-cleanup-size-warning">
      <p className="text-sm font-medium">{t("system:databaseCleanup.sizeWarningTitle")}</p>
      <p className="text-xs text-muted-foreground">{t("system:databaseCleanup.sizeWarningHelp")}</p>
      <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
        <label className="min-w-0 flex-1 space-y-1 text-xs font-medium">
          <span>{t("system:databaseCleanup.sizeWarningGiB")}</span>
          <Input
            type="number"
            min={0.1}
            step={0.1}
            inputMode="decimal"
            value={value}
            onChange={(event) => setValue(event.target.value)}
            className={settingsControlClassName("w-full")}
            data-testid="database-cleanup-size-warning-input"
          />
        </label>
        <div className="flex gap-2">
          <Button
            size="sm"
            className={ACTION_CLASS}
            disabled={!valid || warning.key === null}
            onClick={() => warning.setThreshold(parsed)}
            data-testid="database-cleanup-size-warning-save"
          >
            {t("common:save")}
          </Button>
          {warning.thresholdGiB !== null && (
            <Button
              size="sm"
              variant="outline"
              className={ACTION_CLASS}
              onClick={() => warning.clearThreshold()}
              data-testid="database-cleanup-size-warning-disable"
            >
              {t("system:databaseCleanup.disable")}
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}

function DatabaseFacts({
  database,
  stats,
}: {
  database: DatabaseStats | null;
  stats: DatabaseStatsQueryResult;
}) {
  const { t } = useTranslation();
  if (!database) {
    return (
      <p className="text-sm text-muted-foreground">
        {t("system:databaseCleanup.databaseUnavailable")}
      </p>
    );
  }
  return (
    <>
      <DatabaseStatsRows database={database} />
      <LogicalTotals database={database} />
      <LogicalStatsStatus database={database} isLoading={stats.isLoading} retry={stats.retry} />
      <div className="rounded-md border px-3 py-2 text-xs text-muted-foreground">
        {t("system:databaseCleanup.physicalBreakdownNote")}
      </div>
    </>
  );
}

function SourcesSection({
  status,
  stats,
  onRefreshStorage,
}: {
  status: DatabaseCleanupStatus | null;
  stats: DatabaseStatsQueryResult;
  onRefreshStorage: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const failed = status?.storage.sources.some((source) => source.status === "unavailable") ?? false;
  const retry = () => {
    void Promise.all([stats.reload(), onRefreshStorage(), stats.retry()]);
  };
  return (
    <div className="space-y-2">
      <p className="text-sm font-medium">{t("system:databaseCleanup.sourcesTitle")}</p>
      <SourceStatusList status={status} />
      {(failed || stats.error) && (
        <Button
          variant="outline"
          size="sm"
          className={ACTION_CLASS}
          disabled={stats.isLoading}
          onClick={retry}
          data-testid="database-cleanup-retry-storage"
        >
          <IconRefresh className="mr-1 h-3.5 w-3.5" /> {t("system:databaseCleanup.retry")}
        </Button>
      )}
    </div>
  );
}

function sampledAtMs(database: DatabaseStats | null | undefined): number | undefined {
  if (!database?.sampled_at) return undefined;
  const parsed = Date.parse(database.sampled_at);
  return Number.isFinite(parsed) ? parsed : undefined;
}

export function selectDatabaseSample(
  statsDatabase: DatabaseStats | null | undefined,
  statusDatabase: DatabaseStats | null | undefined,
): DatabaseStats | null {
  if (!statsDatabase) return statusDatabase ?? null;
  if (!statusDatabase) return statsDatabase;
  const statsSampledAt = sampledAtMs(statsDatabase);
  const statusSampledAt = sampledAtMs(statusDatabase);
  if (statsSampledAt === undefined || statusSampledAt === undefined) return statsDatabase;
  if (statusSampledAt !== statsSampledAt) {
    return statusSampledAt > statsSampledAt ? statusDatabase : statsDatabase;
  }
  const statsGeneration = statsDatabase.generation ?? 0;
  const statusGeneration = statusDatabase.generation ?? 0;
  return statusGeneration > statsGeneration ? statusDatabase : statsDatabase;
}

export type DatabaseDetailsBodyProps = {
  status: DatabaseCleanupStatus | null;
  stats: DatabaseStatsQueryResult;
  warning: SizeWarning;
  onRefreshStorage: () => Promise<void>;
};

function DatabaseDetailsBody({
  status,
  stats,
  warning,
  onRefreshStorage,
}: DatabaseDetailsBodyProps) {
  const { t } = useTranslation();
  const database = selectDatabaseSample(stats.database, status?.storage.database);
  const logicalOnly = status?.storage.logical_only ?? true;
  const physicalAvailable = status?.storage.physical_breakdown_available ?? false;
  const storageKind =
    logicalOnly || !physicalAvailable
      ? t("system:databaseCleanup.logicalOnly")
      : t("system:databaseCleanup.physicalAvailable");
  return (
    <div className="space-y-4">
      {stats.error && (
        <p className="text-xs text-destructive" data-testid="database-cleanup-stats-error">
          {stats.error}
        </p>
      )}
      <DatabaseFacts database={database} stats={stats} />
      <SourcesSection status={status} stats={stats} onRefreshStorage={onRefreshStorage} />
      {database && (
        <p className="text-xs text-muted-foreground" data-testid="database-cleanup-storage-kind">
          {storageKind}
        </p>
      )}
      <SizeWarningEditor warning={warning} />
    </div>
  );
}

export function DatabaseDetailsDialog({
  open,
  onOpenChange,
  status,
  stats,
  warning,
  onRefreshStorage,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  status: DatabaseCleanupStatus | null;
  stats: DatabaseStatsQueryResult;
  warning: SizeWarning;
  onRefreshStorage: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const closeRef = useRef<HTMLButtonElement>(null);
  const content = (
    <DatabaseDetailsBody
      status={status}
      stats={stats}
      warning={warning}
      onRefreshStorage={onRefreshStorage}
    />
  );
  if (isMobile) {
    return (
      <Drawer open={open} onOpenChange={onOpenChange}>
        <DrawerContent
          data-testid="database-cleanup-details-drawer"
          className="h-[min(90dvh,720px)] max-h-[calc(100dvh-16px-env(safe-area-inset-bottom,0px))] min-w-0 overflow-hidden p-0"
        >
          <DrawerHeader className="flex shrink-0 flex-row items-start justify-between gap-2 border-b px-4 py-3 text-left">
            <div className="min-w-0">
              <DrawerTitle>{t("system:databaseCleanup.detailsTitle")}</DrawerTitle>
              <DrawerDescription>
                {t("system:databaseCleanup.detailsDescription")}
              </DrawerDescription>
            </div>
            <Button
              variant="ghost"
              size="icon"
              className="cursor-pointer"
              onClick={() => onOpenChange(false)}
              aria-label={t("common:close")}
              data-testid="database-cleanup-details-close"
            >
              <IconX className="h-4 w-4" />
            </Button>
          </DrawerHeader>
          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-4">
            {content}
          </div>
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        data-testid="database-cleanup-details-dialog"
        showCloseButton={false}
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          closeRef.current?.focus();
        }}
        className="flex max-h-[88dvh] w-[calc(100vw-2rem)] max-w-[calc(100vw-2rem)] min-w-0 flex-col overflow-hidden p-0 sm:max-w-2xl"
      >
        <DialogHeader className="flex shrink-0 flex-row items-start justify-between gap-2 border-b px-4 py-3 text-left">
          <div className="min-w-0">
            <DialogTitle>{t("system:databaseCleanup.detailsTitle")}</DialogTitle>
            <DialogDescription>{t("system:databaseCleanup.detailsDescription")}</DialogDescription>
          </div>
          <Button
            ref={closeRef}
            variant="ghost"
            size="icon"
            className="cursor-pointer"
            onClick={() => onOpenChange(false)}
            aria-label={t("common:close")}
            data-testid="database-cleanup-details-close"
          >
            <IconX className="h-4 w-4" />
          </Button>
        </DialogHeader>
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-4">{content}</div>
      </DialogContent>
    </Dialog>
  );
}

export function DatabaseDetailsLoading() {
  const { t } = useTranslation();
  return (
    <span className="inline-flex items-center gap-2 text-sm text-muted-foreground">
      <Spinner className="size-4" /> {t("system:databaseLoading")}
    </span>
  );
}
