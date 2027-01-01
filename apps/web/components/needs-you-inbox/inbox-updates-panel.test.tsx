import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Tabs } from "@kandev/ui/tabs";
import type { InboxUpdateItem } from "@/lib/types/inbox";

vi.mock("./inbox-open-task-link", () => ({
  InboxOpenTaskLink: ({
    children,
    taskId,
    sessionId,
    ...props
  }: { children?: ReactNode; taskId: string; sessionId: string } & Record<string, unknown>) => (
    <a {...props} data-task-id={taskId} data-session-id={sessionId}>
      {children}
    </a>
  ),
}));

vi.mock("@kandev/ui/dropdown-menu", () => ({
  DropdownMenu: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
  DropdownMenuContent: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuItem: ({
    children,
    disabled,
    onSelect,
    "data-testid": testId,
  }: {
    children?: ReactNode;
    disabled?: boolean;
    onSelect?: () => void;
    "data-testid"?: string;
  }) => (
    <button type="button" data-testid={testId} disabled={disabled} onClick={onSelect}>
      {children}
    </button>
  ),
}));

import { InboxUpdatesPanel } from "./inbox-updates-panel";

const ITEM: InboxUpdateItem = {
  task_id: "task-1",
  task_title: "Deploy service",
  session_id: "session-1",
  message_id: "message-1",
  since: "2026-12-31T12:00:00Z",
};

function renderPanel(
  overrides: Partial<{
    items: InboxUpdateItem[];
    status: "idle" | "loading" | "ready" | "error";
    actionPending: boolean;
    actionError: boolean;
    onRetry: () => void;
    onMarkRead: (items: InboxUpdateItem[]) => void;
  }> = {},
) {
  const props = {
    items: [ITEM],
    status: "ready" as const,
    actionPending: false,
    actionError: false,
    onRetry: vi.fn(),
    onMarkRead: vi.fn(),
    ...overrides,
  };
  render(
    <Tabs defaultValue="updates">
      <InboxUpdatesPanel {...props} />
    </Tabs>,
  );
  return props;
}

afterEach(() => cleanup());

describe("InboxUpdatesPanel", () => {
  it("shows a loading status while updates are loading", () => {
    renderPanel({ status: "loading" });
    expect(screen.getByRole("status").textContent).toContain("Loading");
  });

  it("offers retry when the update read fails", () => {
    const onRetry = vi.fn();
    renderPanel({ status: "error", onRetry });
    expect(screen.getByRole("alert").textContent).toContain("Could not load updates");
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it("shows an empty state after a successful read with no updates", () => {
    renderPanel({ items: [] });
    expect(screen.getByTestId("inbox-updates-empty").textContent).toContain("caught up");
  });

  it("marks an update read from its row action", () => {
    const onMarkRead = vi.fn();
    renderPanel({ onMarkRead });
    expect(screen.getByText("Deploy service")).toBeTruthy();
    fireEvent.click(screen.getByTestId("inbox-update-mark-read"));
    expect(onMarkRead).toHaveBeenCalledWith([ITEM]);
  });

  it("names the agent that finished when it is known", () => {
    renderPanel({ items: [{ ...ITEM, agent_name: "Claude" }] });
    expect(screen.getByTestId("inbox-row-text").textContent).toContain("Claude finished · ");
  });

  it("disables row actions while a read is pending", () => {
    renderPanel({ actionPending: true });
    expect((screen.getByTestId("inbox-update-actions") as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByTestId("inbox-update-mark-read") as HTMLButtonElement).disabled).toBe(true);
  });
});
