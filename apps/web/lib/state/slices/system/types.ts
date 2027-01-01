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
import type { SessionResourceEntry, SessionResourceFrame } from "@/lib/types/session-resources";

export type SystemJobsMap = Record<string, SystemJob>;

export type SystemSliceState = {
  system: {
    retention: RetentionStatus | null;
    updates: UpdatesResponse | null;
    jobs: SystemJobsMap;
    metrics: SystemMetricsSnapshot | null;
    /** Latest attributed reading per demanded session. */
    resources: Record<string, SessionResourceEntry>;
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
  setSessionResourceFrame: (frame: SessionResourceFrame, receivedAt: number) => void;
  /** Drops one session's reading, or all of them when no session is named. */
  clearSessionResources: (sessionId?: string) => void;
  setSystemStoragePolicy: (policy: StoragePolicyResponse) => void;
  setSystemStorageOverview: (overview: StorageOverviewResponse) => void;
  bumpSystemStorageAnalysisRevision: () => void;
  setSystemStorageDisk: (disk: StorageDiskCapacityResponse | null, identity: string | null) => void;
  setSystemStorageRuns: (runs: StorageMaintenanceRun[]) => void;
  setSystemStorageQuarantine: (entries: StorageQuarantineEntry[]) => void;
};

export type SystemSlice = SystemSliceState & SystemSliceActions;
