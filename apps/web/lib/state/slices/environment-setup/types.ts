import type {
  EnvironmentSetupRevision,
  EnvironmentSetupSnapshot,
  EnvironmentSetupTask,
} from "@/lib/api/domains/environment-setup-api";

export type EnvironmentSetupProfileState = {
  snapshot: EnvironmentSetupSnapshot | null;
  revisions: EnvironmentSetupRevision[];
  selectedRevisionId: string | null;
  loading: boolean;
  /** Newest snapshot request. Only its response may update this profile. */
  requestId: number;
  loaded: boolean;
  revisionsLoaded: boolean;
  stale: boolean;
  error: string | null;
};

export type EnvironmentSetupTasksState = {
  items: EnvironmentSetupTask[];
  loading: boolean;
  /** The list must be read again, including before its first read. */
  stale: boolean;
};

export type EnvironmentSetupSliceState = {
  environmentSetup: {
    tasksByWorkspaceId: Record<string, EnvironmentSetupTasksState>;
    byProfileId: Record<string, EnvironmentSetupProfileState>;
  };
};

export type EnvironmentSetupSliceActions = {
  setEnvironmentSetupSnapshot: (profileId: string, snapshot: EnvironmentSetupSnapshot) => void;
  setEnvironmentSetupRevisions: (profileId: string, revisions: EnvironmentSetupRevision[]) => void;
  beginEnvironmentSetupLoad: (profileId: string, requestId: number) => void;
  finishEnvironmentSetupLoad: (profileId: string) => void;
  setEnvironmentSetupError: (profileId: string, error: string | null) => void;
  setEnvironmentSetupSelectedRevision: (profileId: string, revisionId: string | null) => void;
  invalidateEnvironmentSetup: (profileId: string) => void;
  beginEnvironmentSetupTasksLoad: (workspaceId: string) => void;
  /** Without items, the read failed and the previous list stays. */
  finishEnvironmentSetupTasksLoad: (workspaceId: string, items?: EnvironmentSetupTask[]) => void;
  invalidateEnvironmentSetupTasks: () => void;
  resetEnvironmentSetup: (profileId?: string) => void;
};

export type EnvironmentSetupSlice = EnvironmentSetupSliceState & EnvironmentSetupSliceActions;
