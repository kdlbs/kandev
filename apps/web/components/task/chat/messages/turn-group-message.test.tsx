import { cleanup, fireEvent, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import { ActivityDisclosures } from "./activity-disclosure";
import { TurnGroupMessage, TurnGroupContent } from "./turn-group-message";

const ACTIVITY_TOGGLE_TEST_ID = "activity-toggle";
const ARIA_EXPANDED_ATTRIBUTE = "aria-expanded";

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
      isLastGroup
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
    ...toolExecute("execution", {}, "pnpm test"),
    metadata: {
      tool_call_id: '"native-session":exec-7',
      status: "complete",
      normalized: { shell_exec: { command: "pnpm test", output: { exit_code: 0 } } },
    },
  };
  const terminal = {
    ...toolExecute("terminal", { exit_code: 7 }, "pnpm test"),
    metadata: {
      tool_call_id: '"native-session":terminal:exec-7',
      status: "complete",
      normalized: { shell_exec: { command: "pnpm test", output: { exit_code: 7 } } },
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

  expect(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID).textContent).toContain("1 tool call");
  fireEvent.click(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID));

  expect(view.container.querySelectorAll("[data-activity-entry]")).toHaveLength(1);
  expect(view.getByTestId("tool-execute-command").textContent).toBe("pnpm test");
  expect(view.getByTestId("tool-execute-exit-code").textContent).toContain("7");
});

it("opens failed command details on the first compact history expansion", () => {
  const successful = toolExecute("successful", {}, "pnpm lint");
  const failed = toolExecute("failed", { exit_code: 3 }, "pnpm test");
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

  fireEvent.click(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID));

  expect(view.getByTestId("tool-execute-exit-code").textContent).toContain("3");
  const failedCommand = view.getAllByTestId("activity-command")[1];
  expect(failedCommand.getAttribute(ARIA_EXPANDED_ATTRIBUTE)).toBe("true");
  fireEvent.click(failedCommand);
  expect(view.getAllByTestId("activity-command")[1].getAttribute(ARIA_EXPANDED_ATTRIBUTE)).toBe(
    "false",
  );
  expect(view.queryByTestId("tool-execute-exit-code")).toBeNull();
});

it("shows the newest thinking summary after completed calls without changing the count", () => {
  const completed = toolExecute("completed", {}, "pnpm test");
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
      isLastGroup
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
        messages: [toolExecute("completed", {}, "pnpm test")],
      }}
      sessionId="s1"
      permissionsByToolCallId={new Map()}
      isLastGroup
      isTurnActive
    />,
  );

  const header = view.getByTestId(ACTIVITY_TOGGLE_TEST_ID);
  expect(header.textContent).toContain("1 tool call");
  expect(header.textContent).not.toContain("Working...");
  expect(header.querySelector(".spinner-grid")).toBeNull();
});

it("uses the Thinking label when the latest summary has no meaningful text", () => {
  const completed = toolExecute("completed", {}, "pnpm test");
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
      isLastGroup
      isTurnActive
    />,
  );

  expect(view.getByTestId(ACTIVITY_TOGGLE_TEST_ID).textContent).toContain("Thinking");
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

// The count badge renders `messages.length` next to this label, so the two must
// agree. The old label built its noun from a subagent-excluding count and read
// "3 tool call, 2 subagents" — wrong number, wrong plural.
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
        isLastGroup
        isTurnActive={isTurnActive}
      />,
    );
  }

  it("pluralizes with the count it displays", () => {
    expect(renderLabel(2)).toContain("2 tool calls");
    const single = renderLabel(1);
    expect(single).toContain("1 tool call");
    expect(single).not.toContain("tool calls");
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
  const done = toolExecute("second");
  const renderRun = (messages: Message[], active: boolean) => (
    <TurnGroupMessage
      group={{ type: "turn_group", turnId: "turn-1", id: "turn-group-command", messages }}
      sessionId="s1"
      permissionsByToolCallId={new Map()}
      isTurnActive={active}
      isLastGroup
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
  expect(header.textContent).toContain("Checking examples");
  expect(view.getAllByTestId("activity-command")).toHaveLength(2);
  view.rerender(renderRun([toolExecute("command"), done], false));
  expect(header.getAttribute(ARIA_EXPANDED_ATTRIBUTE)).toBe("true");
  expect(header.textContent).toContain("2 tool calls");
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

it("omits a duration when a wire date would roll over to another month", () => {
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
  view.rerender(row());
  expect(view.container.textContent).toContain(" · 2");
});
