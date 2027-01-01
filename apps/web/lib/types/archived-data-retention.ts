export type ArchivedDataTargetName = "cleanup_snapshots" | "message_metadata";
export const ARCHIVED_DATA_TARGETS: ArchivedDataTargetName[] = [
  "cleanup_snapshots",
  "message_metadata",
];
export type ArchivedDataAge = { days: number };
export type ArchivedDataTargetPolicy = { enabled: boolean; age: ArchivedDataAge };
export type ArchivedDataPolicy = Record<ArchivedDataTargetName, ArchivedDataTargetPolicy> & {
  revision: number;
};
export type ArchivedDataBackupChoice = "backup" | "skip";
export type ArchivedDataTargetResult = {
  rows: number;
  reduced: number;
  bytes: number;
  eligible: number;
  oversized: number;
  total_bytes: number;
  skipped: Record<string, number>;
  complete?: boolean;
};
export type ArchivedDataOperation = {
  id: string;
  kind: "analysis" | "cleanup" | "backup";
  state: "running" | "succeeded" | "failed" | "partial" | "cancelled";
  targets: ArchivedDataTargetName[];
  results: Partial<Record<ArchivedDataTargetName, ArchivedDataTargetResult>>;
  cutoffs: Partial<Record<ArchivedDataTargetName, string>>;
  policy_revision: number;
  started_at: string;
  finished_at?: string;
  error?: string;
};
export type ArchivedDataRetentionStatus = {
  supported: boolean;
  active: boolean;
  stored_policy_reset?: boolean;
  policy: ArchivedDataPolicy;
  preparation: {
    state: "none" | "pending" | "running" | "failed" | "ready";
    choice: ArchivedDataBackupChoice | "";
    error?: string;
  };
  operation?: ArchivedDataOperation;
  last_analysis?: ArchivedDataOperation;
  last_run?: ArchivedDataOperation;
  next_due_at?: string;
};
export type ArchivedDataPolicyUpdate = ArchivedDataPolicy & {
  backup_choice?: ArchivedDataBackupChoice;
};
