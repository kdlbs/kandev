import { describe, expect, it } from "vitest";
import { buildChatCardSnapshot, type ChatCardViewInput } from "./chat-card-view";

const base: ChatCardViewInput = {
  workspaceId: "ws-1",
  accountId: null,
  connected: true,
  fetchFailed: false,
  state: null,
  runtimes: {},
  removedOperations: {},
  removedPages: {},
  undoing: false,
  removing: false,
  answering: false,
};

describe("buildChatCardSnapshot page state", () => {
  it("copies the page flag and records a failed initial state read", () => {
    const state = {
      revision: 1,
      canUndo: false,
      cards: [{ id: "chat-a", revision: 1, canUndo: false, page: true }],
    };
    expect(buildChatCardSnapshot({ ...base, state }).cards?.[0]?.page).toBe(true);
    expect(buildChatCardSnapshot({ ...base, fetchFailed: true }).loadFailed).toBe(true);
  });

  it("marks only the page whose removal happened in this session", () => {
    const state = {
      revision: 2,
      canUndo: false,
      cards: [
        { id: "chat-a", revision: 2, canUndo: true, page: false },
        { id: "chat-b", revision: 1, canUndo: false, page: true },
      ],
    };
    const snapshot = buildChatCardSnapshot({
      ...base,
      state,
      removedPages: { "chat-a": true },
    });
    expect(snapshot.cards?.map((card) => card.pageRemoved)).toEqual([true, false]);
  });
});
