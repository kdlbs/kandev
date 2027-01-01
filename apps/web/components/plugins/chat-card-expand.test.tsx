import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { EMPTY_CHAT_CARD_SNAPSHOT, type ChatCardSnapshot } from "@/lib/plugins/chat-card-types";
import { ChatCardExpand } from "./chat-card-expand";

const TITLE = "Writable task board";

function snapshot(data: string): ChatCardSnapshot {
  return {
    ...EMPTY_CHAT_CARD_SNAPSHOT,
    id: "chat-a",
    phase: "live",
    card: { id: "chat-a", draft: 1, title: TITLE, digest: "digest-a", data },
    title: TITLE,
    component: () => <div data-testid="expanded-card-body">Board body</div>,
  };
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("ChatCardExpand", () => {
  it("opens a task card that also writes tasks", () => {
    render(<ChatCardExpand snapshot={snapshot("tasks tasks.write")} onRetry={vi.fn()} />);

    fireEvent.click(screen.getByRole("button", { name: "Open larger" }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByText(TITLE)).not.toBeNull();
    expect(within(dialog).getByText("Board body")).not.toBeNull();
  });

  it("lets the dialog own scrolling while the task list uses its height", () => {
    render(<ChatCardExpand snapshot={snapshot("tasks tasks.write")} onRetry={vi.fn()} />);

    fireEvent.click(screen.getByRole("button", { name: "Open larger" }));
    const body = screen.getByTestId("expanded-card-body").parentElement?.parentElement;
    expect(body?.className).toContain("[&_[data-testid='tasks-frame-scroll']]:max-h-none");
    expect(body?.className).toContain("[&_[data-testid='tasks-frame-scroll']]:overflow-visible");
  });
});
