import * as api from "@/lib/api/domains/archived-data-retention-api";
import type {
  ArchivedDataPolicy,
  ArchivedDataPolicyUpdate,
  ArchivedDataRetentionStatus,
} from "@/lib/types/archived-data-retention";
import { useRetentionPolicy, type RetentionPolicyApi } from "./use-retention-policy";

const archivedDataApi: RetentionPolicyApi<
  ArchivedDataRetentionStatus,
  ArchivedDataPolicyUpdate,
  ArchivedDataPolicy
> = {
  fetch: () => api.fetchArchivedDataRetention(),
  save: (policy) => api.saveArchivedDataRetention(policy),
  analyze: (policy) => api.analyzeArchivedDataRetention(policy),
  run: (revision) => api.runArchivedDataRetention(revision),
  cancel: (id) => api.cancelArchivedDataRetention(id),
  cancelPreparation: (revision) => api.cancelArchivedDataRetentionPreparation(revision),
};

// The archived data retention policy shares the tool payload retention
// lifecycle, including the backup-list refresh once a prepared backup settles.
export function useArchivedDataRetention() {
  return useRetentionPolicy(archivedDataApi);
}
