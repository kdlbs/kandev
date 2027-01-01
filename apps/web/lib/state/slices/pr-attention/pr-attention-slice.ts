import type { SliceCreator } from "../../slice-creator";
import type { PRAttentionPage, PRAttentionTask } from "@/lib/types/pr-attention";
import type { PRAttentionSlice, PRAttentionSliceState, PRAttentionWorkspaceState } from "./types";
export const defaultPRAttentionState: PRAttentionSliceState = {
  prAttention: {
    byWorkspaceId: {},
    refreshTick: 0,
    retryTick: 0,
    loadMoreTick: 0,
    hiddenRefreshTick: 0,
    hiddenLoadMoreTick: 0,
  },
};
export const emptyPRAttentionWorkspace = (): PRAttentionWorkspaceState => ({
  tasks: [],
  count: 0,
  complete: false,
  hasMore: false,
  status: "idle",
  health: { state: "unknown" },
  generation: 0,
  hiddenGeneration: 0,
  loadingMore: false,
  loadMoreError: false,
  hiddenTasks: [],
  hiddenTotal: 0,
  hiddenHasMore: false,
  hiddenLoadingMore: false,
  hiddenLoadMoreError: false,
  nextWakeAt: null,
  hiddenStatus: "idle",
});
function mergeTasks(previous: PRAttentionTask[], next: PRAttentionTask[], hasMore: boolean) {
  const tasks = new Map(previous.map((task) => [task.task_id, task]));
  const trailing = previous.at(-1);
  if (
    trailing?.prs_incomplete &&
    (next.some((task) => task.task_id !== trailing.task_id) || (!hasMore && next.length === 0))
  ) {
    tasks.set(trailing.task_id, { ...trailing, prs_incomplete: false });
  }
  for (const task of next) {
    const existing = tasks.get(task.task_id);
    const prs = new Map(existing?.prs.map((pr) => [pr.association_id, pr]));
    for (const pr of task.prs) prs.set(pr.association_id, pr);
    tasks.set(task.task_id, { ...task, prs: [...prs.values()] });
  }
  return [...tasks.values()];
}
function applyPage(
  entry: PRAttentionWorkspaceState,
  page: PRAttentionPage,
  mode: "replace" | "append",
) {
  const append = mode === "append";
  entry.tasks = append ? mergeTasks(entry.tasks, page.tasks, page.has_more) : page.tasks;
  entry.count = append ? entry.tasks.length : page.count;
  entry.complete = append ? entry.complete && page.complete : page.complete;
  entry.hasMore = page.has_more;
  entry.nextCursor = page.next_cursor;
  const replaceable =
    entry.health.state === "ready" ||
    (entry.health.state === "unknown" && page.health.state !== "ready");
  if (!append || replaceable) entry.health = page.health;
  entry.status = "ready";
  entry.hiddenTotal = page.hidden_total ?? 0;
  entry.nextWakeAt = page.next_wake_at ?? null;
  entry.loadingMore = false;
  entry.loadMoreError = false;
  if (
    page.health.retry_at &&
    (!entry.retryAt || Date.parse(page.health.retry_at) > Date.parse(entry.retryAt))
  ) {
    entry.retryAt = page.health.retry_at;
  }
}
type PRAttentionSet = Parameters<SliceCreator<PRAttentionSlice>>[0];

function createPRAttentionReadActions(
  set: PRAttentionSet,
): Pick<
  PRAttentionSlice,
  | "beginPRAttentionRead"
  | "beginPRAttentionHiddenRead"
  | "setPRAttentionHiddenPage"
  | "setPRAttentionHiddenError"
  | "appendPRAttentionHiddenPage"
  | "setPRAttentionHiddenLoadMoreError"
  | "setPRAttentionPage"
  | "appendPRAttentionPage"
  | "setPRAttentionLoadMoreError"
  | "setPRAttentionError"
> {
  return { ...createHiddenReadActions(set), ...createVisibleReadActions(set) };
}

function createHiddenReadActions(
  set: PRAttentionSet,
): Pick<
  PRAttentionSlice,
  | "beginPRAttentionHiddenRead"
  | "setPRAttentionHiddenPage"
  | "setPRAttentionHiddenError"
  | "appendPRAttentionHiddenPage"
  | "setPRAttentionHiddenLoadMoreError"
> {
  return {
    beginPRAttentionHiddenRead: (workspaceId) => {
      let generation = 0;
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId] ?? emptyPRAttentionWorkspace();
        entry.hiddenGeneration += 1;
        generation = entry.hiddenGeneration;
        entry.hiddenStatus = "loading";
        entry.hiddenNextCursor = undefined;
        entry.hiddenLoadingMore = false;
        entry.hiddenLoadMoreError = false;
        state.prAttention.byWorkspaceId[workspaceId] = entry;
      });
      return generation;
    },
    setPRAttentionHiddenPage: (workspaceId, generation, page) =>
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId];
        if (!entry || entry.hiddenGeneration !== generation) return;
        entry.hiddenTasks = page.tasks;
        entry.hiddenTotal = page.hidden_total ?? page.tasks.length;
        entry.hiddenHasMore = page.has_more;
        entry.hiddenNextCursor = page.next_cursor;
        entry.hiddenLoadingMore = false;
        entry.hiddenLoadMoreError = false;
        entry.nextWakeAt = page.next_wake_at ?? null;
        entry.hiddenStatus = "ready";
      }),
    setPRAttentionHiddenError: (workspaceId, generation) =>
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId];
        if (!entry || entry.hiddenGeneration !== generation) return;
        entry.hiddenTasks = [];
        entry.hiddenTotal = 0;
        entry.hiddenHasMore = false;
        entry.hiddenNextCursor = undefined;
        entry.hiddenLoadingMore = false;
        entry.hiddenLoadMoreError = false;
        entry.hiddenStatus = "error";
      }),
    appendPRAttentionHiddenPage: (workspaceId, generation, page) =>
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId];
        if (!entry || entry.hiddenGeneration !== generation) return;
        entry.hiddenTasks = mergeTasks(entry.hiddenTasks, page.tasks, page.has_more);
        entry.hiddenTotal = page.hidden_total ?? entry.hiddenTotal;
        entry.hiddenHasMore = page.has_more;
        entry.hiddenNextCursor = page.next_cursor;
        entry.nextWakeAt = page.next_wake_at ?? entry.nextWakeAt;
        entry.hiddenLoadingMore = false;
        entry.hiddenLoadMoreError = false;
        entry.hiddenStatus = "ready";
      }),
    setPRAttentionHiddenLoadMoreError: (workspaceId, generation) =>
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId];
        if (!entry || entry.hiddenGeneration !== generation) return;
        entry.hiddenLoadingMore = false;
        entry.hiddenLoadMoreError = true;
      }),
  };
}

function createVisibleReadActions(
  set: PRAttentionSet,
): Pick<
  PRAttentionSlice,
  | "beginPRAttentionRead"
  | "setPRAttentionPage"
  | "appendPRAttentionPage"
  | "setPRAttentionLoadMoreError"
  | "setPRAttentionError"
> {
  return {
    beginPRAttentionRead: (workspaceId) => {
      let generation = 0;
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId] ?? emptyPRAttentionWorkspace();
        entry.generation += 1;
        generation = entry.generation;
        entry.status = "loading";
        entry.loadMoreError = false;
        entry.loadingMore = false;
        state.prAttention.byWorkspaceId[workspaceId] = entry;
      });
      return generation;
    },
    setPRAttentionPage: (workspaceId, generation, page) =>
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId];
        if (!entry || entry.generation !== generation) return;
        applyPage(entry, page, "replace");
      }),
    appendPRAttentionPage: (workspaceId, generation, page) =>
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId];
        if (!entry || entry.generation !== generation) return;
        applyPage(entry, page, "append");
      }),
    setPRAttentionLoadMoreError: (workspaceId, generation) =>
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId];
        if (!entry || entry.generation !== generation) return;
        entry.loadingMore = false;
        entry.loadMoreError = true;
      }),
    setPRAttentionError: (workspaceId, generation) =>
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId];
        if (!entry || entry.generation !== generation) return;
        entry.loadingMore = false;
        entry.complete = false;
        entry.tasks = [];
        entry.count = 0;
        entry.hasMore = false;
        entry.nextCursor = undefined;
        entry.status = "error";
        entry.health = { state: "degraded", category: "unavailable" };
      }),
  };
}

function createPRAttentionWorkspaceActions(
  set: PRAttentionSet,
): Pick<
  PRAttentionSlice,
  "setPRAttentionAccessLost" | "setPRAttentionRetryAt" | "seedPRAttentionBoot" | "clearPRAttention"
> {
  return {
    setPRAttentionAccessLost: (workspaceId, generation) =>
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId];
        if (!entry || entry.generation !== generation) return;
        state.prAttention.byWorkspaceId[workspaceId] = {
          ...emptyPRAttentionWorkspace(),
          generation: generation + 1,
          status: "error",
          retryAt: entry.retryAt,
        };
      }),
    setPRAttentionRetryAt: (workspaceId, retryAt) =>
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId];
        if (entry && (!entry.retryAt || Date.parse(retryAt) > Date.parse(entry.retryAt)))
          entry.retryAt = retryAt;
      }),
    seedPRAttentionBoot: (seed) =>
      set((state) => {
        if (state.prAttention.byWorkspaceId[seed.workspaceId]) return;
        state.prAttention.byWorkspaceId[seed.workspaceId] = {
          ...emptyPRAttentionWorkspace(),
          ...seed,
          retryAt: seed.health.retry_at,
        };
      }),
    clearPRAttention: () =>
      set((state) => {
        state.prAttention.byWorkspaceId = {};
      }),
  };
}

function createPRAttentionRequestActions(
  set: PRAttentionSet,
): Pick<
  PRAttentionSlice,
  | "bumpPRAttentionRefreshTick"
  | "requestPRAttentionRetry"
  | "requestPRAttentionLoadMore"
  | "requestPRAttentionHiddenRefresh"
  | "requestPRAttentionHiddenLoadMore"
  | "beginPRAttentionLoadMore"
  | "beginPRAttentionHiddenLoadMore"
> {
  return {
    bumpPRAttentionRefreshTick: () =>
      set((state) => {
        state.prAttention.refreshTick += 1;
      }),
    requestPRAttentionRetry: () =>
      set((state) => {
        state.prAttention.retryTick += 1;
      }),
    requestPRAttentionLoadMore: () =>
      set((state) => {
        state.prAttention.loadMoreTick += 1;
      }),
    requestPRAttentionHiddenRefresh: () =>
      set((state) => {
        state.prAttention.hiddenRefreshTick += 1;
      }),
    requestPRAttentionHiddenLoadMore: () =>
      set((state) => {
        state.prAttention.hiddenLoadMoreTick += 1;
      }),
    beginPRAttentionLoadMore: (workspaceId) => {
      let accepted = false;
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId];
        if (!entry || entry.status !== "ready" || !entry.nextCursor || entry.loadingMore) return;
        entry.loadingMore = true;
        entry.loadMoreError = false;
        accepted = true;
      });
      return accepted;
    },
    beginPRAttentionHiddenLoadMore: (workspaceId) => {
      let accepted = false;
      set((state) => {
        const entry = state.prAttention.byWorkspaceId[workspaceId];
        if (
          !entry ||
          entry.hiddenStatus !== "ready" ||
          !entry.hiddenNextCursor ||
          entry.hiddenLoadingMore
        )
          return;
        entry.hiddenLoadingMore = true;
        entry.hiddenLoadMoreError = false;
        accepted = true;
      });
      return accepted;
    },
  };
}

export const createPRAttentionSlice: SliceCreator<PRAttentionSlice> = (set) => ({
  ...defaultPRAttentionState,
  ...createPRAttentionReadActions(set),
  ...createPRAttentionWorkspaceActions(set),
  ...createPRAttentionRequestActions(set),
});
