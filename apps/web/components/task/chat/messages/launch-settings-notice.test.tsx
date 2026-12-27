import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { StatusMessage } from "./status-message";
import { sessionId, taskId, type Message } from "@/lib/types/http";

afterEach(cleanup);

function launchSettingsMessage(options: unknown[]): Message {
  return {
    id: "launch-settings-notice",
    session_id: sessionId("session-1"),
    task_id: taskId("task-1"),
    author_type: "agent",
    content: "A saved session setting is no longer available.",
    type: "status",
    created_at: "2026-12-25T00:00:00Z",
    metadata: { variant: "notice", kind: "launch_settings_unavailable", options },
  };
}

describe("launch settings notice", () => {
  it("renders one muted line with a sentence for each removed choice", () => {
    render(
      <StatusMessage
        comment={launchSettingsMessage([
          {
            id: "effort",
            name: "Effort",
            value: "max",
            current_value: "high",
            current_choice_name: "High",
          },
          {
            id: "mode",
            name: "Mode",
            value: "legacy",
            current_value: "safe",
            current_choice_name: "Safe",
          },
        ])}
      />,
    );

    expect(
      screen.getByText(
        "Effort changed from max to High. max is no longer available. Mode changed from legacy to Safe. legacy is no longer available.",
      ),
    ).toBeTruthy();
    expect(screen.getByTestId("agent-turn-complete")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("falls back to the option ID and explains when the agent default is used", () => {
    render(
      <StatusMessage
        comment={launchSettingsMessage([{ id: "effort", value: "max", current_value: "" }])}
      />,
    );

    expect(
      screen.getByText(
        "effort changed from max. max is no longer available; the agent default is used.",
      ),
    ).toBeTruthy();
  });

  it("does not render unsafe provider labels or values", () => {
    render(
      <StatusMessage
        comment={launchSettingsMessage([
          {
            id: "effort",
            name: "<svg onload=alert(1)>",
            value: "<script>alert(1)</script>",
            current_value: "\u0000unsafe",
          },
        ])}
      />,
    );

    expect(
      screen.getByText(
        "A saved setting is no longer available. The agent's current setting is kept.",
      ),
    ).toBeTruthy();
    expect(screen.queryByText(/alert\(/)).toBeNull();
    expect(screen.queryByText(/script/)).toBeNull();
    expect(screen.queryByText(/unsafe/)).toBeNull();
  });
});
