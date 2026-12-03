import type { SliceCreator } from "../../slice-creator";
import type { PRAttentionPage, PRAttentionTask } from "@/lib/types/pr-attention";
import type { PRAttentionSlice, PRAttentionSliceState, PRAttentionWorkspaceState } from "./types";
export const defaultPRAttentionState: PRAttentionSliceState = {
  prAttention: { byWorkspaceId: {}, refreshTick: 0, retryTick: 0, loadMoreTick: 0 },
};
export const emptyPRAttentionWorkspace = (): PRAttentionWorkspaceState => ({
  tasks: [],
  count: 0,
  complete: false,
  hasMore: false,
  status: "idle",
  health: { state: "unknown" },
  generation: 0,
  loadingMore: false,
  loadMoreError: false,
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
  if (!append || entry.health.state === "ready") entry.health = page.health;
  entry.status = "ready";
  entry.loadingMore = false;
  entry.loadMoreError = false;
  if (
    page.health.retry_at &&
    (!entry.retryAt || Date.parse(page.health.retry_at) > Date.parse(entry.retryAt))
  ) {
    entry.retryAt = page.health.retry_at;
  }
}
export const createPRAttentionSlice: SliceCreator<PRAttentionSlice> = (set) => ({
  ...defaultPRAttentionState,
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
    }),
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
});
