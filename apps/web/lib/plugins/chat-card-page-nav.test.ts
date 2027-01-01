import { afterEach, describe, expect, it, vi } from "vitest";
import { pluginRegistry } from "./registry";
import {
  CHAT_CARD_PAGE_OWNER,
  clearChatCardPageNav,
  isChatCardPageNavLoading,
  resolveChatCardPageStart,
  updateChatCardPageNav,
  type ChatCardPageNavState,
} from "./chat-card-page-nav";
import { EMPTY_CHAT_CARD_SNAPSHOT, type ChatCardSnapshot } from "./chat-card-types";

const TASK_BOARD_TITLE = "Task board";

afterEach(() => {
  clearChatCardPageNav();
  vi.restoreAllMocks();
});

function snapshot(overrides: Partial<ChatCardSnapshot> = {}): ChatCardSnapshot {
  return {
    ...EMPTY_CHAT_CARD_SNAPSHOT,
    workspaceId: "ws-1",
    state: { revision: 1, canUndo: false },
    ...overrides,
  };
}

describe("chat card page navigation", () => {
  it("registers the same pages only once across identical snapshots", () => {
    const context = { account: "user-a", workspaceId: "ws-1" };
    const navState: ChatCardPageNavState = { context, pages: [] };
    const registerNavItem = vi.spyOn(pluginRegistry, "registerNavItem");
    const pages = snapshot({
      cards: [
        {
          ...EMPTY_CHAT_CARD_SNAPSHOT,
          id: "chat-a",
          title: TASK_BOARD_TITLE,
          page: true,
          card: { id: "chat-a", draft: 1, title: TASK_BOARD_TITLE, digest: "d", data: "tasks" },
        },
      ],
    });

    updateChatCardPageNav(pages, context, navState);
    updateChatCardPageNav({ ...pages, state: { revision: 2, canUndo: true } }, context, navState);

    expect(registerNavItem).toHaveBeenCalledTimes(1);
  });

  it("registers only live pages with task icons and keeps entries while loading", () => {
    updateChatCardPageNav(snapshot({ state: null }), { account: "user-a", workspaceId: "ws-1" });
    updateChatCardPageNav(
      snapshot({
        cards: [
          {
            ...EMPTY_CHAT_CARD_SNAPSHOT,
            id: "chat/tasks",
            title: TASK_BOARD_TITLE,
            page: true,
            card: {
              id: "chat/tasks",
              draft: 1,
              title: TASK_BOARD_TITLE,
              digest: "d",
              data: "tasks",
            },
          },
          {
            ...EMPTY_CHAT_CARD_SNAPSHOT,
            id: "chat/tasks-write",
            title: "Writable task board",
            page: true,
            card: {
              id: "chat/tasks-write",
              draft: 1,
              title: "Writable task board",
              digest: "write-digest",
              data: "tasks tasks.write",
            },
          },
          { ...EMPTY_CHAT_CARD_SNAPSHOT, id: "chat-b", page: false },
        ],
      }),
      { account: "user-a", workspaceId: "ws-1" },
    );
    expect(pluginRegistry.getNavRegistrations()).toContainEqual({
      pluginId: CHAT_CARD_PAGE_OWNER,
      id: "chat/tasks",
      label: TASK_BOARD_TITLE,
      path: "/pages/chat%2Ftasks",
      icon: "checklist",
    });
    expect(pluginRegistry.getNavRegistrations()).toContainEqual({
      pluginId: CHAT_CARD_PAGE_OWNER,
      id: "chat/tasks-write",
      label: "Writable task board",
      path: "/pages/chat%2Ftasks-write",
      icon: "checklist",
    });

    updateChatCardPageNav(snapshot({ workspaceId: "ws-1", state: null }), {
      account: "user-a",
      workspaceId: "ws-1",
    });
    expect(pluginRegistry.getNavItems()).toHaveLength(2);
  });
});

describe("chat card page navigation context", () => {
  it("keeps missing card-page entries pending until the current snapshot settles", () => {
    const context = { account: "user-a", workspaceId: "ws-1" };

    expect(isChatCardPageNavLoading(EMPTY_CHAT_CARD_SNAPSHOT, context)).toBe(true);
    expect(isChatCardPageNavLoading(snapshot({ state: null, loadFailed: true }), context)).toBe(
      true,
    );
    expect(isChatCardPageNavLoading(snapshot(), context)).toBe(false);
    expect(isChatCardPageNavLoading(snapshot({ accessRefused: true, state: null }), context)).toBe(
      false,
    );
    expect(isChatCardPageNavLoading(snapshot({ workspaceId: "ws-old" }), context)).toBe(true);
  });

  it("resolves an automatic start page only after the current workspace snapshot settles", () => {
    const context = { account: "user-a", workspaceId: "ws-1" };
    const page = {
      ...EMPTY_CHAT_CARD_SNAPSHOT,
      id: "chat-a",
      phase: "live" as const,
      page: true,
      card: { id: "chat-a", draft: 1, title: "A", digest: "d" },
    };

    expect(resolveChatCardPageStart(snapshot({ state: null }), "chat-a", context)).toBe("loading");
    expect(resolveChatCardPageStart(snapshot({ cards: [page] }), "chat-a", context)).toBe(
      "available",
    );
    expect(resolveChatCardPageStart(snapshot(), "chat-a", context)).toBe("unavailable");
    expect(
      resolveChatCardPageStart(snapshot({ cards: [{ ...page, page: false }] }), "chat-a", context),
    ).toBe("unavailable");
    expect(
      resolveChatCardPageStart(
        snapshot({ cards: [{ ...page, phase: "removed", removed: true }] }),
        "chat-a",
        context,
      ),
    ).toBe("unavailable");
    expect(resolveChatCardPageStart(snapshot({ accessRefused: true }), "chat-a", context)).toBe(
      "unavailable",
    );
    expect(resolveChatCardPageStart(snapshot({ workspaceId: "ws-old" }), "chat-a", context)).toBe(
      "loading",
    );
    expect(resolveChatCardPageStart(snapshot({ accountId: "user-old" }), "chat-a", context)).toBe(
      "loading",
    );
  });
});

describe("chat card page navigation cleanup", () => {
  it("clears entries on account or workspace changes and refused access", () => {
    const navState: ChatCardPageNavState = { context: null, pages: [] };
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
