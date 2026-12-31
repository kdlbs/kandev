import { describe, expect, it } from "vitest";
import type { ChatCardState } from "./chat-card-types";
import { syncRemovedPages } from "./chat-card-page-state";

const card = (id: string, page: boolean, revision = 1) => ({
  id,
  revision,
  canUndo: true,
  page,
});

describe("syncRemovedPages", () => {
  it("remembers a page removed in this session and clears it when restored", () => {
    const removedPages: Record<string, number> = {};
    const before: ChatCardState = { revision: 1, canUndo: true, cards: [card("chat-a", true, 1)] };
    const removed: ChatCardState = {
      revision: 2,
      canUndo: true,
      cards: [card("chat-a", false, 2)],
    };
    const restored: ChatCardState = {
      revision: 3,
      canUndo: false,
      cards: [card("chat-a", true, 3)],
    };

    syncRemovedPages(removedPages, before, removed);
    expect(removedPages).toEqual({ "chat-a": 2 });
    syncRemovedPages(removedPages, removed, restored);
    expect(removedPages).toEqual({});
  });

  it("clears page removal when the card leaves the state", () => {
    const removedPages: Record<string, number> = { "chat-a": 2 };
    syncRemovedPages(
      removedPages,
      { revision: 2, canUndo: true, cards: [card("chat-a", false, 2)] },
      {
        revision: 3,
        canUndo: false,
        cards: [],
      },
    );
    expect(removedPages).toEqual({});
  });

  it("clears page removal when the card revision changes", () => {
    const removedPages: Record<string, number> = { "chat-a": 2 };
    syncRemovedPages(
      removedPages,
      { revision: 2, canUndo: true, cards: [card("chat-a", false, 2)] },
      {
        revision: 3,
        canUndo: false,
        cards: [card("chat-a", false, 3)],
      },
    );
    expect(removedPages).toEqual({});
  });
});
