import { describe, expect, it, vi } from "vitest";
import { changeChatCardRefresh, type CardRefreshMutationHost } from "./chat-card-refresh";
import type { Session } from "./chat-card-session";
import type { ChatCardState } from "./chat-card-types";

const api = vi.hoisted(() => ({ post: vi.fn() }));
vi.mock("./chat-card-api", () => ({ postCardRefresh: api.post }));

describe("changeChatCardRefresh", () => {
  it("applies and publishes the state returned by the refresh API", async () => {
    const previous: ChatCardState = {
      revision: 1,
      canUndo: false,
      cards: [
        {
          id: "card-1",
          revision: 1,
          canUndo: false,
          refresh: {
            everyMinutes: 60,
            nextAt: "2027-01-02T09:30:00Z",
            running: false,
            paused: false,
          },
        },
      ],
    };
    const next: ChatCardState = {
      ...previous,
      revision: 2,
      cards: previous.cards?.map((card) => ({
        ...card,
        refresh: { ...card.refresh!, paused: true, pauseReason: "user" },
      })),
    };
    const session = {
      token: 4,
      workspaceId: "ws-1",
      connected: true,
      undoing: false,
      removing: false,
      answering: false,
      state: previous,
    } as Session;
    api.post.mockResolvedValueOnce(next);
    const host: CardRefreshMutationHost = {
      isCurrentToken: vi.fn(() => true),
      publishSession: vi.fn(),
      loseAccess: vi.fn(),
      applyMutationReply: vi.fn(),
      maybeStartTrial: vi.fn(),
      refresh: vi.fn(),
    };

    await expect(changeChatCardRefresh(session, "card-1", "pause", host)).resolves.toBe(true);

    expect(api.post).toHaveBeenCalledWith("ws-1", "card-1", "pause");
    expect(host.applyMutationReply).toHaveBeenCalledWith(session, next);
    expect(host.publishSession).toHaveBeenCalledWith(session);
    expect(host.maybeStartTrial).toHaveBeenCalledWith(session, next);
  });

  it("reports a failed action after refreshing the card state", async () => {
    const state: ChatCardState = {
      revision: 1,
      canUndo: false,
      cards: [
        {
          id: "card-1",
          revision: 1,
          canUndo: false,
          refresh: {
            everyMinutes: 60,
            nextAt: "2027-01-02T09:30:00Z",
            running: false,
            paused: false,
          },
        },
      ],
    };
    const session = {
      token: 4,
      workspaceId: "ws-1",
      connected: true,
      undoing: false,
      removing: false,
      answering: false,
      state,
    } as Session;
    api.post.mockRejectedValueOnce(new Error("request failed"));
    const host: CardRefreshMutationHost = {
      isCurrentToken: vi.fn(() => true),
      publishSession: vi.fn(),
      loseAccess: vi.fn(),
      applyMutationReply: vi.fn(),
      maybeStartTrial: vi.fn(),
      refresh: vi.fn(),
    };

    await expect(changeChatCardRefresh(session, "card-1", "pause", host)).resolves.toBe(false);

    expect(host.publishSession).toHaveBeenCalledWith(session);
    expect(host.refresh).toHaveBeenCalledOnce();
    expect(host.applyMutationReply).not.toHaveBeenCalled();
  });
});
