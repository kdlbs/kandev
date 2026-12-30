import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { MaintenanceOperation, MaintenanceOperationState } from "@/lib/types/system";
import {
  maintenanceDismissalStorageKey,
  maintenanceRefreshDelay,
  useMaintenanceDismissal,
  useShrinkDismissal,
} from "./use-maintenance-progress";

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

afterEach(() => {
  window.localStorage.clear();
  vi.restoreAllMocks();
});

describe("maintenanceRefreshDelay", () => {
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2
  it("polls every 5 seconds while an operation is not idle and every 10 seconds otherwise", () => {
    expect(maintenanceRefreshDelay([operation("delivery_cleanup", "running")], null)).toBe(5_000);
    expect(maintenanceRefreshDelay([operation("delivery_cleanup", "checking")], null)).toBe(5_000);
    expect(maintenanceRefreshDelay([operation("delivery_cleanup", "idle")], null)).toBe(10_000);
    expect(maintenanceRefreshDelay(undefined, null)).toBe(10_000);
    expect(
      maintenanceRefreshDelay([operation("delivery_cleanup", "running")], new Error("down")),
    ).toBe(10_000);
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
