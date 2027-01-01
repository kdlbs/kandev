import { useState, type ReactNode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { SettingsTargetProvider } from "@/components/settings/settings-target-provider";
import type { DatabaseCleanupController } from "@/hooks/domains/system/use-database-cleanup";
import type { DatabaseStatsQueryResult } from "@/hooks/domains/system/use-database-stats";
import type {
  CleanupCategoryEstimate,
  CleanupOperationView,
  CleanupRunView,
  DatabaseCleanupStatus,
} from "@/lib/types/database-cleanup";
import type { DatabaseStats } from "@/lib/types/system";

export const CLEANUP_NOW = "2026-12-18T12:00:00Z";

// i18n-exempt: test fixture identity, never rendered as localized copy.
export const CLEANUP_ADMIN_AUTH = {
  mode: "enabled" as const,
  authenticated: true,
  user: {
    id: "user-1",
    email: "admin@example.com",
    display_name: "Admin User",
    role: "admin" as const,
    status: "active" as const,
  },
};

export const CLEANUP_MEMBER_AUTH = {
  ...CLEANUP_ADMIN_AUTH,
  user: { ...CLEANUP_ADMIN_AUTH.user, id: "user-2", role: "member" as const },
};

const ALL_CAPABILITIES = [
  "tool_payloads",
  "historical_diffs",
  "cleanup_jobs",
  "plan_revisions",
  "duplicate_snapshots",
  "orphan_payloads",
  "delivery_data",
] as const;

export function cleanupDatabaseStats(overrides: Partial<DatabaseStats> = {}): DatabaseStats {
  return {
    driver: "sqlite",
    path: "/data/kandev.db",
    backup_directory: "/data/backups",
    size_bytes: 2 * 1024 ** 3,
    wal_size_bytes: 16 * 1024 ** 2,
    message_content_bytes: 256 * 1024 ** 2,
    message_metadata_bytes: 512 * 1024 ** 2,
    message_payload_bytes: 1024 ** 3,
    git_snapshot_bytes: 128 * 1024 ** 2,
    logical_stats_state: "ready",
    logical_stats_measured_at: CLEANUP_NOW,
    metadata_stale: false,
    metadata_measured_at: CLEANUP_NOW,
    schema_version: "42",
    last_backup_at: CLEANUP_NOW,
    ...overrides,
  };
}

export function cleanupStats(
  overrides: Partial<DatabaseStatsQueryResult> = {},
): DatabaseStatsQueryResult {
  return {
    database: cleanupDatabaseStats(),
    isLoading: false,
    error: null,
    reload: vi.fn().mockResolvedValue(undefined),
    retry: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  };
}

export function cleanupCategoryEstimate(
  overrides: Partial<CleanupCategoryEstimate> = {},
): CleanupCategoryEstimate {
  return {
    id: "tool_payloads",
    enabled: true,
    age: { value: 30, unit: "days" },
    cutoff: "2026-11-18T12:00:00Z",
    rows: 12,
    logical_removal_bytes: 1024 ** 3,
    allocated_bytes: 1024 ** 3,
    external_storage_bytes: 0,
    disk_savings_known: false,
    available: true,
    complete: true,
    skipped: {},
    ...overrides,
  };
}

export function readyCleanupOperation(
  overrides: Partial<CleanupOperationView> = {},
): CleanupOperationView {
  return {
    id: "preview-1",
    preview_id: "preview-1",
    kind: "analysis",
    state: "succeeded",
    phase: "succeeded",
    scope: "finished_or_archived",
    selection_digest: "digest-1",
    categories: [
      cleanupCategoryEstimate(),
      cleanupCategoryEstimate({
        id: "historical_diffs",
        rows: 5,
        logical_removal_bytes: 512 * 1024 ** 2,
        allocated_bytes: 512 * 1024 ** 2,
      }),
      cleanupCategoryEstimate({
        id: "cleanup_jobs",
        rows: 3,
        logical_removal_bytes: 256 * 1024 ** 2,
        allocated_bytes: 256 * 1024 ** 2,
      }),
    ],
    selected_estimate_bytes: 1792 * 1024 ** 2,
    coverage: { complete: true, partial: false, checked: 42 },
    checked: 42,
    skipped: {},
    started_at: "2026-12-18T11:00:00Z",
    finished_at: "2026-12-18T11:01:00Z",
    updated_at: "2026-12-18T11:01:00Z",
    expires_at: "2099-01-01T00:00:00Z",
    manifest_digest: "manifest-1",
    ...overrides,
  };
}

export function cleanupStatus(
  overrides: Partial<DatabaseCleanupStatus> = {},
): DatabaseCleanupStatus {
  return {
    supported: true,
    generation: 1,
    phase: "idle",
    capabilities: ALL_CAPABILITIES.map((id) => ({
      id,
      group:
        id === "plan_revisions" ||
        id === "duplicate_snapshots" ||
        id === "orphan_payloads" ||
        id === "delivery_data"
          ? "advanced"
          : "standard",
      available: true,
    })),
    storage: {
      driver: "sqlite",
      sources: [
        {
          key: "database",
          status: "measured",
          size_bytes: 2 * 1024 ** 3,
          measured_at: CLEANUP_NOW,
        },
        {
          key: "wal",
          status: "measured",
          size_bytes: 16 * 1024 ** 2,
          measured_at: CLEANUP_NOW,
        },
        {
          key: "backups",
          status: "measured",
          size_bytes: 1024 ** 3,
          measured_at: CLEANUP_NOW,
        },
        {
          key: "recovery",
          status: "measured",
          size_bytes: 0,
          measured_at: CLEANUP_NOW,
        },
      ],
      growth: {
        from_day: "2026-12-10",
        to_day: "2026-12-18",
        delta_bytes: 1024 ** 2,
        days: 8,
      },
      reusable_bytes: 128 * 1024 ** 2,
      page_size: 4096,
      freelist_count: 32768,
      logical_only: false,
      physical_breakdown_available: true,
      sampled_at: CLEANUP_NOW,
      database: cleanupDatabaseStats(),
      backup_directory: "/data/backups",
      free_bytes: 8 * 1024 ** 3,
      backup_requirement_bytes: 3 * 1024 ** 3,
      shrink_requirement_bytes: 5 * 1024 ** 3,
    },
    ...overrides,
  };
}

export function readyCleanupStatus(
  overrides: Partial<DatabaseCleanupStatus> = {},
): DatabaseCleanupStatus {
  return cleanupStatus({
    last: readyCleanupOperation(),
    preview_id: "preview-1",
    preview_expires_at: "2099-01-01T00:00:00Z",
    manifest_digest: "manifest-1",
    ...overrides,
  });
}

export function terminalRun(overrides: Partial<CleanupRunView> = {}): CleanupRunView {
  return {
    id: "run-1",
    request_id: "request-1",
    preview_id: "preview-1",
    state: "succeeded",
    phase: "complete",
    started_at: "2026-12-18T11:01:00Z",
    updated_at: "2026-12-18T11:02:00Z",
    finished_at: "2026-12-18T11:02:00Z",
    applied_rows: 20,
    removed_bytes: 1792 * 1024 ** 2,
    pages_committed: 4,
    backup: {
      choice: "backup",
      state: "verified",
      verified: true,
      size_bytes: 1792 * 1024 ** 2,
      completed_at: "2026-12-18T11:01:30Z",
    },
    cleanup: {
      state: "succeeded",
      applied_rows: 20,
      removed_bytes: 1792 * 1024 ** 2,
      pages_committed: 4,
    },
    shrink: {
      state: "succeeded",
      requested: true,
      size_before: 2 * 1024 ** 3,
      size_after: 512 * 1024 ** 2,
      reclaimed_bytes: 1536 * 1024 ** 2,
    },
    measurements: {
      database: { before: 2 * 1024 ** 3, after: 512 * 1024 ** 2 },
      net_disk_delta: 1024 ** 2,
      database_delta: -1536 * 1024 ** 2,
      available: true,
    },
    ...overrides,
  };
}

export function cleanupController(
  overrides: Partial<DatabaseCleanupController> = {},
): DatabaseCleanupController {
  return {
    status: readyCleanupStatus(),
    isLoading: false,
    isRefreshing: false,
    error: null,
    actionError: null,
    pending: false,
    acceptedOperationId: null,
    acceptedKind: null,
    refresh: vi.fn().mockResolvedValue(undefined),
    analyze: vi.fn().mockResolvedValue("preview-new"),
    run: vi.fn().mockResolvedValue("run-new"),
    cancel: vi.fn().mockResolvedValue(undefined),
    shrink: vi.fn().mockResolvedValue(undefined),
    saveSchedule: vi.fn().mockResolvedValue({
      revision: 1,
      enabled: false,
    }),
    clearActionError: vi.fn(),
    ...overrides,
  };
}

export function CleanupTestProviders({
  children,
  auth = CLEANUP_ADMIN_AUTH,
  revealTarget = () => undefined,
}: {
  children: ReactNode;
  auth?: typeof CLEANUP_ADMIN_AUTH | typeof CLEANUP_MEMBER_AUTH;
  revealTarget?: (element: HTMLElement) => void;
}) {
  const [queryClient] = useState(() => new QueryClient());
  return (
    <QueryClientProvider client={queryClient}>
      <StateProvider initialState={{ auth }}>
        <TooltipProvider delayDuration={0}>
          <SettingsTargetProvider revealTarget={revealTarget}>{children}</SettingsTargetProvider>
        </TooltipProvider>
      </StateProvider>
    </QueryClientProvider>
  );
}
