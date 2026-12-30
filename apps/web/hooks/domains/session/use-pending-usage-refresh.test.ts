import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { usePendingUsageRefresh } from "./use-pending-usage-refresh";

const connection = vi.hoisted(() => ({ status: "connected" }));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) => selector({ connection }),
}));

function mount(waiting = true) {
  const refresh = vi.fn();
  const view = renderHook((props) => usePendingUsageRefresh(props.waiting, refresh), {
    initialProps: { waiting },
  });
  return { refresh, ...view };
}

const advance = (ms: number) => act(() => vi.advanceTimersByTime(ms));

describe("usePendingUsageRefresh", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    connection.status = "connected";
  });
  afterEach(() => vi.useRealTimers());

  it("rereads every five seconds and stops after six reads", () => {
    const { refresh } = mount();
    advance(4999);
    expect(refresh).not.toHaveBeenCalled();
    advance(1);
    expect(refresh).toHaveBeenCalledTimes(1);
    advance(60_000);
    expect(refresh).toHaveBeenCalledTimes(6);
  });

  it("stops when the publication arrives and starts again for the next one", () => {
    const { refresh, rerender } = mount();
    advance(5000);
    rerender({ waiting: false });
    advance(60_000);
    expect(refresh).toHaveBeenCalledTimes(1);
    rerender({ waiting: true });
    advance(60_000);
    expect(refresh).toHaveBeenCalledTimes(7);
  });

  it("waits for the connection and stops after unmount", () => {
    connection.status = "disconnected";
    const { refresh, rerender, unmount } = mount();
    advance(60_000);
    expect(refresh).not.toHaveBeenCalled();
    connection.status = "connected";
    rerender({ waiting: true });
    advance(5000);
    unmount();
    advance(60_000);
    expect(refresh).toHaveBeenCalledTimes(1);
  });
});
