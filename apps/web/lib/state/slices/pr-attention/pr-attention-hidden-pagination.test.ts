import { describe, expect, it } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";
import { createPRAttentionSlice } from "./pr-attention-slice";
import type { PRAttentionSlice } from "./types";
import { attentionPage, attentionTask } from "./test-helpers";

const newStore = () => create<PRAttentionSlice>()(immer(createPRAttentionSlice));

describe("hidden PR pagination", () => {
  it("appends cursor pages and retains rows when a continuation fails", () => {
    const store = newStore();
    const s = store.getState();
    const generation = s.beginPRAttentionHiddenRead("w1");
    s.setPRAttentionHiddenPage(
      "w1",
      generation,
      attentionPage({
        hidden_total: 2,
        has_more: true,
        next_cursor: "hidden-next",
        tasks: [attentionTask("hidden-1")],
      }),
    );

    expect(store.getState().beginPRAttentionHiddenLoadMore("w1")).toBe(true);
    s.setPRAttentionHiddenLoadMoreError("w1", generation);
    expect(store.getState().prAttention.byWorkspaceId.w1).toMatchObject({
      hiddenTasks: [attentionTask("hidden-1")],
      hiddenHasMore: true,
      hiddenNextCursor: "hidden-next",
      hiddenLoadingMore: false,
      hiddenLoadMoreError: true,
    });

    expect(store.getState().beginPRAttentionHiddenLoadMore("w1")).toBe(true);
    s.appendPRAttentionHiddenPage(
      "w1",
      generation,
      attentionPage({ hidden_total: 2, tasks: [attentionTask("hidden-2")] }),
    );
    expect(store.getState().prAttention.byWorkspaceId.w1).toMatchObject({
      hiddenTasks: [attentionTask("hidden-1"), attentionTask("hidden-2")],
      hiddenTotal: 2,
      hiddenHasMore: false,
      hiddenNextCursor: undefined,
      hiddenLoadingMore: false,
      hiddenLoadMoreError: false,
    });
  });

  it("rejects continuation pages from a stale hidden read", () => {
    const store = newStore();
    const s = store.getState();
    const stale = s.beginPRAttentionHiddenRead("w1");
    s.setPRAttentionHiddenPage(
      "w1",
      stale,
      attentionPage({ hidden_total: 2, has_more: true, next_cursor: "hidden-next" }),
    );
    const current = s.beginPRAttentionHiddenRead("w1");
    const currentTask = attentionTask("current-hidden");
    s.setPRAttentionHiddenPage(
      "w1",
      current,
      attentionPage({ hidden_total: 1, tasks: [currentTask] }),
    );
    s.appendPRAttentionHiddenPage(
      "w1",
      stale,
      attentionPage({ tasks: [attentionTask("stale-hidden")] }),
    );
    expect(store.getState().prAttention.byWorkspaceId.w1.hiddenTasks).toEqual([currentTask]);
  });
});
