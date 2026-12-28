import type { RemoteMachinesOverview } from "@/lib/types/http-remote-machines";

export type RemoteMachinesSliceState = {
  remoteMachines: {
    overview: RemoteMachinesOverview | null;
    /** Bumped by the content-free change signal; readers refetch when it moves. */
    revision: number;
    /** Request number of the applied overview; older responses are dropped. */
    appliedRequest: number;
  };
};

export type RemoteMachinesSliceActions = {
  /** Applies an overview unless a later-issued request was already applied. */
  setRemoteMachinesOverview: (overview: RemoteMachinesOverview, request: number) => void;
  bumpRemoteMachinesRevision: () => void;
};

export type RemoteMachinesSlice = RemoteMachinesSliceState & RemoteMachinesSliceActions;
