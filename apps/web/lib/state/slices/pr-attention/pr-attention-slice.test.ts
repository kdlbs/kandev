import { describe, expect, it } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";
import { createPRAttentionSlice } from "./pr-attention-slice";
import type { PRAttentionSlice } from "./types";
import { attentionTask, attentionPage } from "./test-helpers";
const newStore = () => create<PRAttentionSlice>()(immer(createPRAttentionSlice));
describe("PR attention publication", () => {
  it("merges continuation siblings and repeated associations without counting twice", () => {
    const store = newStore();
    const s = store.getState();
    const g = s.beginPRAttentionRead("w1");
    s.setPRAttentionPage(
      "w1",
      g,
      attentionPage({
        has_more: true,
        next_cursor: "next",
        tasks: [{ ...attentionTask(), prs_incomplete: true }],
      }),
    );
    s.setPRAttentionPage(
      "w1",
      g,
      attentionPage({ tasks: [attentionTask(), attentionTask("t1", "a2"), attentionTask("t2")] }),
      true,
    );
    const result = store.getState().prAttention.byWorkspaceId.w1;
    expect(result.count).toBe(2);
    expect(result.tasks[0].prs).toHaveLength(2);
    expect(result.tasks[0].prs_incomplete).toBe(false);
  });
  it("rejects stale reads and boot seeds and clears rows/count atomically on local failure", () => {
    const store = newStore();
    const s = store.getState();
    const old = s.beginPRAttentionRead("w1");
    const current = s.beginPRAttentionRead("w1");
    s.setPRAttentionPage("w1", old, attentionPage());
    expect(store.getState().prAttention.byWorkspaceId.w1.count).toBe(0);
    s.setPRAttentionPage("w1", current, attentionPage());
    s.seedPRAttentionBoot({
      workspaceId: "w1",
      count: 10,
      hasMore: false,
      complete: true,
      health: { state: "ready" },
    });
    expect(store.getState().prAttention.byWorkspaceId.w1.count).toBe(1);
    s.setPRAttentionError("w1", current);
    expect(store.getState().prAttention.byWorkspaceId.w1).toMatchObject({
      count: 0,
      tasks: [],
      complete: false,
      status: "error",
    });
  });
  it("retains provider cooldown through successful local reads and continuation failure", () => {
    const store = newStore();
    const s = store.getState();
    const g = s.beginPRAttentionRead("w1");
    s.setPRAttentionRetryAt("w1", "2026-12-02T14:30:00Z");
    s.setPRAttentionPage("w1", g, attentionPage({ has_more: true, next_cursor: "next" }));
    s.setPRAttentionError("w1", g, true);
    expect(store.getState().prAttention.byWorkspaceId.w1).toMatchObject({
      count: 1,
      retryAt: "2026-12-02T14:30:00Z",
      loadMoreError: true,
      complete: true,
      hasMore: true,
    });
    s.beginPRAttentionRead("w1");
    expect(store.getState().prAttention.byWorkspaceId.w1.loadMoreError).toBe(false);
    const fresh = store.getState().prAttention.byWorkspaceId.w1.generation;
    s.setPRAttentionPage("w1", fresh, attentionPage(), true);
    expect(store.getState().prAttention.byWorkspaceId.w1).toMatchObject({
      complete: true,
      hasMore: false,
      loadMoreError: false,
    });
  });
});
describe("PR attention coverage across pages", () => {
  it.each(["unknown", "degraded"] as const)(
    "retains earlier %s coverage and health when the final page is healthy",
    (healthState) => {
      const store = newStore();
      const s = store.getState();
      const g = s.beginPRAttentionRead("w1");
      s.setPRAttentionPage(
        "w1",
        g,
        attentionPage({
          complete: false,
          has_more: true,
          next_cursor: "next",
          health: { state: healthState, category: "unavailable" },
        }),
      );
      s.setPRAttentionPage("w1", g, attentionPage({ tasks: [attentionTask("t2")] }), true);
      expect(store.getState().prAttention.byWorkspaceId.w1).toMatchObject({
        count: 2,
        complete: false,
        hasMore: false,
        health: { state: healthState, category: "unavailable" },
      });
    },
  );
  it("completes a healthy truncated prefix when its healthy final page arrives", () => {
    const store = newStore();
    const s = store.getState();
    const g = s.beginPRAttentionRead("w1");
    s.setPRAttentionPage(
      "w1",
      g,
      attentionPage({ complete: true, has_more: true, next_cursor: "next" }),
    );
    s.setPRAttentionPage("w1", g, attentionPage({ tasks: [attentionTask("t2")] }), true);
    expect(store.getState().prAttention.byWorkspaceId.w1).toMatchObject({
      count: 2,
      complete: true,
      hasMore: false,
      health: { state: "ready" },
    });
  });
});

describe("PR sibling enumeration", () => {
  it.each(["next-task", "empty-final"] as const)(
    "clears a previous trailing marker when continuation is %s",
    (continuation) => {
      const store = newStore();
      const s = store.getState();
      const g = s.beginPRAttentionRead("w1");
      s.setPRAttentionPage(
        "w1",
        g,
        attentionPage({
          has_more: true,
          next_cursor: "next",
          tasks: [{ ...attentionTask(), prs_incomplete: true }],
        }),
      );
      s.setPRAttentionPage(
        "w1",
        g,
        attentionPage({ tasks: continuation === "next-task" ? [attentionTask("t2")] : [] }),
        true,
      );
      expect(store.getState().prAttention.byWorkspaceId.w1.tasks[0].prs_incomplete).toBe(false);
    },
  );
});
