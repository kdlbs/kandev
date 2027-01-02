import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useUnansweredTarget } from "./use-unanswered-target";

const listMock = vi.hoisted(() => vi.fn());

vi.mock("@/lib/api/domains/inbox-api", () => ({
  listUnansweredClarifications: listMock,
}));

afterEach(() => {
  cleanup();
  listMock.mockReset();
});

function bundle(pendingId: string, sendToTaskSessionId: string | null = null) {
  return {
    pending_id: pendingId,
    task_id: "task",
    session_id: "source-session",
    session_state: "COMPLETED",
    task_title: "Task",
    created_at: "2027-01-01T00:00:00Z",
    context: "",
    messages: [],
    original_session_terminal: true,
    send_to_task_session_id: sendToTaskSessionId,
  };
}

describe("useUnansweredTarget", () => {
  it("follows unanswered pages until the row's target is found", async () => {
    listMock
      .mockResolvedValueOnce({ bundles: [], count: 50, next_cursor: "cursor-2" })
      .mockResolvedValueOnce({ bundles: [bundle("pending", "primary-session")], count: 1 });

    const hook = renderHook(() => useUnansweredTarget("workspace", "pending", true));

    await waitFor(() => expect(hook.result.current.status).toBe("ready"));
    expect(hook.result.current.info).toEqual({
      originalSessionTerminal: true,
      sendToTaskSessionId: "primary-session",
    });
    expect(listMock.mock.calls.map((call) => call[2])).toEqual([undefined, "cursor-2"]);
  });

  it("loads a new workspace and pending target instead of retaining the prior result", async () => {
    listMock
      .mockResolvedValueOnce({ bundles: [bundle("pending-a", "session-a")], count: 1 })
      .mockResolvedValueOnce({ bundles: [bundle("pending-b", "session-b")], count: 1 });
    const hook = renderHook(
      ({ workspaceId, pendingId }) => useUnansweredTarget(workspaceId, pendingId, true),
      { initialProps: { workspaceId: "workspace-a", pendingId: "pending-a" } },
    );
    await waitFor(() => expect(hook.result.current.info?.sendToTaskSessionId).toBe("session-a"));

    await act(async () => {
      hook.rerender({ workspaceId: "workspace-b", pendingId: "pending-b" });
    });

    await waitFor(() => expect(hook.result.current.info?.sendToTaskSessionId).toBe("session-b"));
    expect(listMock.mock.calls.map((call) => call[0])).toEqual(["workspace-a", "workspace-b"]);
  });
});
