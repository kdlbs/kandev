import { cleanup, fireEvent, render } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import type { AppState } from "@/lib/state/store";
import { StateProvider } from "@/components/state-provider";
import { ActivityDisclosures } from "./activity-disclosure";
import { TurnGroupMessage } from "./turn-group-message";

const ACTIVITY_TOGGLE_TEST_ID = "activity-toggle";
const EXECUTE_EXIT_CODE_TEST_ID = "tool-execute-exit-code";
const WORKING_LABEL = "Working...";
const LATEST_SUMMARY =
  "Summary 10: current reasoning remains available while retained terminal records finish.";
const PAIRED_COMMAND = "pnpm test";
const NATIVE_SESSION_PREFIX = '"native-session":';

afterEach(cleanup);

function toolExecute(id: string, command: string): Message {
  return {
    id,
    session_id: toSessionId("s1"),
    task_id: toTaskId("t1"),
    author_type: "agent",
    content: command,
    type: "tool_execute",
    turn_id: "turn-1",
    created_at: "2026-05-30T10:00:00Z",
    metadata: {
      status: "complete",
      normalized: { shell_exec: { command, output: { exit_code: 0 } } },
    },
  };
}

function thinkingMessage(id: string, text: string): Message {
  return {
    ...toolExecute(id, text),
    type: "thinking",
    metadata: { thinking: text },
  };
}

function renderGroup(
  messages: Message[],
  { isTranscriptTailGroup = false, isTurnActive = false } = {},
) {
  return render(
    <ActivityDisclosures sessionId="s1" messages={messages}>
      <TurnGroupMessage
        group={{
          type: "turn_group",
          id: `turn-group-${messages[0]?.id ?? "empty"}`,
          turnId: "turn-1",
          messages,
        }}
        sessionId="s1"
        permissionsByToolCallId={new Map()}
        isTranscriptTailGroup={isTranscriptTailGroup}
        isTurnActive={isTurnActive}
      />
    </ActivityDisclosures>,
  );
}

it.each([
  { terminalLabel: "a successful terminal exit", terminalOutput: { exit_code: 0 } },
  { terminalLabel: "no terminal exit", terminalOutput: {} },
])("shows the paired failing exit on first expansion with $terminalLabel", ({ terminalOutput }) => {
  const execution = {
    ...toolExecute("execution-error", PAIRED_COMMAND),
    metadata: {
      tool_call_id: `${NATIVE_SESSION_PREFIX}exec-9`,
      status: "error",
      result: "Execution setup failed",
      normalized: { shell_exec: { command: PAIRED_COMMAND, output: { exit_code: 17 } } },
    },
  };
  const terminal = {
    ...toolExecute("terminal-success", PAIRED_COMMAND),
    metadata: {
      tool_call_id: `${NATIVE_SESSION_PREFIX}terminal:exec-9`,
      status: "complete",
      normalized: { shell_exec: { command: PAIRED_COMMAND, output: terminalOutput } },
    },
  };
  const view = renderGroup([execution, terminal]);

  fireEvent.click(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID));

  const visibleCodes = view
    .getAllByTestId(EXECUTE_EXIT_CODE_TEST_ID)
    .filter((element) => !element.closest("details:not([open])"))
    .map((element) => element.textContent);
  expect(visibleCodes).toEqual(["Exit code 17"]);
  const details = view.getByTestId("tool-execute-paired-details") as HTMLDetailsElement;
  expect(details.open).toBe(false);
  expect(details.textContent).toContain("Execution setup failed");
});

it("shows an identical paired failure exit once without empty technical details", () => {
  const execution = {
    ...toolExecute("execution-error", PAIRED_COMMAND),
    metadata: {
      tool_call_id: `${NATIVE_SESSION_PREFIX}exec-9`,
      status: "error",
      normalized: { shell_exec: { command: PAIRED_COMMAND, output: { exit_code: 17 } } },
    },
  };
  const terminal = {
    ...toolExecute("terminal-error", PAIRED_COMMAND),
    metadata: {
      tool_call_id: `${NATIVE_SESSION_PREFIX}terminal:exec-9`,
      status: "error",
      normalized: { shell_exec: { command: PAIRED_COMMAND, output: { exit_code: 17 } } },
    },
  };
  const view = renderGroup([execution, terminal]);

  fireEvent.click(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID));

  expect
    .soft(view.getAllByTestId(EXECUTE_EXIT_CODE_TEST_ID).map((element) => element.textContent))
    .toEqual(["Exit code 17"]);
  expect.soft(view.queryByTestId("tool-execute-paired-details")).toBeNull();
});

it("keeps the newest distinct Thinking summary in both header states", () => {
  const summaries = Array.from({ length: 10 }, (_, index) =>
    thinkingMessage(
      `thinking-${index + 1}`,
      index === 9 ? LATEST_SUMMARY : `Summary ${index + 1}: current reasoning`,
    ),
  );
  const view = renderGroup([toolExecute("tool-before-thinking", PAIRED_COMMAND), ...summaries], {
    isTranscriptTailGroup: true,
    isTurnActive: true,
  });
  const header = view.getByTestId(ACTIVITY_TOGGLE_TEST_ID);
  const currentSummary = () => header.querySelector<HTMLElement>("[title]");

  expect(header.getAttribute("aria-expanded")).toBe("false");
  expect(currentSummary()?.textContent).toBe(LATEST_SUMMARY);
  expect(currentSummary()?.getAttribute("title")).toBe(LATEST_SUMMARY);
  expect(view.getByTestId("activity-live-status").textContent).toBe(WORKING_LABEL);
  const spinner = header.querySelector<HTMLElement>(".spinner-grid");
  expect(spinner).not.toBeNull();
  expect(spinner!.compareDocumentPosition(currentSummary()!) & 4).toBe(4);

  fireEvent.click(header);

  expect(header.getAttribute("aria-expanded")).toBe("true");
  expect(currentSummary()?.textContent).toBe(LATEST_SUMMARY);
});

it("keeps appended reasoning text inside its Thinking message summary", () => {
  const message =
    "Current reasoning summary\nAdditional token chunks remain in the expanded message.";
  const view = renderGroup(
    [
      toolExecute("tool-before-thinking", PAIRED_COMMAND),
      thinkingMessage("thinking-streamed", message),
    ],
    { isTranscriptTailGroup: true, isTurnActive: true },
  );

  expect(view.getByTestId("activity-description").textContent).toBe("Current reasoning summary");
});

it("shows a safe command without exposing arbitrary shell arguments", () => {
  for (const [command, label] of [
    ["pnpm run typecheck", "pnpm run typecheck"],
    ["curl --header secret", "curl"],
    ["pnpm test\necho secret", "pnpm"],
  ]) {
    const call = toolExecute("current", command);
    const view = renderGroup([{ ...call, metadata: { ...call.metadata, status: "running" } }], {
      isTranscriptTailGroup: true,
      isTurnActive: true,
    });
    const header = view.getByTestId(ACTIVITY_TOGGLE_TEST_ID);
    expect(header.querySelector("code")?.textContent).toBe(label);
    expect(header.outerHTML).not.toContain("secret");
    expect(header.getAttribute("aria-expanded")).toBe("false");
    view.unmount();
  }
});

// @covers AC-UI-COMPACT-ACTIVITY-004.1 AC-UI-COMPACT-ACTIVITY-004.5
it("shows Working and elapsed time between calls", () => {
  const startedAt = new Date(Date.now() - 65_000).toISOString();
  const initialState = {
    turns: {
      bySession: { s1: [{ id: "turn-1", session_id: "s1", started_at: startedAt }] },
      activeBySession: { s1: "turn-1" },
    },
  } as unknown as Partial<AppState>;
  const messages = [toolExecute("done", PAIRED_COMMAND)];
  const view = render(
    <StateProvider initialState={initialState}>
      <TurnGroupMessage
        group={{ type: "turn_group", id: "turn-group-done", turnId: "turn-1", messages }}
        sessionId="s1"
        permissionsByToolCallId={new Map()}
        isTranscriptTailGroup
        ownsLiveStatus
        isTurnActive
      />
    </StateProvider>,
  );

  expect(view.getByTestId("activity-description").textContent).toBe(WORKING_LABEL);
  expect(view.getByTestId("activity-operation-count").textContent).toBe("1");
  expect(view.queryByText(PAIRED_COMMAND)).toBeNull();
  const header = view.getByTestId(ACTIVITY_TOGGLE_TEST_ID);
  const liveStatus = view.getByTestId("activity-live-status");
  const description = view.getByTestId("activity-description");
  expect(header.getAttribute("aria-label")).toBe("Activity");
  expect(header.getAttribute("aria-describedby")).toBe(description.id);
  expect(header.contains(liveStatus)).toBe(false);
  expect(liveStatus.getAttribute("role")).toBe("status");
  expect(description.textContent).toBe(WORKING_LABEL);
  expect(liveStatus.textContent).toBe(WORKING_LABEL);
  const elapsed = view.getByRole("timer", { name: "duration" });
  expect(elapsed.textContent).toMatch(/^1m \ds$/);
  expect(elapsed.getAttribute("aria-hidden")).toBeNull();
  expect(elapsed.getAttribute("aria-live")).toBe("off");
  // The timer sits beside the toggle, in the same header row.
  expect(header.contains(elapsed)).toBe(false);
  expect(view.getByTestId("activity-header-row").contains(elapsed)).toBe(true);
  expect(
    description.compareDocumentPosition(elapsed) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  expect(view.getByRole("button", { name: "Activity" })).toBeTruthy();
});
