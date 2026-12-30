import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { onNextWebSocketStatus, setWebSocketClient, useWebSocketClient } from "./connection";
import type { WebSocketClient } from "./client";

describe("useWebSocketClient", () => {
  afterEach(() => {
    setWebSocketClient(null);
  });

  it("rerenders mounted consumers when the active client changes", () => {
    const first = {} as WebSocketClient;
    const second = {} as WebSocketClient;
    const { result } = renderHook(() => useWebSocketClient());

    act(() => setWebSocketClient(first));
    expect(result.current).toBe(first);

    act(() => setWebSocketClient(second));
    expect(result.current).toBe(second);
  });
});

describe("onNextWebSocketStatus", () => {
  afterEach(() => {
    setWebSocketClient(null);
  });

  function fakeClient() {
    const handlers = new Set<(status: string) => void>();
    const client = {
      onConnectionStatus: (handler: (status: string) => void) => {
        handlers.add(handler);
        return () => handlers.delete(handler);
      },
    } as unknown as WebSocketClient;
    return { client, handlers, emit: (status: string) => handlers.forEach((h) => h(status)) };
  }

  it("follows a replaced client and fires once", () => {
    const listener = vi.fn();
    const first = fakeClient();
    const second = fakeClient();
    onNextWebSocketStatus(listener);
    setWebSocketClient(first.client);
    first.emit("connecting");
    setWebSocketClient(second.client);
    expect(first.handlers.size).toBe(0);
    expect(listener).not.toHaveBeenCalled();

    second.emit("error");
    second.emit("connected");
    expect(listener).toHaveBeenCalledTimes(1);
    expect(second.handlers.size).toBe(0);
  });

  it("stops when cancelled", () => {
    const listener = vi.fn();
    const { client, emit } = fakeClient();
    setWebSocketClient(client);
    onNextWebSocketStatus(listener)();
    emit("connected");
    expect(listener).not.toHaveBeenCalled();
  });
});
