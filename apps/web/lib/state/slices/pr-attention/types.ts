import type {
  PRAttentionBootSeed,
  PRAttentionHealth,
  PRAttentionPage,
  PRAttentionTask,
} from "@/lib/types/pr-attention";
export type PRAttentionWorkspaceState = {
  tasks: PRAttentionTask[];
  count: number;
  complete: boolean;
  hasMore: boolean;
  nextCursor?: string;
  status: "idle" | "loading" | "ready" | "error";
  health: PRAttentionHealth;
  generation: number;
  hiddenGeneration: number;
  loadingMore: boolean;
  loadMoreError: boolean;
  retryAt?: string;
  hiddenTasks: PRAttentionTask[];
  hiddenTotal: number;
  hiddenHasMore: boolean;
  hiddenNextCursor?: string;
  hiddenLoadingMore: boolean;
  hiddenLoadMoreError: boolean;
  nextWakeAt: string | null;
  hiddenStatus: "idle" | "loading" | "ready" | "error";
};
export type PRAttentionSliceState = {
  prAttention: {
    byWorkspaceId: Record<string, PRAttentionWorkspaceState>;
    refreshTick: number;
    retryTick: number;
    loadMoreTick: number;
    hiddenRefreshTick: number;
    hiddenLoadMoreTick: number;
  };
};
export type PRAttentionSliceActions = {
  beginPRAttentionRead: (workspaceId: string) => number;
  beginPRAttentionHiddenRead: (workspaceId: string) => number;
  setPRAttentionHiddenPage: (
    workspaceId: string,
    generation: number,
    page: PRAttentionPage,
  ) => void;
  setPRAttentionHiddenError: (workspaceId: string, generation: number) => void;
  appendPRAttentionHiddenPage: (
    workspaceId: string,
    generation: number,
    page: PRAttentionPage,
  ) => void;
  setPRAttentionHiddenLoadMoreError: (workspaceId: string, generation: number) => void;
  setPRAttentionPage: (workspaceId: string, generation: number, page: PRAttentionPage) => void;
  appendPRAttentionPage: (workspaceId: string, generation: number, page: PRAttentionPage) => void;
  setPRAttentionError: (workspaceId: string, generation: number) => void;
  setPRAttentionLoadMoreError: (workspaceId: string, generation: number) => void;
  setPRAttentionAccessLost: (workspaceId: string, generation: number) => void;
  setPRAttentionRetryAt: (workspaceId: string, retryAt: string) => void;
  seedPRAttentionBoot: (seed: PRAttentionBootSeed) => void;
  clearPRAttention: () => void;
  bumpPRAttentionRefreshTick: () => void;
  requestPRAttentionRetry: () => void;
  requestPRAttentionLoadMore: () => void;
  requestPRAttentionHiddenRefresh: () => void;
  requestPRAttentionHiddenLoadMore: () => void;
  beginPRAttentionLoadMore: (workspaceId: string) => boolean;
  beginPRAttentionHiddenLoadMore: (workspaceId: string) => boolean;
};
export type PRAttentionSlice = PRAttentionSliceState & PRAttentionSliceActions;
