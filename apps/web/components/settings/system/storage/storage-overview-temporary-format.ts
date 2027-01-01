import type { StorageSystemTemporarySummary } from "@/lib/types/system";
import { formatGigabytes } from "./storage-units";

type Translate = (key: string, options?: Record<string, unknown>) => string;

const STORAGE_UNAVAILABLE_VALUE_KEY = "system:storageUnavailableValue";

function measuredBytes(value: number | undefined): number | undefined {
  if (value === undefined || !Number.isFinite(value) || value < 0) return undefined;
  return value;
}

function temporaryRootStatus(
  t: Translate,
  status: StorageSystemTemporarySummary["status"],
): string {
  switch (status) {
    case "measured":
      return t("system:storageSystemTemporaryComplete");
    case "partial":
      return t("system:storageSystemTemporaryPartial");
    case "unavailable":
      return t("system:storageSystemTemporaryUnavailable");
    case "not_applicable":
      return t("system:storageSystemTemporaryNotApplicable");
  }
}

export function temporaryRootLine(
  t: Translate,
  root: NonNullable<StorageSystemTemporarySummary["roots"]>[number],
): string {
  const path =
    root.requested_path === root.path
      ? root.path
      : t("system:storageSystemTemporaryResolvedRoot", {
          requested: root.requested_path,
          resolved: root.path,
        });
  let value: string;
  if (root.status === "unavailable" || root.status === "not_applicable") {
    value = temporaryRootStatus(t, root.status);
  } else if (root.size_bytes === undefined) {
    value = t(STORAGE_UNAVAILABLE_VALUE_KEY);
  } else {
    value = formatGigabytes(root.size_bytes);
  }
  const line = t("system:storageSystemTemporaryRoot", {
    path,
    size: value,
    status: temporaryRootStatus(t, root.status),
  });
  return [
    line,
    root.skipped_count
      ? t("system:storageSystemTemporarySkippedCount", { count: root.skipped_count })
      : undefined,
  ]
    .filter(Boolean)
    .join(" · ");
}

export function temporarySummaryBytes(summary: StorageSystemTemporarySummary): number | undefined {
  if (summary.status === "unavailable" || summary.status === "not_applicable") {
    return undefined;
  }
  return measuredBytes(summary.size_bytes);
}

export function temporarySummaryValue(
  t: Translate,
  summary: StorageSystemTemporarySummary,
): string {
  if (summary.status === "unavailable") {
    return t(STORAGE_UNAVAILABLE_VALUE_KEY);
  }
  if (summary.status === "not_applicable") {
    return t("system:storageNotApplicableValue");
  }
  const sizeBytes = temporarySummaryBytes(summary);
  if (sizeBytes === undefined) {
    return t(STORAGE_UNAVAILABLE_VALUE_KEY);
  }
  return formatGigabytes(sizeBytes);
}

export function temporarySummaryDetail(
  t: Translate,
  status: StorageSystemTemporarySummary["status"],
): string {
  switch (status) {
    case "partial":
      return t("system:storageSystemTemporaryPartialDetail");
    case "unavailable":
      return t("system:storageSystemTemporaryUnavailableDetail");
    case "not_applicable":
      return t("system:storageSystemTemporaryNotApplicableDetail");
    case "measured":
      return t("system:storageSystemTemporaryCompleteDetail");
  }
}
