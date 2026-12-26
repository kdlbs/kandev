import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import { ToolCallMessage } from "./tool-call-message";

afterEach(cleanup);

function controlMessage(title: string, control?: string): Message {
  return {
    id: `tool-${title}`,
    session_id: toSessionId("session-1"),
    task_id: toTaskId("task-1"),
    author_type: "agent",
    content: title,
    type: "tool_call",
    created_at: "2026-11-01T12:00:00Z",
    metadata: {
      title,
      status: "complete",
      normalized: {
        kind: "generic",
        generic: { name: "other", subagent_control: control },
      },
    },
  };
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-004.2
describe("ToolCallMessage subagent control labels", () => {
  it.each([
    ["wait", "Waited for subagents"],
    ["close", "Closed subagent"],
    ["message", "Messaged subagent"],
    ["read", "Read subagent"],
    ["list", "Listed subagents"],
    ["resume", "Resumed subagent"],
  ])("renders the localized label for %s", (control, label) => {
    render(<ToolCallMessage comment={controlMessage("provider operation", control)} />);

    expect(screen.getByText(label)).toBeTruthy();
  });

  it("falls back to the provider title for an unknown value", () => {
    render(<ToolCallMessage comment={controlMessage("Custom Operation", "future-control")} />);

    expect(screen.getByText("Custom Operation")).toBeTruthy();
  });

  it("keeps a generic wait title when there is no recognized provider control", () => {
    render(<ToolCallMessage comment={controlMessage("wait")} />);

    expect(screen.getByText("wait")).toBeTruthy();
  });
});

function toolCallMessage(
  id: string,
  metadata: Record<string, unknown>,
  type = "tool_call",
): Message {
  return {
    id,
    session_id: toSessionId("s1"),
    task_id: toTaskId("t1"),
    turn_id: "turn-1",
    author_type: "agent",
    type,
    content: "Run tests",
    created_at: "2026-12-25T12:00:00Z",
    metadata,
  } as Message;
}

describe("ToolCallMessage status icon", () => {
  it("shows no check mark for a failed call without a permission", () => {
    const call = toolCallMessage("m1", {
      tool_call_id: "c1",
      title: "Run tests",
      status: "error",
    });
    const { container } = render(<ToolCallMessage comment={call} />);

    expect(container.querySelector(".tabler-icon-check")).toBeNull();
    expect(container.querySelector(".tabler-icon-x")).toBeTruthy();
  });

  it("shows the error icon for a failed call with an approved permission", () => {
    const call = toolCallMessage("m1", {
      tool_call_id: "c1",
      title: "Run tests",
      status: "error",
    });
    const request = toolCallMessage(
      "p1",
      { tool_call_id: "c1", status: "approved" },
      "permission_request",
    );
    const { container } = render(
      <ToolCallMessage comment={call} permissionMessage={request} />,
    );

    expect(container.querySelector(".tabler-icon-check")).toBeNull();
    expect(container.querySelector(".tabler-icon-x")).toBeTruthy();
  });

  it("shows the spinner for a running call with an approved permission", () => {
    const call = toolCallMessage("m1", {
      tool_call_id: "c1",
      title: "Run tests",
      status: "running",
    });
    const request = toolCallMessage(
      "p1",
      { tool_call_id: "c1", status: "approved" },
      "permission_request",
    );
    const { container } = render(
      <ToolCallMessage comment={call} permissionMessage={request} />,
    );

    expect(container.querySelector(".tabler-icon-check")).toBeNull();
    expect(screen.getByRole("status", { name: "Loading" })).toBeTruthy();
  });
});
