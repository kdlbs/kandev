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

  it("copies refresh state to each card snapshot", () => {
    const refresh = {
      everyMinutes: 60,
      nextAt: "2027-01-02T09:30:00Z",
      running: false,
      paused: false,
    };
    const state = {
      revision: 1,
      canUndo: false,
      cards: [{ id: "chat-a", revision: 1, canUndo: false, refresh }],
    };

    const snapshot = buildChatCardSnapshot({ ...base, state });
    expect(snapshot.cards?.[0]?.refresh).toEqual(refresh);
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
      removedPages: { "chat-a": 1 },
    });
    expect(snapshot.cards?.map((card) => card.pageRemoved)).toEqual([true, false]);
  });
});
