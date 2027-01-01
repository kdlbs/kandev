import { describe, expect, it, vi } from "vitest";
import { ResourceDemandRegistry, type ResourceDemandPayload } from "./resource-demand";

function setup(connected = true) {
  const state = { connected };
  const send = vi.fn<(payload: ResourceDemandPayload) => void>();
  const released = vi.fn<(sessionIds: string[]) => void>();
  const registry = new ResourceDemandRegistry(send, () => state.connected, released);
  return { registry, send, released, state };
}

const nextTick = () => Promise.resolve();

describe("ResourceDemandRegistry", () => {
  // @covers AC-PLATFORM-RESOURCES-001.4
  it("sends the union and releases the last session with an empty demand", async () => {
    const { registry, send } = setup();
    const first = registry.acquire({ sessionId: "a" });
    const duplicate = registry.acquire({ sessionId: "a" });
    await nextTick();
    expect(send).toHaveBeenCalledTimes(1);
    expect(send).toHaveBeenLastCalledWith({
      generation: 1,
      session_ids: ["a"],
      detail_session_ids: [],
      active: false,
    });

    const second = registry.acquire({ sessionId: "b", detail: true });
    await nextTick();
    expect(send).toHaveBeenLastCalledWith({
      generation: 2,
      session_ids: ["a", "b"],
      detail_session_ids: ["b"],
      active: false,
    });

    first();
    duplicate();
    await nextTick();
    expect(send.mock.lastCall?.[0]).toMatchObject({
      session_ids: ["b"],
      detail_session_ids: ["b"],
    });
    second();
    second();
    await nextTick();
    expect(send).toHaveBeenLastCalledWith({
      generation: 4,
      session_ids: [],
      detail_session_ids: [],
      active: false,
    });
    expect(send).toHaveBeenCalledTimes(4);
  });

  it("coalesces 50 acquires into one request", async () => {
    const { registry, send } = setup();
    for (let index = 0; index < 50; index++) {
      registry.acquire({ sessionId: `s-${String(index).padStart(2, "0")}`, active: true });
    }
    await nextTick();
    expect(send).toHaveBeenCalledTimes(1);
    expect(send.mock.calls[0]?.[0]).toMatchObject({
      generation: 1,
      detail_session_ids: [],
      active: true,
    });
    expect(send.mock.calls[0]?.[0].session_ids).toHaveLength(50);
  });

  it("sends nothing when releasing and reacquiring the same set in one tick", async () => {
    const { registry, send, released } = setup();
    const ids = ["a", "b", "c"];
    const leases = ids.map((sessionId) => registry.acquire({ sessionId, active: true }));
    await nextTick();
    expect(send).toHaveBeenCalledTimes(1);

    leases.forEach((release) => release());
    ids.forEach((sessionId) => registry.acquire({ sessionId, active: true }));
    await nextTick();
    expect(send).toHaveBeenCalledTimes(1);
    expect(registry.has("a")).toBe(true);
    expect(released).not.toHaveBeenCalled();

    leases.forEach((release) => release());
    await nextTick();
    expect(send).toHaveBeenCalledTimes(1);
    expect(send.mock.lastCall?.[0]).toMatchObject({ generation: 1, session_ids: ids });
  });

  it("waits for the connection and resends what is still wanted", async () => {
    const { registry, send, state } = setup(false);
    registry.acquire({ sessionId: "a", active: true });
    await nextTick();
    expect(send).not.toHaveBeenCalled();
    state.connected = true;
    registry.resend();
    registry.resend();
    await nextTick();
    expect(send.mock.calls.map(([payload]) => payload.generation)).toEqual([1, 2]);
    expect(registry.has("a")).toBe(true);
    expect(registry.has("b")).toBe(false);
  });
});

it("reports released sessions once per flush, including while offline", async () => {
  const { registry, send, released, state } = setup();
  const releaseA = registry.acquire({ sessionId: "a" });
  const releaseB = registry.acquire({ sessionId: "b" });
  await nextTick();
  expect(send).toHaveBeenCalledTimes(1);

  state.connected = false;
  releaseA();
  releaseB();
  await nextTick();
  expect(released).toHaveBeenCalledOnce();
  expect(released).toHaveBeenCalledWith(["a", "b"]);
  expect(send).toHaveBeenCalledTimes(1);

  releaseA();
  releaseB();
  await nextTick();
  expect(released).toHaveBeenCalledOnce();
});
