import type { StateCreator } from "zustand";
import type { AppState } from "../../app-state-types";
import type { InboxSlice, InboxSliceState, InboxWorkspaceState } from "./types";

export const defaultInboxState: InboxSliceState = {
  inbox: {
    byWorkspaceId: {},
    generationByWorkspaceId: {},
    hiddenGenerationByWorkspaceId: {},
    refreshTick: 0,
    retryTick: 0,
    hiddenRefreshTick: 0,
  },
};

export function emptyInboxWorkspace(
  readAtWorkspaceRevision = 0,
  readAtIdentity = "",
): InboxWorkspaceState {
  return {
    items: [],
    sources: {},
    count: 0,
    hasMore: false,
    hiddenItems: [],
    hiddenSources: {},
    hiddenTotal: 0,
    nextWakeAt: null,
    status: "idle",
    hiddenStatus: "idle",
    appliedGeneration: 0,
    readAtWorkspaceRevision,
    readAtIdentity,
    lastAppliedOk: false,
  };
}

type ImmerSet = Parameters<StateCreator<AppState, [["zustand/immer", never]], [], InboxSlice>>[0];
type ImmerGet = Parameters<StateCreator<AppState, [["zustand/immer", never]], [], InboxSlice>>[1];

function currentReadRevision(get: ImmerGet): number {
  return get().workspaces.activeIdRevision ?? 0;
}

function currentReadIdentity(get: ImmerGet): string {
  const auth = get().auth;
  return `${auth?.mode ?? ""}|${auth?.authenticated ?? false}|${auth?.user?.id ?? ""}`;
}

function ownsWorkspaceRead(
  get: ImmerGet,
  workspaceId: string,
  revision: number,
  identity: string,
): boolean {
  const state = get();
  return (
    (state.workspaces.activeId === null || state.workspaces.activeId === workspaceId) &&
    currentReadRevision(get) === revision &&
    currentReadIdentity(get) === identity
  );
}

function applyPage(
  entry: InboxWorkspaceState,
  page: {
    items: InboxWorkspaceState["items"];
    sources: InboxWorkspaceState["sources"];
    hiddenTotal: number;
    nextWakeAt: string | null;
  },
  generation: number,
) {
  entry.items = page.items;
  entry.sources = page.sources;
  entry.count = page.items.length;
  entry.hasMore = Object.values(page.sources).some((source) => source.has_more);
  entry.hiddenTotal = page.hiddenTotal;
  entry.nextWakeAt = page.nextWakeAt;
  entry.status = "ready";
  entry.appliedGeneration = generation;
  entry.lastAppliedOk = true;
}

function erroredWorkspace(
  previous: InboxWorkspaceState | undefined,
  readRevision: number,
  readIdentity: string,
  generation: number,
): InboxWorkspaceState {
  return {
    ...emptyInboxWorkspace(readRevision, readIdentity),
    hiddenItems: previous?.hiddenItems ?? [],
    hiddenSources: previous?.hiddenSources ?? {},
    hiddenTotal: previous?.hiddenTotal ?? 0,
    nextWakeAt: previous?.nextWakeAt ?? null,
    hiddenStatus: previous?.hiddenStatus ?? "idle",
    status: "error",
    appliedGeneration: generation,
  };
}

export function createInboxSlice(set: ImmerSet, get: ImmerGet): InboxSlice {
  return {
    ...defaultInboxState,
    ...createInboxReadActions(set, get),
    ...createHiddenInboxActions(set, get),
    ...createInboxBootAndRefreshActions(set, get),
  };
}

function createInboxReadActions(
  set: ImmerSet,
  get: ImmerGet,
): Pick<InboxSlice, "clearInbox" | "beginInboxRead" | "setInboxPage" | "setInboxError"> {
  return {
    clearInbox: () =>
      set((draft) => {
        draft.inbox.byWorkspaceId = {};
      }),
    beginInboxRead: (workspaceId) => {
      const readRevision = currentReadRevision(get);
      const readIdentity = currentReadIdentity(get);
      let generation = 0;
      set((draft) => {
        generation = (draft.inbox.generationByWorkspaceId[workspaceId] ?? 0) + 1;
        draft.inbox.generationByWorkspaceId[workspaceId] = generation;
        const existing = draft.inbox.byWorkspaceId[workspaceId] ?? emptyInboxWorkspace();
        if (
          existing.readAtWorkspaceRevision !== readRevision ||
          existing.readAtIdentity !== readIdentity
        ) {
          draft.inbox.byWorkspaceId[workspaceId] = {
            ...emptyInboxWorkspace(readRevision, readIdentity),
            status: "loading",
          };
        } else {
          existing.status = "loading";
          draft.inbox.byWorkspaceId[workspaceId] = existing;
        }
      });
      return generation;
    },
    setInboxPage: (workspaceId, generation, page) =>
      set((draft) => {
        if (draft.inbox.generationByWorkspaceId[workspaceId] !== generation) return;
        const entry = draft.inbox.byWorkspaceId[workspaceId];
        const readRevision = entry?.readAtWorkspaceRevision ?? 0;
        const readIdentity = entry?.readAtIdentity ?? "";
        if (!ownsWorkspaceRead(get, workspaceId, readRevision, readIdentity)) return;
        const currentEntry = entry ?? emptyInboxWorkspace(readRevision, readIdentity);
        applyPage(currentEntry, page, generation);
        draft.inbox.byWorkspaceId[workspaceId] = currentEntry;
      }),
    setInboxError: (workspaceId, generation) =>
      set((draft) => {
        if (draft.inbox.generationByWorkspaceId[workspaceId] !== generation) return;
        const previous = draft.inbox.byWorkspaceId[workspaceId];
        const readRevision = previous?.readAtWorkspaceRevision ?? 0;
        const readIdentity = previous?.readAtIdentity ?? "";
        if (!ownsWorkspaceRead(get, workspaceId, readRevision, readIdentity)) return;
        draft.inbox.byWorkspaceId[workspaceId] = erroredWorkspace(
          previous,
          readRevision,
          readIdentity,
          generation,
        );
      }),
  };
}

function createHiddenInboxActions(
  set: ImmerSet,
  get: ImmerGet,
): Pick<InboxSlice, "beginHiddenInboxRead" | "setHiddenInboxPage" | "setHiddenInboxError"> {
  return {
    beginHiddenInboxRead: (workspaceId) => {
      const readRevision = currentReadRevision(get);
      const readIdentity = currentReadIdentity(get);
      let generation = 0;
      set((draft) => {
        generation = (draft.inbox.hiddenGenerationByWorkspaceId[workspaceId] ?? 0) + 1;
        draft.inbox.hiddenGenerationByWorkspaceId[workspaceId] = generation;
        const entry =
          draft.inbox.byWorkspaceId[workspaceId] ?? emptyInboxWorkspace(readRevision, readIdentity);
        entry.hiddenStatus = "loading";
        if (
          entry.readAtWorkspaceRevision !== readRevision ||
          entry.readAtIdentity !== readIdentity
        ) {
          Object.assign(entry, emptyInboxWorkspace(readRevision, readIdentity));
          entry.hiddenStatus = "loading";
        }
        draft.inbox.byWorkspaceId[workspaceId] = entry;
      });
      return generation;
    },
    setHiddenInboxPage: (workspaceId, generation, page) =>
      set((draft) => {
        if (draft.inbox.hiddenGenerationByWorkspaceId[workspaceId] !== generation) return;
        const entry = draft.inbox.byWorkspaceId[workspaceId];
        const readRevision = entry?.readAtWorkspaceRevision ?? 0;
        const readIdentity = entry?.readAtIdentity ?? "";
        if (!entry || !ownsWorkspaceRead(get, workspaceId, readRevision, readIdentity)) return;
        entry.hiddenItems = page.items;
        entry.hiddenSources = page.sources;
        entry.hiddenTotal = page.hiddenTotal;
        entry.nextWakeAt = page.nextWakeAt;
        entry.hiddenStatus = "ready";
      }),
    setHiddenInboxError: (workspaceId, generation) =>
      set((draft) => {
        if (draft.inbox.hiddenGenerationByWorkspaceId[workspaceId] !== generation) return;
        const entry = draft.inbox.byWorkspaceId[workspaceId];
        if (
          !entry ||
          !ownsWorkspaceRead(get, workspaceId, entry.readAtWorkspaceRevision, entry.readAtIdentity)
        )
          return;
        entry.hiddenStatus = "error";
        entry.hiddenItems = [];
      }),
  };
}

function createInboxBootAndRefreshActions(
  set: ImmerSet,
  get: ImmerGet,
): Pick<
  InboxSlice,
  "seedInboxBoot" | "bumpInboxRefreshTick" | "requestInboxRetry" | "requestHiddenInboxRefresh"
> {
  return {
    seedInboxBoot: (workspaceId, seed) =>
      set((draft) => {
        if (draft.inbox.generationByWorkspaceId[workspaceId]) return;
        if (draft.inbox.byWorkspaceId[workspaceId]) return;
        const readRevision = currentReadRevision(get);
        draft.inbox.byWorkspaceId[workspaceId] = {
          ...emptyInboxWorkspace(readRevision, currentReadIdentity(get)),
          count: seed.count,
          hasMore: seed.hasMore,
        };
      }),
    bumpInboxRefreshTick: () =>
      set((draft) => {
        draft.inbox.refreshTick += 1;
      }),
    requestInboxRetry: () =>
      set((draft) => {
        draft.inbox.retryTick += 1;
      }),
    requestHiddenInboxRefresh: () =>
      set((draft) => {
        draft.inbox.hiddenRefreshTick += 1;
      }),
  };
}
