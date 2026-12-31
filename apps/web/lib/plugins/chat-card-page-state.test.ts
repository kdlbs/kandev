import { describe, expect, it } from "vitest";
import type { ChatCardState } from "./chat-card-types";
import { syncRemovedPages } from "./chat-card-page-state";

const card = (id: string, page: boolean) => ({
  id,
  revision: 1,
  canUndo: true,
  page,
});

describe("syncRemovedPages", () => {
  it("remembers a page removed in this session and clears it when restored", () => {
    const removedPages: Record<string, boolean> = {};
    const before: ChatCardState = { revision: 1, canUndo: true, cards: [card("chat-a", true)] };
    const removed: ChatCardState = { revision: 2, canUndo: true, cards: [card("chat-a", false)] };
    const restored: ChatCardState = { revision: 3, canUndo: false, cards: [card("chat-a", true)] };

    syncRemovedPages(removedPages, before, removed);
    expect(removedPages).toEqual({ "chat-a": true });
    syncRemovedPages(removedPages, removed, restored);
    expect(removedPages).toEqual({});
  });

  it("clears page removal when the card leaves the state", () => {
    const removedPages: Record<string, boolean> = { "chat-a": true };
    syncRemovedPages(
      removedPages,
      { revision: 2, canUndo: true, cards: [card("chat-a", false)] },
      {
        revision: 3,
        canUndo: false,
        cards: [],
      },
    );
    expect(removedPages).toEqual({});
  });
});
