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
  loadingMore: boolean;
  loadMoreError: boolean;
  retryAt?: string;
};
export type PRAttentionSliceState = {
  prAttention: {
    byWorkspaceId: Record<string, PRAttentionWorkspaceState>;
    refreshTick: number;
    retryTick: number;
    loadMoreTick: number;
  };
};
export type PRAttentionSliceActions = {
  beginPRAttentionRead: (workspaceId: string) => number;
  setPRAttentionPage: (
    workspaceId: string,
    generation: number,
    page: PRAttentionPage,
    append?: boolean,
  ) => void;
  setPRAttentionError: (workspaceId: string, generation: number, append?: boolean) => void;
  setPRAttentionAccessLost: (workspaceId: string, generation: number) => void;
  setPRAttentionRetryAt: (workspaceId: string, retryAt: string) => void;
  seedPRAttentionBoot: (seed: PRAttentionBootSeed) => void;
  clearPRAttention: () => void;
  bumpPRAttentionRefreshTick: () => void;
  requestPRAttentionRetry: () => void;
  requestPRAttentionLoadMore: () => void;
  beginPRAttentionLoadMore: (workspaceId: string) => boolean;
};
export type PRAttentionSlice = PRAttentionSliceState & PRAttentionSliceActions;
