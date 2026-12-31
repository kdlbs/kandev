import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import type { AgentState, AgentView } from "@/lib/subagents/subagent-views";
import type { Message } from "@/lib/types/http";
import { AgentList } from "./agent-list";
import { agentRowMiddleText } from "./agent-row-text";

const SESSION_ID = "session-1";
const STARTED = "2026-12-30T10:00:00Z";
const NOW = "2026-12-30T10:01:12Z";
const STEP_1_TEST_ID = "agent-list-step-agent-1";

function agent(id = "agent-1", overrides: Partial<AgentView> = {}): AgentView {
  return {
    id,
    title: "Review auth changes",
    state: "running",
    startedAt: STARTED,
    hasDetails: true,
    depth: 0,
    ...overrides,
  };
}

function childMessage(id: string, parentId: string, overrides: Partial<Message> = {}): Message {
  return {
    id,
    session_id: SESSION_ID as Message["session_id"],
    task_id: "task-1" as Message["task_id"],
    author_type: "agent",
    type: "tool_read",
    content: "Read auth.go",
    created_at: STARTED,
    metadata: {
      parent_tool_call_id: parentId,
      normalized: { read_file: { file_path: "auth.go" } },
    } as Message["metadata"],
    ...overrides,
  };
}

function renderList(
  agents: AgentView[],
  options: {
    touchTargets?: boolean;
    onOpen?: (agent: AgentView) => void;
    messages?: Message[];
    testId?: string;
  } = {},
) {
  const initialMessages = options.messages ?? [];
  return render(
    <StateProvider
      initialState={{
        ...defaultState,
        messages: {
          ...defaultState.messages,
          bySession: { [SESSION_ID]: initialMessages },
        },
      }}
    >
      <AgentList
        sessionId={SESSION_ID}
        agents={agents}
        touchTargets={options.touchTargets}
        onOpen={options.onOpen ?? vi.fn()}
        testId={options.testId}
      />
    </StateProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("AgentList rows", () => {
  it("renders state, title, latest store step, duration and chevron in one button row", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(NOW));
    const onOpen = vi.fn();
    renderList([agent()], {
      onOpen,
      messages: [
        childMessage("older", "agent-1", {
          type: "tool_search",
          metadata: {
            parent_tool_call_id: "agent-1",
            normalized: { code_search: { query: "older" } },
          } as Message["metadata"],
        }),
        childMessage("latest", "agent-1"),
        childMessage("other-agent", "agent-2"),
      ],
    });

    const list = screen.getByTestId("agent-list");
    const row = screen.getByTestId("agent-list-item-agent-1");
    expect(list.contains(row)).toBe(true);
    const button = screen.getByRole("button", { name: /Review auth changes/ });
    expect(button.className).toContain("min-h-8");
    expect(button.className).toContain("w-full");
    expect(button.className).toContain("rounded-md");
    expect(button.className).toContain("text-left");
    expect(button.className).toContain("hover:bg-muted");
    expect(screen.getByRole("status", { name: "Running" })).toBeTruthy();
    const title = screen.getByTestId("agent-list-title-agent-1");
    expect(title.textContent).toBe("Review auth changes");
    expect(title.className).toContain("max-w-[60%]");
    expect(title.className).toContain("truncate");
    const step = screen.getByTestId(STEP_1_TEST_ID);
    expect(step.textContent).toBe("Reading file auth.go");
    expect(step.className).toContain("flex-1");
    expect(step.className).toContain("truncate");
    expect(screen.getByTestId("agent-list-duration-agent-1").textContent).toBe("1m 12s");
  });

  it("orders row content left to right and opens on click", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(NOW));
    const onOpen = vi.fn();
    renderList([agent()], {
      onOpen,
      messages: [childMessage("latest", "agent-1")],
    });
    const order = [
      screen.getByRole("status"),
      screen.getByTestId("agent-list-title-agent-1"),
      screen.getByTestId(STEP_1_TEST_ID),
      screen.getByTestId("agent-list-duration-agent-1"),
      screen.getByTestId("agent-list-chevron-agent-1"),
    ];
    for (let index = 0; index < order.length - 1; index++) {
      expect(
        order[index]!.compareDocumentPosition(order[index + 1]!) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
    fireEvent.click(screen.getByRole("button", { name: /Review auth changes/ }));
    expect(onOpen).toHaveBeenCalledWith(expect.objectContaining({ id: "agent-1" }));
  });

  it("uses touch heights and visible chevrons on touch targets", () => {
    renderList([agent()], { touchTargets: true, messages: [childMessage("m", "agent-1")] });
    const button = screen.getByRole("button", { name: /Review auth changes/ });
    expect(button.className).toContain("min-h-11");
    expect(screen.getByTestId("agent-list-chevron-agent-1").className).toContain("opacity-70");
  });
});

describe("AgentList middle text and layout", () => {
  it("shows the middle text rules for every state", () => {
    const states: Array<[AgentState, string, Partial<AgentView>]> = [
      ["waiting", "Waiting for you", {}],
      ["completed", "All checks passed", { resultPreview: "\n All checks passed \nmore" }],
      [
        "failed",
        "Failed: Permission denied",
        { resultPreview: "Permission denied", finishedAt: STARTED },
      ],
      ["failed", "Failed", { finishedAt: STARTED }],
      ["stopped", "Stopped", {}],
      ["started", "Started", {}],
      ["unknown", "Unknown", {}],
    ];
    for (const [state, expected, overrides] of states) {
      renderList([agent(`agent-${state}`, { state, ...overrides })]);
      expect(screen.getByTestId(`agent-list-step-agent-${state}`).textContent).toBe(expected);
      cleanup();
    }
  });

  it("shortens the title rather than the waiting status", () => {
    renderList([agent("agent-1", { state: "waiting" })]);
    expect(screen.getByTestId(STEP_1_TEST_ID).className).toContain("shrink-0");
    expect(screen.getByTestId("agent-list-title-agent-1").className).not.toContain("shrink-0");
  });

  it("omits the middle step when no child message is loaded", () => {
    renderList([agent()]);
    expect(screen.queryByTestId(STEP_1_TEST_ID)).toBeNull();
  });

  it("does not show a step from a non-tool child message", () => {
    renderList([agent()], {
      messages: [
        childMessage("text", "agent-1", {
          type: "message",
          content: "I am still working on it",
        }),
      ],
    });
    expect(screen.queryByTestId(STEP_1_TEST_ID)).toBeNull();
  });

  it("renders a plain div with the same row layout when there is nothing to open", () => {
    const onOpen = vi.fn();
    renderList([agent("plain", { hasDetails: false })], { onOpen, touchTargets: true });
    const row = screen.getByTestId("agent-list-item-plain");
    const plain = screen.getByTestId("agent-list-row-plain");
    expect(plain.tagName).toBe("DIV");
    expect(plain.className).toContain("min-h-11");
    expect(plain.className).not.toContain("hover:bg-muted");
    expect(row.querySelector("button")).toBeNull();
    expect(screen.queryByTestId("agent-list-chevron-plain")).toBeNull();
    fireEvent.click(plain);
    expect(onOpen).not.toHaveBeenCalled();
  });
});

describe("AgentList structure and timing", () => {
  it("indents nested agents by 16px per depth level and caps at three levels", () => {
    renderList([
      agent("root", { depth: 0 }),
      agent("child", { depth: 1 }),
      agent("grandchild", { depth: 2 }),
      agent("deep", { depth: 5 }),
    ]);
    expect(screen.getByTestId("agent-list-item-root").style.paddingLeft).toBe("0px");
    expect(screen.getByTestId("agent-list-item-child").style.paddingLeft).toBe("16px");
    expect(screen.getByTestId("agent-list-item-grandchild").style.paddingLeft).toBe("32px");
    expect(screen.getByTestId("agent-list-item-deep").style.paddingLeft).toBe("48px");
  });

  it("uses one shared clock for all running rows and none when nothing runs", () => {
    vi.useFakeTimers();
    const setIntervalSpy = vi.spyOn(globalThis, "setInterval");
    renderList([
      agent("a", { id: "a" }),
      agent("b", { id: "b", startedAt: "2026-12-30T10:00:10Z" }),
    ]);
    expect(setIntervalSpy).toHaveBeenCalledTimes(1);
    expect(setIntervalSpy).toHaveBeenCalledWith(expect.any(Function), 1000);
  });

  it("keeps counting while the only live agent waits for the user", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(NOW));
    renderList([agent("agent-1", { state: "waiting" })]);
    const duration = screen.getByTestId("agent-list-duration-agent-1");
    expect(duration.textContent).toBe("1m 12s");
    act(() => vi.advanceTimersByTime(3000));
    expect(duration.textContent).toBe("1m 15s");
  });

  it("does not start a timer when no agent is running", () => {
    vi.useFakeTimers();
    const setIntervalSpy = vi.spyOn(globalThis, "setInterval");
    renderList([agent("done", { state: "completed" }), agent("done-2", { state: "failed" })]);
    expect(setIntervalSpy).not.toHaveBeenCalled();
  });

  it("supports a custom test id and renders rows in the given order", () => {
    renderList([agent("first", { title: "First" }), agent("second", { title: "Second" })], {
      testId: "custom-list",
    });
    const list = screen.getByTestId("custom-list");
    const titles = within(list)
      .getAllByTestId(/agent-list-title-/)
      .map((element) => element.textContent);
    expect(titles).toEqual(["First", "Second"]);
  });
});

describe("agentRowMiddleText", () => {
  it("formats middle text with a supplied translator", async () => {
    const translate = (key: string) =>
      ({
        "task:workflowUsage.waitingForYou": "Waiting for you",
        "task:failed": "Failed",
        "task:recoveryTurnStopped": "Stopped",
        "task:started": "Started",
        "task:unknown": "Unknown",
      })[key] ?? key;
    expect(agentRowMiddleText("running", "Reading auth.go", "", translate as never)).toBe(
      "Reading auth.go",
    );
    expect(agentRowMiddleText("running", null, "", translate as never)).toBe("");
    expect(agentRowMiddleText("failed", null, "boom", translate as never)).toBe("Failed: boom");
  });
});
