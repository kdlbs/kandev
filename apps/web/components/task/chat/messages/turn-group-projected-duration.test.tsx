import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { TurnGroupMessage } from "./turn-group-message";

afterEach(cleanup);

it("formats a summarized group's duration in minutes and seconds", () => {
  const row = (durationMs?: number) => (
    <TurnGroupMessage
      group={{
        type: "turn_group",
        turnId: "turn-1",
        id: "g",
        messages: [],
        projected: {
          type: "activity_group",
          id: "g",
          turn_id: "turn-1",
          count: 49,
          tool_count: 49,
          running: false,
          failed: false,
          cancelled: false,
          fold_eligible: true,
          latest_action: "tool_execute",
          last_id: "a",
          epoch: "e",
          revision: "r",
          duration_ms: durationMs,
        },
      }}
      sessionId="s1"
      permissionsByToolCallId={new Map()}
    />
  );
  const view = render(row(342_000));
  const description = () => view.getByTestId("activity-description").textContent;
  expect(description()).toBe("49 tool calls · 5m 42s");
  view.rerender(row());
  expect(description()).toBe("49 tool calls");
});
