import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ChatCardSnapshot } from "@/lib/plugins/chat-card";
import { ChatCardPanel } from "./chat-card-panel";

const CARD_ACTIONS = "Card actions";
const REMOVE = "Remove";
const OPEN_AS_PAGE = "Open as page";
const OPEN_PAGE = "Open page";
const REMOVE_PAGE = "Remove page";

function isDisabled(element: HTMLElement): boolean {
  return element.getAttribute("aria-disabled") === "true";
}

function snap(overrides: Partial<ChatCardSnapshot> = {}): ChatCardSnapshot {
  return {
    id: "chat-1",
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
    ...overrides,
  };
}

function props(snapshot: ChatCardSnapshot) {
  return {
    snapshot,
    onUndo: vi.fn(),
    onRemove: vi.fn(),
    onRetry: vi.fn(),
    onAllow: vi.fn(),
    onDecline: vi.fn(),
    onSetPage: vi.fn(),
    onBackToChat: vi.fn(),
    onBack: vi.fn(),
  };
}

function pendingSnapshot(phase: "applying" | "approval"): ChatCardSnapshot {
  return snap({
    phase,
    component: null,
    canUndo: false,
    state: {
      revision: 0,
      canUndo: false,
      pending: {
        operation: "op",
        kind: "apply",
        target: {
          id: "chat-1",
          draft: 1,
          title: phase === "approval" ? "Board" : "Applying card",
          digest: "digest-1",
          ...(phase === "approval" ? { data: "tasks" } : {}),
        },
        claimed: false,
        ...(phase === "approval" ? { needsApproval: true } : {}),
      },
    },
  });
}

function removedSnapshot(): ChatCardSnapshot {
  return snap({
    phase: "removed",
    component: null,
    card: null,
    canUndo: true,
    title: null,
    state: {
      revision: 2,
      canUndo: true,
      last: { operation: "remove-op", kind: "remove", status: "removed" },
    },
  });
}

async function openMenu() {
  fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
  return screen.findByRole("menu");
}

async function expectRemoveEnabled(snapshot: ChatCardSnapshot) {
  const p = props(snapshot);
  render(<ChatCardPanel {...p} />);
  await openMenu();
  const remove = screen.getByRole("menuitem", { name: REMOVE });
  expect(isDisabled(remove)).toBe(false);
  fireEvent.click(remove);
  expect(p.onRemove).toHaveBeenCalledTimes(1);
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("ChatCardPanel menu across states", () => {
  it("lets a failed live card be removed", async () => {
    await expectRemoveEnabled(snap({ phase: "failed", component: null, canUndo: true }));
  });

  it("lets a card be removed while an apply is waiting", async () => {
    await expectRemoveEnabled(pendingSnapshot("applying"));
  });

  it("lets a card be removed while approval is waiting", async () => {
    await expectRemoveEnabled(pendingSnapshot("approval"));
  });

  it("keeps the menu in offline state with Remove disabled and no Undo", async () => {
    render(<ChatCardPanel {...props(snap({ phase: "offline", canUndo: false }))} />);
    await openMenu();
    const remove = screen.getByRole("menuitem", { name: REMOVE });
    expect(isDisabled(remove)).toBe(true);
    expect(screen.queryByRole("menuitem", { name: "Undo" })).toBeNull();
  });

  it("shows desktop actions without touch sizing", async () => {
    render(<ChatCardPanel {...props(snap())} />);
    await openMenu();
    expect(screen.getByRole("menuitem", { name: "Undo" }).className).toContain("min-h-8");
    expect(screen.getByRole("menuitem", { name: REMOVE }).className).toContain("min-h-8");
  });

  it("shows the removed row in a normal card with Undo", () => {
    const p = props(removedSnapshot());
    const { container } = render(<ChatCardPanel {...p} />);
    expect(container.querySelector('[data-slot="card"]')).not.toBeNull();
    expect(screen.getByRole("status").textContent).toBe("Card removed");
    expect(screen.queryByRole("button", { name: CARD_ACTIONS })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Undo" }));
    expect(p.onUndo).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("button", { name: "Back to chat" })).toBeNull();
  });
});

describe("ChatCardPanel page menu", () => {
  it("offers Open as page on a live card without a page", async () => {
    const p = props(snap({ page: false }));
    render(<ChatCardPanel {...p} />);
    await openMenu();
    const openAsPage = screen.getByRole("menuitem", { name: OPEN_AS_PAGE });
    fireEvent.click(openAsPage);
    expect(p.onSetPage).toHaveBeenCalledWith(true);
  });

  it("does not offer Open as page before a card has gone live", async () => {
    render(
      <ChatCardPanel
        {...props(
          snap({
            phase: "approval",
            card: null,
            pending: {
              operation: "pending-a",
              kind: "apply",
              target: {
                id: "chat-1",
                draft: 1,
                title: "My agent",
                digest: "digest-1",
              },
              claimed: false,
              needsApproval: true,
            },
          }),
        )}
      />,
    );
    await openMenu();
    expect(screen.queryByRole("menuitem", { name: OPEN_AS_PAGE })).toBeNull();
  });

  it("offers Open page and Remove page on a card that has a page", async () => {
    const p = props(snap({ page: true }));
    render(<ChatCardPanel {...p} variant="phone-full" />);
    await openMenu();
    const openPage = screen.getByRole("menuitem", { name: OPEN_PAGE });
    expect(openPage.getAttribute("href")).toBe("/pages/chat-1");
    expect(openPage.className).toContain("min-h-11");
    fireEvent.click(screen.getByRole("menuitem", { name: REMOVE_PAGE }));
    expect(p.onSetPage).toHaveBeenCalledWith(false);
  });

  it("separates Remove page from Remove with a divider when refresh items are absent", async () => {
    render(<ChatCardPanel {...props(snap({ page: true }))} />);
    const menu = await openMenu();
    const children = Array.from(menu.children);
    const removePageIndex = children.findIndex((el) => el.textContent === REMOVE_PAGE);
    const removeIndex = children.findIndex((el) => el.textContent === REMOVE);
    expect(removePageIndex).toBeGreaterThanOrEqual(0);
    expect(removeIndex).toBe(removePageIndex + 2);
    expect(children[removePageIndex + 1].getAttribute("role")).toBe("separator");
  });

  it("does not double the divider when refresh items already separate Remove page and Remove", async () => {
    render(
      <ChatCardPanel
        {...props(
          snap({
            page: true,
            refresh: {
              everyMinutes: 15,
              nextAt: "2027-01-02T12:00:00Z",
              running: false,
              paused: false,
            },
          }),
        )}
      />,
    );
    const menu = await openMenu();
    const separators = menu.querySelectorAll('[role="separator"]');
    expect(separators).toHaveLength(2);
  });

  it("disables page menu actions while offline", async () => {
    render(<ChatCardPanel {...props(snap({ phase: "offline", page: false }))} />);
    await openMenu();
    expect(isDisabled(screen.getByRole("menuitem", { name: OPEN_AS_PAGE }))).toBe(true);
  });

  it.each([{ undoing: true }, { removing: true }])(
    "disables Open as page while the card is busy (%o)",
    async (busy) => {
      render(<ChatCardPanel {...props(snap({ ...busy, page: false }))} />);
      await openMenu();
      expect(isDisabled(screen.getByRole("menuitem", { name: OPEN_AS_PAGE }))).toBe(true);
    },
  );
});

describe("ChatCardPanel touch menu", () => {
  it("uses a touch-sized Undo button on the phone removed row", () => {
    const p = props(removedSnapshot());
    render(<ChatCardPanel {...p} variant="phone" />);
    const undo = screen.getByRole("button", { name: "Undo" });
    expect(undo.className).toContain("max-md:min-h-[44px]");
    expect(undo.className).toContain("control-face");
    fireEvent.click(undo);
    expect(p.onUndo).toHaveBeenCalledTimes(1);
  });
});

describe("ChatCardPanel move menu", () => {
  it("shows Move up and Move down and respects boundaries", async () => {
    const p = {
      ...props(snap()),
      canMoveUp: false,
      canMoveDown: true,
      onMoveUp: vi.fn(),
      onMoveDown: vi.fn(),
    };
    render(<ChatCardPanel {...p} />);
    await openMenu();
    const moveUp = screen.getByRole("menuitem", { name: "Move up" });
    const moveDown = screen.getByRole("menuitem", { name: "Move down" });
    expect(isDisabled(moveUp)).toBe(true);
    expect(isDisabled(moveDown)).toBe(false);
    expect(moveDown.className).toContain("min-h-8");
    fireEvent.click(moveDown);
    expect(p.onMoveDown).toHaveBeenCalledTimes(1);
    expect(p.onMoveUp).not.toHaveBeenCalled();
  });

  it("uses 44px touch targets for move menu items on phone", async () => {
    const p = {
      ...props(snap()),
      variant: "phone-full" as const,
      canMoveUp: true,
      canMoveDown: false,
      onMoveUp: vi.fn(),
      onMoveDown: vi.fn(),
    };
    render(<ChatCardPanel {...p} />);
    await openMenu();
    expect(screen.getByRole("menuitem", { name: "Move up" }).className).toContain("min-h-11");
    expect(screen.getByRole("menuitem", { name: "Move down" }).className).toContain("min-h-11");
  });

  it("offers Hide from Home on a card with a page", async () => {
    const p = { ...props(snap({ page: true })), onSetHomeHidden: vi.fn() };
    render(<ChatCardPanel {...p} />);
    await openMenu();
    const hideItem = screen.getByRole("menuitem", { name: "Hide from Home" });
    expect(isDisabled(hideItem)).toBe(false);
    fireEvent.click(hideItem);
    expect(p.onSetHomeHidden).toHaveBeenCalledWith(true);
  });

  it("hides Hide from Home when card does not have a page", async () => {
    const p = { ...props(snap({ page: false })), onSetHomeHidden: vi.fn() };
    render(<ChatCardPanel {...p} />);
    await openMenu();
    expect(screen.queryByRole("menuitem", { name: "Hide from Home" })).toBeNull();
  });
});

describe("ChatCardPanel Open chat", () => {
  it("links Open chat to the originating task and session when available", async () => {
    const p = props(
      snap({
        card: {
          id: "chat-1",
          draft: 1,
          title: "My agent",
          digest: "digest-1",
          originTaskId: "task-9",
          originSessionId: "sess-3",
        },
      }),
    );
    render(<ChatCardPanel {...p} />);
    await openMenu();
    const openChat = screen.getByRole("menuitem", { name: "Open chat" });
    expect(openChat.getAttribute("href")).toBe("/t/task-9?from=card&sessionId=sess-3");
  });

  it("hides Open chat when originTaskId is absent", async () => {
    render(<ChatCardPanel {...props(snap())} />);
    await openMenu();
    expect(screen.queryByRole("menuitem", { name: "Open chat" })).toBeNull();
  });

  it("disables Open chat in the menu when the origin chat is gone", async () => {
    render(
      <ChatCardPanel
        {...props(
          snap({
            card: {
              id: "chat-1",
              draft: 1,
              title: "My agent",
              digest: "digest-1",
              originTaskId: "task-9",
            },
            refresh: {
              everyMinutes: 60,
              nextAt: "2027-01-02T00:00:00Z",
              running: false,
              paused: true,
              pauseReason: "chat_gone",
            },
          }),
        )}
      />,
    );
    await openMenu();
    const openChat = screen.getByRole("menuitem", { name: "Open chat" });
    expect(isDisabled(openChat)).toBe(true);
    expect(openChat.getAttribute("href")).toBeNull();
  });
});

describe("ChatCardPanel failed fallback Open chat", () => {
  it("shows Open chat beside Try again in the failed fallback", () => {
    render(
      <ChatCardPanel
        {...props(
          snap({
            phase: "failed",
            component: null,
            card: {
              id: "chat-1",
              draft: 1,
              title: "My agent",
              digest: "digest-1",
              originTaskId: "task-9",
              originSessionId: "sess-3",
            },
          }),
        )}
      />,
    );
    expect(screen.getByRole("button", { name: "Try again" })).not.toBeNull();
    expect(screen.getByRole("link", { name: "Open chat" }).getAttribute("href")).toBe(
      "/t/task-9?from=card&sessionId=sess-3",
    );
  });

  it("explains plainly in the failed fallback when the origin chat is gone", () => {
    render(
      <ChatCardPanel
        {...props(
          snap({
            phase: "failed",
            component: null,
            card: {
              id: "chat-1",
              draft: 1,
              title: "My agent",
              digest: "digest-1",
              originTaskId: "task-9",
            },
            refresh: {
              everyMinutes: 60,
              nextAt: "2027-01-02T00:00:00Z",
              running: false,
              paused: true,
              pauseReason: "chat_gone",
            },
          }),
        )}
      />,
    );
    expect(screen.getByRole("button", { name: "Try again" })).not.toBeNull();
    expect(screen.queryByRole("link", { name: "Open chat" })).toBeNull();
    expect(screen.getByText("The chat that made this card is no longer available.")).not.toBeNull();
  });
});
