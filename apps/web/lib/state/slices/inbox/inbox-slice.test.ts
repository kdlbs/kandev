import { describe, expect, it } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";
import { createWorkspaceSlice } from "../workspace/workspace-slice";
import type { WorkspaceSlice } from "../workspace/types";
import type { InboxSlice } from "./types";
import type { InboxItem } from "@/lib/types/inbox";
import { createInboxSlice } from "./inbox-slice";
import { selectInboxCount, selectInboxHasMore, selectInboxIncomplete } from "./selectors";

type TestStore = InboxSlice & WorkspaceSlice;

function newStore() {
  return create<TestStore>()(
    immer((set, get) => ({
      ...createWorkspaceSlice(set, get),
      ...createInboxSlice(
        set as unknown as Parameters<typeof createInboxSlice>[0],
        get as unknown as Parameters<typeof createInboxSlice>[1],
      ),
    })),
  );
}

function item(key: string): InboxItem {
  return {
    kind: "failed",
    key,
    revision: "session:failure",
    group: "waiting",
    task_id: key,
    task_title: key,
    session_id: "session",
    since: "2026-12-30T12:00:00Z",
    hidden: null,
    detail: { reason: "failed" },
  };
}

describe("Inbox slice", () => {
  it("keeps the boot count visible while the first live read is loading", () => {
    const store = newStore();
    store.getState().setActiveWorkspace("w1");
    store.getState().seedInboxBoot("w1", { count: 4, hasMore: true });
    store.getState().beginInboxRead("w1");

    expect(store.getState().inbox.byWorkspaceId.w1.count).toBe(4);
    expect(store.getState().inbox.byWorkspaceId.w1.status).toBe("loading");
  });

  it("keeps row count and partial-source state together from one combined read", () => {
    const store = newStore();
    store.getState().setActiveWorkspace("w1");
    const generation = store.getState().beginInboxRead("w1");

    store.getState().setInboxPage("w1", generation, {
      items: [item("t1"), item("t2")],
      sources: {
        failed: { status: "ok", has_more: true },
        questions: { status: "unavailable", has_more: false },
      },
      hiddenTotal: 3,
      nextWakeAt: "2026-12-31T21:00:00Z",
    });

    const state = store.getState();
    expect(selectInboxCount(state)).toBe(2);
    expect(selectInboxHasMore(state)).toBe(true);
    expect(selectInboxIncomplete(state)).toBe(true);
    expect(state.inbox.byWorkspaceId.w1.hiddenTotal).toBe(3);
    expect(state.inbox.byWorkspaceId.w1.nextWakeAt).toBe("2026-12-31T21:00:00Z");
  });

  it("drops a response superseded by a newer read", () => {
    const store = newStore();
    store.getState().setActiveWorkspace("w1");
    const stale = store.getState().beginInboxRead("w1");
    const current = store.getState().beginInboxRead("w1");

    store.getState().setInboxPage("w1", current, {
      items: [item("current")],
      sources: {},
      hiddenTotal: 0,
      nextWakeAt: null,
    });
    store.getState().setInboxPage("w1", stale, {
      items: [item("stale")],
      sources: {},
      hiddenTotal: 0,
      nextWakeAt: null,
    });

    expect(store.getState().inbox.byWorkspaceId.w1.items.map(({ key }) => key)).toEqual([
      "current",
    ]);
  });
});

describe("Inbox slice hidden view", () => {
  it("updates the hidden view without replacing the visible rows", () => {
    const store = newStore();
    store.getState().setActiveWorkspace("w1");
    const generation = store.getState().beginInboxRead("w1");
    store.getState().setInboxPage("w1", generation, {
      items: [item("visible")],
      sources: {},
      hiddenTotal: 1,
      nextWakeAt: null,
    });
    const hiddenGeneration = store.getState().beginHiddenInboxRead("w1");
    store.getState().setHiddenInboxPage("w1", hiddenGeneration, {
      items: [{ ...item("hidden"), hidden: { state: "dismissed", snooze_until: null } }],
      sources: {},
      hiddenTotal: 1,
      nextWakeAt: null,
    });

    expect(store.getState().inbox.byWorkspaceId.w1.items.map(({ key }) => key)).toEqual([
      "visible",
    ]);
    expect(store.getState().inbox.byWorkspaceId.w1.hiddenItems.map(({ key }) => key)).toEqual([
      "hidden",
    ]);
  });

  it("preserves independently loaded Snoozed rows when the visible read fails", () => {
    const store = newStore();
    store.getState().setActiveWorkspace("w1");
    const visibleGeneration = store.getState().beginInboxRead("w1");
    store.getState().setInboxPage("w1", visibleGeneration, {
      items: [item("visible")],
      sources: {},
      hiddenTotal: 1,
      nextWakeAt: "2027-01-01T01:00:00Z",
    });
    const hiddenItem = {
      ...item("hidden"),
      hidden: { state: "dismissed" as const, snooze_until: null },
    };
    const hiddenGeneration = store.getState().beginHiddenInboxRead("w1");
    store.getState().setHiddenInboxPage("w1", hiddenGeneration, {
      items: [hiddenItem],
      sources: { failed: { status: "ok", has_more: false } },
      hiddenTotal: 1,
      nextWakeAt: null,
    });

    const failedGeneration = store.getState().beginInboxRead("w1");
    store.getState().setInboxError("w1", failedGeneration);

    const entry = store.getState().inbox.byWorkspaceId.w1;
    expect(entry.status).toBe("error");
    expect(entry.hiddenItems).toEqual([hiddenItem]);
    expect(entry.hiddenSources).toEqual({ failed: { status: "ok", has_more: false } });
    expect(entry.hiddenTotal).toBe(1);
    expect(entry.hiddenStatus).toBe("ready");
  });
});
