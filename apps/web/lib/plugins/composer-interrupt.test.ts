import { beforeEach, expect, it, vi } from "vitest";
import { interruptComposerTurn } from "./composer-interrupt";

const { request, getStatus } = vi.hoisted(() => ({ request: vi.fn(), getStatus: vi.fn() }));
vi.mock("@/lib/ws/connection", () => ({ getWebSocketClient: () => ({ request, getStatus }) }));

beforeEach(() => {
  request.mockReset();
  getStatus.mockReturnValue("connected");
});

it("requests cancellation for exactly the observed turn", async () => {
  request.mockResolvedValueOnce({ success: true });
  const { signal } = new AbortController();
  await expect(interruptComposerTurn("session", "turn-1", signal)).resolves.toEqual({
    status: "cancelled",
  });
  expect(request).toHaveBeenLastCalledWith(
    "agent.cancel_turn",
    { session_id: "session", expected_turn_id: "turn-1" },
    15000,
    signal,
  );
});

it("does not retry on a stale turn or dispatch without turn identity", async () => {
  request.mockRejectedValueOnce(new Error("turn changed"));
  const { signal } = new AbortController();
  await expect(interruptComposerTurn("session", "previous-turn", signal)).resolves.toEqual({
    status: "unavailable",
  });
  await expect(interruptComposerTurn("session", undefined, signal)).resolves.toEqual({
    status: "unavailable",
  });
  await expect(interruptComposerTurn("session", null, signal)).resolves.toEqual({ status: "idle" });
  expect(request).toHaveBeenCalledOnce();
});

it("does not queue an interruption for a disconnected client", async () => {
  getStatus.mockReturnValue("reconnecting");
  const { signal } = new AbortController();
  await expect(interruptComposerTurn("session", "turn-1", signal)).resolves.toEqual({
    status: "unavailable",
  });
  expect(request).not.toHaveBeenCalled();
});
