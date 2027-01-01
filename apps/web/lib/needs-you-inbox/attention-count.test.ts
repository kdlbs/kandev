import { expect, it } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { attentionPage } from "@/lib/state/slices/pr-attention/test-helpers";
import {
  selectAttentionCount,
  selectAttentionIncomplete,
  selectAttentionTruncated,
  formatAttentionCountLabel,
} from "./attention-count";
it("counts questions and PR task groups while excluding Failed/History and marking unknown", () => {
  const store = createAppStore({ workspaces: { activeId: "w1", items: [] } });
  expect(selectAttentionIncomplete(store.getState())).toBe(true);
  const s = store.getState();
  s.setFailedInboxPage("w1", s.beginFailedInboxRead("w1"), {
    rows: [],
    count: 7,
    truncated: false,
  });
  s.setInboxHistoryPage("w1", s.beginInboxHistoryRead("w1"), {
    bundles: [],
    total: 9,
    hasMore: false,
  });
  const q = s.beginNeedsYouInboxRead("w1");
  s.setNeedsYouInboxPage("w1", q, {
    bundles: [],
    count: 2,
    hiddenCount: 0,
    nextSnoozeExpiry: null,
    hasMore: false,
  });
  const pr = s.beginPRAttentionRead("w1");
  s.setPRAttentionPage("w1", pr, attentionPage());
  expect(selectAttentionCount(store.getState())).toBe(3);
  expect(selectAttentionIncomplete(store.getState())).toBe(false);
  expect(selectAttentionTruncated(store.getState())).toBe(false);
  s.setPRAttentionError("w1", pr);
  expect(selectAttentionCount(store.getState())).toBe(2);
  expect(selectAttentionIncomplete(store.getState())).toBe(true);
});

it("keeps complete not_configured empty PR state from flagging incomplete, but warns when incomplete", () => {
  const store = createAppStore({ workspaces: { activeId: "w1", items: [] } });
  const s = store.getState();
  const q = s.beginNeedsYouInboxRead("w1");
  s.setNeedsYouInboxPage("w1", q, {
    bundles: [],
    count: 0,
    hiddenCount: 0,
    nextSnoozeExpiry: null,
    hasMore: false,
  });
  const pr = s.beginPRAttentionRead("w1");
  s.setPRAttentionPage(
    "w1",
    pr,
    attentionPage({
      tasks: [],
      count: 0,
      complete: true,
      health: { state: "not_configured" },
    }),
  );
  expect(selectAttentionIncomplete(store.getState())).toBe(false);

  s.setPRAttentionPage(
    "w1",
    pr,
    attentionPage({
      tasks: [],
      count: 0,
      complete: false,
      health: { state: "not_configured" },
    }),
  );
  expect(selectAttentionIncomplete(store.getState())).toBe(true);
});

it("distinguishes truncated + from incomplete ! in badge formatting", () => {
  const store = createAppStore({ workspaces: { activeId: "w1", items: [] } });
  const s = store.getState();
  const q = s.beginNeedsYouInboxRead("w1");
  s.setNeedsYouInboxPage("w1", q, {
    bundles: [],
    count: 50,
    hiddenCount: 0,
    nextSnoozeExpiry: null,
    hasMore: true,
  });
  const pr = s.beginPRAttentionRead("w1");
  s.setPRAttentionPage("w1", pr, attentionPage({ tasks: [], count: 0, complete: true }));
  expect(selectAttentionIncomplete(store.getState())).toBe(false);
  expect(selectAttentionTruncated(store.getState())).toBe(true);

  expect(formatAttentionCountLabel(0, true)).toBe("!");
  expect(formatAttentionCountLabel(0, false)).toBeNull();
  expect(formatAttentionCountLabel(3, true)).toBe("3 !");
  expect(formatAttentionCountLabel(3, false, true)).toBe("3+");
  expect(formatAttentionCountLabel(3, true, true)).toBe("3 !");
  expect(formatAttentionCountLabel(3, false)).toBe("3");
});

it("shows incomplete attention when the boot scan ends before finding any PR rows", () => {
  const store = createAppStore({ workspaces: { activeId: "w1", items: [] } });
  const s = store.getState();
  s.setNeedsYouInboxPage("w1", s.beginNeedsYouInboxRead("w1"), {
    bundles: [],
    count: 0,
    hiddenCount: 0,
    nextSnoozeExpiry: null,
    hasMore: false,
  });
  s.seedPRAttentionBoot({
    workspaceId: "w1",
    count: 0,
    hasMore: true,
    complete: true,
    health: { state: "ready" },
  });

  const state = store.getState();
  expect(
    formatAttentionCountLabel(
      selectAttentionCount(state),
      selectAttentionIncomplete(state),
      selectAttentionTruncated(state),
    ),
  ).toBe("!");
});
