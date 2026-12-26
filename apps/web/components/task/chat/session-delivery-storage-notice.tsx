"use client";

import { useEffect, useRef, useState } from "react";
import Link from "@/components/routing/app-link";
import { IconAlertTriangle, IconChevronDown, IconX } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { markStorageNoticeDismissed, wasStorageNoticeDismissed } from "@/lib/local-storage";
import type { RuntimeStorageHealth } from "@/lib/types/http";
import {
  formatStorageUsage,
  isRuntimeStoragePressureStale,
  isRuntimeStorageStale,
  runtimeStorageUsagePercent,
  storageAdvisoryVisible,
} from "@/lib/session-delivery-storage";
import { formatBytes } from "@/lib/utils/format-bytes";
import { formatDateTime } from "@/lib/i18n/formats";

import { ComposerWarning, ComposerWarningRow } from "./composer-warning";

type StorageTranslate = ReturnType<typeof useTranslation>["t"];

type NoticeView = {
  usage: string | null;
  usagePercent: number | null;
  local: boolean;
  remote: boolean;
  executor: string;
  pressure: boolean;
  observedAt: Date | null;
  pressureObservedAt: Date | null;
};

const PRESSURE_REASON_KEYS: Record<string, string> = {
  disk_space_low: "task:storagePressureLowSpace",
  filesystem_full: "task:storagePressureFilesystemFull",
  disk_quota_exceeded: "task:storagePressureQuota",
  journal_limit_reached: "task:storagePressureJournalLimit",
  stream_limit_reached: "task:storagePressureStreamLimit",
  event_too_large: "task:storagePressureOversized",
  storage_write_failed: "task:storagePressureWriteFailed",
};

function pressureReasonLabel(health: RuntimeStorageHealth, t: StorageTranslate): string {
  const reason = health.failure_storage?.reason;
  const key = reason ? PRESSURE_REASON_KEYS[reason] : undefined;
  return key ? t(key) : t("task:storagePressureUnknown");
}

function highUsageLabel(
  health: RuntimeStorageHealth,
  view: NoticeView,
  t: StorageTranslate,
): string | null {
  const reason = health.failure_storage?.reason;
  if (!view.pressure || health.state !== "warning" || reason === "disk_space_low" || !view.usage) {
    return null;
  }
  return t("task:storageAdvisoryHighUsage", { usage: view.usage });
}

function buildNoticeView(health: RuntimeStorageHealth, t: StorageTranslate): NoticeView {
  const usagePercent = runtimeStorageUsagePercent(health);
  const usageNumber = formatStorageUsage(usagePercent);
  const local = health.location === "local_runtime";
  const remote = health.location === "executor_runtime";
  const parsed = health.observed_at ? new Date(health.observed_at) : null;
  const parsedPressure = health.pressure_observed_at ? new Date(health.pressure_observed_at) : null;
  return {
    usage: usageNumber,
    usagePercent,
    local,
    remote,
    executor: health.executor_label?.trim() || t("task:storageAdvisoryExecutorFallback"),
    pressure: health.write_pressure === true,
    observedAt: parsed && !Number.isNaN(parsed.getTime()) ? parsed : null,
    pressureObservedAt:
      parsedPressure && !Number.isNaN(parsedPressure.getTime()) ? parsedPressure : null,
  };
}

function capacityGuidanceKey(health: RuntimeStorageHealth): string {
  const reason = health.failure_storage?.reason;
  const location = health.failure_storage?.location;
  if (reason === "filesystem_full") {
    if (location === "local_runtime") return "task:storageRecoveryFilesystemBodyLocal";
    if (location === "executor_runtime") return "task:storageRecoveryFilesystemBodyRemote";
    return "task:storageRecoveryFilesystemBodyUnknown";
  }
  if (location === "local_runtime") return "task:storageRecoveryQuotaBodyLocal";
  if (location === "executor_runtime") return "task:storageRecoveryQuotaBodyRemote";
  return "task:storageRecoveryQuotaBodyUnknown";
}

function shouldShowStorageSettings(health: RuntimeStorageHealth, view: NoticeView): boolean {
  if (!view.local) return false;
  if (health.state === "warning") {
    return true;
  }
  const reason = health.failure_storage?.reason;
  return (
    view.pressure &&
    (reason === "disk_space_low" ||
      reason === "filesystem_full" ||
      reason === "disk_quota_exceeded")
  );
}

/** Local monotonic elapsed time since this revision entered the browser. */
function useReceiptElapsed(key: string, initialElapsedMs = 0): number {
  const initial = Number.isFinite(initialElapsedMs) && initialElapsedMs > 0 ? initialElapsedMs : 0;
  const receipt = useRef({ key, at: performance.now() - initial });
  if (receipt.current.key !== key) {
    receipt.current = { key, at: performance.now() - initial };
  }
  const [, setTick] = useState(0);
  useEffect(() => {
    const timer = setInterval(() => setTick((tick) => tick + 1), 10_000);
    return () => clearInterval(timer);
  }, [key]);
  return Math.max(0, performance.now() - receipt.current.at);
}

function NoticeGuidance({ health, view }: { health: RuntimeStorageHealth; view: NoticeView }) {
  const { t } = useTranslation();
  if (view.pressure) {
    const reason = health.failure_storage?.reason;
    if (!reason || !PRESSURE_REASON_KEYS[reason]) {
      return <>{t("task:storageAdvisoryPressureGuidanceUnknown")}</>;
    }
    if (reason === "event_too_large") {
      return <>{t("task:storageAdvisoryPressureGuidanceOversized")}</>;
    }
    if (reason === "journal_limit_reached" || reason === "stream_limit_reached") {
      return <>{t("task:storageAdvisoryPressureGuidanceLimit")}</>;
    }
    if (reason === "storage_write_failed") {
      return <>{t("task:storageAdvisoryPressureGuidanceWriteFailed")}</>;
    }
    if (reason === "filesystem_full" || reason === "disk_quota_exceeded") {
      return (
        <>
          {t(capacityGuidanceKey(health), {
            executor: health.failure_storage?.executor_label || view.executor,
          })}
        </>
      );
    }
    if (reason !== "disk_space_low") {
      return <>{t("task:storageAdvisoryPressureGuidanceUnknown")}</>;
    }
    return <>{t("task:storageAdvisoryPressureGuidance", { executor: view.executor })}</>;
  }
  if (view.remote) {
    return <>{t("task:storageAdvisoryGuidanceRemote", { executor: view.executor })}</>;
  }
  return <>{t("task:storageAdvisoryGuidanceLocal")}</>;
}

function NoticeDetails({ health, view }: { health: RuntimeStorageHealth; view: NoticeView }) {
  const { t } = useTranslation();
  const kind =
    health.storage_kind === "workspace"
      ? t("task:storageAdvisoryWorkspaceKind")
      : t("task:storageAdvisoryJournalKind");
  const free =
    health.available_bytes !== undefined
      ? t("task:storageAdvisoryFree", { free: formatBytes(health.available_bytes) })
      : null;
  const total =
    health.total_bytes !== undefined
      ? t("task:storageAdvisoryTotal", { total: formatBytes(health.total_bytes) })
      : null;
  const reason = health.failure_storage?.reason;
  const reasonKey = reason ? PRESSURE_REASON_KEYS[reason] : undefined;
  const usageLabel = highUsageLabel(health, view, t);
  return (
    <div
      data-testid="session-delivery-storage-details-panel"
      className="text-muted-foreground min-w-0 space-y-1 text-xs"
    >
      <p className="min-w-0 break-words">
        <NoticeGuidance health={health} view={view} />
      </p>
      {reasonKey && (
        <p className="min-w-0 break-words">
          {t("task:storageAdvisoryPressureCause", { cause: t(reasonKey) })}
        </p>
      )}
      <p className="min-w-0 break-words tabular-nums">
        {[kind, free, total].filter(Boolean).join(" · ")}
      </p>
      {usageLabel && <p className="min-w-0 break-words tabular-nums">{usageLabel}</p>}
      {view.remote && health.executor_label && (
        <p className="min-w-0 break-words">
          {t("task:storageAdvisoryExecutorLabel", { executor: health.executor_label })}
        </p>
      )}
      {view.observedAt && (
        <p className="min-w-0 break-words">
          {t("task:storageAdvisoryCapacityObserved", { time: formatDateTime(view.observedAt) })}
        </p>
      )}
      {view.pressureObservedAt && (
        <p className="min-w-0 break-words">
          {t("task:storageAdvisoryPressureObserved", {
            time: formatDateTime(view.pressureObservedAt),
          })}
        </p>
      )}
    </div>
  );
}

function cachedReceiptElapsed(health?: RuntimeStorageHealth | null): number {
  if (health?.client_received_at_ms === undefined) return 0;
  return Math.max(0, Date.now() - health.client_received_at_ms);
}

/** One compact advisory or blocked-output row. It never offers Resume. */
type StorageNoticeProps = { health?: RuntimeStorageHealth | null; taskId?: string | null };

export function SessionDeliveryStorageNotice(props: StorageNoticeProps) {
  return <TaskStorageNotice key={props.taskId ?? ""} {...props} />;
}

function TaskStorageNotice({ health, taskId }: StorageNoticeProps) {
  const { t } = useTranslation();
  const [detailsOpen, setDetailsOpen] = useState(false);
  const [dismissed, setDismissed] = useState(() => !!taskId && wasStorageNoticeDismissed(taskId));
  const dismiss = () => {
    if (taskId) markStorageNoticeDismissed(taskId);
    setDismissed(true);
  };
  const visible = storageAdvisoryVisible(health);
  const capacityReceiptKey = health
    ? `${health.epoch}:${health.revision}:${health.observed_at ?? ""}`
    : "";
  // Include the accepted age identity. A capacity refresh can carry a larger
  // pressure age for the same observation timestamp; adding local elapsed time
  // from the first snapshot would count that interval twice. A detail refresh
  // at the same revision must also reset the local baseline when its age moves.
  const pressureReceiptKey = health
    ? `${health.epoch}:${health.revision}:${health.pressure_observed_at ?? "unknown"}:${
        health.pressure_age_seconds ?? "unknown"
      }`
    : "";
  const cachedElapsed = cachedReceiptElapsed(health);
  const capacityElapsed = useReceiptElapsed(capacityReceiptKey, cachedElapsed);
  const pressureElapsed = useReceiptElapsed(pressureReceiptKey, cachedElapsed);
  if (!health || !visible || dismissed) return null;
  const view = buildNoticeView(health, t);
  const stale = view.pressure
    ? isRuntimeStoragePressureStale(health.pressure_age_seconds, pressureElapsed)
    : isRuntimeStorageStale(health.age_seconds, capacityElapsed);
  const usageLabel = view.usage ? t("task:storageAdvisoryUsage", { usage: view.usage }) : null;
  const primaryLabel = view.pressure ? pressureReasonLabel(health, t) : usageLabel;
  if (!primaryLabel) return null;
  return (
    <ComposerWarning
      className="bg-transparent py-1"
      data-testid="session-delivery-storage-notice"
      data-storage-state={health.state}
      data-pressure={view.pressure ? "true" : "false"}
      data-stale={stale ? "true" : "false"}
    >
      <StorageNoticeRow
        health={health}
        view={view}
        primaryLabel={primaryLabel}
        stale={stale}
        detailsOpen={detailsOpen}
        onToggleDetails={() => setDetailsOpen((open) => !open)}
        onDismiss={dismiss}
      />
    </ComposerWarning>
  );
}

function StorageNoticeRow({
  health,
  view,
  primaryLabel,
  stale,
  detailsOpen,
  onToggleDetails,
  onDismiss,
}: {
  health: RuntimeStorageHealth;
  view: NoticeView;
  primaryLabel: string;
  stale: boolean;
  detailsOpen: boolean;
  onToggleDetails: () => void;
  onDismiss: () => void;
}) {
  const { t } = useTranslation();
  const showStorageSettings = shouldShowStorageSettings(health, view);
  return (
    <>
      <ComposerWarningRow icon={IconAlertTriangle}>
        <StorageNoticeSummary
          health={health}
          view={view}
          primaryLabel={primaryLabel}
          stale={stale}
        />
        <span className="ml-auto flex shrink-0 items-center gap-1">
          {showStorageSettings && (
            <Link
              href="/settings/system/storage"
              data-testid="session-delivery-storage-settings"
              className={controlSizingClassName(
                "standard",
                "inline-flex cursor-pointer items-center rounded px-2 text-xs font-medium underline-offset-2 hover:bg-muted hover:underline focus-visible:ring-2 focus-visible:ring-ring",
              )}
            >
              {t("task:storageAdvisorySettings")}
            </Link>
          )}
          <button
            type="button"
            aria-expanded={detailsOpen}
            data-testid="session-delivery-storage-details"
            onClick={onToggleDetails}
            className={controlSizingClassName(
              "standard",
              "inline-flex cursor-pointer items-center gap-1 rounded px-2 text-xs hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring",
            )}
          >
            {t("task:storageAdvisoryDetails")}
            <IconChevronDown
              className={`size-3 transition-transform ${detailsOpen ? "rotate-180" : ""}`}
              aria-hidden="true"
            />
          </button>
          <button
            type="button"
            aria-label={t("task:dismiss")}
            data-testid="session-delivery-storage-dismiss"
            onClick={onDismiss}
            className={controlSizingClassName(
              "icon",
              "inline-flex shrink-0 cursor-pointer items-center justify-center rounded hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring",
            )}
          >
            <IconX className="size-3" aria-hidden="true" />
          </button>
        </span>
      </ComposerWarningRow>
      {detailsOpen && <NoticeDetails health={health} view={view} />}
    </>
  );
}

function StorageNoticeSummary({
  health,
  view,
  primaryLabel,
  stale,
}: {
  health: RuntimeStorageHealth;
  view: NoticeView;
  primaryLabel: string;
  stale: boolean;
}) {
  const { t } = useTranslation();
  const usageLabel = view.usage ? t("task:storageAdvisoryUsage", { usage: view.usage }) : null;
  return (
    <span className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden text-xs">
      {stale && (
        <span className="shrink-0 font-medium">{t("task:storageAdvisoryLastReported")}:</span>
      )}
      {view.remote && health.executor_label && (
        <>
          <span className="max-w-[45%] shrink-0 truncate" title={health.executor_label}>
            {t("task:storageAdvisoryRemotePrefix", { executor: health.executor_label })}
          </span>{" "}
        </>
      )}
      <span className="min-w-0 font-medium break-words">
        {view.pressure ? primaryLabel : t("task:storageAdvisoryTitle")}
      </span>
      {view.pressure && health.failure_storage?.reason === "disk_space_low" && usageLabel && (
        <span className="text-muted-foreground hidden shrink-0 tabular-nums md:inline">
          {usageLabel}
        </span>
      )}
      {!view.pressure && health.available_bytes !== undefined && (
        <span className="text-muted-foreground hidden shrink-0 tabular-nums md:inline">
          {t("task:storageAdvisoryFree", { free: formatBytes(health.available_bytes) })}
        </span>
      )}
      {!view.pressure && view.usage && (
        <span
          aria-label={usageLabel ?? undefined}
          className="shrink-0 rounded bg-amber-500/15 px-1.5 py-0.5 font-medium text-amber-700 tabular-nums dark:text-amber-300"
        >
          {view.usage}%
        </span>
      )}
    </span>
  );
}
