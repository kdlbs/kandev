import type { ReactNode } from "react";
import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import { sessionId, taskId } from "@/lib/types/ids";
import type { Message } from "@/lib/types/http";
import type { SessionTimelineState } from "@/lib/types/session-timeline";
import { useAgentLatestStep } from "./use-agent-latest-step";

const SESSION = "session-1";
const CALL = "call-1";

function message(id: string, overrides: Partial<Message>): Message {
  return {
    id,
    session_id: sessionId(SESSION),
    task_id: taskId("task-1"),
    author_type: "agent",
    type: "tool_execute",
    content: id,
    created_at: "2026-12-30T10:00:00Z",
    ...overrides,
  };
}

const timeline = {
  rows: [
    {
      type: "message",
      id: "card",
      turn_id: "turn-1",
      message: message("card", { type: "tool_call" }),
      children: { latest_action: "tool_read" },
    },
  ],
} as unknown as SessionTimelineState;

function step(raw: Message[], active = true) {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <StateProvider
      initialState={{
        messages: {
          ...defaultState.messages,
          bySession: { [SESSION]: raw },
          timelineBySession: { [SESSION]: timeline },
        },
      }}
    >
      {children}
    </StateProvider>
  );
  return renderHook(() => useAgentLatestStep(SESSION, CALL, "card", active), { wrapper }).result
    .current;
}

afterEach(cleanup);

it("prefers a live child tool over the timeline summary", () => {
  const tool = message("tool", {
    metadata: {
      parent_tool_call_id: CALL,
      normalized: { kind: "shell_exec", shell_exec: { command: "pnpm docs:build" } },
    },
  });
  expect(step([tool])).toBe("Running command pnpm");
});

it("falls back to the timeline summary, and shows nothing for a settled agent", () => {
  expect(step([])).toBe("Reading file");
  expect(step([], false)).toBeNull();
});
