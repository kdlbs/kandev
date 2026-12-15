import type { StateCreator } from "zustand";
import type { AppState } from "../../app-state-types";
import type { RemoteMachinesSlice, RemoteMachinesSliceState } from "./types";

export const defaultRemoteMachinesState: RemoteMachinesSliceState = {
  remoteMachines: { overview: null, revision: 0, appliedRequest: 0 },
};

type ImmerSet = Parameters<
  StateCreator<AppState, [["zustand/immer", never]], [], RemoteMachinesSlice>
>[0];

export const createRemoteMachinesSlice = (set: ImmerSet): RemoteMachinesSlice => ({
  ...defaultRemoteMachinesState,
  setRemoteMachinesOverview: (overview, request) =>
    set((draft) => {
      if (request <= draft.remoteMachines.appliedRequest) return;
      draft.remoteMachines.overview = overview;
      draft.remoteMachines.appliedRequest = request;
    }),
  bumpRemoteMachinesRevision: () =>
    set((draft) => {
      draft.remoteMachines.revision += 1;
    }),
});
