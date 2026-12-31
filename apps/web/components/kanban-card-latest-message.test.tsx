import { act, cleanup, render, screen, within } from "@testing-library/react";
import type { StoreApi } from "zustand";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { KanbanCardPreview } from "./kanban-card-preview";
import { KanbanCardShell } from "./kanban-card-content";
import type { Task } from "./kanban-card";
import { StateProvider, useAppStoreApi } from "./state-provider";
import { ToastProvider } from "./toast-provider";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { defaultState } from "@/lib/state/default-state";
import type { AppState } from "@/lib/state/store";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";

const NOW = new Date("2026-12-30T12:00:00Z");
const PREVIEW = "The tests pass. Should I open the pull request?";
const DESCRIPTION = "Task description";
const STRIP = "task-card-latest-message";
const STATUS = "task-card-latest-message-status";
const CARD = "task-card-task-1";

const SUMMARY: TaskStatusSummary = {
  revision: 1,
  updated_at: "2026-12-30T11:55:00Z",
  latest_message: {
    session_id: "session-1",
    message_id: "message-1",
    created_at: "2026-12-30T11:55:00Z",
    preview: PREVIEW,
  },
};

const TASK: Task = {
  id: "task-1",
  title: "Fix the bug",
  description: DESCRIPTION,
  workflowStepId: "step-1",
  state: "REVIEW",
  primarySessionId: "session-1",
  primarySessionState: "WAITING_FOR_INPUT",
  statusSummary: SUMMARY,
};

/** The card's markup without the ids that differ between two renders. */
function cardMarkup(): string {
  return screen.getByTestId(CARD).outerHTML.replace(/ id="[^"]*"/g, "");
}

function StoreCapture({ holder }: { holder: { current: StoreApi<AppState> | null } }) {
  holder.current = useAppStoreApi();
  return null;
}

function renderCard(
  task: Task,
  { enabled = true, isMultiSelectMode = false, dragCopy = false } = {},
): StoreApi<AppState> {
  const holder: { current: StoreApi<AppState> | null } = { current: null };
  const card = dragCopy ? (
    <KanbanCardPreview task={task} />
  ) : (
    <KanbanCardShell
      task={task}
      attributes={{} as never}
      listeners={undefined}
      setNodeRef={() => {}}
      transform={null}
      isDragging={false}
      isPreviewed={false}
      isMultiSelectMode={isMultiSelectMode}
      onClick={() => {}}
      onCheckboxClick={() => {}}
      menuEntries={[]}
    />
  );
  render(
    <ToastProvider>
      <StateProvider
        initialState={{ features: { ...defaultState.features, cardLatestMessage: enabled } }}
      >
        <StoreCapture holder={holder} />
        <TooltipProvider>{card}</TooltipProvider>
      </StateProvider>
    </ToastProvider>,
  );
  if (!holder.current) throw new Error("store was not captured");
  return holder.current;
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(NOW);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("latest message on a task card", () => {
  // @covers AC-TASKS-CARD-LATEST-MESSAGE-001.2
  it("shows the message, its age and whose move it is", () => {
    renderCard(TASK);

    const strip = within(screen.getByTestId(CARD)).getByTestId(STRIP);
    expect(strip.textContent).toContain(PREVIEW);
    expect(screen.getByTestId(STATUS).textContent).toBe("Waiting for you");
    expect(within(strip).getByText("5m")).toBeTruthy();
    expect(within(strip).getByText("5 minutes ago")).toBeTruthy();
  });

  it("takes the place of the description", () => {
    renderCard(TASK);
    expect(screen.queryByText(DESCRIPTION)).toBeNull();
  });

  it("keeps the age current without a new message", () => {
    renderCard(TASK);
    act(() => {
      vi.advanceTimersByTime(120_000);
    });
    expect(screen.getByText("7m")).toBeTruthy();
  });

  it.each([
    ["now", "2026-12-30T11:59:10Z"],
    // The clock of the server can be ahead of the browser.
    ["now", "2026-12-30T12:00:30Z"],
    ["1m", "2026-12-30T11:59:00Z"],
    ["3h", "2026-12-30T09:00:00Z"],
  ])("shows %s for a message from %s", (age, createdAt) => {
    const latest_message = { ...SUMMARY.latest_message!, created_at: createdAt };
    renderCard({ ...TASK, statusSummary: { ...SUMMARY, latest_message } });
    expect(screen.getByRole("time").firstChild?.textContent).toBe(age);
  });

  it.each(["", "yesterday", "2026-02-30T10:00:00Z", "2026-12-30 12:00"])(
    "shows no age for the malformed time %j",
    (created_at) => {
      const latest_message = { ...SUMMARY.latest_message!, created_at };
      renderCard({ ...TASK, statusSummary: { ...SUMMARY, latest_message } });
      expect(screen.getByTestId(STRIP)).toBeTruthy();
      expect(screen.queryByRole("time")).toBeNull();
    },
  );

  // @covers AC-TASKS-CARD-LATEST-MESSAGE-001.1
  it("leaves the card as it is while the toggle is off", () => {
    renderCard(TASK, { enabled: false });
    const withMessage = cardMarkup();
    cleanup();
    renderCard({ ...TASK, statusSummary: { ...SUMMARY, latest_message: null } });

    expect(screen.queryByTestId(STRIP)).toBeNull();
    expect(screen.getByText(DESCRIPTION)).toBeTruthy();
    expect(cardMarkup()).toBe(withMessage);
  });

  // @covers AC-TASKS-CARD-LATEST-MESSAGE-001.8
  it("shows the strip in multi-select mode and on the drag copy", () => {
    renderCard(TASK, { isMultiSelectMode: true });
    expect(screen.getByTestId(STRIP)).toBeTruthy();
    cleanup();
    renderCard(TASK, { dragCopy: true });
    expect(screen.getByTestId(STRIP)).toBeTruthy();
    expect(screen.queryByText(DESCRIPTION)).toBeNull();
  });

  // @covers AC-TASKS-CARD-LATEST-MESSAGE-001.7
  it("reads as failed until the error is acknowledged", () => {
    const error = {
      session_id: "session-1",
      stamp: "error-1",
      occurred_at: "2026-12-30T11:56:00Z",
      preview: "Agent stopped",
    };
    const store = renderCard({ ...TASK, statusSummary: { ...SUMMARY, active_error: error } });
    expect(screen.getByTestId(STATUS).textContent).toBe("Failed");

    act(() => {
      store.setState((state) => ({
        ...state,
        dismissedAgentErrors: { "session-1": "error-1" },
      }));
    });
    expect(screen.getByTestId(STATUS).textContent).toBe("Waiting for you");
  });
});
