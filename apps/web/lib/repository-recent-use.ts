import type { RepositoryRecentUseApiRecord } from "@/lib/types/http-repository-recent-use";
import { fetchRepositoryRecentUse } from "@/lib/api/domains/repository-recent-use-api";

export const MAX_REPOSITORY_RECENT_USE_IDS = 25;

export type RepositoryRecentUseRecord = {
  workspaceId: string;
  repositoryIds: string[];
  revision: number;
  updatedAt: string;
};

export type RepositoryRecentUseRecords = Partial<Record<string, RepositoryRecentUseRecord>>;

export type RepositoryRecentUseState = {
  records: RepositoryRecentUseRecords;
  loaded: boolean;
};

type RepositoryRecentUseStore = {
  getState: () => {
    repositoryRecentUse: RepositoryRecentUseState;
    setRepositoryRecentUse: (state: RepositoryRecentUseState) => void;
  };
};

const recentUseLoadRequests = new WeakMap<RepositoryRecentUseStore, Promise<void>>();

export function ensureRepositoryRecentUseLoaded(store: RepositoryRecentUseStore): Promise<void> {
  if (store.getState().repositoryRecentUse.loaded) return Promise.resolve();
  const existing = recentUseLoadRequests.get(store);
  if (existing) return existing;

  const request = fetchRepositoryRecentUse()
    .then((records) => {
      store.getState().setRepositoryRecentUse(mapRepositoryRecentUseApiRecords(records));
    })
    .catch(() => undefined)
    .finally(() => {
      recentUseLoadRequests.delete(store);
    });
  recentUseLoadRequests.set(store, request);
  return request;
}

export function mapRepositoryRecentUseApiRecord(
  record: RepositoryRecentUseApiRecord,
): RepositoryRecentUseRecord {
  return {
    workspaceId: record.workspace_id,
    repositoryIds: record.repository_ids.slice(0, MAX_REPOSITORY_RECENT_USE_IDS),
    revision: record.revision,
    updatedAt: record.updated_at,
  };
}

export function mapRepositoryRecentUseApiRecords(
  records: readonly RepositoryRecentUseApiRecord[],
): RepositoryRecentUseState {
  const byWorkspace: RepositoryRecentUseRecords = {};
  for (const record of records) {
    byWorkspace[record.workspace_id] = mapRepositoryRecentUseApiRecord(record);
  }
  return { records: byWorkspace, loaded: true };
}

export function mergeRepositoryRecentUseState(
  current: RepositoryRecentUseState,
  incoming: Partial<RepositoryRecentUseState>,
): RepositoryRecentUseState {
  const records: RepositoryRecentUseRecords = { ...current.records };
  for (const [workspaceId, incomingRecord] of Object.entries(incoming.records ?? {})) {
    if (!incomingRecord) continue;
    const currentRecord = records[workspaceId];
    if (!currentRecord || incomingRecord.revision > currentRecord.revision) {
      records[workspaceId] = {
        workspaceId,
        repositoryIds: incomingRecord.repositoryIds.slice(0, MAX_REPOSITORY_RECENT_USE_IDS),
        revision: incomingRecord.revision,
        updatedAt: incomingRecord.updatedAt,
      };
    }
  }
  return { records, loaded: current.loaded || incoming.loaded === true };
}
