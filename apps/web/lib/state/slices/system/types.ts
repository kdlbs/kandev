import type {
  UpdatesResponse,
  SystemJob,
  SystemMetricsSnapshot,
  StorageMaintenanceRun,
  StorageDiskCapacityResponse,
  StorageOverviewResponse,
  StoragePolicyResponse,
  StorageQuarantineEntry,
  RetentionStatus,
} from "@/lib/types/system";

export type SystemJobsMap = Record<string, SystemJob>;

export type SystemSliceState = {
  system: {
    retention: RetentionStatus | null;
    updates: UpdatesResponse | null;
    jobs: SystemJobsMap;
    metrics: SystemMetricsSnapshot | null;
    storage: {
      policy: StoragePolicyResponse | null;
      overview: StorageOverviewResponse | null;
      analysisRevision: number;
      disk: StorageDiskCapacityResponse | null;
      diskIdentity: string | null;
      runs: StorageMaintenanceRun[];
      quarantine: StorageQuarantineEntry[];
    };
  };
};

export type SystemSliceActions = {
  setSystemRetention: (status: RetentionStatus) => void;
  setSystemUpdates: (updates: UpdatesResponse) => void;
  upsertSystemJob: (job: SystemJob) => void;
  clearSystemJob: (jobId: string) => void;
  setSystemMetricsSnapshot: (snapshot: SystemMetricsSnapshot) => void;
  clearSystemMetricsSnapshot: () => void;
  setSystemStoragePolicy: (policy: StoragePolicyResponse) => void;
  setSystemStorageOverview: (overview: StorageOverviewResponse) => void;
  bumpSystemStorageAnalysisRevision: () => void;
  setSystemStorageDisk: (disk: StorageDiskCapacityResponse | null, identity: string | null) => void;
  setSystemStorageRuns: (runs: StorageMaintenanceRun[]) => void;
  setSystemStorageQuarantine: (entries: StorageQuarantineEntry[]) => void;
};

export type SystemSlice = SystemSliceState & SystemSliceActions;
