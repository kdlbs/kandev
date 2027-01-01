import type {
  StorageAnalysisState,
  StorageCapabilities,
  StorageMaintenanceRun,
  StorageMaintenanceSettings,
  StorageSummary,
} from "./system";

export type StorageRunState =
  | "queued"
  | "running"
  | "succeeded"
  | "failed"
  | "cancelled"
  | "skipped_busy";

export interface StorageBusyResource {
  kind: string;
  label: string;
}

export interface StorageBusyResponse {
  error: string;
  busy_resources: StorageBusyResource[];
  force_available: boolean;
}

export interface StorageQuarantineEntry {
  id: string;
  resource_type: "task_workspace" | "go_cache" | "temporary_artifact";
  task_id?: string;
  workspace_id?: string;
  original_path: string;
  quarantine_path: string;
  size_bytes: number;
  state: "quarantined" | "restored" | "deleted" | "failed";
  quarantined_at: string;
  delete_after: string;
  restored_at?: string;
  deleted_at?: string;
  last_error: string;
  metadata: Record<string, unknown>;
}

export type StorageQuarantinePurgeScope = "eligible" | "all";

export interface StorageQuarantinePurgeFailure {
  id: string;
  error: string;
}

export interface StorageQuarantinePurgeResult {
  scope: StorageQuarantinePurgeScope;
  considered: number;
  deleted: number;
  deleted_bytes: number;
  protected: number;
  protected_bytes: number;
  failed: number;
  failed_bytes: number;
  failures?: StorageQuarantinePurgeFailure[];
}

export interface StorageOverviewResponse {
  settings: StorageMaintenanceSettings;
  capabilities: StorageCapabilities;
  summary: StorageSummary | null;
  analyzed_at: string | null;
  analysis: StorageAnalysisState;
  last_run: StorageMaintenanceRun | null;
}

export interface StoragePolicyResponse {
  settings: StorageMaintenanceSettings;
  capabilities: StorageCapabilities;
}

export interface StorageSettingsResponse {
  settings: StorageMaintenanceSettings;
}

export interface StorageAdoptionResponse extends StorageSettingsResponse {
  capabilities: StorageCapabilities;
}
