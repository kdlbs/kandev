import type { StorageMaintenanceRun, StorageRunState } from "@/lib/types/system";

export type StorageRunDisplayStatus =
  | "queued"
  | "running"
  | "succeeded"
  | "failed"
  | "cancelled"
  | "skipped_busy"
  | "incomplete"
  | "partial"
  | "unknown";

export type StorageHistoryIssueCategory =
  | "entries_changed"
  | "entries_preserved"
  | "unreadable"
  | "delete_failed"
  | "boundary_preserved"
  | "entry_limit"
  | "deadline"
  | "policy_changed"
  | "cancelled"
  | "other"
  | "unknown";

export interface StorageGoCacheOutcome {
  reclaimedBytes: number;
  bytesBefore: number | null;
  bytesBeforeComplete: boolean;
  bytesAfter: number | null;
  reason: string | null;
  skippedChangedCount: number;
  hotProtected: boolean;
  canContinue: boolean;
  canContinueKnown: boolean;
  skipped: boolean;
  partial: boolean;
  issueCategories: StorageHistoryIssueCategory[];
  hasUnknownIssue: boolean;
  otherProvidersSkipped: boolean;
}

export interface StorageGoCacheZeroComparison {
  bytesBefore: number;
  triggerBytes: number;
}

export interface StorageRunSummary {
  status: StorageRunDisplayStatus;
  goCache: StorageGoCacheOutcome | null;
  goCacheZeroComparison: StorageGoCacheZeroComparison | null;
  hasOtherProviders: boolean;
  hasProviderError: boolean;
  hasNonGoProviderError: boolean;
  otherProvidersSkipped: boolean;
  busyPolicyEnabled: boolean;
}

const RESERVED_RESULT_KEYS = new Set(["skipped_providers", "busy_resources", "run_id", "state"]);
const USEFUL_BYTE_FIELDS = [
  "reclaimed_bytes",
  "quarantined_bytes",
  "deleted_bytes",
  "bytes_reclaimed",
] as const;
const FREED_BYTE_FIELDS_BY_PROVIDER: Readonly<Record<string, readonly string[]>> = {
  go_cache: ["reclaimed_bytes"],
  workspace_dependencies: ["reclaimed_bytes"],
  docker_build_cache: ["bytes_reclaimed"],
  docker_unused_images: ["bytes_reclaimed"],
  quarantine: ["deleted_bytes"],
};
const PRESERVED_STATES: readonly StorageRunState[] = [
  "queued",
  "running",
  "cancelled",
  "skipped_busy",
];
const KNOWN_STATES = new Set<string>([...PRESERVED_STATES, "succeeded", "failed"]);
const INCOMPLETE_REASONS = new Set([
  "incomplete_scan",
  "cleanup_in_progress",
  "cleanup_time_limit",
  "cleanup_policy_changed",
  "cleanup_no_progress",
  "cleanup_scan_restart_limit",
  "cache_scan_invalidated",
]);
const INCOMPLETE_ISSUES = new Set([
  "entry_limit_reached",
  "cleanup_deadline_reached",
  "cache_scan_invalidated",
  "path_changed_or_unsafe",
]);
const RETIRED_INFORMATIONAL_ISSUES = new Set(["hot_entries_protected", "cleanup_target_unmet"]);

const ISSUE_CATEGORY_BY_CODE: Readonly<Record<string, StorageHistoryIssueCategory>> = {
  cache_parent_changed: "entries_changed",
  path_changed_or_unsafe: "entries_changed",
  entry_read_failed: "unreadable",
  entry_delete_failed: "delete_failed",
  symlink_skipped: "entries_preserved",
  unsupported_entry_skipped: "entries_preserved",
  directory_depth_limit_reached: "entries_preserved",
  filesystem_boundary_skipped: "boundary_preserved",
  cache_root_changed: "boundary_preserved",
  directory_read_failed: "unreadable",
  directory_open_failed: "unreadable",
  entry_limit_reached: "entry_limit",
  cleanup_deadline_reached: "deadline",
  cleanup_cancelled: "cancelled",
  cache_scan_invalidated: "entries_changed",
  hot_entries_protected: "entries_preserved",
  cleanup_target_unmet: "entries_preserved",
  cleanup_time_limit: "deadline",
};

// A recognized failure category already explains a raw cause. Progress and
// stop categories do not, so uncovered raw errors stay visible beside them.
const FAILURE_CATEGORIES: ReadonlySet<StorageHistoryIssueCategory> = new Set([
  "entries_changed",
  "entries_preserved",
  "unreadable",
  "delete_failed",
  "boundary_preserved",
  "unknown",
]);

function recordValue(value: unknown): Record<string, unknown> | undefined {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function runResultRecord(result: Record<string, unknown>): Record<string, unknown> {
  return recordValue(result.result) ?? result;
}

function finiteNonNegative(value: unknown): number | null {
  return typeof value === "number" && Number.isFinite(value) && value >= 0 ? value : null;
}

export function storageFreedBytes(result: Record<string, unknown>): number {
  const outer = recordValue(result.result) ?? result;
  return Object.entries(FREED_BYTE_FIELDS_BY_PROVIDER).reduce((total, [name, fields]) => {
    const provider = recordValue(outer[name]);
    const cleanup = recordValue(provider?.result) ?? provider;
    const bytes = fields
      .map((field) => finiteNonNegative(cleanup?.[field]))
      .find((value) => value !== null);
    return bytes === undefined || bytes === null ? total : total + bytes;
  }, 0);
}

function providerEntries(result: Record<string, unknown>): Array<[string, unknown]> {
  return Object.entries(runResultRecord(result)).filter(
    ([name]) => !RESERVED_RESULT_KEYS.has(name),
  );
}

function providerHasFailure(entry: unknown): boolean {
  const provider = recordValue(entry);
  if (!provider) return true;
  const error = provider.error;
  if (error !== undefined && error !== null) {
    if (typeof error !== "string" || error.trim() !== "") return true;
  }
  const result = provider.result;
  if (result === undefined || result === null) return false;
  const record = recordValue(result);
  if (!record) return true;
  if (record.partial === true) return true;
  const issues = record.errors;
  if (issues !== undefined) {
    if (!Array.isArray(issues) || issues.some((issue) => typeof issue !== "string")) return true;
    if (issues.length > 0) return true;
  }
  const failedCount = record.failed;
  return typeof failedCount === "number" && failedCount > 0;
}

function expectedGoCacheProgress(
  providers: Array<[string, unknown]>,
  message: string | undefined,
): boolean {
  const goCache = recordValue(providers.find(([name]) => name === "go_cache")?.[1]);
  const cleanup = recordValue(goCache?.result);
  if (!goCache || !cleanup) return false;
  if (!hasGoCacheProgress(cleanup) || !hasAllowedProgressIssues(cleanup.errors)) return false;
  if (!progressTextOnly(goCache.error)) return false;
  if (message !== undefined && !progressTextOnly(message)) return false;
  return providers.every(([name, entry]) => name === "go_cache" || !providerHasFailure(entry));
}

function hasGoCacheProgress(cleanup: Record<string, unknown>): boolean {
  const reason = typeof cleanup.reason === "string" ? cleanup.reason : "";
  const errors = Array.isArray(cleanup.errors) ? cleanup.errors : [];
  return (
    (INCOMPLETE_REASONS.has(reason) &&
      (reason !== "cache_scan_invalidated" || errors.length > 0)) ||
    cleanup.can_continue === true
  );
}

function hasAllowedProgressIssues(value: unknown): boolean {
  if (value === undefined) return true;
  if (!Array.isArray(value)) return false;
  return value.every(
    (issue) =>
      typeof issue === "string" &&
      (INCOMPLETE_ISSUES.has(issue) || RETIRED_INFORMATIONAL_ISSUES.has(issue)),
  );
}

function progressTextOnly(value: unknown): boolean {
  if (value === undefined || value === null || value === "") return true;
  if (typeof value !== "string") return false;
  return rawErrorTokens(value).every(
    (token) => INCOMPLETE_ISSUES.has(token) || RETIRED_INFORMATIONAL_ISSUES.has(token),
  );
}

function retiredGoCacheInformationOnly(entry: unknown): boolean {
  const provider = recordValue(entry);
  const cleanup = recordValue(provider?.result);
  if (!provider || !cleanup || !Array.isArray(cleanup.errors) || cleanup.errors.length === 0) {
    return false;
  }
  if (
    cleanup.errors.some(
      (issue) => typeof issue !== "string" || !RETIRED_INFORMATIONAL_ISSUES.has(issue),
    )
  ) {
    return false;
  }
  return progressTextOnly(provider.error);
}

function providerUsefulBytes(entry: unknown): number {
  const result = recordValue(recordValue(entry)?.result);
  if (!result) return 0;
  return USEFUL_BYTE_FIELDS.reduce((total, field) => {
    const value = finiteNonNegative(result[field]);
    return value !== null ? total + value : total;
  }, 0);
}

function hasUsefulWork(
  providers: Array<[string, unknown]>,
  goCache: StorageGoCacheOutcome | null,
): boolean {
  if (goCache !== null && goCache.reclaimedBytes > 0) return true;
  return providers.some(([, entry]) => providerUsefulBytes(entry) > 0);
}

function legacyParentChange(text: string): boolean {
  return /parent changed/i.test(text);
}

function rawErrorTokens(text: string): string[] {
  return text
    .split(/[\n,]/)
    .map((token) => token.trim())
    .filter(Boolean)
    .map((token) => token.replace(/^[a-z_][a-z0-9_]*:\s*/i, ""));
}

function hasIdentityEvidence(issues: unknown, texts: string[]): boolean {
  if (Array.isArray(issues) && issues.includes("cache_parent_changed")) return true;
  return texts.some((text) => legacyParentChange(text));
}

function categoryForCode(code: string): StorageHistoryIssueCategory | undefined {
  return Object.prototype.hasOwnProperty.call(ISSUE_CATEGORY_BY_CODE, code)
    ? ISSUE_CATEGORY_BY_CODE[code]
    : undefined;
}

function issueCategory(issue: unknown, identityChanged: boolean): StorageHistoryIssueCategory {
  if (typeof issue !== "string") return "unknown";
  if (identityChanged && (issue === "entry_read_failed" || issue === "entry_delete_failed")) {
    return "entries_changed";
  }
  return categoryForCode(issue) ?? "unknown";
}

function goCacheIssueCategories(
  issues: unknown,
  providerError: unknown,
  message: string | undefined,
): { categories: StorageHistoryIssueCategory[]; hasUnknownIssue: boolean } {
  const texts = [providerError, message].filter((text): text is string => typeof text === "string");
  const identityChanged = hasIdentityEvidence(issues, texts);
  let unrelatedCause = false;
  if (typeof providerError === "string") {
    for (const token of rawErrorTokens(providerError)) {
      if (legacyParentChange(token)) continue;
      if (categoryForCode(token) === undefined) unrelatedCause = true;
    }
  }
  const foldIdentityFailures = identityChanged && !unrelatedCause;
  const categories: StorageHistoryIssueCategory[] = [];
  const seen = new Set<StorageHistoryIssueCategory>();
  let hasUnknownIssue = false;
  const add = (category: StorageHistoryIssueCategory) => {
    if (category === "unknown") hasUnknownIssue = true;
    if (seen.has(category)) return;
    seen.add(category);
    categories.push(category);
  };
  if (issues !== undefined && issues !== null) {
    const list = Array.isArray(issues) ? issues : [undefined];
    for (const issue of list) add(issueCategory(issue, foldIdentityFailures));
  }
  if (identityChanged) add("entries_changed");
  if (unrelatedCause && !categories.some((category) => FAILURE_CATEGORIES.has(category))) {
    add("other");
  }
  return { categories, hasUnknownIssue };
}

/**
 * Reads Go-cache bytes and issue evidence from a maintenance result. The
 * returned outcome keeps stored payloads untouched and never turns retained
 * issue samples into exact counts.
 */
export function storageGoCacheResultSummary(
  result: Record<string, unknown>,
  message?: string,
): StorageGoCacheOutcome | null {
  const outer = recordValue(result.result) ?? result;
  const provider = recordValue(outer.go_cache);
  const cleanup = recordValue(provider?.result) ?? provider;
  if (!cleanup) return null;
  const reclaimedBytes = finiteNonNegative(cleanup.reclaimed_bytes);
  if (reclaimedBytes === null) return null;
  const { categories, hasUnknownIssue } = goCacheIssueCategories(
    cleanup.errors,
    provider?.error,
    message,
  );
  const reason = typeof cleanup.reason === "string" ? cleanup.reason : null;
  const skippedChangedCount = finiteNonNegative(cleanup.skipped_changed_count) ?? 0;
  const hotProtected = cleanup.hot_protected === true;
  const canContinue = cleanup.can_continue === true;
  const canContinueKnown = typeof cleanup.can_continue === "boolean";
  addDerivedGoCacheIssueCategories(categories, reason, skippedChangedCount, hotProtected);
  const skippedProviders = recordValue(outer.skipped_providers);
  return {
    reclaimedBytes,
    bytesBefore: finiteNonNegative(cleanup.bytes_before),
    bytesBeforeComplete: cleanup.bytes_before_complete === true,
    bytesAfter: finiteNonNegative(cleanup.bytes_after),
    reason,
    skippedChangedCount,
    hotProtected,
    canContinue,
    canContinueKnown,
    skipped: cleanup.skipped === true,
    partial:
      (cleanup.partial === true || (Array.isArray(cleanup.errors) && cleanup.errors.length > 0)) &&
      !retiredGoCacheInformationOnly(provider),
    issueCategories: categories,
    hasUnknownIssue,
    otherProvidersSkipped: Boolean(skippedProviders && Object.keys(skippedProviders).length > 0),
  };
}

function addDerivedGoCacheIssueCategories(
  categories: StorageHistoryIssueCategory[],
  reason: string | null,
  skippedChangedCount: number,
  hotProtected: boolean,
): void {
  const derived: Array<[boolean, StorageHistoryIssueCategory]> = [
    [reason === "cleanup_time_limit", "deadline"],
    [reason === "cleanup_policy_changed", "policy_changed"],
    [
      reason === "cache_scan_invalidated" ||
        reason === "cleanup_scan_restart_limit" ||
        skippedChangedCount > 0,
      "entries_changed",
    ],
    [
      reason === "cleanup_target_unmet" || reason === "cleanup_no_progress" || hotProtected,
      "entries_preserved",
    ],
  ];
  for (const [present, category] of derived) {
    if (present && !categories.includes(category)) categories.push(category);
  }
}

function completeUnchangedZero(
  goCache: StorageGoCacheOutcome | null,
): goCache is StorageGoCacheOutcome & { bytesBefore: number; bytesAfter: number } {
  return Boolean(
    goCache &&
    goCache.reclaimedBytes === 0 &&
    goCache.bytesBeforeComplete &&
    goCache.bytesBefore !== null &&
    goCache.bytesAfter !== null &&
    goCache.bytesBefore === goCache.bytesAfter &&
    !goCache.skipped &&
    !goCache.partial,
  );
}

function goCacheCleanupRecord(run: StorageMaintenanceRun): Record<string, unknown> | undefined {
  const outer = recordValue(runResultRecord(run.result));
  const provider = recordValue(outer?.go_cache);
  return recordValue(provider?.result) ?? provider;
}

function cleanGoCacheEvidence(cleanup: Record<string, unknown>): boolean {
  if (cleanup.skipped !== undefined && typeof cleanup.skipped !== "boolean") return false;
  if (cleanup.partial !== undefined && typeof cleanup.partial !== "boolean") return false;
  if (
    cleanup.reason !== undefined &&
    cleanup.reason !== null &&
    (typeof cleanup.reason !== "string" || cleanup.reason.trim() !== "")
  ) {
    return false;
  }
  if (
    cleanup.errors !== undefined &&
    cleanup.errors !== null &&
    (!Array.isArray(cleanup.errors) ||
      cleanup.errors.some((issue) => typeof issue !== "string") ||
      cleanup.errors.length > 0)
  ) {
    return false;
  }
  return true;
}

function snapshotGoCacheTrigger(run: StorageMaintenanceRun): number | null {
  const settings = recordValue(run.settings_snapshot);
  const goCacheSettings = recordValue(settings?.go_cache);
  return finiteNonNegative(goCacheSettings?.max_bytes);
}

function zeroGoCacheComparison(
  run: StorageMaintenanceRun,
  goCache: StorageGoCacheOutcome | null,
  hasProviderError: boolean,
): StorageGoCacheZeroComparison | null {
  if (run.state !== "succeeded" || hasProviderError || !completeUnchangedZero(goCache)) return null;
  const cleanup = goCacheCleanupRecord(run);
  if (!cleanup || !cleanGoCacheEvidence(cleanup)) return null;
  const triggerBytes = snapshotGoCacheTrigger(run);
  if (triggerBytes === null || triggerBytes <= 0 || goCache.bytesBefore > triggerBytes) return null;
  return { bytesBefore: goCache.bytesBefore, triggerBytes };
}

function deriveStatus(
  run: StorageMaintenanceRun,
  providers: Array<[string, unknown]>,
  goCache: StorageGoCacheOutcome | null,
  hasProviderError: boolean,
): StorageRunDisplayStatus {
  if (!KNOWN_STATES.has(run.state)) return "unknown";
  if (PRESERVED_STATES.includes(run.state)) return run.state;
  if (expectedGoCacheProgress(providers, run.message)) {
    return "incomplete";
  }
  if (hasProviderError) {
    return hasUsefulWork(providers, goCache) ? "partial" : "failed";
  }
  const goEntry = providers.find(([name]) => name === "go_cache")?.[1];
  if (run.state === "failed" && retiredGoCacheInformationOnly(goEntry)) return "succeeded";
  return run.state === "succeeded" ? "succeeded" : "failed";
}

/**
 * Derives one display outcome from every provider result. Stored run states and
 * payloads stay unchanged; unknown or malformed evidence stays a failure.
 */
export function storageRunSummary(run: StorageMaintenanceRun): StorageRunSummary {
  const providers = providerEntries(run.result);
  const hasProviderError = providers.some(([name, entry]) =>
    name === "go_cache" && retiredGoCacheInformationOnly(entry) ? false : providerHasFailure(entry),
  );
  const hasNonGoProviderError = providers.some(
    ([name, entry]) => name !== "go_cache" && providerHasFailure(entry),
  );
  const goCache = storageGoCacheResultSummary(run.result, run.message);
  const skippedProviders = recordValue(runResultRecord(run.result).skipped_providers);
  const settings = recordValue(run.settings_snapshot);
  const goCacheSettings = recordValue(settings?.go_cache);
  const hasOtherProviders = providers.some(([name]) => name !== "go_cache");
  return {
    status: deriveStatus(run, providers, goCache, hasProviderError),
    goCache,
    goCacheZeroComparison: zeroGoCacheComparison(run, goCache, hasProviderError),
    hasOtherProviders,
    hasProviderError,
    hasNonGoProviderError,
    otherProvidersSkipped: Boolean(skippedProviders && Object.keys(skippedProviders).length > 0),
    busyPolicyEnabled: goCacheSettings?.allow_cleanup_while_busy === true,
  };
}
