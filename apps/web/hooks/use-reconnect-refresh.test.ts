import { renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  status: "connected",
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: { connection: { status: string } }) => unknown) =>
    selector({ connection: { status: mocks.status } }),
}));

import { useReconnectRefresh } from "./use-reconnect-refresh";

beforeEach(() => {
  mocks.status = "connected";
});

afterEach(() => {
  vi.clearAllMocks();
});

describe("useReconnectRefresh", () => {
  it("refreshes on the first connection when mounted before the socket opened", () => {
    mocks.status = "disconnected";
    const refresh = vi.fn();
    const { rerender } = renderHook(() => useReconnectRefresh(refresh));

    mocks.status = "connecting";
    rerender();
    expect(refresh).not.toHaveBeenCalled();

    mocks.status = "connected";
    rerender();
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("does not refresh when mounted while already connected", () => {
    const refresh = vi.fn();
    const { rerender } = renderHook(() => useReconnectRefresh(refresh));

    rerender();

    expect(refresh).not.toHaveBeenCalled();
  });

  it("refreshes once when the connection returns after a drop", () => {
    const refresh = vi.fn();
    const { rerender } = renderHook(() => useReconnectRefresh(refresh));

    mocks.status = "reconnecting";
    rerender();
    expect(refresh).not.toHaveBeenCalled();

    mocks.status = "connected";
    rerender();
    expect(refresh).toHaveBeenCalledTimes(1);

    rerender();
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("refreshes after a first connection and a later drop", () => {
    mocks.status = "disconnected";
    const refresh = vi.fn();
    const { rerender } = renderHook(() => useReconnectRefresh(refresh));

    mocks.status = "connected";
    rerender();
    expect(refresh).toHaveBeenCalledTimes(1);

    mocks.status = "disconnected";
    rerender();
    mocks.status = "connected";
    rerender();
    expect(refresh).toHaveBeenCalledTimes(2);
  });

  it("does not refresh while disabled", () => {
    const refresh = vi.fn();
    const { rerender } = renderHook(() => useReconnectRefresh(refresh, false));

    mocks.status = "reconnecting";
    rerender();
    mocks.status = "connected";
    rerender();

    expect(refresh).not.toHaveBeenCalled();
  });

  it("calls the newest refresh after a reconnect", () => {
    const stale = vi.fn();
    const fresh = vi.fn();
    const { rerender } = renderHook(({ refresh }) => useReconnectRefresh(refresh), {
      initialProps: { refresh: stale },
    });

    rerender({ refresh: fresh });
    mocks.status = "reconnecting";
    rerender({ refresh: fresh });
    mocks.status = "connected";
    rerender({ refresh: fresh });

    expect(fresh).toHaveBeenCalledTimes(1);
    expect(stale).not.toHaveBeenCalled();
  });

  it("ignores a rejected recovery read", async () => {
    const refresh = vi.fn().mockRejectedValue(new Error("offline"));
    const { rerender } = renderHook(() => useReconnectRefresh(refresh));

    mocks.status = "reconnecting";
    rerender();
    mocks.status = "connected";
    rerender();

    await Promise.resolve();
    expect(refresh).toHaveBeenCalledTimes(1);
  });
});
