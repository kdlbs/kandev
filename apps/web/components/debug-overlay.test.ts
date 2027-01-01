import { describe, expect, it } from "vitest";
import { formatDebugCopyText } from "./debug-overlay";

describe("formatDebugCopyText", () => {
  it("formats selected keys in requested order", () => {
    const result = formatDebugCopyText(
      {
        ws_status: "connected",
        task_id: "task-123",
        session_id: "session-456",
        acp_session_id: "acp-789",
      },
      ["task_id", "session_id", "acp_session_id"],
    );

    expect(result).toBe("task_id: task-123\nsession_id: session-456\nacp_session_id: acp-789");
  });

  it("formats null values and skips missing keys", () => {
    const result = formatDebugCopyText(
      {
        task_id: "task-123",
        acp_session_id: null,
      },
      ["task_id", "session_id", "acp_session_id"],
    );

    expect(result).toBe("task_id: task-123\nacp_session_id: null");
  });

  it("returns an empty string when no keys match", () => {
    expect(formatDebugCopyText({ ws_status: "connected" }, ["task_id"])).toBe("");
  });
});
