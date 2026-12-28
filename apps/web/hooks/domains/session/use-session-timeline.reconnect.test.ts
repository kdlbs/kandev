import { createElement, type ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { sessionId } from "@/lib/types/http";
import { useSessionTimeline } from "./use-session-timeline";

const request = vi.fn();

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({
    request,
    subscribeSessionWithReady: () => ({ ready: Promise.resolve(), unsubscribe: vi.fn() }),
    registerCoreSessionRecovery: () => vi.fn(),
  }),
}));

const id = sessionId("reconnecting");
const window = (messageId: string) => ({
  projection: "timeline_v1",
  rows: [
    {
      id: messageId,
      type: "message",
      turn_id: "turn",
      message: {
        id: messageId,
        session_id: id,
        task_id: "task",
        turn_id: "turn",
        type: "message",
        author_type: "agent",
        content: messageId,
        created_at: "2026-12-23T00:00:00Z",
      },
    },
  ],
  pending_actions: [],
  context: {},
  turns: [],
  has_more: false,
});

describe("timeline reconnect", () => {
  it("reads again when the previous read was lost with its connection", async () => {
    // A request sent on a dropped socket is never answered.
    request
      .mockReturnValueOnce(new Promise(() => {}))
      .mockResolvedValue(window("sent-while-disconnected"));
    const wrapper = ({ children }: { children: ReactNode }) =>
      createElement(
        StateProvider,
        { initialState: { connection: { status: "connected", error: null } } } as never,
        children,
      );
    const { result } = renderHook(
      () => ({ store: useAppStoreApi(), timeline: useSessionTimeline(id, true) }),
      { wrapper },
    );
    await waitFor(() => expect(request).toHaveBeenCalledTimes(1));

    act(() => result.current.store.getState().setConnectionStatus("disconnected"));
    act(() => result.current.store.getState().setConnectionStatus("connected"));

    await waitFor(() =>
      expect(result.current.timeline.data?.rows.map((row) => row.id)).toEqual([
        "sent-while-disconnected",
      ]),
    );
  });
});
