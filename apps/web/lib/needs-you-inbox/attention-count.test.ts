import { expect, it } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { attentionPage } from "@/lib/state/slices/pr-attention/test-helpers";
import {
  selectAttentionCount,
  hasPRAttentionProblem,
  selectPRAttention,
  selectAttentionTruncated,
  formatAttentionCountLabel,
} from "./attention-count";
it("counts questions and PR task groups while excluding History", () => {
  const store = createAppStore({ workspaces: { activeId: "w1", items: [] } });
  const s = store.getState();
  const inboxRead = s.beginInboxRead("w1");
  s.setInboxPage("w1", inboxRead, {
    items: [
      {
        kind: "failed",
        key: "failed-1",
        revision: "r1",
        group: "waiting",
        task_id: "t1",
        task_title: "T1",
        session_id: "s1",
        since: "2026-01-01T00:00:00Z",
        hidden: null,
        detail: {},
      },
      {
        kind: "question",
        key: "question-1",
        revision: "",
        group: "blocking",
        task_id: "t2",
        task_title: "T2",
        session_id: "s2",
        since: "2026-01-01T00:00:00Z",
        hidden: null,
        detail: [],
      },
    ],
    sources: { questions: { status: "ok", has_more: false } },
    hiddenTotal: 0,
    nextWakeAt: null,
  });
  s.setInboxHistoryPage("w1", s.beginInboxHistoryRead("w1"), {
    bundles: [],
    total: 9,
    hasMore: false,
  });
  const pr = s.beginPRAttentionRead("w1");
  s.setPRAttentionPage("w1", pr, attentionPage());
  expect(selectAttentionCount(store.getState())).toBe(3);
  expect(selectAttentionTruncated(store.getState())).toBe(false);
  s.setPRAttentionError("w1", pr);
  expect(selectAttentionCount(store.getState())).toBe(2);
});

it.each([
  ["healthy status", { complete: true, health: { state: "ready" } }, false],
  ["status GitHub does not know yet", { complete: false, health: { state: "unknown" } }, false],
  [
    "no connection and no linked PR",
    { complete: true, health: { state: "not_configured" } },
    false,
  ],
  ["no connection for a linked PR", { complete: false, health: { state: "not_configured" } }, true],
  ["lost authorization", { complete: false, health: { state: "auth_required" } }, true],
  ["failing refreshes", { complete: false, health: { state: "degraded" } }, true],
] as const)("decides whether to report %s", (_, page, expected) => {
  const store = createAppStore({ workspaces: { activeId: "w1", items: [] } });
  const s = store.getState();
  s.setPRAttentionPage("w1", s.beginPRAttentionRead("w1"), attentionPage(page));
  expect(hasPRAttentionProblem(selectPRAttention(store.getState()))).toBe(expected);
});

it("reports a failed read until the next one succeeds", () => {
  const store = createAppStore({ workspaces: { activeId: "w1", items: [] } });
  const s = store.getState();
  const problem = () => hasPRAttentionProblem(selectPRAttention(store.getState()));
  s.setPRAttentionError("w1", s.beginPRAttentionRead("w1"));
  expect(problem()).toBe(true);
  const retry = s.beginPRAttentionRead("w1");
  expect(problem()).toBe(true);
  s.setPRAttentionPage("w1", retry, attentionPage());
  expect(problem()).toBe(false);
});

it("formats the count and marks only a longer list", () => {
  const store = createAppStore({ workspaces: { activeId: "w1", items: [] } });
  const s = store.getState();
  const inboxRead = s.beginInboxRead("w1");
  s.setInboxPage("w1", inboxRead, {
    items: Array.from({ length: 50 }, (_, index) => ({
      kind: "failed" as const,
      key: `failed-${index}`,
      revision: "r",
      group: "waiting" as const,
      task_id: `t-${index}`,
      task_title: "Task",
      session_id: "s",
      since: "2026-01-01T00:00:00Z",
      hidden: null,
      detail: {},
    })),
    sources: { failed: { status: "ok", has_more: true } },
    hiddenTotal: 0,
    nextWakeAt: null,
  });
  const pr = s.beginPRAttentionRead("w1");
  s.setPRAttentionPage("w1", pr, attentionPage({ tasks: [], count: 0, complete: true }));
  expect(selectAttentionTruncated(store.getState())).toBe(true);

  expect(formatAttentionCountLabel(0, true)).toBeNull();
  expect(formatAttentionCountLabel(undefined)).toBeNull();
  expect(formatAttentionCountLabel(3)).toBe("3");
  expect(formatAttentionCountLabel(3, true)).toBe("3+");
});
