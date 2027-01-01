import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { WebSocketClient } from "./client";
import { FakeWebSocket } from "./client-test-socket";

function connectClient() {
  const client = new WebSocketClient("ws://test", undefined, {
    enabled: false,
    conversationProtocol: "v1",
  });
  client.connect();
  const socket = FakeWebSocket.latest();
  socket.open();
  return { client, socket };
}

beforeEach(() => {
  vi.stubGlobal("WebSocket", FakeWebSocket);
  FakeWebSocket.reset();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("resource history replies", () => {
  it("dispatches the host history carried by the subscribe reply", async () => {
    const { client, socket } = connectClient();
    const seen: unknown[] = [];
    client.on("system.metrics.history", (message) => seen.push(message.payload));

    const unsubscribe = client.subscribeSystemMetrics();
    const request = socket.sent.find((message) => message.action === "system.metrics.subscribe");
    if (!request) throw new Error("missing subscribe request");
    const history = {
      interval_seconds: 5,
      samples: [{ time: 1_000, cpu: 12, memory: 30 }],
    };
    socket.receive({
      id: request.id,
      type: "response",
      action: "system.metrics.subscribe",
      payload: { success: true, history },
    });
    await Promise.resolve();
    await Promise.resolve();
    expect(seen).toEqual([history]);

    unsubscribe();
    client.disconnect();
  });

  it("dispatches session histories carried by the replace reply", async () => {
    const { client, socket } = connectClient();
    const seen: unknown[] = [];
    client.on("system.resources.history", (message) => seen.push(message.payload));

    const release = client.resources.acquire({ sessionId: "s1" });
    await Promise.resolve();
    const request = socket.sent.find((message) => message.action === "system.resources.replace");
    if (!request) throw new Error("missing replace request");
    const history = {
      session_id: "s1",
      execution_id: "exec-1",
      interval_seconds: 5,
      samples: [{ time: 1_000, cpu: 0.5, memory: 1024 }],
    };
    socket.receive({
      id: request.id,
      type: "response",
      action: "system.resources.replace",
      payload: { success: true, histories: [history] },
    });
    await Promise.resolve();
    await Promise.resolve();
    expect(seen).toEqual([{ histories: [history] }]);

    release();
    client.disconnect();
  });

  it("dispatches released session ids locally", async () => {
    const { client, socket } = connectClient();
    const seen: unknown[] = [];
    client.on("system.resources.released", (message) => seen.push(message.payload));

    const release = client.resources.acquire({ sessionId: "s1" });
    await Promise.resolve();
    release();
    await Promise.resolve();

    expect(seen).toEqual([{ session_ids: ["s1"] }]);
    client.disconnect();
    socket.close();
  });
});
