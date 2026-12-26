import type { SliceCreator } from "@/lib/state/slice-creator";
import type {
  EnvironmentSetupProfileState,
  EnvironmentSetupSlice,
  EnvironmentSetupSliceState,
} from "./types";

export const defaultEnvironmentSetupState: EnvironmentSetupSliceState = {
  environmentSetup: {
    tasksByWorkspaceId: {},
    byProfileId: {},
  },
};

export function emptyEnvironmentSetupProfileState(): EnvironmentSetupProfileState {
  return {
    snapshot: null,
    revisions: [],
    selectedRevisionId: null,
    loading: false,
    requestId: 0,
    loaded: false,
    revisionsLoaded: false,
    stale: false,
    error: null,
  };
}

type ImmerSet = Parameters<SliceCreator<EnvironmentSetupSlice>>[0];

function ensureProfile(
  draft: EnvironmentSetupSliceState,
  profileId: string,
): EnvironmentSetupProfileState {
  if (!draft.environmentSetup.byProfileId[profileId]) {
    draft.environmentSetup.byProfileId[profileId] = emptyEnvironmentSetupProfileState();
  }
  return draft.environmentSetup.byProfileId[profileId];
}

function markTasksStale(draft: EnvironmentSetupSliceState) {
  for (const tasks of Object.values(draft.environmentSetup.tasksByWorkspaceId)) tasks.stale = true;
}

export const createEnvironmentSetupSlice = (set: ImmerSet): EnvironmentSetupSlice => ({
  ...defaultEnvironmentSetupState,
  setEnvironmentSetupSnapshot: (profileId, snapshot) =>
    set((draft) => {
      const state = ensureProfile(draft, profileId);
      state.snapshot = snapshot;
      state.loaded = true;
      state.error = null;
      if (!state.selectedRevisionId && snapshot.open_revision?.id) {
        state.selectedRevisionId = snapshot.open_revision.id;
      }
    }),
  setEnvironmentSetupRevisions: (profileId, revisions) =>
    set((draft) => {
      const state = ensureProfile(draft, profileId);
      state.revisions = revisions;
      state.revisionsLoaded = true;
    }),
  // Staleness clears when a request starts, so an update that arrives before
  // its response still marks the profile for another load.
  beginEnvironmentSetupLoad: (profileId, requestId) =>
    set((draft) => {
      const state = ensureProfile(draft, profileId);
      state.requestId = requestId;
      state.loading = true;
      state.stale = false;
      state.error = null;
    }),
  finishEnvironmentSetupLoad: (profileId) =>
    set((draft) => {
      ensureProfile(draft, profileId).loading = false;
    }),
  setEnvironmentSetupError: (profileId, error) =>
    set((draft) => {
      ensureProfile(draft, profileId).error = error;
    }),
  setEnvironmentSetupSelectedRevision: (profileId, revisionId) =>
    set((draft) => {
      ensureProfile(draft, profileId).selectedRevisionId = revisionId;
    }),
  invalidateEnvironmentSetup: (profileId) =>
    set((draft) => {
      const state = ensureProfile(draft, profileId);
      state.stale = true;
      markTasksStale(draft);
    }),
  beginEnvironmentSetupTasksLoad: (workspaceId) =>
    set((draft) => {
      const items = draft.environmentSetup.tasksByWorkspaceId[workspaceId]?.items ?? [];
      draft.environmentSetup.tasksByWorkspaceId[workspaceId] = {
        items,
        loading: true,
        stale: false,
      };
    }),
  finishEnvironmentSetupTasksLoad: (workspaceId, items) =>
    set((draft) => {
      const tasks = draft.environmentSetup.tasksByWorkspaceId[workspaceId];
      if (!tasks) return;
      tasks.loading = false;
      if (items) tasks.items = items;
    }),
  invalidateEnvironmentSetupTasks: () => set(markTasksStale),
  resetEnvironmentSetup: (profileId) =>
    set((draft) => {
      if (profileId) {
        delete draft.environmentSetup.byProfileId[profileId];
        return;
      }
      draft.environmentSetup.byProfileId = {};
      draft.environmentSetup.tasksByWorkspaceId = {};
    }),
});

export const mergeEnvironmentSetupHydration = (
  initialState?: Partial<EnvironmentSetupSliceState>,
): EnvironmentSetupSliceState => ({
  environmentSetup: {
    tasksByWorkspaceId: initialState?.environmentSetup?.tasksByWorkspaceId ?? {},
    byProfileId: {
      ...defaultEnvironmentSetupState.environmentSetup.byProfileId,
      ...(initialState?.environmentSetup?.byProfileId ?? {}),
    },
  },
});
