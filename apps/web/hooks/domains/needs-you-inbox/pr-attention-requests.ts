import { ApiError } from "@/lib/api/client";
import {
  listHiddenPRAttention,
  listPRAttention,
  refreshPRAttention,
} from "@/lib/api/domains/pr-attention-api";
import type { AppState } from "@/lib/state/store";
import type { StoreApi } from "zustand";

export async function requestPRAttentionRefresh(
  store: StoreApi<AppState>,
  workspaceId: string,
  signal: AbortSignal,
) {
  const retryAt = store.getState().prAttention.byWorkspaceId[workspaceId]?.retryAt;
  if (retryAt && Date.parse(retryAt) > Date.now()) return;
  try {
    await refreshPRAttention(workspaceId, signal);
  } catch (error) {
    if (signal.aborted) return;
    if (error instanceof ApiError && error.retryAfterSeconds) {
      store
        .getState()
        .setPRAttentionRetryAt(
          workspaceId,
          new Date(Date.now() + error.retryAfterSeconds * 1000).toISOString(),
        );
    }
    // Recovery is determined by canonical observations in the subsequent local read.
  }
}
export async function loadMorePRAttention(
  store: StoreApi<AppState>,
  workspaceId: string,
  signal: AbortSignal,
) {
  const entry = store.getState().prAttention.byWorkspaceId[workspaceId];
  if (!entry?.nextCursor || !store.getState().beginPRAttentionLoadMore(workspaceId)) return;
  try {
    const page = await listPRAttention(workspaceId, entry.nextCursor, { init: { signal } });
    if (!signal.aborted)
      store.getState().appendPRAttentionPage(workspaceId, entry.generation, page);
  } catch (error) {
    if (signal.aborted) return;
    if (error instanceof ApiError && [401, 403, 404].includes(error.status)) {
      store.getState().setPRAttentionAccessLost(workspaceId, entry.generation);
      return;
    }
    store.getState().setPRAttentionLoadMoreError(workspaceId, entry.generation);
  }
}

export async function loadMorePRAttentionHidden(
  store: StoreApi<AppState>,
  workspaceId: string,
  signal: AbortSignal,
) {
  const entry = store.getState().prAttention.byWorkspaceId[workspaceId];
  if (!entry?.hiddenNextCursor || !store.getState().beginPRAttentionHiddenLoadMore(workspaceId))
    return;
  try {
    const page = await listHiddenPRAttention(workspaceId, entry.hiddenNextCursor, {
      init: { signal },
    });
    if (!signal.aborted)
      store.getState().appendPRAttentionHiddenPage(workspaceId, entry.hiddenGeneration, page);
  } catch (error) {
    if (signal.aborted) return;
    if (error instanceof ApiError && [401, 403, 404].includes(error.status)) {
      store.getState().setPRAttentionHiddenError(workspaceId, entry.hiddenGeneration);
      return;
    }
    store.getState().setPRAttentionHiddenLoadMoreError(workspaceId, entry.hiddenGeneration);
  }
}
