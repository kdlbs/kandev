import type { InboxItem, InboxSourceStatus } from "@/lib/types/inbox";

export type InboxReadStatus = "idle" | "loading" | "ready" | "error";

export type InboxWorkspaceState = {
  items: InboxItem[];
  sources: Record<string, InboxSourceStatus>;
  count: number;
  hasMore: boolean;
  hiddenItems: InboxItem[];
  hiddenSources: Record<string, InboxSourceStatus>;
  hiddenTotal: number;
  nextWakeAt: string | null;
  status: InboxReadStatus;
  hiddenStatus: InboxReadStatus;
  appliedGeneration: number;
  readAtWorkspaceRevision: number;
  readAtIdentity: string;
  lastAppliedOk: boolean;
};

export type InboxSliceState = {
  inbox: {
    byWorkspaceId: Record<string, InboxWorkspaceState>;
    generationByWorkspaceId: Record<string, number>;
    hiddenGenerationByWorkspaceId: Record<string, number>;
    refreshTick: number;
    retryTick: number;
    hiddenRefreshTick: number;
  };
};

export type InboxSliceActions = {
  clearInbox: () => void;
  beginInboxRead: (workspaceId: string) => number;
  setInboxPage: (
    workspaceId: string,
    generation: number,
    page: {
      items: InboxItem[];
      sources: Record<string, InboxSourceStatus>;
      hiddenTotal: number;
      nextWakeAt: string | null;
    },
  ) => void;
  setInboxError: (workspaceId: string, generation: number) => void;
  beginHiddenInboxRead: (workspaceId: string) => number;
  setHiddenInboxPage: (
    workspaceId: string,
    generation: number,
    page: {
      items: InboxItem[];
      sources: Record<string, InboxSourceStatus>;
      hiddenTotal: number;
      nextWakeAt: string | null;
    },
  ) => void;
  setHiddenInboxError: (workspaceId: string, generation: number) => void;
  seedInboxBoot: (workspaceId: string, seed: { count: number; hasMore: boolean }) => void;
  bumpInboxRefreshTick: () => void;
  requestInboxRetry: () => void;
  requestHiddenInboxRefresh: () => void;
};

export type InboxSlice = InboxSliceState & InboxSliceActions;
