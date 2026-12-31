import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ChatCardSnapshot } from "@/lib/plugins/chat-card";
import { ChatCardPanel } from "./chat-card-panel";

const CARD_ACTIONS = "Card actions";

function snap(overrides: Partial<ChatCardSnapshot> = {}): ChatCardSnapshot {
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
  const remove = screen.getByRole("menuitem", { name: "Remove" });
  expect(remove.getAttribute("aria-disabled")).not.toBe("true");
  fireEvent.click(remove);
  expect(p.onRemove).toHaveBeenCalledTimes(1);
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("ChatCardPanel menu across states", () => {
  it("offers Remove on a failed live card", async () => {
    await expectRemoveEnabled(snap({ phase: "failed", component: null, canUndo: true }));
  });

  it("offers Remove while an apply is waiting", async () => {
    await expectRemoveEnabled(pendingSnapshot("applying"));
  });

  it("offers Remove while approval is waiting", async () => {
    await expectRemoveEnabled(pendingSnapshot("approval"));
  });

  it("keeps the menu in offline state with Remove disabled and no Undo", async () => {
    render(<ChatCardPanel {...props(snap({ phase: "offline", canUndo: false }))} />);
    await openMenu();
    const remove = screen.getByRole("menuitem", { name: "Remove" });
    expect(remove.getAttribute("aria-disabled")).toBe("true");
    expect(screen.queryByRole("menuitem", { name: "Undo" })).toBeNull();
  });

  it("shows Undo and Remove in the desktop menu without touch sizing", async () => {
    render(<ChatCardPanel {...props(snap())} />);
    await openMenu();
    expect(screen.getByRole("menuitem", { name: "Undo" }).className).toContain("min-h-8");
    expect(screen.getByRole("menuitem", { name: "Remove" }).className).toContain("min-h-8");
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

  it("uses a touch-sized Undo button on the phone removed row", () => {
    const p = props(removedSnapshot());
    render(<ChatCardPanel {...p} variant="phone" />);
    const undo = screen.getByRole("button", { name: "Undo" });
    expect(undo.className).toContain("min-h-11");
    fireEvent.click(undo);
    expect(p.onUndo).toHaveBeenCalledTimes(1);
  });
});
