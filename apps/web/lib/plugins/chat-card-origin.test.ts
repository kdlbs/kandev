import { describe, expect, it } from "vitest";
import { getCardOriginChat } from "./chat-card-origin";

describe("getCardOriginChat", () => {
  it("adds from=card to the origin task link", () => {
    expect(
      getCardOriginChat({
        card: {
          id: "card-1",
          draft: 1,
          title: "Card",
          digest: "d1",
          originTaskId: "task-1",
          originSessionId: "session-2",
        },
        pending: undefined,
        refresh: undefined,
      }),
    ).toEqual({
      href: "/t/task-1?from=card&sessionId=session-2",
      gone: false,
    });
  });

  it("returns null when there is no origin task", () => {
    expect(
      getCardOriginChat({
        card: { id: "card-1", draft: 1, title: "Card", digest: "d1" },
        pending: undefined,
        refresh: undefined,
      }),
    ).toBeNull();
  });
});
