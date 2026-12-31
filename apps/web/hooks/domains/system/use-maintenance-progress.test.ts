import { act, cleanup, renderHook } from "@testing-library/react";
import { focusManager, useQueryClient } from "@tanstack/react-query";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { SystemInfoQueryProvider } from "@/components/system-info-query-provider";
import * as systemApi from "@/lib/api/domains/system-api";
import { registerSystemEventsHandlers } from "@/lib/ws/handlers/system-events";
import type {
  MaintenanceOperation,
  MaintenanceOperationState,
  MaintenanceProgress,
} from "@/lib/types/system";
import { createMaintenanceProgressQueryKey } from "./system-info-query";
import {
  maintenanceDismissalStorageKey,
  maintenanceRefreshDelay,
  useMaintenanceDismissal,
  useMaintenanceProgress,
  useShrinkDismissal,
} from "./use-maintenance-progress";

const mocks = vi.hoisted(() => ({
  apiBaseUrl: "https://backend.example/api",
}));

vi.mock("@/lib/config", () => ({
  getBackendConfig: () => ({ apiBaseUrl: mocks.apiBaseUrl }),
}));
vi.mock("@/lib/api/domains/system-api");

const AUTH = {
  mode: "enabled" as const,
  authenticated: true,
  user: {
    id: "user-1",
    email: "user@example.com",
    display_name: "User",
    role: "admin",
    status: "active",
  },
};
const CONNECTION = {
  status: "connected" as const,
  error: null,
  issueSeverity: "none" as const,
  generation: 0,
};

function setVisibility(state: DocumentVisibilityState) {
  Object.defineProperty(document, "visibilityState", { configurable: true, value: state });
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

function wrapper({ children }: { children: ReactNode }) {
  return createElement(StateProvider, {
    initialState: { auth: AUTH, connection: CONNECTION },
    children: createElement(SystemInfoQueryProvider, {
      bootId: "maintenance-test-boot",
      children,
    }),
  });
}

function useMaintenanceHarness() {
  return {
    progress: useMaintenanceProgress(),
    store: useAppStoreApi(),
    queryClient: useQueryClient(),
  };
}

function idleProgress(): MaintenanceProgress {
  return { operations: [operation("delivery_cleanup", "idle")], shrink: null };
}

async function flushPromises() {
  await act(async () => {
    for (let i = 0; i < 5; i += 1) await Promise.resolve();
    if (vi.isFakeTimers()) await vi.advanceTimersByTimeAsync(0);
  });
}

function dispatchMaintenanceEvent(store: ReturnType<typeof useAppStoreApi>) {
  const handler = registerSystemEventsHandlers(store)["system.database.maintenance.updated"];
  handler?.({
    type: "notification",
    action: "system.database.maintenance.updated",
    payload: {},
  } as never);
}

function operation(kind: string, state: MaintenanceOperationState): MaintenanceOperation {
  return {
    kind,
    state,
    started_at: state === "idle" ? null : "2026-12-30T12:46:20Z",
    processed: 0,
    remaining: null,
    percent: null,
    estimated_seconds_remaining: null,
  };
}

function renderDismissal(operations: MaintenanceOperation[]) {
  return renderHook(({ current }) => useMaintenanceDismissal(current), {
    initialProps: { current: operations },
  });
}

beforeEach(() => {
  vi.mocked(systemApi.fetchMaintenanceProgress).mockReset();
  setVisibility("visible");
  focusManager.setFocused(true);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  window.localStorage.clear();
  setVisibility("visible");
  focusManager.setFocused(true);
  vi.restoreAllMocks();
});

describe("maintenanceRefreshDelay", () => {
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2
  it("polls every 5 seconds while an operation is not idle or after an error and never while idle", () => {
    expect(maintenanceRefreshDelay([operation("delivery_cleanup", "running")], null)).toBe(5_000);
    expect(maintenanceRefreshDelay([operation("delivery_cleanup", "checking")], null)).toBe(5_000);
    expect(maintenanceRefreshDelay([operation("delivery_cleanup", "idle")], null)).toBe(false);
    expect(maintenanceRefreshDelay(undefined, null)).toBe(false);
    expect(
      maintenanceRefreshDelay([operation("delivery_cleanup", "running")], new Error("down")),
    ).toBe(5_000);
  });
});

describe("useMaintenanceProgress polling", () => {
  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-004.4
  it("sends no idle requests and starts polling from the pushed event until operations idle", async () => {
    vi.useFakeTimers();
    const fetchProgress = vi.mocked(systemApi.fetchMaintenanceProgress);
    let runStarted = 0;
    fetchProgress.mockImplementation(async () => {
      if (runStarted === 0) return idleProgress();
      const elapsed = Date.now() - runStarted;
      if (elapsed < 29_000) {
        return { operations: [operation("delivery_cleanup", "checking")], shrink: null };
      }
      if (elapsed < 34_000) {
        return { operations: [operation("delivery_cleanup", "running")], shrink: null };
      }
      return idleProgress();
    });
    const { result } = renderHook(() => useMaintenanceHarness(), { wrapper });
    await flushPromises();
    expect(fetchProgress).toHaveBeenCalledTimes(1);
    expect(result.current.progress.operations[0]?.state).toBe("idle");

    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000);
    });
    expect(fetchProgress).toHaveBeenCalledTimes(1);

    runStarted = Date.now();
    act(() => dispatchMaintenanceEvent(result.current.store));
    await flushPromises();
    expect(fetchProgress).toHaveBeenCalledTimes(2);
    expect(result.current.progress.operations[0]?.state).toBe("checking");

    await act(async () => {
      await vi.advanceTimersByTimeAsync(29_999);
    });
    expect(result.current.progress.operations[0]?.state).toBe("checking");
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10);
    });
    await flushPromises();
    expect(result.current.progress.operations[0]?.state).toBe("running");
    const afterRunning = fetchProgress.mock.calls.length;

    await act(async () => {
      await vi.advanceTimersByTimeAsync(5_000);
    });
    await flushPromises();
    expect(result.current.progress.operations[0]?.state).toBe("idle");
    const afterIdle = fetchProgress.mock.calls.length;
    expect(afterIdle).toBeGreaterThan(afterRunning);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000);
    });
    expect(fetchProgress).toHaveBeenCalledTimes(afterIdle);
  });
});

describe("useMaintenanceProgress invalidation", () => {
  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-004.4
  it("starts a fresh read after an event arrives during a pending read and covers every identity", async () => {
    vi.useFakeTimers();
    const fetchProgress = vi.mocked(systemApi.fetchMaintenanceProgress);
    const pending = deferred<MaintenanceProgress>();
    const fresh: MaintenanceProgress = {
      operations: [operation("delivery_cleanup", "running")],
      shrink: null,
    };
    fetchProgress.mockReturnValueOnce(pending.promise).mockResolvedValue(fresh);
    const { result } = renderHook(() => useMaintenanceHarness(), { wrapper });
    await flushPromises();
    expect(fetchProgress).toHaveBeenCalledTimes(1);

    const otherKey = createMaintenanceProgressQueryKey({
      apiBaseUrl: "https://other.example/api",
      bootId: "other-boot",
      authMode: "enabled",
      authenticated: true,
      userId: "user-2",
    });
    result.current.queryClient.setQueryData(otherKey, idleProgress());

    act(() => dispatchMaintenanceEvent(result.current.store));
    await flushPromises();
    expect(fetchProgress).toHaveBeenCalledTimes(2);
    expect(result.current.progress.operations[0]?.state).toBe("running");
    expect(result.current.queryClient.getQueryState(otherKey)?.isInvalidated).toBe(true);
  });

  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-004.4
  it("invalidates the query once when the connection returns", async () => {
    vi.useFakeTimers();
    const fetchProgress = vi.mocked(systemApi.fetchMaintenanceProgress);
    fetchProgress.mockResolvedValue(idleProgress());
    const { result } = renderHook(() => useMaintenanceHarness(), { wrapper });
    await flushPromises();
    expect(fetchProgress).toHaveBeenCalledTimes(1);

    act(() => result.current.store.getState().setConnectionStatus("reconnecting", null));
    act(() => result.current.store.getState().setConnectionStatus("connected", null));
    await flushPromises();
    expect(fetchProgress).toHaveBeenCalledTimes(2);
  });

  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-004.4
  it("reads once for one event seen by two mounted observers", async () => {
    vi.useFakeTimers();
    const fetchProgress = vi.mocked(systemApi.fetchMaintenanceProgress);
    fetchProgress.mockResolvedValue(idleProgress());
    const { result } = renderHook(
      () => ({ first: useMaintenanceHarness(), second: useMaintenanceHarness() }),
      { wrapper },
    );
    await flushPromises();
    expect(fetchProgress).toHaveBeenCalledTimes(1);

    act(() => dispatchMaintenanceEvent(result.current.first.store));
    await flushPromises();
    expect(fetchProgress).toHaveBeenCalledTimes(2);
  });

  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-004.4
  it("pauses maintenance polling while the document is hidden", async () => {
    vi.useFakeTimers();
    const fetchProgress = vi.mocked(systemApi.fetchMaintenanceProgress);
    fetchProgress.mockResolvedValue({
      operations: [operation("delivery_cleanup", "checking")],
      shrink: null,
    });
    const { result } = renderHook(() => useMaintenanceHarness(), { wrapper });
    await flushPromises();
    expect(fetchProgress).toHaveBeenCalledTimes(1);

    setVisibility("hidden");
    document.dispatchEvent(new Event("visibilitychange"));
    act(() => focusManager.setFocused(false));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000);
    });
    expect(fetchProgress).toHaveBeenCalledTimes(1);
    expect(result.current.progress.operations[0]?.state).toBe("checking");
  });
});

describe("useMaintenanceDismissal", () => {
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.4
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.8
  it("keeps a closed notice hidden until its operation idles, without touching other operations", () => {
    const first = renderDismissal([
      operation("delivery_cleanup", "running"),
      operation("second_operation", "running"),
    ]);
    act(() => first.result.current.close("delivery_cleanup"));
    expect(first.result.current.isClosed("delivery_cleanup")).toBe(true);
    expect(first.result.current.isClosed("second_operation")).toBe(false);
    first.unmount();

    // A reload or a Kandev restart starts at checking and must keep the notice hidden.
    const reloaded = renderDismissal([operation("delivery_cleanup", "checking")]);
    expect(reloaded.result.current.isClosed("delivery_cleanup")).toBe(true);
    reloaded.rerender({ current: [operation("delivery_cleanup", "running")] });
    expect(reloaded.result.current.isClosed("delivery_cleanup")).toBe(true);

    reloaded.rerender({ current: [operation("delivery_cleanup", "idle")] });
    expect(reloaded.result.current.isClosed("delivery_cleanup")).toBe(false);
    reloaded.rerender({ current: [operation("delivery_cleanup", "running")] });
    expect(reloaded.result.current.isClosed("delivery_cleanup")).toBe(false);
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.4
  it("scopes the stored dismissal to one user", () => {
    expect(maintenanceDismissalStorageKey("user-a")).not.toBe(
      maintenanceDismissalStorageKey("user-b"),
    );

    const hook = renderDismissal([operation("delivery_cleanup", "running")]);
    act(() => hook.result.current.close("delivery_cleanup"));
    const keys = Array.from({ length: window.localStorage.length }, (_, index) =>
      window.localStorage.key(index),
    );
    const stored = keys.filter((key) => key?.startsWith("kandev:"));
    expect(stored).toEqual([maintenanceDismissalStorageKey("mode:disabled")]);
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.4
  it("hides the notice for the page even when storage is unavailable", () => {
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("quota exceeded");
    });
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("storage disabled");
    });

    const hook = renderDismissal([operation("delivery_cleanup", "running")]);
    expect(() => act(() => hook.result.current.close("delivery_cleanup"))).not.toThrow();
    expect(hook.result.current.isClosed("delivery_cleanup")).toBe(true);
  });
});

describe("useShrinkDismissal", () => {
  const shrink = (finishedAt: string) => ({
    finished_at: finishedAt,
    reusable_bytes: 5 * 1024 ** 3,
    database_bytes: 20 * 1024 ** 3,
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.4
  it("stays closed for the same finish time and suggests again after a later run", () => {
    const first = renderHook(({ current }) => useShrinkDismissal(current), {
      initialProps: { current: shrink("2026-12-30T12:46:20Z") as ReturnType<typeof shrink> | null },
    });
    act(() => first.result.current.close());
    expect(first.result.current.isClosed).toBe(true);
    first.unmount();

    const remounted = renderHook(({ current }) => useShrinkDismissal(current), {
      initialProps: { current: shrink("2026-12-30T12:46:20Z") as ReturnType<typeof shrink> | null },
    });
    expect(remounted.result.current.isClosed).toBe(true);
    remounted.rerender({ current: shrink("2026-12-30T14:00:00Z") });
    expect(remounted.result.current.isClosed).toBe(false);
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.4
  it("is never closed without a suggestion", () => {
    const hook = renderHook(() => useShrinkDismissal(null));
    expect(hook.result.current.isClosed).toBe(false);
  });
});
