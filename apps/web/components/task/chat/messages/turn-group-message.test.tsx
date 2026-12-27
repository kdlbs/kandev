import { cleanup, fireEvent, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import { ActivityDisclosures } from "./activity-disclosure";
import { TurnGroupMessage, TurnGroupContent } from "./turn-group-message";

const ACTIVITY_TOGGLE_TEST_ID = "activity-toggle";
const ACTIVITY_COMMAND_TEST_ID = "activity-command";
const EXECUTE_EXIT_CODE_TEST_ID = "tool-execute-exit-code";
const ONE_TOOL_CALL_LABEL = "Ran 1 command";
const EXIT_CODE_SEVEN = "7";
const ARIA_EXPANDED_ATTRIBUTE = "aria-expanded";
const PAIRED_COMMAND = "pnpm test";
const NATIVE_SESSION_PREFIX = '"native-session":';

afterEach(cleanup);

function toolExecute(
  id: string,
  output: Record<string, unknown> = {},
  command = "gh pr checks",
): Message {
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
      normalized: {
        shell_exec: {
          command,
          output: { exit_code: 0, ...output },
        },
      },
    },
  };
}

function cancelledToolExecute(id: string): Message {
  const message = toolExecute(id);
  return {
    ...message,
    metadata: {
      ...message.metadata,
      status: "cancelled",
      normalized: {
        shell_exec: {
          command: "cancelled-command",
          output: { has_output: true, stdout_bytes: 16, stderr_bytes: 0 },
        },
      },
    },
  };
}

function staleCodexSubagent(): Message {
  return {
    id: "codex-subagent",
    session_id: toSessionId("s1"),
    task_id: toTaskId("t1"),
    author_type: "agent",
    content: "ten_second_probe",
    type: "tool_call",
    turn_id: "turn-codex",
    created_at: "2026-07-23T12:00:00Z",
    metadata: {
      status: "in_progress",
      tool_call_id: "codex-subagent-tool",
      normalized: {
        kind: "subagent_task",
        subagent_task: {
          description: "ten_second_probe",
          subagent_type: "subagent",
          status: "started",
          child_session_id: "child-session",
        },
      },
    },
  };
}

function renderCodexSubagentGroup(isTurnActive: boolean): string {
  return renderToStaticMarkup(
    <TurnGroupMessage
      group={{
        type: "turn_group",
        id: "turn-group-codex",
        turnId: "turn-codex",
        messages: [staleCodexSubagent()],
      }}
      sessionId="s1"
      permissionsByToolCallId={new Map()}
      isTranscriptTailGroup
      isTurnActive={isTurnActive}
    />,
  );
}

describe("TurnGroupMessage repeated tool compaction", () => {
  it("summarizes the middle of a long run of identical terminal commands", () => {
    const messages = Array.from({ length: 6 }, (_, i) => toolExecute(`tool-${i + 1}`));

    const html = renderToStaticMarkup(
      <TurnGroupContent
        group={{
          type: "turn_group",
          id: "turn-group-tool-1",
          turnId: "turn-1",
          messages,
        }}
        sessionId="s1"
        permissionsByToolCallId={new Map()}
        isTurnActive
      />,
    );

    expect(html).toContain('data-testid="repeated-tool-summary"');
    expect(html).toContain("4 repeated identical terminal commands hidden");
  });

  it("does not summarize commands when only their output bodies distinguish them", () => {
    const messages = Array.from({ length: 6 }, (_, i) =>
      toolExecute(`tool-${i + 1}`, { has_output: true, stdout_bytes: 8, stderr_bytes: 0 }),
    );

    const html = renderToStaticMarkup(
      <TurnGroupContent
        group={{
          type: "turn_group",
          id: "turn-group-output-tool-1",
          turnId: "turn-1",
          messages,
        }}
        sessionId="s1"
        permissionsByToolCallId={new Map()}
        isTurnActive
      />,
    );

    expect(html).not.toContain('data-testid="repeated-tool-summary"');
  });

  it("treats a cancelled tool as terminal", () => {
    const html = renderToStaticMarkup(
      <TurnGroupMessage
        group={{
          type: "turn_group",
          id: "turn-group-cancelled",
          turnId: "turn-1",
          messages: [cancelledToolExecute("tool-cancelled")],
        }}
        sessionId="s1"
        permissionsByToolCallId={new Map()}
      />,
    );

    expect(html).not.toContain('aria-label="Loading"');
  });
});

it("renders a verified execution pair once and exposes its retained exit code", () => {
  const execution = {
    ...toolExecute("execution", {}, PAIRED_COMMAND),
    metadata: {
      tool_call_id: `${NATIVE_SESSION_PREFIX}exec-7`,
      status: "complete",
      normalized: { shell_exec: { command: PAIRED_COMMAND, output: { exit_code: 0 } } },
    },
  };
  const terminal = {
    ...toolExecute("terminal", { exit_code: 7 }, PAIRED_COMMAND),
    metadata: {
      tool_call_id: `${NATIVE_SESSION_PREFIX}terminal:exec-7`,
      status: "complete",
      normalized: { shell_exec: { command: PAIRED_COMMAND, output: { exit_code: 7 } } },
    },
  };
  const view = render(
    <ActivityDisclosures sessionId="s1" messages={[execution, terminal]}>
      <TurnGroupMessage
        group={{
          type: "turn_group",
          id: "turn-group-execution",
          turnId: "turn-1",
          messages: [execution, terminal],
        }}
        sessionId="s1"
        permissionsByToolCallId={new Map()}
      />
    </ActivityDisclosures>,
  );

  expect(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID).textContent).toContain(ONE_TOOL_CALL_LABEL);
  fireEvent.click(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID));

  expect(view.container.querySelectorAll("[data-activity-entry]")).toHaveLength(1);
  expect(view.getByTestId("tool-execute-command").textContent).toBe(PAIRED_COMMAND);
  expect(view.getByTestId(EXECUTE_EXIT_CODE_TEST_ID).textContent).toContain(EXIT_CODE_SEVEN);
});

it("keeps paired execution failures visible beside terminal-owned output", () => {
  const execution = {
    ...toolExecute("execution-error", {}, PAIRED_COMMAND),
    metadata: {
      tool_call_id: `${NATIVE_SESSION_PREFIX}exec-8`,
      status: "error",
      result: "Execution setup failed",
      normalized: { shell_exec: { command: PAIRED_COMMAND, output: { exit_code: 0 } } },
    },
  };
  const terminal = {
    ...toolExecute("terminal-success", {}, PAIRED_COMMAND),
    metadata: {
      tool_call_id: `${NATIVE_SESSION_PREFIX}terminal:exec-8`,
      status: "complete",
      normalized: { shell_exec: { command: PAIRED_COMMAND, output: { exit_code: 0 } } },
    },
  };
  const messages = [execution, terminal];
  const view = render(
    <ActivityDisclosures sessionId="s1" messages={messages}>
      <TurnGroupMessage
        group={{
          type: "turn_group",
          id: "turn-group-execution-error",
          turnId: "turn-1",
          messages,
        }}
        sessionId="s1"
        permissionsByToolCallId={new Map()}
      />
    </ActivityDisclosures>,
  );

  fireEvent.click(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID));

  expect(view.getByLabelText("Command failed")).toBeTruthy();
  expect(view.queryByLabelText("Command succeeded")).toBeNull();
  expect(view.getByTestId(EXECUTE_EXIT_CODE_TEST_ID).textContent).toContain("0");
  const details = view.getByTestId("tool-execute-paired-details") as HTMLDetailsElement;
  expect(details.open).toBe(false);
  fireEvent.click(details.querySelector("summary")!);
  expect(details.textContent).toContain("Execution setup failed");
});

it("preserves a manually closed failed command when its group remounts", () => {
  const messages = [
    toolExecute("successful", {}, "pnpm lint"),
    toolExecute("failed", { exit_code: 3 }, PAIRED_COMMAND),
  ];
  const view = render(
    <ActivityDisclosures sessionId="s1" messages={messages}>
      <TurnGroupMessage
        group={{
          type: "turn_group",
          id: "turn-group-failed-command-choice",
          turnId: "turn-1",
          messages,
        }}
        sessionId="s1"
        permissionsByToolCallId={new Map()}
      />
    </ActivityDisclosures>,
  );

  fireEvent.click(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID));
  const failedCommand = view.getAllByTestId(ACTIVITY_COMMAND_TEST_ID)[1];
  expect(failedCommand.getAttribute(ARIA_EXPANDED_ATTRIBUTE)).toBe("true");
  fireEvent.click(failedCommand);
  fireEvent.click(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID));
  fireEvent.click(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID));
  view.rerender(
    <ActivityDisclosures sessionId="s1" messages={[...messages]}>
      <TurnGroupMessage
        group={{
          type: "turn_group",
          id: "turn-group-failed-command-choice",
          turnId: "turn-1",
          messages: [...messages],
        }}
        sessionId="s1"
        permissionsByToolCallId={new Map()}
      />
    </ActivityDisclosures>,
  );

  expect(
    view.getAllByTestId(ACTIVITY_COMMAND_TEST_ID)[1].getAttribute(ARIA_EXPANDED_ATTRIBUTE),
  ).toBe("false");
});

it("opens failed command details on the first compact history expansion", () => {
  const successful = toolExecute("successful", {}, "pnpm lint");
  const failed = toolExecute("failed", { exit_code: 3 }, PAIRED_COMMAND);
  const messages = [successful, failed];
  const view = render(
    <ActivityDisclosures sessionId="s1" messages={messages}>
      <TurnGroupMessage
        group={{
          type: "turn_group",
          id: "turn-group-failed",
          turnId: "turn-1",
          messages,
        }}
        sessionId="s1"
        permissionsByToolCallId={new Map()}
      />
    </ActivityDisclosures>,
  );

  const header = view.getByTestId(ACTIVITY_TOGGLE_TEST_ID);
  expect(header.textContent).not.toContain("1 failed");
  expect(view.queryByTestId(EXECUTE_EXIT_CODE_TEST_ID)).toBeNull();
  fireEvent.click(header);
  expect(header.textContent).not.toContain("1 failed");

  expect(view.getByTestId(EXECUTE_EXIT_CODE_TEST_ID).textContent).toContain("3");
  const failedCommand = view.getAllByTestId(ACTIVITY_COMMAND_TEST_ID)[1];
  expect(failedCommand.getAttribute(ARIA_EXPANDED_ATTRIBUTE)).toBe("true");
  fireEvent.click(failedCommand);
  expect(
    view.getAllByTestId(ACTIVITY_COMMAND_TEST_ID)[1].getAttribute(ARIA_EXPANDED_ATTRIBUTE),
  ).toBe("false");
  expect(view.queryByTestId(EXECUTE_EXIT_CODE_TEST_ID)).toBeNull();
});

it("shows the newest thinking summary after completed calls without changing the count", () => {
  const completed = toolExecute("completed", {}, PAIRED_COMMAND);
  const thought: Message = {
    ...completed,
    id: "thought",
    type: "thinking",
    content: "The tests passed.\nI will inspect the generated report next.",
  };
  const view = render(
    <TurnGroupMessage
      group={{
        type: "turn_group",
        id: "turn-group-completed",
        turnId: "turn-1",
        messages: [completed, thought],
      }}
      sessionId="s1"
      permissionsByToolCallId={new Map()}
      isTranscriptTailGroup
      isTurnActive
    />,
  );

  expect(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID).textContent).toContain("The tests passed.");
  expect(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID).textContent).toContain("1");
  expect(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID).querySelector(".spinner-grid")).not.toBeNull();
});

it("summarizes completed calls without duplicating the Working status during a gap", () => {
  const view = render(
    <TurnGroupMessage
      group={{
        type: "turn_group",
        id: "turn-group-gap",
        turnId: "turn-1",
        messages: [toolExecute("completed", {}, PAIRED_COMMAND)],
      }}
      sessionId="s1"
      permissionsByToolCallId={new Map()}
      isTranscriptTailGroup
      isTurnActive
    />,
  );

  const header = view.getByTestId(ACTIVITY_TOGGLE_TEST_ID);
  expect(header.textContent).toContain(ONE_TOOL_CALL_LABEL);
  expect(header.textContent).toContain(PAIRED_COMMAND);
  expect(header.querySelector(".spinner-grid")).toBeNull();
});

it("uses the Thinking label when the latest summary has no meaningful text", () => {
  const completed = toolExecute("completed", {}, PAIRED_COMMAND);
  const thought: Message = { ...completed, id: "thought", type: "thinking", content: "**" };
  const view = render(
    <TurnGroupMessage
      group={{
        type: "turn_group",
        id: "turn-group-empty-thinking",
        turnId: "turn-1",
        messages: [completed, thought],
      }}
      sessionId="s1"
      permissionsByToolCallId={new Map()}
      isTranscriptTailGroup
      isTurnActive
    />,
  );

  expect(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID).textContent).toContain("Thinking");
});

it("settles a completed Thinking summary when a later transcript item exists", () => {
  const completed = toolExecute("completed-before-prose", {}, PAIRED_COMMAND);
  const thought: Message = {
    ...completed,
    id: "thought-before-prose",
    type: "thinking",
    content: "The tests passed.",
  };
  const view = render(
    <TurnGroupMessage
      group={{
        type: "turn_group",
        id: "turn-group-before-prose",
        turnId: "turn-1",
        messages: [completed, thought],
      }}
      sessionId="s1"
      permissionsByToolCallId={new Map()}
      isTranscriptTailGroup={false}
      isTurnActive
    />,
  );

  const header = view.getByTestId(ACTIVITY_TOGGLE_TEST_ID);
  expect(header.textContent).toContain(ONE_TOOL_CALL_LABEL);
  expect(header.textContent).not.toContain("The tests passed.");
  expect(header.querySelector(".spinner-grid")).toBeNull();
});

describe("TurnGroupMessage Codex subagent activity", () => {
  it("runs the group only while the stale lifecycle belongs to an active turn", () => {
    const activeHtml = renderCodexSubagentGroup(true);
    const settledHtml = renderCodexSubagentGroup(false);

    expect(activeHtml).toContain('aria-label="Loading"');
    expect(activeHtml).toContain("Working...");
    expect(settledHtml).not.toContain('aria-label="Loading"');
    expect(settledHtml).not.toContain("Working...");
  });
});

describe("TurnGroupMessage collapsed label", () => {
  function renderLabel(messageCount: number, isTurnActive = false): string {
    return renderToStaticMarkup(
      <TurnGroupMessage
        group={{
          type: "turn_group",
          id: "turn-group-tool-1",
          turnId: "turn-1",
          messages: Array.from({ length: messageCount }, (_, i) =>
            toolExecute(`tool-${i + 1}`, {}, `command-${i + 1}`),
          ),
        }}
        sessionId="s1"
        permissionsByToolCallId={new Map()}
        isTranscriptTailGroup
        isTurnActive={isTurnActive}
      />,
    );
  }

  it("pluralizes with the count it displays", () => {
    expect(renderLabel(2)).toContain("Ran 2 commands");
    const single = renderLabel(1);
    expect(single).toContain(ONE_TOOL_CALL_LABEL);
    expect(single).not.toContain("commands");
  });

  it("never mentions subagents, which are hoisted out of groups", () => {
    expect(renderLabel(3)).not.toContain("subagent");
  });

  it("keeps active tool history collapsed until inspected", () => {
    expect(renderLabel(2)).toContain(`${ARIA_EXPANDED_ATTRIBUTE}="false"`);
    expect(renderLabel(2, true)).toContain(`${ARIA_EXPANDED_ATTRIBUTE}="false"`);
  });
});

// @covers AC-UI-COMPACT-ACTIVITY-001.1 AC-UI-COMPACT-ACTIVITY-001.3
it("keeps the active title and manual history choice across streamed updates", () => {
  const call = {
    ...toolExecute("command"),
    metadata: {
      status: "running",
      normalized: { shell_exec: { command: "sensitive --flag", description: "Checking examples" } },
    },
  };
  const done = { ...toolExecute("second"), updated_at: "2026-05-30T10:28:57Z" };
  const renderRun = (messages: Message[], active: boolean) => (
    <TurnGroupMessage
      group={{ type: "turn_group", turnId: "turn-1", id: "turn-group-command", messages }}
      sessionId="s1"
      permissionsByToolCallId={new Map()}
      isTurnActive={active}
      isTranscriptTailGroup
    />
  );
  const view = render(renderRun([call], true));
  const header = view.getByTestId(ACTIVITY_TOGGLE_TEST_ID);
  expect(header.textContent).toContain("Checking examples");
  expect(view.container.textContent).not.toContain("sensitive");
  fireEvent.click(header);
  const command = view.getByTestId("tool-execute-command");
  command.tabIndex = 0;
  command.focus();
  view.rerender(renderRun([call, done], true));
  expect(document.activeElement === command).toBe(true);
  expect(view.getByTestId("tool-execute-command")).toBe(command);
  expect(header.textContent).not.toContain(" · ");
  expect(header.textContent).toContain("Checking examples");
  expect(view.getAllByTestId(ACTIVITY_COMMAND_TEST_ID)).toHaveLength(2);
  view.rerender(renderRun([toolExecute("command"), done], false));
  expect(header.getAttribute(ARIA_EXPANDED_ATTRIBUTE)).toBe("true");
  expect(header.textContent).toContain("Ran 2 commands · 28m 57s");
});

// @covers AC-UI-COMPACT-ACTIVITY-001.3
it("restores an inspected read across parent toggles without carrying it to a new session", () => {
  const contents = "guide contents";
  const read: Message = {
    ...toolExecute("read"),
    type: "tool_read",
    metadata: {
      status: "complete",
      normalized: {
        read_file: { file_path: "guide.md", output: { content: contents, line_count: 1 } },
      },
    },
  };
  const messages = [read];
  const transcript = (sessionId: string, nested = false) => (
    <ActivityDisclosures
      sessionId={sessionId}
      messages={nested ? [] : messages}
      nested={nested ? new Map([["parent", messages]]) : undefined}
    >
      <TurnGroupMessage
        group={{ type: "turn_group", turnId: "turn-1", id: "turn-group-read", messages }}
        sessionId={sessionId}
        permissionsByToolCallId={new Map()}
      />
    </ActivityDisclosures>
  );
  const view = render(transcript("first"));
  const toggle = () =>
    fireEvent.click(view.container.querySelector(`[data-testid="${ACTIVITY_TOGGLE_TEST_ID}"]`)!);
  toggle();
  fireEvent.click(view.container.querySelector("[data-activity-entry] button")!);
  expect(view.container.textContent).toContain(contents);
  toggle();
  expect(view.container.textContent).not.toContain(contents);
  view.rerender(transcript("first", true));
  toggle();
  expect(view.container.textContent).toContain(contents);
  view.rerender(transcript("second"));
  toggle();
  expect(view.container.textContent).not.toContain(contents);
});

it("keeps the inspected entry open through a prepend and a split", () => {
  const calls = ["a", "b", "c"].map((id) => toolExecute(id, {}, id));
  const older = toolExecute("older");
  const transcript = (groups: Message[][]) => (
    <ActivityDisclosures sessionId="s1" messages={groups.flat()}>
      {groups.map((messages) => (
        <TurnGroupMessage
          key={messages[0].id}
          group={{
            type: "turn_group",
            turnId: "turn-1",
            id: "turn-group-" + messages[0].id,
            messages,
          }}
          sessionId="s1"
          permissionsByToolCallId={new Map()}
        />
      ))}
    </ActivityDisclosures>
  );
  const view = render(transcript([calls]));
  const headers = () =>
    Array.from(view.container.querySelectorAll(`[data-testid="${ACTIVITY_TOGGLE_TEST_ID}"]`));
  fireEvent.click(headers()[0]);
  fireEvent.click(view.container.querySelector('[data-activity-entry="b"] button')!);
  view.rerender(transcript([[older, ...calls]]));
  expect(headers()[0].getAttribute(ARIA_EXPANDED_ATTRIBUTE)).toBe("true");
  view.rerender(transcript([[older, calls[0]], [calls[1]], [calls[2]]]));
  expect(headers().map((h) => h.getAttribute(ARIA_EXPANDED_ATTRIBUTE))).toEqual([
    "false",
    "true",
    "false",
  ]);
});

it("omits invalid spans and formats corrected durations across minute and hour boundaries", () => {
  const message = {
    ...toolExecute("a"),
    created_at: "2026-02-30T00:00:00Z",
    updated_at: "2026-03-02T00:00:02Z",
  };
  const row = () => (
    <TurnGroupMessage
      group={{ type: "turn_group", turnId: "turn-1", id: "g", messages: [{ ...message }] }}
      sessionId="s1"
      permissionsByToolCallId={new Map()}
    />
  );
  const view = render(row());
  expect(view.container.textContent).not.toContain(" · ");
  message.created_at = "2026-03-02T00:00:00Z";
  for (const [seconds, suffix] of [
    [-1, ""],
    [0, ""],
    [59, " · 59s"],
    [59.6, " · 1m 0s"],
    [3600, " · 1h 0m 0s"],
    [3661, " · 1h 1m 1s"],
  ] as const) {
    message.updated_at = new Date(Date.parse(message.created_at) + seconds * 1000).toISOString();
    view.rerender(row());
    expect(view.getByTestId("activity-description").textContent).toBe(ONE_TOOL_CALL_LABEL + suffix);
  }
});
