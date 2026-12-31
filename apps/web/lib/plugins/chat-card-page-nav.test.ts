import { afterEach, describe, expect, it } from "vitest";
import { pluginRegistry } from "./registry";
import {
  CHAT_CARD_PAGE_OWNER,
  clearChatCardPageNav,
  updateChatCardPageNav,
  type ChatCardPageNavState,
} from "./chat-card-page-nav";
import { EMPTY_CHAT_CARD_SNAPSHOT, type ChatCardSnapshot } from "./chat-card-types";

afterEach(() => clearChatCardPageNav());

function snapshot(overrides: Partial<ChatCardSnapshot> = {}): ChatCardSnapshot {
  return {
    ...EMPTY_CHAT_CARD_SNAPSHOT,
    workspaceId: "ws-1",
    state: { revision: 1, canUndo: false },
    ...overrides,
  };
}

describe("chat card page navigation", () => {
  it("registers only live pages with task icons and keeps entries while loading", () => {
    updateChatCardPageNav(snapshot({ state: null }), { account: "user-a", workspaceId: "ws-1" });
    updateChatCardPageNav(
      snapshot({
        cards: [
          {
            ...EMPTY_CHAT_CARD_SNAPSHOT,
            id: "chat/tasks",
            title: "Task board",
            page: true,
            card: { id: "chat/tasks", draft: 1, title: "Task board", digest: "d", data: "tasks" },
          },
          { ...EMPTY_CHAT_CARD_SNAPSHOT, id: "chat-b", page: false },
        ],
      }),
      { account: "user-a", workspaceId: "ws-1" },
    );
    expect(pluginRegistry.getNavRegistrations()).toContainEqual({
      pluginId: CHAT_CARD_PAGE_OWNER,
      id: "chat/tasks",
      label: "Task board",
      path: "/pages/chat%2Ftasks",
      icon: "checklist",
    });

    updateChatCardPageNav(snapshot({ workspaceId: "ws-1", state: null }), {
      account: "user-a",
      workspaceId: "ws-1",
    });
    expect(pluginRegistry.getNavItems()).toHaveLength(1);
  });
});

describe("chat card page navigation context", () => {
  it("clears entries on account or workspace changes and refused access", () => {
    const navState: ChatCardPageNavState = { context: null };
    const context = { account: "user-a", workspaceId: "ws-1" };
    updateChatCardPageNav(snapshot({ state: null }), context, navState);
    updateChatCardPageNav(
      snapshot({
        cards: [
          {
            ...EMPTY_CHAT_CARD_SNAPSHOT,
            id: "chat-a",
            page: true,
            card: { id: "chat-a", draft: 1, title: "A", digest: "d" },
          },
        ],
      }),
      context,
      navState,
    );
    updateChatCardPageNav(snapshot(), { account: "user-b", workspaceId: "ws-1" }, navState);
    expect(pluginRegistry.getNavItems()).toHaveLength(0);

    updateChatCardPageNav(
      snapshot({
        cards: [
          {
            ...EMPTY_CHAT_CARD_SNAPSHOT,
            id: "chat-a",
            page: true,
            card: { id: "chat-a", draft: 1, title: "A", digest: "d" },
          },
        ],
      }),
      { account: "user-b", workspaceId: "ws-1" },
      navState,
    );
    updateChatCardPageNav(
      snapshot({ accessRefused: true, state: null }),
      { account: "user-b", workspaceId: "ws-1" },
      navState,
    );
    expect(pluginRegistry.getNavItems()).toHaveLength(0);

    updateChatCardPageNav(
      snapshot({
        cards: [
          {
            ...EMPTY_CHAT_CARD_SNAPSHOT,
            id: "chat-a",
            page: true,
            card: { id: "chat-a", draft: 1, title: "A", digest: "d" },
          },
        ],
      }),
      { account: "user-b", workspaceId: "ws-1" },
      navState,
    );
    expect(pluginRegistry.getNavItems()).toHaveLength(1);
    updateChatCardPageNav(snapshot(), { account: "user-b", workspaceId: "ws-2" }, navState);
    expect(pluginRegistry.getNavItems()).toHaveLength(0);
  });
});
