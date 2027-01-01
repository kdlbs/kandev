import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { LIVE_REFRESH_INTERVAL_MS, useLiveRefresh } from "./use-live-refresh";

function setVisibility(value: DocumentVisibilityState) {
  Object.defineProperty(document, "visibilityState", { configurable: true, value });
}

beforeEach(() => {
  vi.useFakeTimers();
  setVisibility("visible");
});

afterEach(() => {
  vi.useRealTimers();
  setVisibility("visible");
});

it("skips a tick while the previous automatic read is pending", async () => {
  let resolve!: () => void;
  const refresh = vi.fn(
    () =>
      new Promise<void>((yes) => {
        resolve = yes;
      }),
  );
  renderHook(() => useLiveRefresh(true, refresh));

  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  expect(refresh).toHaveBeenCalledTimes(1);

  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS * 2);
  });
  expect(refresh).toHaveBeenCalledTimes(1);

  await act(async () => resolve());
  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  expect(refresh).toHaveBeenCalledTimes(2);
});

it("does not let a rejected read block later ticks", async () => {
  const refresh = vi
    .fn<() => Promise<void>>()
    .mockRejectedValueOnce(new Error("offline"))
    .mockResolvedValue(undefined);
  renderHook(() => useLiveRefresh(true, refresh));

  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  expect(refresh).toHaveBeenCalledTimes(1);

  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  expect(refresh).toHaveBeenCalledTimes(2);
});

describe("useLiveRefresh", () => {
  it("re-asks while something is in flight", async () => {
    // A run ends without the page asking, so a row that says "Running" would
    // keep saying it until the user reloaded.
    const refresh = vi.fn();
    renderHook(() => useLiveRefresh(true, refresh));

    await act(async () => {
      await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS * 2);
    });

    expect(refresh).toHaveBeenCalledTimes(2);
  });

  it("makes no requests at all when nothing is running", async () => {
    const refresh = vi.fn();
    renderHook(() => useLiveRefresh(false, refresh));

    await act(async () => {
      await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS * 5);
    });

    expect(refresh).not.toHaveBeenCalled();
  });

  it("skips ticks while the document is hidden and resumes when visible", async () => {
    const refresh = vi.fn();
    renderHook(() => useLiveRefresh(true, refresh));
    setVisibility("hidden");

    await act(async () => {
      await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS * 3);
    });
    expect(refresh).not.toHaveBeenCalled();

    setVisibility("visible");
    await act(async () => {
      await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
    });
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("stops once the last run finishes", async () => {
    const refresh = vi.fn();
    const { rerender } = renderHook(({ active }) => useLiveRefresh(active, refresh), {
      initialProps: { active: true },
    });

    await act(async () => {
      await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
    });
    expect(refresh).toHaveBeenCalledTimes(1);

    rerender({ active: false });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS * 3);
    });

    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("keeps ticking when the caller rebuilds its refresh every render", async () => {
    // Callers construct refresh inline. Depending on it would restart the
    // interval on every render, so it would never actually fire.
    let calls = 0;
    const { rerender } = renderHook(() =>
      useLiveRefresh(true, () => {
        calls += 1;
      }),
    );

    await act(async () => {
      await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS / 2);
    });
    rerender();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS / 2 + 1);
    });

    expect(calls).toBe(1);
  });

  it("calls the newest refresh, not the one it was mounted with", async () => {
    const stale = vi.fn();
    const fresh = vi.fn();
    const { rerender } = renderHook(({ refresh }) => useLiveRefresh(true, refresh), {
      initialProps: { refresh: stale },
    });

    rerender({ refresh: fresh });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
    });

    expect(fresh).toHaveBeenCalledTimes(1);
    expect(stale).not.toHaveBeenCalled();
  });
});
