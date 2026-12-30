import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { sessionId, taskId, type Message } from "@/lib/types/http";
import type { ActivitySummary } from "@/lib/types/session-timeline";
import type { ToolCallMetadata } from "@/components/task/chat/types";
import { TimelineInspection } from "../timeline-inspection";
import { ToolSubagentMessage } from "./tool-subagent-message";

afterEach(cleanup);

it("opens thought-only children from their timeline summary", async () => {
  const comment: Message = {
    id: "subagent-card",
    session_id: sessionId("session-1"),
    task_id: taskId("task-1"),
    author_type: "agent",
    type: "tool_call",
    content: "Worker",
    created_at: "2026-07-23T12:00:00Z",
    metadata: {
      status: "complete",
      tool_call_id: "subagent-card",
      normalized: {
        kind: "subagent_task",
        subagent_task: { description: "Worker", subagent_type: "task", status: "complete" },
      },
    } as ToolCallMetadata,
  };
  const summary: ActivitySummary = {
    count: 0,
    tool_count: 0,
    running: false,
    failed: false,
    cancelled: false,
    fold_eligible: false,
    latest_action: "",
    last_id: "thought-1",
    epoch: "epoch",
    revision: "1",
  };
  const member = vi.fn(() => ({
    promise: Promise.resolve({
      projection: "timeline_v1",
      rows: [],
      turns: [],
      pending_actions: [],
      context: {},
      has_more: false,
    }),
    release: vi.fn(),
  }));

  render(
    <TimelineInspection.Provider
      value={
        {
          view: { id: "timeline", member },
          rows: [{ id: comment.id, type: "message", children: summary }],
        } as never
      }
    >
      <ToolSubagentMessage
        comment={comment}
        childMessages={[]}
        renderChild={(message) => <span>{message.content}</span>}
      />
    </TimelineInspection.Provider>,
  );

  fireEvent.click(screen.getByRole("button"));
  await waitFor(() =>
    expect(member).toHaveBeenCalledWith(
      expect.objectContaining({ kind: "children", owner: comment.id }),
    ),
  );
});
