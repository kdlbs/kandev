import type { StorageSystemTemporarySummary, StorageTemporaryIssue } from "@/lib/types/system";

// i18n-exempt: stable backend error marker from older storage snapshots.
const LEGACY_DEADLINE_WARNING = "context deadline exceeded";
const TEMPORARY_WARNING_LIMIT = 10;

type Translate = (key: string, options?: Record<string, unknown>) => string;

export function normalizeTemporaryWarnings(warnings: string[]): {
  values: string[];
  includesDeadline: boolean;
} {
  const values: string[] = [];
  let includesDeadline = false;
  for (const warning of warnings) {
    for (const line of warning.split(/\r?\n/)) {
      const value = line.trim();
      if (!value) continue;
      if (value === LEGACY_DEADLINE_WARNING) {
        includesDeadline = true;
        continue;
      }
      if (values.includes(value) || values.length >= TEMPORARY_WARNING_LIMIT) continue;
      values.push(value);
    }
  }
  return { values, includesDeadline };
}

export function temporaryIssues(summary: StorageSystemTemporarySummary): StorageTemporaryIssue[] {
  if (summary.issues?.length) return summary.issues;
  const issues: StorageTemporaryIssue[] = [];
  for (const root of summary.roots) {
    for (const issue of root.issues ?? []) {
      const current = issues.find((entry) => entry.code === issue.code);
      if (!current) {
        issues.push({
          ...issue,
          sample_paths: issue.sample_paths?.slice(0, TEMPORARY_WARNING_LIMIT),
        });
        continue;
      }
      current.count += issue.count;
      for (const path of issue.sample_paths ?? []) {
        if (current.sample_paths?.length === TEMPORARY_WARNING_LIMIT) break;
        if (!current.sample_paths?.includes(path)) {
          current.sample_paths = [...(current.sample_paths ?? []), path];
        }
      }
    }
  }
  return issues;
}

export function temporaryIssueSentence(
  t: Translate,
  issue: StorageTemporaryIssue,
): string | undefined {
  if (!Number.isSafeInteger(issue.count) || issue.count <= 0) return undefined;
  switch (issue.code) {
    case "permission_denied":
      return t("system:storageTemporaryPermissionIssue", { count: issue.count });
    case "read_failed":
      return t("system:storageTemporaryReadIssue", { count: issue.count });
    default:
      return undefined;
  }
}

export function temporaryIssueDetail(
  t: Translate,
  issue: StorageTemporaryIssue,
): string | undefined {
  if (!Number.isSafeInteger(issue.count) || issue.count <= 0) return undefined;
  return t("system:storageTemporaryIssueDetail", { code: issue.code, count: issue.count });
}

export function temporaryExcludedCount(summary: StorageSystemTemporarySummary): number {
  if (Number.isSafeInteger(summary.excluded_count) && (summary.excluded_count ?? 0) > 0) {
    return summary.excluded_count ?? 0;
  }
  return summary.roots.reduce((total, root) => total + (root.excluded_count ?? 0), 0);
}
