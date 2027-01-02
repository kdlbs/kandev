import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ChatCardSnapshot } from "@/lib/plugins/chat-card";
import { ChatCardHomeColumn } from "./chat-card-home";

const CARD_ROW_TEST_ID = "chat-card-row";
const CARD_ACTIONS = "Card actions";
const CARD_PANEL_TEST_ID = "chat-card-panel";
const FULL_VIEW_TEST_ID = "chat-card-full-view";
const SIDE_TEST_ID = "chat-card-side";
const OPEN_AS_PAGE = "Open as page";

const state = vi.hoisted(() => ({
  snapshot: null as ChatCardSnapshot | null,
  mobile: false,
  pathname: "/",
}));
const pageActions = vi.hoisted(() => ({ setPage: vi.fn() }));
const navigation = vi.hoisted(() => ({ push: vi.fn() }));

vi.mock("@/lib/plugins/chat-card", () => ({
  useChatCard: () => state.snapshot,
  undoChatCard: vi.fn(),
  removeChatCard: vi.fn(),
  retryChatCard: vi.fn(),
  allowChatCard: vi.fn(),
  declineChatCard: vi.fn(),
  dismissRemovedCard: vi.fn(),
  setChatCardPage: pageActions.setPage,
}));
vi.mock("@/lib/routing/client-router", () => ({
  usePathname: () => state.pathname,
  useRouter: () => ({ push: navigation.push }),
}));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: state.mobile }),
}));

function liveSnapshot(): ChatCardSnapshot {
  return {
    phase: "live",
    workspaceId: "ws-1",
    state: { revision: 1, canUndo: true },
    card: { id: "chat-1", draft: 1, title: "My agent", digest: "digest-1" },
    title: "My agent",
    component: () => <span data-testid="card-body">Agent body</span>,
    canUndo: true,
    failure: null,
    undoing: false,
    removing: false,
    answering: false,
    loadFailed: false,
    accessRefused: false,
  };
}

function setContainerWidth(width: number) {
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(width);
}

function renderColumn() {
  return render(
    <ChatCardHomeColumn
      columnRef={{ current: null }}
      workspaceId="ws-1"
      keyboardOpen={false}
      body={<div data-testid="chat-body">Chat body</div>}
      recent={<div data-testid="recent">Recent</div>}
    />,
  );
}

afterEach(() => {
  cleanup();
  pageActions.setPage.mockReset();
  navigation.push.mockReset();
  state.pathname = "/";
  vi.restoreAllMocks();
});

describe("ChatCardHomeColumn", () => {
  it("looks like plain Home when there is no card", () => {
    state.snapshot = {
      phase: "empty",
      workspaceId: "ws-1",
      state: null,
      card: null,
      title: null,
      component: null,
      canUndo: false,
      failure: null,
      undoing: false,
      removing: false,
      answering: false,
      loadFailed: false,
      accessRefused: false,
    };
    state.mobile = false;
    setContainerWidth(1088);
    renderColumn();
    expect(screen.getByTestId("chat-body")).not.toBeNull();
    expect(screen.getByTestId("recent")).not.toBeNull();
    expect(screen.queryByTestId(CARD_PANEL_TEST_ID)).toBeNull();
    expect(document.querySelector("[data-home-column]")?.className).toContain("max-w-2xl");
  });

  it("places the live card beside chat on wide desktop containers", () => {
    state.snapshot = liveSnapshot();
    state.mobile = false;
    setContainerWidth(1088);
    renderColumn();
    expect(screen.getByTestId("chat-body")).not.toBeNull();
    expect(screen.getByTestId("card-body")).not.toBeNull();
    expect(screen.getByRole("button", { name: CARD_ACTIONS })).not.toBeNull();
    expect(screen.getByTestId(SIDE_TEST_ID).className).toContain("w-80");
    expect(screen.queryByTestId(CARD_ROW_TEST_ID)).toBeNull();
    const wrapper = document.querySelector("[data-home-column] .max-w-\\[63\\.5rem\\]");
    expect(wrapper?.className).toContain("relative");
    expect(wrapper?.querySelector(".max-w-2xl")).not.toBeNull();
    expect(screen.getByTestId(SIDE_TEST_ID).className).toContain("right-0");
    expect(screen.getByTestId(SIDE_TEST_ID).className).toContain("absolute");
  });
});

describe("ChatCardHomeColumn page navigation", () => {
  it("opens a page after the server accepts the page change", async () => {
    state.snapshot = liveSnapshot();
    state.mobile = false;
    setContainerWidth(1088);
    pageActions.setPage.mockResolvedValue(true);
    renderColumn();

    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
    fireEvent.click(await screen.findByRole("menuitem", { name: OPEN_AS_PAGE }));

    await waitFor(() => expect(navigation.push).toHaveBeenCalledWith("/pages/chat-1"));
    expect(pageActions.setPage).toHaveBeenCalledWith("chat-1", true);
  });

  it("stays on Home when the server rejects the page change", async () => {
    state.snapshot = liveSnapshot();
    state.mobile = false;
    setContainerWidth(1088);
    pageActions.setPage.mockResolvedValue(false);
    renderColumn();

    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
    fireEvent.click(await screen.findByRole("menuitem", { name: OPEN_AS_PAGE }));

    await waitFor(() => expect(pageActions.setPage).toHaveBeenCalledWith("chat-1", true));
    expect(navigation.push).not.toHaveBeenCalled();
  });

  it("stays on Home if the person leaves before the page change completes", async () => {
    let resolvePage!: (accepted: boolean) => void;
    pageActions.setPage.mockReturnValue(
      new Promise<boolean>((resolve) => {
        resolvePage = resolve;
      }),
    );
    state.snapshot = liveSnapshot();
    state.mobile = false;
    setContainerWidth(1088);
    const { rerender } = renderColumn();

    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
    fireEvent.click(await screen.findByRole("menuitem", { name: OPEN_AS_PAGE }));
    await waitFor(() => expect(pageActions.setPage).toHaveBeenCalledWith("chat-1", true));

    state.pathname = "/tasks";
    rerender(
      <ChatCardHomeColumn
        columnRef={{ current: null }}
        workspaceId="ws-1"
        keyboardOpen={false}
        body={<div data-testid="chat-body">Chat body</div>}
        recent={<div data-testid="recent">Recent</div>}
      />,
    );
    resolvePage(true);
    await waitFor(() => expect(navigation.push).not.toHaveBeenCalled());
  });

  it("stays on Home if the workspace changes before the page change completes", async () => {
    let resolvePage!: (accepted: boolean) => void;
    pageActions.setPage.mockReturnValue(
      new Promise<boolean>((resolve) => {
        resolvePage = resolve;
      }),
    );
    state.snapshot = liveSnapshot();
    state.mobile = false;
    setContainerWidth(1088);
    const { rerender } = renderColumn();

    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
    fireEvent.click(await screen.findByRole("menuitem", { name: OPEN_AS_PAGE }));
    await waitFor(() => expect(pageActions.setPage).toHaveBeenCalledWith("chat-1", true));

    rerender(
      <ChatCardHomeColumn
        columnRef={{ current: null }}
        workspaceId="ws-2"
        keyboardOpen={false}
        body={<div data-testid="chat-body">Chat body</div>}
        recent={<div data-testid="recent">Recent</div>}
      />,
    );
    resolvePage(true);
    await waitFor(() => expect(navigation.push).not.toHaveBeenCalled());
  });
});

describe("ChatCardHomeColumn layouts", () => {
  it("uses the phone title row on narrow desktop containers", () => {
    state.snapshot = liveSnapshot();
    state.mobile = false;
    setContainerWidth(800);
    renderColumn();
    expect(screen.getByTestId("chat-body")).not.toBeNull();
    expect(screen.queryByTestId("card-body")).toBeNull();
    expect(screen.getByTestId(CARD_ROW_TEST_ID)).not.toBeNull();
    expect(document.querySelector("[data-home-column] .max-w-2xl")).not.toBeNull();
  });

  it("shows approval inline and closes an open phone full view", () => {
    state.snapshot = liveSnapshot();
    state.mobile = true;
    setContainerWidth(358);
    const { rerender } = renderColumn();
    fireEvent.click(screen.getByTestId(CARD_ROW_TEST_ID));
    expect(screen.getByTestId(FULL_VIEW_TEST_ID)).not.toBeNull();
    state.snapshot = {
      ...liveSnapshot(),
      phase: "approval",
      component: null,
      canUndo: false,
      title: "Task board",
    };
    rerender(
      <ChatCardHomeColumn
        columnRef={{ current: null }}
        workspaceId="ws-1"
        keyboardOpen={false}
        body={<div data-testid="chat-body">Chat body</div>}
        recent={<div data-testid="recent">Recent</div>}
      />,
    );
    expect(screen.queryByTestId("chat-card-full-view")).toBeNull();
    expect(screen.queryByTestId(CARD_ROW_TEST_ID)).toBeNull();
    const panel = screen.getByTestId(CARD_PANEL_TEST_ID);
    expect(panel.getAttribute("data-variant")).toBe("phone");
    expect(within(panel).getByText("Task board")).not.toBeNull();
    expect(within(panel).getByText("Allow")).not.toBeNull();
    expect(within(panel).getByText("Not now")).not.toBeNull();
    expect(within(panel).queryByText("Undo")).toBeNull();
  });

  it("opens the phone title row as a full view with Back and the card menu", async () => {
    state.snapshot = liveSnapshot();
    state.mobile = true;
    setContainerWidth(358);
    renderColumn();
    expect(screen.getByTestId("chat-body")).not.toBeNull();
    expect(screen.queryByTestId("card-body")).toBeNull();
    fireEvent.click(screen.getByTestId(CARD_ROW_TEST_ID));
    expect(screen.getByTestId("card-body")).not.toBeNull();
    expect(screen.getByRole("button", { name: "Back" })).not.toBeNull();
    const trigger = screen.getByRole("button", { name: CARD_ACTIONS });
    fireEvent.keyDown(trigger, { key: "Enter" });
    expect(await screen.findByRole("menuitem", { name: "Undo" })).not.toBeNull();
    expect(screen.getByRole("menuitem", { name: "Remove" })).not.toBeNull();
    expect(screen.getByTestId(FULL_VIEW_TEST_ID)).not.toBeNull();
  });
});

describe("ChatCardHomeColumn card identity", () => {
  it("keeps Home empty when an empty cards list has a top-level result", () => {
    state.snapshot = {
      ...liveSnapshot(),
      phase: "empty",
      state: {
        revision: 3,
        canUndo: false,
        last: { operation: "finished", kind: "apply", status: "failed" },
      },
      card: null,
      title: null,
      component: null,
      cards: [],
    };
    state.mobile = false;
    setContainerWidth(1088);
    renderColumn();

    expect(screen.getByTestId("chat-body")).not.toBeNull();
    expect(screen.getByTestId("recent")).not.toBeNull();
    expect(screen.queryByTestId(CARD_PANEL_TEST_ID)).toBeNull();
  });

  it("ignores a last-only journal result while showing other cards", () => {
    state.snapshot = {
      ...liveSnapshot(),
      phase: "empty",
      card: null,
      title: null,
      component: null,
      cards: [
        {
          ...liveSnapshot(),
          id: "journal-only",
          phase: "empty",
          card: null,
          title: null,
          component: null,
          state: {
            revision: 3,
            canUndo: false,
            last: { operation: "finished", kind: "apply", status: "applied" },
          },
        },
        { ...liveSnapshot(), id: "chat-1" },
      ],
    };
    state.mobile = false;
    setContainerWidth(1088);
    renderColumn();

    const side = screen.getByTestId(SIDE_TEST_ID);
    expect(side.querySelectorAll(`[data-testid="${CARD_PANEL_TEST_ID}"]`)).toHaveLength(1);
    expect(screen.getByText("My agent", { exact: true })).not.toBeNull();
  });

  it("keeps a card panel and its focused menu trigger mounted while an update is checked", () => {
    state.snapshot = liveSnapshot();
    state.mobile = false;
    setContainerWidth(1088);
    const { rerender } = renderColumn();
    const panel = screen.getByTestId(CARD_PANEL_TEST_ID);
    const trigger = within(panel).getByRole("button", { name: CARD_ACTIONS });
    trigger.focus();

    state.snapshot = {
      ...liveSnapshot(),
      phase: "approval",
      component: null,
      title: "Updated agent",
    };
    rerender(
      <ChatCardHomeColumn
        columnRef={{ current: null }}
        workspaceId="ws-1"
        keyboardOpen={false}
        body={<div data-testid="chat-body">Chat body</div>}
        recent={<div data-testid="recent">Recent</div>}
      />,
    );

    expect(screen.getByTestId(CARD_PANEL_TEST_ID)).toBe(panel);
    expect(document.activeElement).toBe(trigger);
    expect(within(panel).getByRole("button", { name: "Allow" })).not.toBeNull();
  });
});

describe("ChatCardHomeColumn removal", () => {
  it("returns to normal centred Home and focuses the composer when the card is removed", () => {
    state.snapshot = liveSnapshot();
    state.mobile = false;
    setContainerWidth(1088);
    const body = (
      <div>
        <div data-testid="workspace-home-composer">
          <textarea data-testid="composer-input" />
        </div>
      </div>
    );
    const recent = <div data-testid="recent">Recent</div>;
    const { rerender } = render(
      <ChatCardHomeColumn
        columnRef={{ current: null }}
        workspaceId="ws-1"
        keyboardOpen={false}
        body={body}
        recent={recent}
      />,
    );
    expect(screen.getByTestId("card-body")).not.toBeNull();
    state.snapshot = {
      phase: "empty",
      workspaceId: "ws-1",
      state: {
        revision: 2,
        canUndo: false,
        last: { operation: "undo", kind: "rollback", status: "removed" },
      },
      card: null,
      title: null,
      component: null,
      canUndo: false,
      failure: null,
      undoing: false,
      removing: false,
      answering: false,
      loadFailed: false,
      accessRefused: false,
    };
    rerender(
      <ChatCardHomeColumn
        columnRef={{ current: null }}
        workspaceId="ws-1"
        keyboardOpen={false}
        body={body}
        recent={recent}
      />,
    );
    expect(screen.queryByTestId(CARD_PANEL_TEST_ID)).toBeNull();
    expect(document.querySelector("[data-home-column]")?.className).toContain("max-w-2xl");
    expect(document.activeElement).toBe(screen.getByTestId("composer-input"));
  });
});

describe("ChatCardHomeColumn removed row", () => {
  it("shows a removed row with Undo until dismissed", () => {
    state.snapshot = liveSnapshot();
    state.mobile = false;
    setContainerWidth(1088);
    const { rerender } = renderColumn();
    expect(screen.getByTestId("card-body")).not.toBeNull();
    state.snapshot = {
      phase: "removed",
      workspaceId: "ws-1",
      state: {
        revision: 2,
        canUndo: true,
        last: { operation: "remove-1", kind: "remove", status: "removed" },
      },
      card: null,
      title: null,
      component: null,
      canUndo: true,
      failure: null,
      undoing: false,
      removing: false,
      answering: false,
      loadFailed: false,
      accessRefused: false,
    };
    rerender(
      <ChatCardHomeColumn
        columnRef={{ current: null }}
        workspaceId="ws-1"
        keyboardOpen={false}
        body={<div data-testid="chat-body">Chat body</div>}
        recent={<div data-testid="recent">Recent</div>}
      />,
    );
    expect(screen.getByText("Card removed")).not.toBeNull();
    expect(screen.getByRole("button", { name: "Undo" })).not.toBeNull();
    expect(screen.queryByTestId("card-body")).toBeNull();
    expect(screen.queryByRole("button", { name: CARD_ACTIONS })).toBeNull();
    state.snapshot = {
      ...state.snapshot,
      phase: "empty",
      state: {
        revision: 2,
        canUndo: true,
        last: { operation: "remove-1", kind: "remove", status: "removed" },
      },
      canUndo: false,
    };
    rerender(
      <ChatCardHomeColumn
        columnRef={{ current: null }}
        workspaceId="ws-1"
        keyboardOpen={false}
        body={<div data-testid="chat-body">Chat body</div>}
        recent={<div data-testid="recent">Recent</div>}
      />,
    );
    expect(screen.queryByTestId(CARD_PANEL_TEST_ID)).toBeNull();
  });
});

describe("ChatCardHomeColumn several cards", () => {
  function multiSnapshot(cards: ChatCardSnapshot[]): ChatCardSnapshot {
    return { ...liveSnapshot(), cards };
  }

  function liveCard(id: string, title: string): ChatCardSnapshot {
    return {
      ...liveSnapshot(),
      id,
      title,
      card: { id, draft: 1, title, digest: `digest-${id}` },
      component: () => <span data-testid={`body-${id}`}>{title} body</span>,
      cards: undefined,
    };
  }

  it("shows several desktop cards in one side column even when one fails", () => {
    state.snapshot = multiSnapshot([
      liveCard("chat-a", "Card A"),
      { ...liveCard("chat-b", "Card B"), phase: "failed", failure: "load", component: null },
    ]);
    state.mobile = false;
    setContainerWidth(1088);
    renderColumn();
    const side = screen.getByTestId(SIDE_TEST_ID);
    expect(side.className).toContain("w-80");
    expect(within(side).getAllByTestId(CARD_PANEL_TEST_ID)).toHaveLength(2);
    expect(within(side).getByText("Card A")).not.toBeNull();
    expect(within(side).getByTestId("body-chat-a")).not.toBeNull();
    expect(within(side).getByText("Card B")).not.toBeNull();
    expect(within(side).getByRole("alert")).not.toBeNull();
    expect(within(side).getAllByRole("button", { name: CARD_ACTIONS })).toHaveLength(2);
  });

  it("shows one phone row per live card and opens the tapped card larger", () => {
    state.snapshot = multiSnapshot([liveCard("chat-a", "Card A"), liveCard("chat-b", "Card B")]);
    state.mobile = true;
    setContainerWidth(358);
    renderColumn();
    const rows = screen.getAllByTestId(CARD_ROW_TEST_ID);
    expect(rows).toHaveLength(2);
    expect(rows[0].textContent).toContain("Card A");
    expect(rows[1].textContent).toContain("Card B");
    fireEvent.click(rows[1]);
    const full = screen.getByTestId(FULL_VIEW_TEST_ID);
    expect(within(full).getByText("Card B")).not.toBeNull();
    expect(within(full).getByTestId("body-chat-b")).not.toBeNull();
  });

  it("keeps compact card rows quiet on hover and visible on keyboard focus", () => {
    state.snapshot = multiSnapshot([liveCard("chat-a", "Card A")]);
    state.mobile = true;
    setContainerWidth(358);
    renderColumn();

    const row = screen.getByTestId(CARD_ROW_TEST_ID);
    expect(row.className).toContain("hover:bg-muted");
    expect(row.className).not.toContain("hover:bg-accent");
    expect(row.className).toContain("focus-visible:ring-2");
  });

  it("places the card block and recent chats 24px apart below chat", () => {
    state.snapshot = multiSnapshot([liveCard("chat-a", "Card A")]);
    state.mobile = true;
    setContainerWidth(358);
    renderColumn();
    expect(screen.getByTestId(CARD_ROW_TEST_ID).parentElement?.className).toContain("mt-6");
    expect(screen.getByTestId("recent").parentElement?.className).toContain("mt-6");
    expect(screen.getByTestId("recent").parentElement?.className).toContain("top-full");
  });

  it("does not count removed tombstones as reorderable cards", async () => {
    const removedCard: ChatCardSnapshot = {
      ...liveSnapshot(),
      id: "chat-removed",
      phase: "removed",
      card: null,
      component: null,
      title: null,
      canUndo: true,
    };
    state.snapshot = multiSnapshot([removedCard, liveCard("chat-a", "Card A")]);
    state.mobile = false;
    setContainerWidth(1088);
    renderColumn();

    const trigger = screen.getByRole("button", { name: CARD_ACTIONS });
    fireEvent.keyDown(trigger, { key: "Enter" });
    await screen.findByRole("menu");
    expect(screen.queryByRole("menuitem", { name: "Move up" })).toBeNull();
    expect(screen.queryByRole("menuitem", { name: "Move down" })).toBeNull();
  });
});
