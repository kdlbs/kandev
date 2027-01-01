import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import { MessageItem } from "../message-list-shared";

afterEach(cleanup);

describe("subagent in-progress state in a turn", () => {
  it.each([
    ["its own turn", "turn-1", "Running"],
    ["no turn", null, "Unknown"],
    ["a later turn", "turn-2", "Unknown"],
  ])(
    "does not show Completed while %s is the active turn",
    (_name, activeTurnId, expectedState) => {
      const call: Message = {
        id: "m2",
        session_id: toSessionId("s1"),
        task_id: toTaskId("t1"),
        turn_id: "turn-1",
        author_type: "agent",
        type: "tool_call",
        content: "probe",
        created_at: "2026-12-25T12:00:00Z",
        metadata: {
          tool_call_id: "c2",
          status: "in_progress",
          normalized: {
            kind: "subagent_task",
            subagent_task: { description: "probe", subagent_type: "task" },
          },
        },
      };

      render(
        <StateProvider>
          <MessageItem
            item={{ type: "message", message: call }}
            sessionId="s1"
            permissionsByToolCallId={new Map()}
            childrenByParentToolCallId={new Map()}
            isTranscriptTailGroup={false}
            activeTurnId={activeTurnId}
            onScrollToMessage={() => {}}
          />
        </StateProvider>,
      );

      expect(screen.queryByLabelText("Completed")).toBeNull();
      expect(screen.getByTestId("subagent-row-step").textContent).toBe(
        expectedState === "Running" ? "" : expectedState,
      );
      if (expectedState === "Running") {
        expect(screen.getByRole("status", { name: "Running" })).toBeTruthy();
      } else {
        expect(screen.getByRole("img", { name: "Unknown" })).toBeTruthy();
      }
      expect(screen.queryByText("Working...")).toBeNull();
    },
  );
});
