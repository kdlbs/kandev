import { describe, expect, it, vi } from "vitest";
import { ResourceDemandRegistry, type ResourceDemandPayload } from "./resource-demand";

function setup(connected = true) {
  const state = { connected };
  const send = vi.fn<(payload: ResourceDemandPayload) => void>();
  const registry = new ResourceDemandRegistry(send, () => state.connected);
  return { registry, send, state };
}

describe("ResourceDemandRegistry", () => {
  // @covers AC-PLATFORM-RESOURCES-001.4
  it("sends the union and releases the last session with an empty demand", () => {
    const { registry, send } = setup();
    const first = registry.acquire({ sessionId: "a" });
    const duplicate = registry.acquire({ sessionId: "a" });
    expect(send).toHaveBeenCalledTimes(1);

    const second = registry.acquire({ sessionId: "b", detail: true });
    expect(send).toHaveBeenLastCalledWith({
      generation: 2,
      session_ids: ["a", "b"],
      detail: false,
      active: false,
    });

    first();
    duplicate();
    expect(send.mock.lastCall?.[0]).toMatchObject({ session_ids: ["b"], detail: true });
    second();
    second();
    expect(send).toHaveBeenLastCalledWith({
      generation: 4,
      session_ids: [],
      detail: false,
      active: false,
    });
    expect(send).toHaveBeenCalledTimes(4);
  });

  it("waits for the connection and resends what is still wanted", () => {
    const { registry, send, state } = setup(false);
    registry.acquire({ sessionId: "a", active: true });
    expect(send).not.toHaveBeenCalled();
    state.connected = true;
    registry.resend();
    registry.resend();
    expect(send.mock.calls.map(([payload]) => payload.generation)).toEqual([1, 2]);
    expect(registry.has("a")).toBe(true);
    expect(registry.has("b")).toBe(false);
  });
});
