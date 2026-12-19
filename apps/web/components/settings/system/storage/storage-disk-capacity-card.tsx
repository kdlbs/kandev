import type { ReactNode } from "react";
import { Button } from "@kandev/ui/button";
import { Card, CardContent } from "@kandev/ui/card";
import { Progress } from "@kandev/ui/progress";
import { Spinner } from "@kandev/ui/spinner";
import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { formatDateTime, formatNumber } from "@/lib/i18n/formats";
import type { StorageDiskCapacityResponse, StorageTemporaryDiskCapacity } from "@/lib/types/system";
import { formatGigabytes } from "./storage-units";

type Props = {
  disk: StorageDiskCapacityResponse | null;
  loading?: boolean;
  error?: string | null;
  onViewTemporary?: () => void;
};

type Severity = "normal" | "warning" | "critical";

const CHECKING_KEY = "system:storageDiskChecking";
const UNAVAILABLE_KEY = "system:storageDiskUnavailableShort";
const MUTED_TEXT = "text-xs text-muted-foreground";
const TITLE_TEXT = "text-sm font-medium";
const METER_CONTAINER = "min-w-0 space-y-2 max-md:space-y-1";
const BREAK_WORDS = "break-words";
const METER_HEADER = "flex min-w-0 flex-wrap items-baseline justify-between gap-x-3 gap-y-1";

function clampPercent(value: number): number {
  if (!Number.isFinite(value)) return 0;
  return Math.min(100, Math.max(0, value));
}

function severityForPercent(percent: number, availableBytes?: number): Severity {
  if (availableBytes === 0 || percent >= 90) return "critical";
  if (percent >= 80) return "warning";
  return "normal";
}

function validCapacity(capacity: {
  total_bytes: number;
  used_bytes: number;
  available_bytes: number;
  used_percent: number;
}): boolean {
  return (
    Number.isFinite(capacity.total_bytes) &&
    capacity.total_bytes > 0 &&
    Number.isFinite(capacity.used_bytes) &&
    capacity.used_bytes >= 0 &&
    Number.isFinite(capacity.available_bytes) &&
    capacity.available_bytes >= 0 &&
    capacity.available_bytes <= capacity.total_bytes &&
    Number.isFinite(capacity.used_percent) &&
    capacity.used_percent >= 0
  );
}

function severityTextClassName(severity: Severity): string {
  switch (severity) {
    case "critical":
      return "text-sm font-semibold text-red-600 dark:text-red-400";
    case "warning":
      return "text-sm font-semibold text-amber-600 dark:text-amber-400";
    default:
      return "text-sm font-semibold";
  }
}

function severityProgressClassName(severity: Severity): string {
  switch (severity) {
    case "critical":
      return "h-2 [&_[data-slot=progress-indicator]]:bg-red-500";
    case "warning":
      return "h-2 [&_[data-slot=progress-indicator]]:bg-amber-500";
    default:
      return "h-2";
  }
}

function WarningText({ severity, testId }: { severity: Severity; testId: string }) {
  const { t } = useTranslation();
  if (severity === "normal") return null;
  return (
    <p
      className={
        severity === "critical"
          ? "flex items-start gap-1.5 text-xs text-red-600 dark:text-red-400"
          : "flex items-start gap-1.5 text-xs text-amber-600 dark:text-amber-400"
      }
      data-testid={testId}
    >
      <IconAlertTriangle className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
      <span>
        {severity === "critical"
          ? t("system:storageDiskCriticalWarning")
          : t("system:storageDiskHighWarning")}
      </span>
    </p>
  );
}

function CapacityStatus({
  loading,
  available,
  observedAt,
  testId,
}: {
  loading: boolean;
  available: boolean;
  observedAt?: string | null;
  testId: string;
}) {
  const { t } = useTranslation();
  if (loading) {
    return (
      <span className="flex items-center gap-1 text-xs text-muted-foreground" data-testid={testId}>
        <Spinner className="size-3" aria-hidden="true" />
        {t(CHECKING_KEY)}
      </span>
    );
  }
  if (!available) {
    return (
      <span className={MUTED_TEXT} data-testid={testId}>
        {t(UNAVAILABLE_KEY)}
      </span>
    );
  }
  if (observedAt) {
    return (
      <span className={MUTED_TEXT} data-testid={testId}>
        {t("system:storageDiskLastMeasured", { at: formatDateTime(observedAt) })}
      </span>
    );
  }
  return null;
}

function VolumeDetails({
  path,
  aliases,
  observedAt,
  warning,
  relationship,
  risk,
  staleMessage,
}: {
  path?: string;
  aliases?: string[];
  observedAt: string | null;
  warning?: string;
  relationship?: string;
  risk?: string;
  staleMessage?: string;
}) {
  const { t } = useTranslation();
  const names = [path, ...(aliases ?? [])].filter(
    (value, index, list): value is string => Boolean(value) && list.indexOf(value) === index,
  );
  const hasDetails =
    names.length > 0 || observedAt || warning || relationship || risk || staleMessage;
  if (!hasDetails) return null;
  return (
    <details
      className="min-w-0 text-xs text-muted-foreground"
      data-testid="storage-disk-volume-details"
    >
      <summary className="min-h-7 cursor-pointer select-none py-1 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11">
        {t("system:storageDiskDetails")}
      </summary>
      <div className="space-y-1 pb-1">
        {names.length > 0 && (
          <p className="min-w-0">
            <span>{t("system:storageDiskPath")}: </span>
            <code className="break-all" data-testid="storage-disk-capacity-path">
              {names.join(" · ")}
            </code>
          </p>
        )}
        {relationship && <p className={BREAK_WORDS}>{relationship}</p>}
        {staleMessage && (
          <p
            className="break-words text-amber-700 dark:text-amber-300"
            data-testid="storage-temporary-disk-stale"
          >
            {staleMessage}
          </p>
        )}
        {warning && <p className={BREAK_WORDS}>{warning}</p>}
        {risk && <p className={BREAK_WORDS}>{risk}</p>}
        {observedAt && (
          <p className={BREAK_WORDS} data-testid="storage-disk-observed-at">
            {t("system:storageDiskObservedAt", { at: observedAt })}
          </p>
        )}
      </div>
    </details>
  );
}

function MeterHeader({
  title,
  prefix,
  usable,
  loading,
  severity,
  percentLabel,
}: {
  title: ReactNode;
  prefix: string;
  usable: boolean;
  loading: boolean;
  severity: Severity;
  percentLabel: string;
}) {
  const { t } = useTranslation();
  return (
    <div className={METER_HEADER}>
      {title}
      {usable ? (
        <span className={severityTextClassName(severity)} data-testid={`${prefix}-used-percent`}>
          {t("system:storageDiskUsedPercent", { percent: percentLabel })}
        </span>
      ) : (
        <span className={MUTED_TEXT} data-testid={`${prefix}-unavailable`}>
          {loading ? t(CHECKING_KEY) : t(UNAVAILABLE_KEY)}
        </span>
      )}
    </div>
  );
}

function MeterProgress({
  usable,
  percent,
  percentLabel,
  severity,
  availableBytes,
  totalBytes,
  freeTestId,
}: {
  usable: boolean;
  percent: number;
  percentLabel: string;
  severity: Severity;
  availableBytes: number;
  totalBytes: number;
  freeTestId: string;
}) {
  const { t } = useTranslation();
  if (!usable) return <div className="h-2 rounded-full bg-muted" aria-hidden="true" />;
  return (
    <>
      <Progress
        value={percent}
        aria-label={t("system:storageDiskProgressAria", { percent: percentLabel })}
        aria-valuemin={0}
        aria-valuemax={100}
        className={severityProgressClassName(severity)}
      />
      <p className={MUTED_TEXT} data-testid={freeTestId}>
        {t("system:storageDiskFreeOf", {
          available: formatGigabytes(availableBytes),
          total: formatGigabytes(totalBytes),
        })}
      </p>
    </>
  );
}

function deriveMainDisk(
  disk: StorageDiskCapacityResponse | null,
  error: string | null | undefined,
  t: (key: string, options?: Record<string, string>) => string,
) {
  const available = Boolean(disk && disk.available && validCapacity(disk));
  const percent = available && disk ? clampPercent(disk.used_percent) : 0;
  const severity = available ? severityForPercent(percent, disk?.available_bytes) : "normal";
  const percentLabel = formatNumber(percent, { maximumFractionDigits: 1 });
  const observedAt = disk?.observed_at ? formatDateTime(disk.observed_at) : null;
  const stale = disk?.stale === true || Boolean(error);
  const staleMessage =
    stale && observedAt ? t("system:storageDiskStale", { at: observedAt }) : undefined;
  return { available, percent, severity, percentLabel, observedAt, staleMessage };
}

function MainDiskFooter({
  disk,
  available,
  severity,
  observedAt,
  staleMessage,
  error,
}: {
  disk: StorageDiskCapacityResponse | null;
  available: boolean;
  severity: Severity;
  observedAt: string | null;
  staleMessage?: string;
  error?: string | null;
}) {
  const { t } = useTranslation();
  return (
    <>
      {error && (
        <p className="break-words text-xs text-destructive" data-testid="storage-disk-error">
          {t("system:storageSectionUnavailable")}: {error}
        </p>
      )}
      <WarningText
        severity={available ? severity : "normal"}
        testId="storage-disk-threshold-warning"
      />
      {available && disk && (
        <VolumeDetails
          path={disk.path}
          observedAt={observedAt}
          warning={disk.warning}
          staleMessage={staleMessage}
        />
      )}
    </>
  );
}

function MainDiskMeter({
  disk,
  loading,
  error,
}: {
  disk: StorageDiskCapacityResponse | null;
  loading: boolean;
  error?: string | null;
}) {
  const { t } = useTranslation();
  const { available, percent, severity, percentLabel, observedAt, staleMessage } = deriveMainDisk(
    disk,
    error,
    t,
  );
  return (
    <div
      className={METER_CONTAINER}
      data-testid="storage-main-disk-meter"
      data-severity={available ? severity : "unavailable"}
    >
      <MeterHeader
        title={<span className={TITLE_TEXT}>{t("system:storageMainDisk")}</span>}
        prefix="storage-disk"
        usable={available && Boolean(disk)}
        loading={loading}
        severity={severity}
        percentLabel={percentLabel}
      />
      <MeterProgress
        usable={available && Boolean(disk)}
        percent={percent}
        percentLabel={percentLabel}
        severity={severity}
        availableBytes={disk?.available_bytes ?? 0}
        totalBytes={disk?.total_bytes ?? 0}
        freeTestId="storage-disk-free-space"
      />
      <CapacityStatus
        loading={loading}
        available={available}
        observedAt={disk?.observed_at}
        testId="storage-disk-status"
      />
      <MainDiskFooter
        disk={disk}
        available={available}
        severity={severity}
        observedAt={observedAt}
        staleMessage={staleMessage}
        error={error}
      />
    </div>
  );
}

export interface CollapsedTemporaryVolume {
  requested_path: string;
  path: string;
  aliases: string[];
  total_bytes: number;
  used_bytes: number;
  available_bytes: number;
  used_percent: number;
  available: boolean;
  warning?: string;
  observed_at?: string;
  shared_with_home: boolean | null;
  stale?: boolean;
}

/** Collapses duplicate measurements that share a known path or alias. */
export function collapseTemporaryVolumes(
  roots: StorageTemporaryDiskCapacity[] | undefined,
): CollapsedTemporaryVolume[] {
  const collapsed: CollapsedTemporaryVolume[] = [];
  for (const root of roots ?? []) {
    const names = [root.path, root.requested_path, ...(root.aliases ?? [])].filter(Boolean);
    const existing = collapsed.find((candidate) =>
      names.some((name) => candidate.aliases.includes(name)),
    );
    if (!existing) {
      collapsed.push({
        ...root,
        aliases: Array.from(new Set(names)),
      });
      continue;
    }
    existing.aliases = Array.from(new Set([...existing.aliases, ...names]));
  }
  return collapsed;
}

function temporaryRelationship(t: (key: string) => string, root: CollapsedTemporaryVolume): string {
  if (root.shared_with_home === true) return t("system:storageTemporaryDiskSharedWithHome");
  if (root.shared_with_home === false) return t("system:storageTemporaryDiskSeparateFromHome");
  return t("system:storageTemporaryDiskRelationUnknown");
}

function temporaryStaleMessage(
  t: (key: string, options?: Record<string, string>) => string,
  root: CollapsedTemporaryVolume,
  error: string | null | undefined,
  observedAt: string | null,
): string | undefined {
  if (root.stale !== true && !error) return undefined;
  return observedAt
    ? t("system:storageDiskStale", { at: observedAt })
    : t("system:storageTemporaryDiskRefreshFailed");
}

function TemporaryDiskMeter({
  root,
  index,
  loading,
  error,
  showViewEntries,
  onViewTemporary,
}: {
  root: CollapsedTemporaryVolume;
  index: number;
  loading: boolean;
  error?: string | null;
  showViewEntries: boolean;
  onViewTemporary?: () => void;
}) {
  const { t } = useTranslation();
  const usable = Boolean(root.available && validCapacity(root));
  const percent = usable ? clampPercent(root.used_percent) : 0;
  const severity = usable ? severityForPercent(percent, root.available_bytes) : "normal";
  const percentLabel = formatNumber(percent, { maximumFractionDigits: 1 });
  const observedAt = root.observed_at ? formatDateTime(root.observed_at) : null;
  const staleMessage = temporaryStaleMessage(t, root, error, observedAt);
  return (
    <div
      className={METER_CONTAINER}
      data-testid={`storage-temporary-disk-capacity-${index}`}
      data-severity={usable ? severity : "unavailable"}
    >
      <MeterHeader
        title={
          <span className={TITLE_TEXT} data-testid="storage-temporary-disk-path">
            {root.aliases[0] ?? root.path}
          </span>
        }
        prefix="storage-temporary-disk"
        usable={usable}
        loading={loading}
        severity={severity}
        percentLabel={percentLabel}
      />
      <MeterProgress
        usable={usable}
        percent={percent}
        percentLabel={percentLabel}
        severity={severity}
        availableBytes={root.available_bytes}
        totalBytes={root.total_bytes}
        freeTestId="storage-temporary-disk-free-space"
      />
      <CapacityStatus
        loading={loading}
        available={usable}
        observedAt={root.observed_at}
        testId="storage-temporary-disk-status"
      />
      {error || root.warning ? (
        <p
          className="break-words text-xs text-amber-700 dark:text-amber-300"
          data-testid="storage-temporary-disk-refresh-failed"
        >
          {t("system:storageTemporaryDiskRefreshFailed")}
        </p>
      ) : null}
      <WarningText
        severity={usable ? severity : "normal"}
        testId="storage-temporary-disk-warning"
      />
      <VolumeDetails
        path={root.path}
        aliases={root.aliases}
        observedAt={observedAt}
        warning={root.warning}
        relationship={temporaryRelationship(t, root)}
        risk={t("system:storageTemporaryDiskRisk")}
        staleMessage={staleMessage}
      />
      {showViewEntries && (
        <Button
          type="button"
          variant="outline"
          className="h-7 min-h-7 w-full cursor-pointer px-3 text-xs max-md:h-11 max-md:min-h-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11"
          onClick={() => onViewTemporary?.()}
          data-testid="storage-disk-view-temporary"
        >
          {t("system:storageTemporaryDiskViewEntries")}
        </Button>
      )}
    </div>
  );
}

function EmptyTemporaryDiskMeter({ loading, error }: { loading: boolean; error?: string | null }) {
  const { t } = useTranslation();
  return (
    <div
      className={METER_CONTAINER}
      data-testid="storage-temporary-disk-capacity-0"
      data-severity={loading ? undefined : "unavailable"}
    >
      <div className="flex items-baseline justify-between gap-2">
        <span className={TITLE_TEXT}>{t("system:storageTemporaryDiskTitle")}</span>
        <span
          className={MUTED_TEXT}
          data-testid={loading ? undefined : "storage-temporary-disk-unavailable"}
        >
          {loading ? t(CHECKING_KEY) : t(UNAVAILABLE_KEY)}
        </span>
      </div>
      {loading ? (
        <div className="h-2 rounded-full bg-muted" aria-hidden="true" />
      ) : (
        error && (
          <p
            className="break-words text-xs text-destructive"
            data-testid="storage-temporary-disk-error"
          >
            {t("system:storageSectionUnavailable")}: {error}
          </p>
        )
      )}
    </div>
  );
}

export function StorageDiskCapacityCard({ disk, loading = false, error, onViewTemporary }: Props) {
  const { t } = useTranslation();
  if (!disk) {
    return (
      <Card data-testid="storage-disk-capacity-card">
        <CardContent className="grid min-w-0 grid-cols-1 gap-4 p-4 max-md:gap-2 max-md:px-3 max-md:py-2 @[44rem]/storage:grid-cols-2">
          <MainDiskMeter disk={null} loading={loading} error={error} />
          <EmptyTemporaryDiskMeter loading={loading} error={error} />
        </CardContent>
      </Card>
    );
  }
  const temporaryVolumes = collapseTemporaryVolumes(disk.temporary_roots);
  const mainUsable = disk.available && validCapacity(disk);
  const mainSeverity = mainUsable
    ? severityForPercent(clampPercent(disk.used_percent), disk.available_bytes)
    : "normal";
  return (
    <Card data-testid="storage-disk-capacity-card" data-severity={mainSeverity}>
      <CardContent className="grid min-w-0 grid-cols-1 gap-4 p-4 max-md:gap-2 max-md:px-3 max-md:py-2 @[44rem]/storage:grid-cols-2">
        <MainDiskMeter disk={disk} loading={loading} error={error} />
        <div className="min-w-0 space-y-4 max-md:space-y-2">
          {temporaryVolumes.length === 0 ? (
            <div
              className={METER_CONTAINER}
              data-testid="storage-temporary-disk-capacity-0"
              data-severity={disk.temporary_roots_warning || error ? "unavailable" : "pending"}
            >
              <div className="flex items-baseline justify-between gap-2">
                <span className={TITLE_TEXT}>{t("system:storageTemporaryDiskTitle")}</span>
                <span className={MUTED_TEXT} data-testid="storage-temporary-disk-unavailable">
                  {loading ? t(CHECKING_KEY) : t(UNAVAILABLE_KEY)}
                </span>
              </div>
              {(disk.temporary_roots_warning || error) && (
                <p
                  className="text-xs text-amber-700 dark:text-amber-300"
                  data-testid="storage-temporary-disk-refresh-failed"
                >
                  {t("system:storageTemporaryDiskRefreshFailed")}
                </p>
              )}
            </div>
          ) : (
            temporaryVolumes.map((root, index) => (
              <TemporaryDiskMeter
                key={`${root.path}:${root.aliases.join("|")}`}
                root={root}
                index={index}
                loading={loading}
                error={error ?? disk.temporary_roots_warning}
                showViewEntries={index === temporaryVolumes.length - 1}
                onViewTemporary={onViewTemporary}
              />
            ))
          )}
        </div>
      </CardContent>
    </Card>
  );
}
