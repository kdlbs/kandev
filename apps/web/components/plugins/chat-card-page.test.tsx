import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { EMPTY_CHAT_CARD_SNAPSHOT, type ChatCardSnapshot } from "@/lib/plugins/chat-card-types";
import { defaultSidebarLayout } from "@/lib/sidebar/layout-types";
import { createDefaultUserSettings } from "@/lib/ssr/user-settings";
import { ChatCardPage } from "./chat-card-page";

const state = vi.hoisted(() => ({ snapshot: null as ChatCardSnapshot | null }));
const CARD_ID = "chat-a";
const TITLE = "Task board";
const CARD_ACTIONS = "Card actions";
const REMOVE_PAGE_MENU_ITEM = "Remove page";
const actions = vi.hoisted(() => ({
  allow: vi.fn(),
  decline: vi.fn(),
  retry: vi.fn(),
  setPage: vi.fn(),
  undo: vi.fn(),
  mutateSidebar: vi.fn(),
}));

vi.mock("@/lib/plugins/chat-card", () => ({
  useChatCard: () => state.snapshot,
  allowChatCard: actions.allow,
  declineChatCard: actions.decline,
  retryChatCard: actions.retry,
  setChatCardPage: actions.setPage,
  undoChatCard: actions.undo,
}));

vi.mock("@/hooks/domains/sidebar/use-sidebar-customization", () => ({
  useSidebarCustomization: () => ({ mutate: actions.mutateSidebar, status: null, enabled: true }),
}));

function renderPageInWorkspace(workspaceId: string, accountId?: string, startPageId?: string) {
  return render(
    <StateProvider
      initialState={{
        workspaces: { activeId: workspaceId, items: [] },
        ...(startPageId
          ? {
              userSettings: {
                ...createDefaultUserSettings(),
                sidebarLayoutsByWorkspace: {
                  [workspaceId]: {
                    version: 1,
                    revision: 1,
                    nodes: [],
                    start_page_id: startPageId,
                  },
                },
              },
            }
          : {}),
        ...(accountId
          ? {
              auth: {
                mode: "enabled" as const,
                authenticated: true,
                user: {
                  id: accountId,
                  email: "person@example.com",
                  display_name: "Person",
                  role: "member" as const,
                  status: "active" as const,
                },
              },
            }
          : {}),
      }}
    >
      <ChatCardPage id={CARD_ID} />
    </StateProvider>,
  );
}

function pageSnapshot(overrides: Partial<ChatCardSnapshot> = {}): ChatCardSnapshot {
  const entry: ChatCardSnapshot = {
    ...EMPTY_CHAT_CARD_SNAPSHOT,
    id: CARD_ID,
    phase: "live",
    workspaceId: "ws-1",
    state: {
      revision: 1,
      canUndo: true,
      cards: [
        {
          id: CARD_ID,
          revision: 1,
          canUndo: true,
          page: true,
          card: {
            id: CARD_ID,
            draft: 1,
            title: TITLE,
            digest: "digest-a",
            data: "tasks",
          },
        },
      ],
    },
    card: { id: CARD_ID, draft: 1, title: TITLE, digest: "digest-a", data: "tasks" },
    title: TITLE,
    component: () => <div data-testid="page-card-body">Board body</div>,
    canUndo: true,
    page: true,
  };
  return {
    ...EMPTY_CHAT_CARD_SNAPSHOT,
    ...entry,
    cards: [entry],
    ...overrides,
  };
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  state.snapshot = null;
  window.history.pushState({}, "", "/");
});

describe("ChatCardPage", () => {
  it("renders the card body in a full width page with Undo and Remove page", async () => {
    state.snapshot = pageSnapshot();
    renderPageInWorkspace("ws-1");
    expect(screen.getByText("Board body")).not.toBeNull();
    expect(screen.getByText(TITLE)).not.toBeNull();
    expect(document.querySelector(".max-w-none")).not.toBeNull();
    expect(screen.getByTestId("page-card-body").parentElement?.parentElement?.className).toContain(
      "[&_[data-slot='surface-action']]:px-0",
    );
    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
    expect(screen.getAllByRole("menuitem").map((item) => item.textContent?.trim())).toEqual([
      "Undo",
      "Hide from Home",
      "Use as start page",
      REMOVE_PAGE_MENU_ITEM,
    ]);
    fireEvent.click(await screen.findByRole("menuitem", { name: REMOVE_PAGE_MENU_ITEM }));
    expect(actions.setPage).toHaveBeenCalledWith(CARD_ID, false);
  });

  it("adds scheduled refresh actions to the card page menu", async () => {
    const snapshot = pageSnapshot();
    const refresh = {
      everyMinutes: 120,
      nextAt: "2027-01-02T09:30:00Z",
      running: false,
      paused: false,
    };
    const entry = snapshot.cards?.[0];
    state.snapshot = {
      ...snapshot,
      cards: entry ? [{ ...entry, refresh }] : [],
    };
    renderPageInWorkspace("ws-1");

    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });

    expect(await screen.findByRole("menuitem", { name: "Pause updates" })).not.toBeNull();
    expect(screen.getByRole("menuitem", { name: "Stop updates" })).not.toBeNull();
  });

  it("uses the full width for cards that read and write tasks", () => {
    const snapshot = pageSnapshot();
    const writableCard = { ...snapshot.card!, data: "tasks tasks.write" };
    state.snapshot = {
      ...snapshot,
      card: writableCard,
      cards: snapshot.cards?.map((entry) => ({ ...entry, card: writableCard })),
    };
    renderPageInWorkspace("ws-1");

    expect(document.querySelector(".max-w-none")).not.toBeNull();
  });

  it("disables page actions while a card answer is in flight", async () => {
    const snapshot = pageSnapshot();
    state.snapshot = {
      ...snapshot,
      cards: snapshot.cards?.map((entry) => ({ ...entry, answering: true })),
    };
    renderPageInWorkspace("ws-1");
    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
    const removePage = await screen.findByRole("menuitem", { name: REMOVE_PAGE_MENU_ITEM });
    expect(removePage.getAttribute("aria-disabled")).toBe("true");
  });

  it("sets and clears the workspace start page from the page menu", async () => {
    state.snapshot = pageSnapshot();
    renderPageInWorkspace("ws-1");
    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
    fireEvent.click(await screen.findByRole("menuitem", { name: "Use as start page" }));
    expect(actions.mutateSidebar).toHaveBeenCalledTimes(1);
    const setStartPage = actions.mutateSidebar.mock.calls[0]?.[0] as (
      layout: ReturnType<typeof defaultSidebarLayout>,
    ) => ReturnType<typeof defaultSidebarLayout>;
    expect(setStartPage(defaultSidebarLayout()).startPageId).toBe(CARD_ID);

    actions.mutateSidebar.mockClear();
    cleanup();
    renderPageInWorkspace("ws-1", undefined, CARD_ID);
    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
    expect(screen.getAllByRole("menuitem").map((item) => item.textContent?.trim())).toEqual([
      "Undo",
      "Hide from Home",
      "Stop using as start page",
      REMOVE_PAGE_MENU_ITEM,
    ]);
    fireEvent.click(await screen.findByRole("menuitem", { name: "Stop using as start page" }));
    expect(actions.mutateSidebar).toHaveBeenCalledTimes(1);
    const clearStartPage = actions.mutateSidebar.mock.calls[0]?.[0] as (
      layout: ReturnType<typeof defaultSidebarLayout>,
    ) => ReturnType<typeof defaultSidebarLayout>;
    expect(clearStartPage({ ...defaultSidebarLayout(), startPageId: CARD_ID }).startPageId).toBe(
      undefined,
    );
  });
});

describe("ChatCardPage approval state", () => {
  it("shows a page for a first card while it is waiting for Allow", () => {
    const target = {
      id: CARD_ID,
      draft: 1,
      title: TITLE,
      digest: "digest-a",
      data: "tasks",
    };
    const pending = {
      ...EMPTY_CHAT_CARD_SNAPSHOT,
      id: CARD_ID,
      phase: "approval" as const,
      workspaceId: "ws-1",
      state: null,
      card: null,
      title: TITLE,
      page: true,
    };
    state.snapshot = pageSnapshot({
      phase: "approval",
      card: null,
      state: {
        revision: 1,
        canUndo: false,
        cards: [
          {
            id: CARD_ID,
            title: TITLE,
            revision: 1,
            canUndo: false,
            page: true,
            pending: {
              operation: "pending-a",
              kind: "apply",
              target,
              claimed: false,
              needsApproval: true,
            },
          },
        ],
      },
      cards: [pending],
    });
    renderPageInWorkspace("ws-1");
    expect(
      screen.getByText("Review what this card can do before applying the update."),
    ).not.toBeNull();
    expect(document.querySelector(".max-w-none")).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Allow" }));
    expect(actions.allow).toHaveBeenCalledWith(CARD_ID);
  });
});

describe("ChatCardPage retry states", () => {
  it("shows Try again when a failed card can also be undone", () => {
    state.snapshot = pageSnapshot({
      phase: "failed",
      component: null,
      cards: [
        {
          ...EMPTY_CHAT_CARD_SNAPSHOT,
          id: CARD_ID,
          title: TITLE,
          phase: "failed",
          page: true,
          canUndo: true,
          card: { id: CARD_ID, draft: 1, title: TITLE, digest: "digest-a", data: "tasks" },
        },
      ],
    });
    renderPageInWorkspace("ws-1");
    expect(
      screen.getByText("This card couldn't load. Undo the change, or ask the agent to fix it."),
    ).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(actions.retry).toHaveBeenCalledWith(CARD_ID);
  });

  it("keeps Retry available while the card is applying", () => {
    state.snapshot = pageSnapshot({
      phase: "applying",
      cards: [
        {
          ...EMPTY_CHAT_CARD_SNAPSHOT,
          id: CARD_ID,
          title: TITLE,
          phase: "applying",
          page: true,
          canUndo: true,
          card: { id: CARD_ID, draft: 1, title: TITLE, digest: "digest-a", data: "tasks" },
        },
      ],
    });
    renderPageInWorkspace("ws-1");
    expect(screen.getByText("Applying card")).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(actions.retry).toHaveBeenCalledWith(CARD_ID);
  });
});

describe("ChatCardPage unavailable states", () => {
  it("shows an undo path after the page is removed", () => {
    state.snapshot = pageSnapshot({
      cards: [
        {
          ...EMPTY_CHAT_CARD_SNAPSHOT,
          id: CARD_ID,
          title: TITLE,
          pageRemoved: true,
          card: { id: CARD_ID, draft: 1, title: TITLE, digest: "digest-a" },
        },
      ],
    });
    renderPageInWorkspace("ws-1");
    expect(screen.getByText("Page removed. The card is still on Home.")).not.toBeNull();
    const undo = screen.getByRole("button", { name: "Undo" });
    const backHome = screen.getAllByRole("link", { name: "Back to Home" }).at(-1)!;
    expect(undo.getAttribute("data-variant")).toBe("outline");
    expect(backHome.getAttribute("data-variant")).toBe("outline");
    expect(undo.getAttribute("data-size")).toBe("default");
    expect(backHome.getAttribute("data-size")).toBe("default");
    expect(undo.className).toBe(backHome.className);
    expect(undo.className).toContain("max-md:min-h-[44px]");
    fireEvent.click(undo);
    expect(actions.undo).toHaveBeenCalledWith(CARD_ID);
    expect(backHome).not.toBeNull();
  });
});

describe("ChatCardPage removed-page state", () => {
  it("hides Undo when the server entry cannot be undone", () => {
    state.snapshot = pageSnapshot({
      state: {
        revision: 1,
        canUndo: false,
        cards: [
          {
            id: CARD_ID,
            revision: 1,
            canUndo: false,
            page: false,
            pending: {
              operation: "pending-a",
              kind: "apply",
              target: {
                id: CARD_ID,
                draft: 1,
                title: TITLE,
                digest: "digest-a",
              },
              claimed: false,
              needsApproval: true,
            },
          },
        ],
      },
      cards: [
        {
          ...EMPTY_CHAT_CARD_SNAPSHOT,
          id: CARD_ID,
          title: TITLE,
          canUndo: true,
          pageRemoved: true,
        },
      ],
    });
    renderPageInWorkspace("ws-1");
    expect(screen.getByText("Page removed. The card is still on Home.")).not.toBeNull();
    const message = screen.getByTestId("chat-card-page-message");
    expect(message.className).toContain("justify-center");
    expect(message.className).toContain("flex-1");
    expect(message.parentElement?.className).toContain("flex-1");
    expect(screen.getByTestId("chat-card-page-content").className).toContain("flex-col");
    expect(screen.getByTestId("chat-card-page-message-actions").className).toContain("gap-3");
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
  });

  it("disables Undo when offline", () => {
    state.snapshot = pageSnapshot({
      cards: [
        {
          ...EMPTY_CHAT_CARD_SNAPSHOT,
          id: CARD_ID,
          title: TITLE,
          phase: "offline",
          pageRemoved: true,
        },
      ],
      state: {
        revision: 2,
        canUndo: true,
        cards: [{ id: CARD_ID, revision: 2, canUndo: true, page: false }],
      },
    });
    renderPageInWorkspace("ws-1");
    expect(screen.getByRole("button", { name: "Undo" }).hasAttribute("disabled")).toBe(true);
    expect(screen.getByTestId("chat-card-page-message-actions").children).toHaveLength(2);
  });
});

describe("ChatCardPage unavailable states", () => {
  it("shows the unavailable and failed first-read states", () => {
    state.snapshot = pageSnapshot({ cards: [] });
    const view = renderPageInWorkspace("ws-1");
    expect(screen.getByText("This page is not available.")).not.toBeNull();
    const backHome = screen.getAllByRole("link", { name: "Back to Home" }).at(-1)!;
    expect(backHome.getAttribute("aria-current")).toBe(null);
    expect(backHome.getAttribute("data-variant")).toBe("outline");
    expect(backHome.getAttribute("data-size")).toBe("default");
    expect(backHome.className).toContain("max-md:min-h-[44px]");
    expect(screen.getByRole("link", { name: "Page" }).getAttribute("aria-current")).toBe("page");
    const message = screen.getByTestId("chat-card-page-message");
    expect(message.className).toContain("justify-center");
    expect(message.className).toContain("flex-1");
    expect(message.parentElement?.className).toContain("flex-1");
    expect(screen.getByTestId("chat-card-page-content").className).toContain("flex-col");
    expect(screen.getByTestId("chat-card-page-message-actions").className).toContain("gap-3");
    view.rerender(
      <StateProvider initialState={{ workspaces: { activeId: "ws-1", items: [] } }}>
        <ChatCardPage id={CARD_ID} />
      </StateProvider>,
    );
    state.snapshot = pageSnapshot({ state: null, cards: [], loadFailed: true });
    view.rerender(
      <StateProvider initialState={{ workspaces: { activeId: "ws-1", items: [] } }}>
        <ChatCardPage id={CARD_ID} />
      </StateProvider>,
    );
    expect(screen.getByText("Offline")).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(actions.retry).toHaveBeenCalledWith(CARD_ID);
  });

  it("does not render a page from a different active workspace", () => {
    state.snapshot = pageSnapshot({ workspaceId: "ws-old" });
    renderPageInWorkspace("ws-new");
    expect(screen.getByText("This page is not available.")).not.toBeNull();
    expect(screen.queryByText(TITLE)).toBeNull();
  });

  it("does not render a page from a different signed-in person", () => {
    state.snapshot = pageSnapshot({ accountId: "user-old" });
    renderPageInWorkspace("ws-1", "user-new");
    expect(screen.getByText("This page is not available.")).not.toBeNull();
    expect(screen.queryByText(TITLE)).toBeNull();
  });

  it("links Open chat in the page menu to the originating task and session", async () => {
    const base = pageSnapshot();
    const card = {
      ...base.card!,
      originTaskId: "task-7",
      originSessionId: "sess-4",
    };
    const entry = { ...base.cards![0]!, card };
    state.snapshot = { ...base, card, cards: [entry] };
    renderPageInWorkspace("ws-1");
    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
    const openChat = await screen.findByRole("menuitem", { name: "Open chat" });
    expect(openChat.getAttribute("href")).toBe("/t/task-7?from=card&sessionId=sess-4");
  });

  it("disables Open chat in the page menu when the origin chat is gone", async () => {
    const base = pageSnapshot();
    const card = { ...base.card!, originTaskId: "task-7" };
    const refresh = {
      everyMinutes: 60,
      nextAt: "2027-01-02T00:00:00Z",
      running: false,
      paused: true,
      pauseReason: "chat_gone" as const,
    };
    const entry = { ...base.cards![0]!, card, refresh };
    state.snapshot = { ...base, card, refresh, cards: [entry] };
    renderPageInWorkspace("ws-1");
    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
    const openChat = await screen.findByRole("menuitem", { name: "Open chat" });
    expect(openChat.getAttribute("aria-disabled")).toBe("true");
    expect(openChat.getAttribute("href")).toBeNull();
  });
});
