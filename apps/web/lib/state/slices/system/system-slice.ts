import type { SliceCreator } from "@/lib/state/slice-creator";
import type { SystemJobState } from "@/lib/types/system";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";

import type { SystemSlice, SystemSliceState } from "./types";

const TERMINAL_JOB_STATES = new Set<SystemJobState>(["succeeded", "failed", "cancelled"]);

export const defaultSystemState: SystemSliceState = {
  system: {
    retention: null,
    updates: null,
    jobs: {},
    metrics: null,
    resources: {},
    storage: {
      policy: null,
      overview: null,
      analysisRevision: 0,
      disk: null,
      diskIdentity: null,
      runs: [],
      quarantine: [],
    },
  },
};

type ImmerSet = Parameters<SliceCreator<SystemSlice>>[0];

export const createSystemSlice: SliceCreator<SystemSlice> = (set: ImmerSet) => ({
  ...defaultSystemState,
  setSystemRetention: (status) =>
    set((draft) => {
      draft.system.retention = status;
    }),
  setSystemUpdates: (updates) =>
    set((draft) => {
      draft.system.updates = updates;
    }),
  upsertSystemJob: (job) =>
    set((draft) => {
      const current = draft.system.jobs[job.id];
      if (
        current &&
        TERMINAL_JOB_STATES.has(current.state) &&
        !TERMINAL_JOB_STATES.has(job.state)
      ) {
        return;
      }
      draft.system.jobs[job.id] = job;
    }),
  clearSystemJob: (jobId) =>
    set((draft) => {
      delete draft.system.jobs[jobId];
    }),
  setSystemMetricsSnapshot: (snapshot) =>
    set((draft) => {
      const current = draft.system.metrics;
      if (current) {
        const currentTimestamp = parseStrictRfc3339Timestamp(current.timestamp);
        const nextTimestamp = parseStrictRfc3339Timestamp(snapshot.timestamp);
        if (
          currentTimestamp !== null &&
          (nextTimestamp === null || nextTimestamp < currentTimestamp)
        ) {
          return;
        }
      }
      draft.system.metrics = snapshot;
    }),
  clearSystemMetricsSnapshot: () =>
    set((draft) => {
      draft.system.metrics = null;
    }),
  setSessionResourceFrame: (frame, receivedAt) =>
    set((draft) => {
      draft.system.resources[frame.session_id] = { frame, receivedAt };
    }),
  clearSessionResources: (sessionId) =>
    set((draft) => {
      if (sessionId === undefined) draft.system.resources = {};
      else delete draft.system.resources[sessionId];
    }),
  setSystemStoragePolicy: (policy) =>
    set((draft) => {
      draft.system.storage.policy = policy;
    }),
  setSystemStorageOverview: (overview) =>
    set((draft) => {
      draft.system.storage.overview = overview;
    }),
  bumpSystemStorageAnalysisRevision: () =>
    set((draft) => {
      draft.system.storage.analysisRevision += 1;
    }),
  setSystemStorageDisk: (disk, identity) =>
    set((draft) => {
      draft.system.storage.disk = disk;
      draft.system.storage.diskIdentity = identity;
    }),
  setSystemStorageRuns: (runs) =>
    set((draft) => {
      draft.system.storage.runs = runs;
    }),
  setSystemStorageQuarantine: (entries) =>
    set((draft) => {
      draft.system.storage.quarantine = entries;
    }),
});
