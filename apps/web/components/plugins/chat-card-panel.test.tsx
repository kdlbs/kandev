import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ChatCardSnapshot } from "@/lib/plugins/chat-card";
import { ChatCardPanel } from "./chat-card-panel";

const FAILED_TEXT = "This card couldn't load. Undo the change, or ask the agent to fix it.";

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
    answering: false,
    ...overrides,
  };
}

function props(snapshot: ChatCardSnapshot) {
  return {
    snapshot,
    onUndo: vi.fn(),
    onRetry: vi.fn(),
    onBackToChat: vi.fn(),
    onBack: vi.fn(),
  };
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("ChatCardPanel", () => {
  it("renders the live card title, body and Undo only when canUndo", () => {
    const live = props(snap());
    const { rerender } = render(<ChatCardPanel {...live} />);
    expect(screen.getByText("My agent")).not.toBeNull();
    expect(screen.getByTestId("card-body")).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Undo" }));
    expect(live.onUndo).toHaveBeenCalledTimes(1);

    rerender(<ChatCardPanel {...live} snapshot={snap({ canUndo: false })} />);
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
  });

  it("catches a render crash and keeps title and Undo available", () => {
    const report = vi.spyOn(console, "error").mockImplementation(() => {});
    const crash = () => {
      throw new Error("render failed");
    };
    render(<ChatCardPanel {...props(snap({ component: crash }))} />);
    expect(screen.getByText("My agent")).not.toBeNull();
    expect(screen.getByRole("alert").textContent).toBe(FAILED_TEXT);
    expect(screen.getByRole("button", { name: "Undo" })).not.toBeNull();
    expect(report).toHaveBeenCalled();
  });

  it("shows failed with one action when there is no live card", () => {
    const p = props(snap({ phase: "failed", component: null, canUndo: false, title: null }));
    render(<ChatCardPanel {...p} />);
    expect(screen.getByRole("alert").textContent).toBe(FAILED_TEXT);
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(p.onRetry).toHaveBeenCalledTimes(1);
    expect(screen.getAllByRole("button")).toHaveLength(1);
  });

  it("shows one action for applying, offline and removed states", () => {
    const p = props(snap({ phase: "applying", component: null, canUndo: false, title: null }));
    const { rerender } = render(<ChatCardPanel {...p} />);
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual(["Retry"]);

    rerender(
      <ChatCardPanel
        {...p}
        snapshot={snap({ phase: "offline", component: null, canUndo: false, title: null })}
      />,
    );
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual(["Retry"]);

    rerender(
      <ChatCardPanel
        {...p}
        snapshot={snap({ phase: "removed", component: null, canUndo: false, title: null })}
      />,
    );
    const back = screen.getByRole("button", { name: "Back to chat" });
    fireEvent.click(back);
    expect(p.onBackToChat).toHaveBeenCalledTimes(1);
    expect(screen.getAllByRole("button")).toHaveLength(1);
  });

  it("shows an unframed phone full view with a labelled Back icon, title and Undo", () => {
    const { container } = render(<ChatCardPanel {...props(snap())} variant="phone-full" />);
    expect(screen.getByRole("button", { name: "Back" })).not.toBeNull();
    expect(screen.getByText("My agent")).not.toBeNull();
    const undo = screen.getByRole("button", { name: "Undo" });
    expect(undo.className).toContain("control-face");
    expect(container.querySelector('[data-slot="card"]')).toBeNull();
    expect(screen.getByTestId("chat-card-panel").className).toContain("px-4");
  });
});
