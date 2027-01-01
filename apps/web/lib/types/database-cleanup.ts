import type { DatabaseStats } from "./system";

export type CleanupScope = "finished_or_archived" | "inactive";
export type CleanupAgeUnit = "days" | "weeks" | "months";

export type CleanupAge = {
  value: number;
  unit: CleanupAgeUnit;
};

export type CleanupCategoryId =
  | "tool_payloads"
  | "historical_diffs"
  | "cleanup_jobs"
  | "plan_revisions"
  | "duplicate_snapshots"
  | "orphan_payloads"
  | "delivery_data";

export type CleanupCategorySelection = {
  id: CleanupCategoryId;
  enabled: boolean;
  age?: CleanupAge;
};

export type CleanupSelection = {
  scope: CleanupScope;
  age: CleanupAge;
  categories: CleanupCategorySelection[];
};

export type CleanupCapability = {
  id: CleanupCategoryId;
  group: "standard" | "advanced";
  available: boolean;
  reason?: string;
};

export type CleanupSourceStatus = {
  key: string;
  status: "measured" | "unavailable" | "not_applicable" | string;
  size_bytes?: number;
  measured_at?: string;
  reason?: string;
  warning?: string;
};

export type CleanupGrowth = {
  from_day: string;
  to_day: string;
  delta_bytes: number;
  days: number;
};

export type CleanupStorageStatus = {
  driver?: string;
  sources: CleanupSourceStatus[];
  growth?: CleanupGrowth;
  reusable_bytes?: number;
  page_size?: number;
  freelist_count?: number;
  logical_only: boolean;
  physical_breakdown_available?: boolean;
  sampled_at?: string;
  database?: DatabaseStats;
  backup_directory?: string;
  free_bytes?: number;
  free_reason?: string;
  backup_requirement_bytes?: number;
  backup_requirement_reason?: string;
  shrink_requirement_bytes?: number;
};

export type CleanupCategoryEstimate = {
  id: CleanupCategoryId;
  enabled: boolean;
  age: CleanupAge;
  cutoff: string;
  rows: number;
  logical_removal_bytes: number;
  allocated_bytes: number;
  external_storage_bytes: number;
  disk_savings_known: boolean;
  available: boolean;
  reason?: string;
  complete: boolean;
  skipped?: Record<string, number>;
};

export type CleanupCoverage = {
  complete: boolean;
  partial: boolean;
  checked: number;
  limit_reached?: boolean;
  reason?: string;
};

export type CleanupOperationView = {
  id?: string;
  preview_id?: string;
  kind: string;
  state: "running" | "succeeded" | "partial" | "failed" | "cancelled" | string;
  phase: string;
  scope?: CleanupScope;
  selection_digest?: string;
  categories?: CleanupCategoryEstimate[];
  selected_estimate_bytes?: number;
  coverage?: CleanupCoverage;
  checked?: number;
  skipped?: Record<string, number>;
  started_at?: string;
  finished_at?: string;
  updated_at?: string;
  expires_at?: string;
  expired?: boolean;
  stale?: boolean;
  error?: string;
  manifest_digest?: string;
};

export type CleanupBackupResult = {
  choice: string;
  state: string;
  verified: boolean;
  size_bytes?: number;
  completed_at?: string;
  error?: string;
  /** Old diffs already missing when the backup ran. */
  unavailable_turns?: number;
};

export type CleanupShrinkResult = {
  state: string;
  requested: boolean;
  started_at?: string;
  finished_at?: string;
  size_before?: number;
  size_after?: number;
  wal_before?: number;
  wal_after?: number;
  reclaimed_bytes?: number;
  free_before?: number;
  free_after?: number;
  error?: string;
};

export type CleanupStageResult = {
  state: string;
  applied_rows?: number;
  removed_bytes?: number;
  pages_committed?: number;
  skipped?: Record<string, number>;
  error?: string;
};

export type CleanupMeasurementRange = {
  before?: number;
  after?: number;
};

export type CleanupRunMeasurements = {
  database?: CleanupMeasurementRange;
  wal?: CleanupMeasurementRange;
  backups?: CleanupMeasurementRange;
  recovery?: CleanupMeasurementRange;
  disk_free?: CleanupMeasurementRange;
  database_delta?: number;
  net_disk_delta?: number;
  available?: boolean;
  reason?: string;
};

export type CleanupRunView = {
  id?: string;
  request_id?: string;
  preview_id?: string;
  state: "running" | "succeeded" | "partial" | "failed" | "cancelled" | string;
  phase: string;
  cancel_requested?: boolean;
  cancel_allowed?: boolean;
  started_at?: string;
  updated_at?: string;
  finished_at?: string;
  applied_rows?: number;
  removed_bytes?: number;
  pages_committed?: number;
  skipped?: Record<string, number>;
  error?: string;
  backup?: CleanupBackupResult;
  cleanup?: CleanupStageResult;
  shrink?: CleanupShrinkResult;
  measurements?: CleanupRunMeasurements;
  stale?: boolean;
};

export type CleanupScheduleCategory = {
  id: CleanupCategoryId;
  enabled: boolean;
  age: CleanupAge;
};

export type CleanupScheduleRule = {
  id: string;
  source: string;
  scope: CleanupScope;
  age?: CleanupAge;
  categories: CleanupScheduleCategory[];
  enabled: boolean;
  backup_choice?: string;
  preparation_state?: string;
  approved_revision?: number;
  policy_revision?: number;
  next_due_at?: string;
  last_outcome?: string;
};

export type CleanupScheduleView = {
  revision: number;
  enabled: boolean;
  scope?: CleanupScope;
  age?: CleanupAge;
  categories?: CleanupCategorySelection[];
  backup_choice?: string;
  preparation_state?: string;
  approved_revision?: number;
  next_due_at?: string;
  last_outcome?: string;
  disabled_reason?: string;
  rules?: CleanupScheduleRule[];
  replaced?: boolean;
};

export type CleanupAdoptionView = {
  adopted: boolean;
  status: string;
  reason?: string;
  adopted_at?: string;
};

export type CleanupRunLookup = {
  run_id: string;
  retained: boolean;
};

export type DatabaseCleanupStatus = {
  supported: boolean;
  generation: number;
  phase: string;
  capabilities: CleanupCapability[];
  storage: CleanupStorageStatus;
  active?: CleanupOperationView;
  last?: CleanupOperationView;
  run?: CleanupRunView;
  run_lookup?: CleanupRunLookup;
  schedule?: CleanupScheduleView;
  adoption?: CleanupAdoptionView;
  operation_id?: string;
  preview_id?: string;
  preview_expires_at?: string;
  preview_expired?: boolean;
  preview_stale?: boolean;
  manifest_digest?: string;
};

export type CleanupRunRequest = {
  preview_id: string;
  request_id?: string;
  backup_choice?: "backup" | "skip";
  shrink?: boolean;
};

export type CleanupScheduleUpdate = {
  revision: number;
  enabled: boolean;
  scope?: CleanupScope;
  age?: CleanupAge;
  categories?: CleanupCategorySelection[];
  backup_choice?: "backup" | "skip";
};

export const CLEANUP_CATEGORY_ORDER: CleanupCategoryId[] = [
  "tool_payloads",
  "historical_diffs",
  "cleanup_jobs",
  "plan_revisions",
  "duplicate_snapshots",
  "orphan_payloads",
  "delivery_data",
];

export const CLEANUP_STANDARD_CATEGORIES: CleanupCategoryId[] = [
  "tool_payloads",
  "historical_diffs",
  "cleanup_jobs",
];

export const CLEANUP_ADVANCED_CATEGORIES: CleanupCategoryId[] = [
  "plan_revisions",
  "duplicate_snapshots",
  "orphan_payloads",
  "delivery_data",
];

export function defaultCleanupSelection(): CleanupSelection {
  return {
    scope: "finished_or_archived",
    age: { value: 30, unit: "days" },
    categories: CLEANUP_STANDARD_CATEGORIES.map((id) => ({ id, enabled: true })),
  };
}
