import { createElement, type ReactNode } from "react";
import { renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { useNativeHistory } from "@/components/task/chat/projected-chat";
import { sessionId } from "@/lib/types/http";

const request = vi.fn();

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({
    request,
    subscribeSessionWithReady: () => ({ ready: Promise.resolve(), unsubscribe: vi.fn() }),
    getSessionSubscriptionReadiness: () => Promise.resolve(),
    registerCoreSessionRecovery: () => vi.fn(),
    subscribeSession: () => vi.fn(),
    subscribe: () => vi.fn(),
  }),
}));

describe("compact history against an older server", () => {
  it("keeps the raw history contract when the projection is not understood", async () => {
    const id = sessionId("older-server");
    request.mockResolvedValue({
      messages: [
        {
          id: "raw",
          session_id: id,
          task_id: "task",
          type: "message",
          author_type: "agent",
          content: "raw row",
          created_at: "2026-12-23T00:00:00Z",
        },
      ],
      has_more: false,
    });
    const wrapper = ({ children }: { children: ReactNode }) =>
      createElement(
        StateProvider,
        { initialState: { connection: { status: "connected", error: null } } } as never,
        children,
      );

    const { result } = renderHook(() => useNativeHistory(id, true, undefined), { wrapper });

    await waitFor(() => expect(result.current.messages.map((m) => m.id)).toEqual(["raw"]));
    expect(result.current.timeline).toBeUndefined();
    expect(result.current.historyInitialized).toBe(true);
    const actions = request.mock.calls.map(([, payload]) => payload.projection);
    expect(actions.filter(Boolean)).toEqual(["timeline_v1"]);
  });
});
