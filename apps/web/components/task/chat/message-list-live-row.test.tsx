import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import type { RenderItem, TurnGroup } from "@/hooks/use-processed-messages";
import type { AppState } from "@/lib/state/store";
import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type Message,
  type TaskSessionState,
} from "@/lib/types/http";
import { NativeMessageList } from "./message-list-native";

const SESSION = "session-1";
const TURN = "turn-1";
const HEADER = "activity-toggle";
const START = Date.parse("2026-12-25T12:00:00Z");
const NO_MESSAGES = new Map();

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(START + 44_000);
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

function message(id: string, type: Message["type"], status?: string): Message {
  return {
    id,
    session_id: toSessionId(SESSION),
    task_id: toTaskId("task-1"),
    author_type: "agent",
    content: id,
    type,
    turn_id: TURN,
    created_at: new Date(START).toISOString(),
    metadata: status ? { status, normalized: { shell_exec: { command: "pnpm test" } } } : {},
  };
}

function localGroup(id: string, running: boolean): TurnGroup {
  const call = message(id, "tool_execute", running ? "running" : "complete");
  return { type: "turn_group", id: `turn-group-${id}`, turnId: TURN, messages: [call] };
}

function projectedGroup(id: string, running: boolean): TurnGroup {
  return {
    type: "turn_group",
    id: `turn-group-${id}`,
    turnId: TURN,
    messages: [],
    projected: {
      type: "activity_group",
      id: `turn-group-${id}`,
      turn_id: TURN,
      count: 1,
      tool_count: 1,
      running,
      failed: false,
      cancelled: false,
      fold_eligible: !running,
      latest_action: "tool_execute",
      last_id: id,
      epoch: "1",
      revision: "1",
    },
  };
}

function prose(id: string): RenderItem {
  return { type: "message", message: message(id, "message") };
}

const initialState = {
  turns: {
    bySession: {
      [SESSION]: [
        {
          id: TURN,
          session_id: SESSION,
          task_id: "task-1",
          started_at: new Date(START).toISOString(),
          created_at: new Date(START).toISOString(),
          updated_at: new Date(START).toISOString(),
        },
      ],
    },
    activeBySession: { [SESSION]: TURN },
  },
} as unknown as Partial<AppState>;

function chat(items: RenderItem[], sessionState: TaskSessionState = "RUNNING") {
  return (
    <StateProvider initialState={initialState}>
      <NativeMessageList
        items={items}
        messages={items.flatMap((item) => {
          if (item.type === "message") return [item.message];
          return item.type === "turn_group" ? item.messages : [];
        })}
        permissionsByToolCallId={NO_MESSAGES}
        childrenByParentToolCallId={NO_MESSAGES}
        sessionId={SESSION}
        messagesLoading={false}
        isWorking={sessionState === "RUNNING"}
        sessionState={sessionState}
      />
    </StateProvider>
  );
}

const footerRows = () =>
  screen
    .queryAllByRole("status", { name: "Working..." })
    .filter((element) => element.getAttribute("data-testid") !== "activity-live-status");
const liveRows = () => [...footerRows(), ...screen.queryAllByTestId("activity-active-indicator")];

// @covers AC-UI-COMPACT-ACTIVITY-003.3 AC-UI-COMPACT-ACTIVITY-004.1 AC-UI-COMPACT-ACTIVITY-004.5
it.each([
  ["local", localGroup],
  ["projected", projectedGroup],
])("keeps one live row through tool transitions in a %s group", (_kind, group) => {
  const view = render(chat([prose("intro"), group("a", true)]));
  const header = screen.getByTestId(HEADER);
  expect(liveRows()).toHaveLength(1);
  expect(footerRows()).toHaveLength(0);
  expect(header.parentElement?.textContent).toContain("44s");

  act(() => vi.advanceTimersByTime(1000));
  view.rerender(chat([prose("intro"), group("a", false)]));
  expect(screen.getByTestId(HEADER)).toBe(header);
  expect(liveRows()).toHaveLength(1);
  expect(footerRows()).toHaveLength(0);
  expect(header.textContent).toContain("Working...");
  expect(header.parentElement?.textContent).toContain("45s");

  act(() => vi.advanceTimersByTime(1000));
  view.rerender(chat([prose("intro"), group("a", true)]));
  expect(screen.getByTestId(HEADER)).toBe(header);
  expect(liveRows()).toHaveLength(1);
  expect(header.textContent).not.toContain("Working...");
  expect(header.parentElement?.textContent).toContain("46s");

  view.rerender(chat([prose("intro"), group("a", false)], "WAITING_FOR_INPUT"));
  expect(liveRows()).toHaveLength(0);
});

// @covers AC-UI-COMPACT-ACTIVITY-003.3
it.each([
  ["local", localGroup],
  ["projected", projectedGroup],
])("hands the live row over at transcript boundaries with %s groups", (_kind, group) => {
  const view = render(chat([prose("intro")]));
  expect(footerRows()).toHaveLength(1);

  view.rerender(chat([prose("intro"), group("a", false)]));
  expect(liveRows()).toHaveLength(1);
  expect(footerRows()).toHaveLength(0);

  view.rerender(chat([prose("intro"), group("a", false), prose("update")]));
  expect(liveRows()).toHaveLength(1);
  expect(footerRows()[0].textContent).toContain("44s");

  view.rerender(chat([prose("intro"), group("a", false), prose("update"), group("b", true)]));
  expect(liveRows()).toHaveLength(1);
  expect(footerRows()).toHaveLength(0);
  expect(screen.getAllByTestId(HEADER)[1].parentElement?.textContent).toContain("44s");
});

it.each([
  ["local", localGroup],
  ["projected", projectedGroup],
])(
  "keeps a running %s foreground group as the sole live row before newer prose",
  (_kind, group) => {
    render(chat([prose("before"), group("running", true), prose("after")]));

    const header = screen.getByTestId(HEADER);
    expect(header.querySelector('[data-testid="activity-active-indicator"]')).not.toBeNull();
    expect(liveRows()).toHaveLength(1);
    expect(footerRows()).toHaveLength(0);
    expect(header.parentElement?.textContent).toContain("44s");
  },
);
