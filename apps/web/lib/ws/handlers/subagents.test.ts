import { describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { SubagentRunUpdate } from "@/lib/types/subagent-run";
import { registerSubagentsHandlers } from "./subagents";

const OBSERVED_AT = "2026-12-30T10:00:00Z";

function message(payload: SubagentRunUpdate) {
  return {
    type: "notification" as const,
    action: "session.subagent.updated" as const,
    payload,
  };
}

describe("session.subagent.updated handler", () => {
  it("upserts the row under its session id without the routing field", () => {
    const upsertSubagentRun = vi.fn();
    const store = { getState: () => ({ upsertSubagentRun }) } as unknown as StoreApi<AppState>;
    const handlers = registerSubagentsHandlers(store);

    handlers["session.subagent.updated"]!(
      message({
        session_id: "session-1",
        tool_call_id: "call-1",
        title: "Review",
        is_async: false,
        observed_at: OBSERVED_AT,
        updated_at: OBSERVED_AT,
        has_details: false,
      }),
    );

    expect(upsertSubagentRun).toHaveBeenCalledWith("session-1", {
      tool_call_id: "call-1",
      title: "Review",
      is_async: false,
      observed_at: OBSERVED_AT,
      updated_at: OBSERVED_AT,
      has_details: false,
    });
  });

  it("ignores a payload without session or call identity", () => {
    const upsertSubagentRun = vi.fn();
    const store = { getState: () => ({ upsertSubagentRun }) } as unknown as StoreApi<AppState>;
    const handlers = registerSubagentsHandlers(store);

    handlers["session.subagent.updated"]!(
      message({
        session_id: "",
        tool_call_id: "call-1",
        is_async: false,
        observed_at: OBSERVED_AT,
        updated_at: OBSERVED_AT,
        has_details: false,
      }),
    );
    expect(upsertSubagentRun).not.toHaveBeenCalled();
  });
});
