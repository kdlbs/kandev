import type { Page } from "@playwright/test";
import { describe, expect, it, vi } from "vitest";
import { routeSessionEntryRecovery } from "./session-entry-recovery";

vi.mock("./causal-waits", () => ({ injectLatency: vi.fn() }));

function createGateway() {
  let fromClient!: (message: string) => void | Promise<void>;
  let fromServer!: (message: string) => void;
  const server = {
    send: vi.fn(),
    onMessage: (handler: typeof fromServer) => {
      fromServer = handler;
    },
  };
  const route = {
    connectToServer: () => server,
    send: vi.fn(),
    onMessage: (handler: typeof fromClient) => {
      fromClient = handler;
    },
  };
  const page = {
    evaluate: async <Arg, Result>(fn: (arg: Arg) => Result, arg: Arg) => fn(arg),
    routeWebSocket: async (_pattern: RegExp, handler: (socket: typeof route) => void) =>
      handler(route),
  } as unknown as Page;
  return {
    page,
    route,
    server,
    request: (id: string, sessionId: string, action = "session.ensure") =>
      fromClient(
        JSON.stringify({
          type: "request",
          id,
          action,
          payload: { session_id: sessionId },
        }),
      ),
    response: (id: string) =>
      fromServer(
        JSON.stringify({
          type: "response",
          id,
          action: "session.ensure",
          payload: { success: true },
        }),
      ),
  };
}

describe("session entry rejection lifetime", () => {
  it("refuses one targeted Stop before forwarding it", async () => {
    const gateway = createGateway();
    const proxy = await routeSessionEntryRecovery(gateway.page);
    proxy.rejectNextRequest("session.stop", "Stop was refused", { sessionId: "target" });

    await gateway.request("sibling", "other", "session.stop");
    await gateway.request("refused", "target", "session.stop");
    await gateway.request("later", "target", "session.stop");

    expect(gateway.server.send.mock.calls.map(([frame]) => JSON.parse(frame).id)).toEqual([
      "sibling",
      "later",
    ]);
    expect(gateway.route.send.mock.calls.map(([frame]) => JSON.parse(frame))).toEqual([
      {
        id: "refused",
        action: "session.stop",
        type: "error",
        payload: { code: "INTERNAL_ERROR", message: "Stop was refused" },
      },
    ]);
  });

  it("keeps in-flight requests rejected after release and allows later requests", async () => {
    const gateway = createGateway();
    const proxy = await routeSessionEntryRecovery(gateway.page);
    proxy.rejectResponsesUntilReleased("session.ensure", "simulated failure", {
      sessionId: "target",
    });
    gateway.request("pending", "target");
    gateway.request("other", "sibling");
    proxy.releaseRejectedResponses("session.ensure");
    gateway.response("pending");
    gateway.response("other");
    gateway.request("later", "target");
    gateway.response("later");

    const frames = gateway.route.send.mock.calls.map(([frame]) => JSON.parse(frame));
    expect(frames).toEqual([
      expect.objectContaining({
        id: "pending",
        type: "error",
        payload: { code: "E2E_SIMULATED_ERROR", message: "simulated failure" },
      }),
      expect.objectContaining({ id: "other", type: "response" }),
      expect.objectContaining({ id: "later", type: "response" }),
    ]);
    expect(proxy.rejectedResponseCount("session.ensure")).toBe(1);
    expect(gateway.server.send).toHaveBeenCalledTimes(3);
  });

  it("keeps background and pending reads rejected until the Retry click", async () => {
    const gateway = createGateway();
    const proxy = await routeSessionEntryRecovery(gateway.page);
    proxy.rejectResponsesUntilReleased("session.ensure", "simulated failure", {
      sessionId: "target",
    });
    gateway.request("pending", "target");
    const retry = document.createElement("button");
    retry.dataset.testid = "history-retry-fixture";
    document.body.append(retry);
    try {
      await proxy.releaseRejectedResponsesOnClick("session.ensure", "history-retry-fixture");
      await gateway.request("background", "target");
      retry.click();
      await gateway.request("retry", "target");
      gateway.response("pending");
      gateway.response("background");
      gateway.response("retry");
      expect(gateway.route.send.mock.calls.map(([frame]) => JSON.parse(frame))).toEqual([
        expect.objectContaining({ id: "pending", type: "error" }),
        expect.objectContaining({ id: "background", type: "error" }),
        expect.objectContaining({ id: "retry", type: "response" }),
      ]);
      expect(proxy.rejectedResponseCount("session.ensure")).toBe(2);
      expect(gateway.server.send).toHaveBeenCalledTimes(3);
    } finally {
      retry.remove();
    }
  });
});
