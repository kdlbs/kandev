import type { RemoteMachinesOverview } from "@/lib/types/http-remote-machines";

export type RemoteMachinesSliceState = {
  remoteMachines: {
    overview: RemoteMachinesOverview | null;
    /** Bumped by the content-free change signal; readers refetch when it moves. */
    revision: number;
  };
};

export type RemoteMachinesSliceActions = {
  setRemoteMachinesOverview: (overview: RemoteMachinesOverview) => void;
  bumpRemoteMachinesRevision: () => void;
};

export type RemoteMachinesSlice = RemoteMachinesSliceState & RemoteMachinesSliceActions;
