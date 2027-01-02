import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ChatCardSnapshot } from "@/lib/plugins/chat-card";
import { ChatCardPanel } from "./chat-card-panel";
import { usePluginActionSurface } from "./plugin-action-surface";

const FAILED_TEXT = "This card couldn't load. Undo the change, or ask the agent to fix it.";
const OPEN_LARGER = "Open larger";
const CARD_ACTIONS = "Card actions";
const TASK_BOARD_TITLE = "Task board";
const PHONE_TOUCH_TARGET_CLASS = "max-md:min-h-[44px]";

function snap(overrides: Partial<ChatCardSnapshot> = {}): ChatCardSnapshot {
  return {
    phase: "live",
    id: "chat-1",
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
    onSetPage: vi.fn(),
    onRetry: vi.fn(),
    onAllow: vi.fn(),
    onDecline: vi.fn(),
    onBackToChat: vi.fn(),
    onBack: vi.fn(),
  };
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("ChatCardPanel card menu ownership", () => {
  it("hides the action menu when only another card has a pending change", () => {
    const pending = {
      operation: "sibling-operation",
      kind: "apply" as const,
      target: {
        id: "chat-sibling",
        draft: 2,
        title: "Sibling update",
        digest: "sibling-digest",
      },
      claimed: false,
    };
    const p = props(
      snap({
        id: "chat-own",
        phase: "empty",
        state: {
          revision: 2,
          canUndo: false,
          pending,
          cards: [
            { id: "chat-own", revision: 1, canUndo: false },
            { id: "chat-sibling", revision: 2, canUndo: false, pending },
          ],
        },
        card: null,
        component: null,
        title: null,
      }),
    );
    render(<ChatCardPanel {...p} />);

    expect(screen.queryByRole("button", { name: CARD_ACTIONS })).toBeNull();
  });

  it("keeps the action menu for its own pending card", () => {
    const pending = {
      operation: "own-operation",
      kind: "apply" as const,
      target: {
        id: "chat-own",
        draft: 2,
        title: "My pending card",
        digest: "own-digest",
      },
      claimed: false,
    };
    const p = props(
      snap({
        id: "chat-own",
        phase: "approval",
        state: { revision: 2, canUndo: false, pending },
        pending,
        card: null,
        component: null,
        title: "My pending card",
      }),
    );
    render(<ChatCardPanel {...p} />);

    expect(screen.getByRole("button", { name: CARD_ACTIONS })).not.toBeNull();
  });
});

describe("ChatCardPanel", () => {
  it("renders the live card title, body and one menu with Undo and Remove", async () => {
    const live = props(snap());
    const { rerender } = render(<ChatCardPanel {...live} />);
    expect(screen.getByText("My agent")).not.toBeNull();
    expect(screen.getByTestId("card-body")).not.toBeNull();
    const trigger = screen.getByRole("button", { name: CARD_ACTIONS });
    expect(trigger.className).toContain("size-8");
    fireEvent.keyDown(trigger, { key: "Enter" });
    fireEvent.click(await screen.findByRole("menuitem", { name: "Undo" }));
    expect(live.onUndo).toHaveBeenCalledTimes(1);
    rerender(<ChatCardPanel {...live} snapshot={snap({ canUndo: false })} />);
    const triggerAfter = screen.getByRole("button", { name: CARD_ACTIONS });
    fireEvent.keyDown(triggerAfter, { key: "Enter" });
    expect(await screen.findByRole("menuitem", { name: "Remove" })).not.toBeNull();
    expect(screen.queryByRole("menuitem", { name: "Undo" })).toBeNull();
  });

  it("catches a render crash and keeps title and Undo available", async () => {
    const report = vi.spyOn(console, "error").mockImplementation(() => {});
    const crash = () => {
      throw new Error("render failed");
    };
    render(<ChatCardPanel {...props(snap({ component: crash }))} />);
    expect(screen.getByText("My agent")).not.toBeNull();
    expect(screen.getByRole("alert").textContent).toBe(FAILED_TEXT);
    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
    expect(await screen.findByRole("menuitem", { name: "Undo" })).not.toBeNull();
    expect(screen.getByRole("menuitem", { name: "Remove" })).not.toBeNull();
    expect(report).toHaveBeenCalled();
  });

  it("shows failed with one action when there is no live card", () => {
    const p = props(
      snap({ phase: "failed", component: null, card: null, canUndo: false, title: null }),
    );
    render(<ChatCardPanel {...p} />);
    expect(screen.getByRole("alert").textContent).toBe(FAILED_TEXT);
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(p.onRetry).toHaveBeenCalledTimes(1);
    expect(screen.getAllByRole("button")).toHaveLength(1);
  });

  it("shows one action for applying, offline and removed states", () => {
    const p = props(
      snap({ phase: "applying", component: null, card: null, canUndo: false, title: null }),
    );
    const { rerender } = render(<ChatCardPanel {...p} />);
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual(["Retry"]);

    rerender(
      <ChatCardPanel
        {...p}
        snapshot={snap({
          phase: "offline",
          component: null,
          card: null,
          canUndo: false,
          title: null,
        })}
      />,
    );
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual(["Retry"]);

    rerender(
      <ChatCardPanel
        {...p}
        snapshot={snap({
          phase: "removed",
          component: null,
          card: null,
          canUndo: false,
          title: null,
          state: {
            revision: 2,
            canUndo: false,
            last: { operation: "undo", kind: "rollback", status: "removed" },
          },
        })}
      />,
    );
    const back = screen.getByRole("button", { name: "Back to chat" });
    fireEvent.click(back);
    expect(p.onBackToChat).toHaveBeenCalledTimes(1);
    expect(screen.getAllByRole("button")).toHaveLength(1);
  });

  it("shows an unframed phone full view with a labelled Back icon, title and menu", async () => {
    const { container } = render(<ChatCardPanel {...props(snap())} variant="phone-full" />);
    expect(screen.getByRole("button", { name: "Back" })).not.toBeNull();
    expect(screen.getByText("My agent")).not.toBeNull();
    const trigger = screen.getByRole("button", { name: CARD_ACTIONS });
    expect(trigger.className).toContain("control-face");
    fireEvent.keyDown(trigger, { key: "Enter" });
    const undo = await screen.findByRole("menuitem", { name: "Undo" });
    expect(undo.className).toContain("min-h-11");
    expect(screen.getByRole("menuitem", { name: "Remove" }).className).toContain("min-h-11");
    expect(container.querySelector('[data-slot="card"]')).toBeNull();
    const panel = screen.getByTestId("chat-card-panel");
    expect(panel.className).toContain("px-4");
    expect(panel.className).toContain("[&_[data-testid='tasks-frame-scroll']]:max-h-none");
    expect(panel.className).toContain("[&_[data-testid='tasks-frame-scroll']]:overflow-visible");
  });
});

describe("ChatCardPanel touch targets", () => {
  it("offers Try again for a failed live card and keeps the phone target touch-sized", () => {
    const p = props(
      snap({
        phase: "failed",
        component: null,
        failure: "load",
        canUndo: true,
        title: "Phone card",
      }),
    );
    render(<ChatCardPanel {...p} variant="phone" />);

    const retry = screen.getByRole("button", { name: "Try again" });
    expect(retry.className).toContain(PHONE_TOUCH_TARGET_CLASS);
    expect(retry.className).toContain("control-face");
  });

  it("keeps Back to chat touch-sized through the shared button control", () => {
    const p = props(
      snap({
        phase: "removed",
        card: null,
        component: null,
        canUndo: false,
        title: null,
      }),
    );
    render(<ChatCardPanel {...p} snapshot={{ ...p.snapshot, canUndo: false }} variant="phone" />);
    const backToChat = screen.getByRole("button", { name: "Back to chat" });
    expect(backToChat.className).toContain(PHONE_TOUCH_TARGET_CLASS);
    expect(backToChat.className).toContain("control-face");
  });
});

describe("ChatCardPanel shared mutations", () => {
  it("disables other card actions while a global mutation is pending", async () => {
    const p = props(snap({ answering: true }));
    const { rerender } = render(<ChatCardPanel {...p} />);
    fireEvent.keyDown(screen.getByRole("button", { name: CARD_ACTIONS }), { key: "Enter" });
    expect(
      (await screen.findByRole("menuitem", { name: "Undo" })).getAttribute("aria-disabled"),
    ).toBe("true");
    expect(screen.getByRole("menuitem", { name: "Remove" }).getAttribute("aria-disabled")).toBe(
      "true",
    );

    rerender(
      <ChatCardPanel
        {...p}
        snapshot={snap({
          phase: "approval",
          component: null,
          title: "Task board",
          removing: true,
        })}
      />,
    );
    expect((screen.getByRole("button", { name: "Allow" }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect((screen.getByRole("button", { name: "Not now" }) as HTMLButtonElement).disabled).toBe(
      true,
    );

    rerender(
      <ChatCardPanel
        {...p}
        snapshot={snap({
          phase: "removed",
          card: null,
          component: null,
          title: null,
          canUndo: true,
          answering: true,
        })}
      />,
    );
    expect((screen.getByRole("button", { name: "Undo" }) as HTMLButtonElement).disabled).toBe(true);
  });
});

describe("ChatCardPanel phase changes", () => {
  it("closes the card menu and restores focus when a live card changes phase", async () => {
    const p = props(snap());
    const { rerender } = render(<ChatCardPanel {...p} />);
    const trigger = screen.getByRole("button", { name: CARD_ACTIONS });
    fireEvent.keyDown(trigger, { key: "Enter" });
    const undo = await screen.findByRole("menuitem", { name: "Undo" });
    expect(document.activeElement).toBe(undo);

    rerender(
      <ChatCardPanel
        {...p}
        snapshot={snap({ phase: "approval", component: null, title: "Updated agent" })}
      />,
    );

    expect(screen.queryByRole("menuitem", { name: "Undo" })).toBeNull();
    expect(document.activeElement).toBe(trigger);
    rerender(<ChatCardPanel {...p} />);
    expect(screen.queryByRole("menuitem", { name: "Undo" })).toBeNull();
  });

  it("returns focus to the card when Undo restores a removed card", () => {
    const p = props(
      snap({
        phase: "removed",
        card: null,
        component: null,
        title: null,
        canUndo: true,
        state: { revision: 2, canUndo: true },
      }),
    );
    const { rerender } = render(<ChatCardPanel {...p} />);
    const undo = screen.getByRole("button", { name: "Undo" });
    undo.focus();
    fireEvent.click(undo);

    rerender(<ChatCardPanel {...p} snapshot={snap()} />);

    const panel = screen.getByTestId("chat-card-panel");
    expect(document.activeElement).toBe(panel);
    expect(panel.className).toContain("focus-visible:ring-2");
  });

  it("keeps chat input focus when Undo restores a removed row elsewhere", () => {
    const p = props(
      snap({
        phase: "removed",
        card: null,
        component: null,
        title: null,
        canUndo: true,
        state: { revision: 2, canUndo: true },
      }),
    );
    const { rerender } = render(
      <div>
        <textarea data-testid="chat-input" />
        <ChatCardPanel {...p} />
      </div>,
    );
    const chatInput = screen.getByTestId("chat-input");
    chatInput.focus();

    rerender(
      <div>
        <textarea data-testid="chat-input" />
        <ChatCardPanel {...p} snapshot={snap()} />
      </div>,
    );

    expect(document.activeElement).toBe(chatInput);
  });

  it("keeps external focus when an open menu changes card phase", async () => {
    const p = props(snap());
    const { rerender } = render(
      <div>
        <input data-testid="outside-input" />
        <ChatCardPanel {...p} />
      </div>,
    );
    const trigger = screen.getByRole("button", { name: CARD_ACTIONS });
    fireEvent.keyDown(trigger, { key: "Enter" });
    expect(await screen.findByRole("menuitem", { name: "Undo" })).not.toBeNull();
    const outsideInput = screen.getByTestId("outside-input");
    outsideInput.focus();

    rerender(
      <div>
        <input data-testid="outside-input" />
        <ChatCardPanel
          {...p}
          snapshot={snap({ phase: "approval", component: null, title: "Updated agent" })}
        />
      </div>,
    );

    expect(document.activeElement).toBe(outsideInput);
  });
});

describe("ChatCardPanel pending undo focus", () => {
  it("keeps chat input focus if it changes after Undo starts", () => {
    const p = props(
      snap({
        phase: "removed",
        card: null,
        component: null,
        title: null,
        canUndo: true,
        state: { revision: 2, canUndo: true },
      }),
    );
    const { rerender } = render(
      <div>
        <textarea data-testid="chat-input" />
        <ChatCardPanel {...p} />
      </div>,
    );
    const undo = screen.getByRole("button", { name: "Undo" });
    fireEvent.focus(undo);
    fireEvent.click(undo);
    rerender(
      <div>
        <textarea data-testid="chat-input" />
        <ChatCardPanel {...p} snapshot={snap({ ...p.snapshot, undoing: true })} />
      </div>,
    );

    const chatInput = screen.getByTestId("chat-input");
    chatInput.focus();
    rerender(
      <div>
        <textarea data-testid="chat-input" />
        <ChatCardPanel {...p} snapshot={snap()} />
      </div>,
    );

    expect(document.activeElement).toBe(chatInput);
  });
});

describe("ChatCardPanel approval", () => {
  it("renders the approval text and buttons without Undo or a dialog", () => {
    const p = props(
      snap({
        phase: "approval",
        component: null,
        canUndo: false,
        title: TASK_BOARD_TITLE,
        answering: false,
        pending: {
          operation: "pending-operation",
          kind: "apply",
          target: {
            id: "chat-1",
            draft: 2,
            title: TASK_BOARD_TITLE,
            digest: "digest-2",
            data: "tasks",
          },
          claimed: false,
        },
      }),
    );
    const { rerender } = render(<ChatCardPanel {...p} />);
    expect(screen.getByText(TASK_BOARD_TITLE)).not.toBeNull();
    expect(screen.getByText("This card can:")).not.toBeNull();
    expect(screen.getByText("Read your tasks and workflows in this workspace.")).not.toBeNull();
    const allow = screen.getByRole("button", { name: "Allow" });
    const notNow = screen.getByRole("button", { name: "Not now" });
    expect(allow.getAttribute("data-variant")).toBe("default");
    expect(notNow.getAttribute("data-variant")).toBe("outline");
    expect(allow.className).not.toContain("min-h-11");
    expect(notNow.className).not.toContain("min-h-11");
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(allow);
    fireEvent.click(notNow);
    expect(p.onAllow).toHaveBeenCalledTimes(1);
    expect(p.onDecline).toHaveBeenCalledTimes(1);

    rerender(<ChatCardPanel {...p} snapshot={{ ...p.snapshot, answering: true }} />);
    expect((screen.getByRole("button", { name: "Allow" }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect((screen.getByRole("button", { name: "Not now" }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    fireEvent.click(screen.getByRole("button", { name: "Allow" }));
    expect(p.onAllow).toHaveBeenCalledTimes(1);
  });
});

describe("ChatCardPanel requested abilities", () => {
  it("lists the create and move permission when requested", () => {
    render(
      <ChatCardPanel
        {...props(
          snap({
            phase: "approval",
            component: null,
            title: TASK_BOARD_TITLE,
            pending: {
              operation: "pending-operation",
              kind: "apply",
              target: {
                id: "chat-1",
                draft: 2,
                title: TASK_BOARD_TITLE,
                digest: "digest-2",
                data: "tasks tasks.write chat.send",
              },
              claimed: false,
            },
          }),
        )}
      />,
    );

    expect(screen.getByText("Read your tasks and workflows in this workspace.")).not.toBeNull();
    expect(
      screen.getByText(
        "Create and move tasks. Moving a task can start its agent if that step is set up to do so.",
      ),
    ).not.toBeNull();
    expect(
      screen.getByText("Send messages to the chat that made this card when you click a button."),
    ).not.toBeNull();
  });
});

describe("ChatCardPanel approval touch targets", () => {
  it("uses touch-sized approval buttons in phone views", () => {
    render(
      <ChatCardPanel
        {...props(
          snap({
            phase: "approval",
            component: null,
            canUndo: false,
            title: TASK_BOARD_TITLE,
          }),
        )}
        variant="phone-full"
      />,
    );
    const allow = screen.getByRole("button", { name: "Allow" });
    const notNow = screen.getByRole("button", { name: "Not now" });
    expect(allow.className).toContain(PHONE_TOUCH_TARGET_CLASS);
    expect(notNow.className).toContain(PHONE_TOUCH_TARGET_CLASS);
    expect(screen.getByRole("button", { name: "Back" })).not.toBeNull();
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
  });
});

function tasksSnapshot(overrides: Partial<ChatCardSnapshot> = {}): ChatCardSnapshot {
  return snap({
    title: TASK_BOARD_TITLE,
    card: { id: "chat-1", draft: 1, title: TASK_BOARD_TITLE, digest: "digest-1", data: "tasks" },
    component: () => <span data-testid="expand-body">Board body</span>,
    ...overrides,
  });
}

describe("ChatCardPanel open larger", () => {
  it("shows Open larger on desktop live cards including non-task cards", () => {
    const p = props(tasksSnapshot());
    const { rerender } = render(<ChatCardPanel {...p} />);
    const button = screen.getByRole("button", { name: OPEN_LARGER });
    expect(button).not.toBeNull();
    fireEvent.focus(button);
    expect(screen.getByRole("tooltip").textContent).toContain(OPEN_LARGER);

    rerender(<ChatCardPanel {...p} variant="phone" />);
    expect(screen.queryByRole("button", { name: OPEN_LARGER })).toBeNull();
    rerender(<ChatCardPanel {...p} variant="phone-full" />);
    expect(screen.queryByRole("button", { name: OPEN_LARGER })).toBeNull();
    rerender(<ChatCardPanel {...p} snapshot={tasksSnapshot({ phase: "approval" })} />);
    expect(screen.queryByRole("button", { name: OPEN_LARGER })).toBeNull();
    rerender(
      <ChatCardPanel
        {...p}
        snapshot={tasksSnapshot({
          card: { id: "chat-1", draft: 1, title: TASK_BOARD_TITLE, digest: "digest-1" },
        })}
      />,
    );
    expect(screen.getByRole("button", { name: OPEN_LARGER })).not.toBeNull();
  });

  it("opens a wide dialog with the title and the card in a desktop surface", () => {
    const Probe = () => {
      const surface = usePluginActionSurface();
      return (
        <span data-testid="expand-provider">
          {surface?.presentation}:{surface?.surface}
        </span>
      );
    };
    const p = props(tasksSnapshot({ component: Probe }));
    render(<ChatCardPanel {...p} />);
    fireEvent.click(screen.getByRole("button", { name: OPEN_LARGER }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByText(TASK_BOARD_TITLE)).not.toBeNull();
    expect(within(dialog).getByTestId("expand-provider").textContent).toBe("desktop:composer");
    expect(within(dialog).queryByRole("alert")).toBeNull();
    expect(dialog.className).toContain("sm:max-w-5xl");
    expect(dialog.className).toContain("max-h-[85vh]");
    expect(dialog.className).toContain("overflow-y-auto");
    fireEvent.click(within(dialog).getByRole("button", { name: "Close" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps the error boundary and retry inside the dialog", () => {
    const report = vi.spyOn(console, "error").mockImplementation(() => {});
    const crash = () => {
      throw new Error("dialog render failed");
    };
    const p = props(tasksSnapshot({ component: crash }));
    render(<ChatCardPanel {...p} />);
    fireEvent.click(screen.getByRole("button", { name: OPEN_LARGER }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByRole("alert").textContent).toBe(FAILED_TEXT);
    fireEvent.click(within(dialog).getByRole("button", { name: "Try again" }));
    expect(p.onRetry).toHaveBeenCalledTimes(1);
    expect(report).toHaveBeenCalled();
  });
});
