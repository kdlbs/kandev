// System pages — frontend types mirroring the
// `apps/backend/internal/system/` HTTP surface (see
// docs/specs/system-page/requirements/system-page.md "Backend surface").

import type { StorageSystemTemporarySummary } from "./system-storage";
import type { StorageRunState } from "./system-maintenance";
export type {
  StorageAdoptionResponse,
  StorageBusyResource,
  StorageBusyResponse,
  StorageOverviewResponse,
  StoragePolicyResponse,
  StorageQuarantineEntry,
  StorageQuarantinePurgeFailure,
  StorageQuarantinePurgeResult,
  StorageQuarantinePurgeScope,
  StorageRunState,
  StorageSettingsResponse,
} from "./system-maintenance";
export type {
  StorageDiskCapacityResponse,
  StorageSystemTemporarySummary,
  StorageTemporaryDiskCapacity,
  StorageTemporaryEntry,
  StorageTemporaryEntryBreakdown,
  StorageTemporaryEntryOwnership,
  StorageTemporaryIssue,
  StorageTemporaryRootMeasurement,
  StorageTemporaryRootStatus,
} from "./system-storage";

export interface SystemInfo {
  version: string;
  commit: string;
  build_time: string;
  go_version: string;
  os: string;
  arch: string;
  boot_id: string;
  started_at: string;
}

export interface DiskBreakdown {
  data_dir: number;
  worktrees: number;
  repos: number;
  sessions: number;
  tasks: number;
  quick_chat: number;
  backups: number;
  total: number;
  warnings: string[];
  /** ISO timestamp. */
  computed_at: string;
}

export interface DiskUsageResponse {
  data: DiskBreakdown | null;
  computing: boolean;
  home_dir: string;
}

export interface DatabaseStats {
  driver: string;
  path: string;
  backup_directory: string;
  size_bytes: number;
  wal_size_bytes: number;
  /** Logical database-byte snapshot is null until its first complete scan. */
  message_content_bytes: number | null;
  message_metadata_bytes: number | null;
  message_payload_bytes: number | null;
  git_snapshot_bytes: number | null;
  logical_stats_state: "pending" | "ready" | "refreshing" | "stale" | "unavailable";
  /** ISO timestamp for the last complete logical scan. */
  logical_stats_measured_at: string | null;
  logical_stats_error?: string;
  metadata_stale: boolean;
  /** ISO timestamp for the current or last-known metadata read. */
  metadata_measured_at: string | null;
  schema_version: string;
  /** ISO timestamp; null when no backup has been taken yet. */
  last_backup_at: string | null;
  page_size?: number;
  freelist_count?: number;
  reusable_bytes?: number | null;
  sampled_at?: string | null;
  generation?: number;
  sources?: Record<
    string,
    {
      status: string;
      size_bytes?: number;
      measured_at?: string;
      reason?: string;
    }
  >;
  size_samples?: Array<{
    day: string;
    size_bytes: number;
    wal_size_bytes: number;
    sampled_at: string;
  }>;
  growth?: {
    from_day: string;
    to_day: string;
    delta_bytes: number;
    days: number;
  } | null;
}

export type SnapshotKind = "auto" | "manual";

export interface SnapshotInfo {
  name: string;
  size_bytes: number;
  /** ISO timestamp. */
  mtime: string;
  kind: SnapshotKind;
}

export type DiagnosticBundleStatus =
  | "collecting"
  | "building"
  | "ready"
  | "partial"
  | "failed"
  | "expired";

export type DiagnosticBundleSource = "backend" | "frontend" | "runtime" | "acp";

export interface DiagnosticBundleCapabilities {
  sources: DiagnosticBundleSource[];
  acp_debug_enabled: boolean;
  acp_max_sessions: number;
}

export type DiagnosticSessionAvailability = "host_retained" | "reachable" | "unavailable";

export interface DiagnosticSession {
  task_id: string;
  /** Returned only by the authorized ACP picker; never included in archive metadata. */
  task_title?: string;
  session_id: string;
  agent?: string;
  provider?: string;
  model?: string;
  status?: string;
  executor_type?: string;
  started_at?: string;
  last_activity_at?: string;
  acp_availability?: DiagnosticSessionAvailability;
}

export interface DiagnosticBundleJob {
  id: string;
  status: DiagnosticBundleStatus;
  sources: DiagnosticBundleSource[];
  session_ids?: string[];
  reused?: boolean;
  build_deadline: string;
  capture_deadline?: string;
  expires_at: string | null;
  browser_profiles: number;
  frontend_entry_count: number;
  frontend_bytes: number;
  warnings: string[];
  runtime_entry_count?: number;
  acp_session_count?: number;
  download_url?: string;
}

export interface FrontendLogUploadChunk {
  browser_id: string;
  capture_stream_id: string;
  chunk_index: number;
  done: boolean;
  storage_mode: "indexeddb" | "memory";
  capture_metadata: Record<string, unknown> | null;
  entries: unknown[];
}

export interface UpdatesResponse {
  current: string;
  latest: string;
  latest_url: string;
  /** ISO timestamp. */
  latest_checked_at: string;
  update_available: boolean;
  channel: UpdatesChannel;
  channel_editable: boolean;
  channel_unsupported_reason: string;
  install?: InstallState;
  apply_supported?: boolean;
  apply_unsupported_reason?: string;
  manual_commands?: string[];
}

export type UpdatesChannel = "stable" | "nightly";

export interface InstallState {
  running_as_service: boolean;
  managed_service: boolean;
  mode?: string;
  manager?: string;
  kind?: string;
  metadata_path?: string;
}

export type SystemJobKind =
  | "vacuum"
  | "optimize"
  | "factory-reset"
  | "backup-create"
  | "restore"
  | "disk-walk"
  | "self-update"
  | "storage-analysis"
  | "storage-cleanup"
  | "storage-quarantine-delete";

export type SystemJobState = "queued" | "running" | "succeeded" | "failed" | "cancelled";

export interface SystemJob {
  id: string;
  kind: SystemJobKind | string;
  state: SystemJobState;
  message?: string;
  result?: Record<string, unknown>;
  /** ISO timestamp. */
  started_at: string;
  /** ISO timestamp. */
  ended_at?: string;
}

export type SystemMetricId =
  | "cpu_percent"
  | "memory_percent"
  | "disk_percent"
  | "cpu_temp"
  | "io_load";

export interface SystemMetricsGlobalSettings {
  metrics: SystemMetricId[];
  interval_seconds: number;
  backend_disk_path: string;
  collect_execution: boolean;
}

export interface SystemMetricsSettingsResponse {
  settings: SystemMetricsGlobalSettings;
}

export interface MessageQueueSettingsValue {
  max_per_session: number;
  merge_enabled: boolean;
  auto_merge_enabled: boolean;
}

/** Partial PATCH payload: omitted fields are left unchanged server-side. */
export type MessageQueueSettingsPatch = Partial<MessageQueueSettingsValue>;

export type MessageQueueSettingsSource = "default" | "setting" | "configuration" | "environment";

export interface MessageQueueEffectiveSettings extends MessageQueueSettingsValue {
  source: MessageQueueSettingsSource;
  locked: boolean;
}

export interface MessageQueueSettingsResponse {
  settings: MessageQueueSettingsValue;
  effective: MessageQueueEffectiveSettings;
}

export type SessionCapacityPolicy = "automatic" | "all";
export interface SessionCapacitySettingsValue {
  enabled: boolean;
  max_sessions: number;
  policy?: SessionCapacityPolicy;
  grade_limits?: Record<string, number>;
}

/** Partial PATCH payload: omitted fields are left unchanged server-side. */
export type SessionCapacitySettingsPatch = Partial<SessionCapacitySettingsValue>;

export type SessionCapacitySettingsSource = "default" | "setting" | "environment";

export interface SessionCapacityEffectiveSettings {
  policy?: SessionCapacityPolicy;
  grade_limits?: Record<string, number>;
  enabled: boolean;
  max_sessions: number;
  source: SessionCapacitySettingsSource;
  locked: boolean;
}

export interface SessionCapacitySettingsResponse {
  settings: SessionCapacitySettingsValue;
  effective: SessionCapacityEffectiveSettings;
}

export type SleepInhibitionPlatform = "darwin" | "windows" | "linux" | "other";
export type SleepInhibitionIssue =
  | "unsupported_platform"
  | "system_service_unavailable"
  | "request_failed";

export interface SleepInhibitionSettings {
  enabled: boolean;
}

export interface SleepInhibitionStatus {
  platform: SleepInhibitionPlatform;
  supported: boolean;
  active: boolean;
  issue?: SleepInhibitionIssue;
}

export interface SleepInhibitionResponse {
  settings: SleepInhibitionSettings;
  status: SleepInhibitionStatus;
}

export interface SystemMetricSample {
  id: SystemMetricId | string;
  label: string;
  unit?: string;
  value?: number;
  total_bytes?: number;
  used_bytes?: number;
  available: boolean;
  error?: string;
}

export interface SystemMetricsSource {
  id: string;
  label: string;
  kind: "backend" | "execution" | string;
  executor_type?: string;
  session_id?: string;
  task_id?: string;
  observed_at?: string;
  metrics: SystemMetricSample[];
  machine?: RemoteMachineFacts;
  memory_pressure?: MemoryPressureEvidence;
}

export interface MemoryPressureEvidence {
  observed_at: string;
  assessment_available: boolean;
  sustained: boolean;
  memory_current_bytes?: number;
  memory_limit_bytes?: number;
  memory_high_bytes?: number;
  psi_some_avg10_percent?: number;
  reclaim_events_delta?: number;
  oom_kill_delta?: number;
}

export interface SystemMetricsSnapshot {
  timestamp: string;
  interval_seconds: number;
  collect_execution?: boolean;
  sources: SystemMetricsSource[];
}

export interface RemoteMachineFacts {
  processor_model?: string;
  cpu_family?: string;
  architecture?: string;
  operating_system?: string;
  logical_cpu_count?: number;
  cpu_quota_equivalents?: number;
}

export interface JobAcceptResponse {
  job_id: string;
}

export interface StorageResourceSettings {
  enabled: boolean;
}

export interface StorageWorkspaceSettings extends StorageResourceSettings {
  dependency_cleanup_enabled: boolean;
}

export interface StorageGoCacheSettings {
  enabled: boolean;
  max_bytes: number;
  adopted_path: string;
  allow_cleanup_while_busy: boolean;
}

export interface StorageDockerSettings {
  dedicated_daemon_acknowledged: boolean;
  build_cache_enabled: boolean;
  build_cache_keep_bytes: number;
  build_cache_unused_hours: number;
  unused_images_enabled: boolean;
  unused_images_hours: number;
}

export interface StorageMaintenanceSettings {
  enabled: boolean;
  check_interval_hours: number;
  idle_for_minutes: number;
  orphan_grace_hours: number;
  quarantine_retention_hours: number;
  workspaces: StorageWorkspaceSettings;
  kandev_containers: StorageResourceSettings;
  temporary_artifacts?: StorageResourceSettings;
  go_cache: StorageGoCacheSettings;
  docker: StorageDockerSettings;
}

export interface StorageCapabilities {
  managed_go_cache_path: string;
  detected_go_cache_path?: string;
  go_cache_adoption_available: boolean;
  temporary_artifacts_available: boolean;
  docker_available: boolean;
  docker_host: string;
  host_global_docker_cleanup_allowed: boolean;
}

export interface StorageWorkspaceSummary {
  total_bytes?: number;
  active_bytes?: number;
  candidate_bytes?: number;
  warnings?: string[];
  available?: boolean;
  warning?: string;
}

export interface StorageGoCacheSummary {
  path?: string;
  size_bytes?: number;
  cleanup_eligible_size_bytes?: number;
  owned?: boolean;
  enabled?: boolean;
  unmanaged_path?: string;
  unmanaged_size_bytes?: number;
  available?: boolean;
  warning?: string;
}

export interface StorageDockerSummary {
  available: boolean;
  image_layer_bytes?: number;
  build_cache_bytes: number;
  unused_image_bytes: number;
  managed_container_count: number;
  managed_container_bytes: number;
  warnings?: string[];
}

export type StorageQuarantineSummary =
  | {
      available?: true;
      count: number;
      size_bytes: number;
      warning?: never;
    }
  | {
      available: false;
      warning: string;
      count?: never;
      size_bytes?: never;
    };

export interface StorageTemporaryArtifactsSummary {
  available?: boolean;
  total_count?: number;
  total_bytes?: number;
  active_count?: number;
  active_bytes?: number;
  protected_count?: number;
  protected_bytes?: number;
  stale_count?: number;
  stale_bytes?: number;
  skipped_count?: number;
  warnings?: string[];
  warning?: string;
}

export type StorageFootprintMeasurementStatus = "measured" | "unavailable" | "not_applicable";

export type StorageFootprintMeasurement =
  | {
      status: "measured";
      size_bytes?: number;
      counted_size_bytes?: number;
      path?: string;
      included_in_total: boolean;
      reason?: string;
      warning?: string;
    }
  | {
      status: "unavailable" | "not_applicable";
      path?: string;
      included_in_total: false;
      reason?: string;
      warning?: string;
    };

export interface StorageSummary {
  workspaces: StorageWorkspaceSummary;
  go_cache: StorageGoCacheSummary;
  quarantine: StorageQuarantineSummary;
  temporary_artifacts: StorageTemporaryArtifactsSummary;
  system_temporary?: StorageSystemTemporarySummary;
  docker: StorageDockerSummary;
  database?: StorageFootprintMeasurement;
  database_backups?: StorageFootprintMeasurement;
}

export type StorageSummaryPartial = {
  workspaces?: StorageWorkspaceSummary | null;
  go_cache?: StorageGoCacheSummary | null;
  quarantine?: StorageQuarantineSummary | null;
  temporary_artifacts?: StorageTemporaryArtifactsSummary | null;
  system_temporary?: StorageSystemTemporarySummary | null;
  docker?: StorageDockerSummary | null;
  database?: StorageFootprintMeasurement | null;
  database_backups?: StorageFootprintMeasurement | null;
};

export type StorageAnalysisStateName = "scanning" | "ready" | "failed";
export type StorageSourceStateName = "pending" | "scanning" | "ready" | "failed";

export interface StorageSourceProgress {
  state: StorageSourceStateName;
  completed_items: number;
  total_items?: number;
  bytes_scanned: number;
  error?: string;
}

export interface StorageAnalysisProgress {
  completed_sources: number;
  total_sources: number;
  sources: Record<string, StorageSourceProgress>;
}

export interface StorageAnalysisState {
  generation: number;
  state: StorageAnalysisStateName;
  started_at: string | null;
  completed_at: string | null;
  duration_ms: number | null;
  cache_ttl_seconds: number;
  refresh_due_at: string | null;
  stale: boolean;
  error: string | null;
  progress: StorageAnalysisProgress;
  partial_summary: StorageSummaryPartial | null;
}

export interface StorageAnalysisUpdatedPayload {
  generation: number;
  state: StorageAnalysisStateName;
}

export interface StorageMaintenanceRun {
  id: string;
  trigger: "scheduled" | "manual" | "analysis";
  state: StorageRunState;
  settings_snapshot: StorageMaintenanceSettings;
  result: Record<string, unknown>;
  message: string;
  started_at: string;
  completed_at?: string;
}

// --- Office run history retention ---------------------------------------

export interface RetentionTableSettings {
  window_days: number;
  floor_per_owner: number;
  warn_rows: number;
}

export interface RetentionRunEventsSettings {
  warn_rows: number;
}

export interface RetentionSettings {
  enabled: boolean;
  sweep_interval_hours: number;
  batch_limit: number;
  routine_runs: RetentionTableSettings;
  runs: RetentionTableSettings;
  run_events: RetentionRunEventsSettings;
}

export interface RetentionTableSweepResult {
  deleted: number;
  backlog: boolean;
  error: string;
}

export interface RetentionSweptTableResult extends RetentionTableSweepResult {
  previewed: boolean;
  would_delete: number;
}

export interface RetentionLastSweep {
  started_at: string;
  finished_at: string;
  office_routine_runs: RetentionSweptTableResult;
  runs: RetentionSweptTableResult;
  run_events: RetentionTableSweepResult;
  route_attempts: RetentionTableSweepResult;
  run_skills: RetentionTableSweepResult;
}

export type RetentionCensusState = "not_computed" | "fresh" | "stale";

export interface RetentionUnknownStatusCount {
  status: string;
  count: number;
}

export interface RetentionTableCensus {
  state: RetentionCensusState;
  retained_count: number;
  as_of: string;
  unknown_statuses?: RetentionUnknownStatusCount[];
  top_routine_id?: string;
  top_routine_share?: number;
}

export interface RetentionRetainedCounts {
  office_routine_runs: RetentionTableCensus;
  runs: RetentionTableCensus;
  run_events: RetentionTableCensus;
}

export interface RetentionStatus {
  settings: RetentionSettings;
  last_sweep: RetentionLastSweep | null;
  skip_count: number;
  last_skip_at?: string;
  retained_counts: RetentionRetainedCounts;
}

export interface RestartCapability {
  supported: boolean;
  mode: "manual" | "supervisor" | string;
  adapter?: string;
  reason?: string;
  details?: Record<string, unknown>;
}

export interface RestartResponse {
  accepted: boolean;
  message: string;
}

/** Progress state of one database maintenance operation. */
export type MaintenanceOperationState = "checking" | "running" | "waiting" | "idle";

/** One database maintenance operation. Unmeasured values are null. */
export interface MaintenanceOperation {
  kind: string;
  state: MaintenanceOperationState;
  started_at: string | null;
  processed: number;
  remaining: number | null;
  percent: number | null;
  estimated_seconds_remaining: number | null;
}

/** Unused SQLite file space after a long run. The endpoint sends it only when a shrink would help. */
export interface MaintenanceShrink {
  finished_at: string;
  reusable_bytes: number;
  database_bytes: number;
}

export interface MaintenanceProgress {
  operations: MaintenanceOperation[];
  shrink: MaintenanceShrink | null;
}

export type LicenseEcosystem = "npm" | "go" | "source";

export interface LicenseEntry {
  name: string;
  version: string;
  license: string;
  repository?: string;
  license_text?: string;
  stale?: boolean;
  ecosystem?: LicenseEcosystem;
}

/** Short texts beside the compact meters. An empty one shows only the ring. */
export type SystemMetricLabels = { cpu: string; memory: string; disk: string };

export type SystemMetricIndicator = "labels" | "icons" | "none";
export type SessionDetailsTrigger = "click" | "hover";
