import { renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { emitAutomationChanged } from "@/lib/automation-changed";
import { AUTOMATION_EVENT_MAX_WAIT_MS } from "./automation-event-debounce";
import { AUTOMATION_CHANGED_DEBOUNCE_MS, useAutomationChanged } from "./use-automation-changed";

function changed(automationId: string, workspaceId = "ws-1") {
  emitAutomationChanged({ workspace_id: workspaceId, automation_id: automationId });
}

describe("useAutomationChanged", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
  it("refreshes once per burst of changes in its workspace", () => {
    const refresh = vi.fn();
    renderHook(() => useAutomationChanged("ws-1", undefined, refresh));
    changed("auto-1");
    changed("auto-2");
    changed("auto-3", "ws-2");
    expect(refresh).not.toHaveBeenCalled();
    vi.advanceTimersByTime(AUTOMATION_CHANGED_DEBOUNCE_MS);
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
  it("ignores other automations when scoped to one, and stops after unmount", () => {
    const refresh = vi.fn();
    const { unmount } = renderHook(() => useAutomationChanged("ws-1", "auto-1", refresh));
    changed("auto-2");
    vi.advanceTimersByTime(AUTOMATION_CHANGED_DEBOUNCE_MS);
    expect(refresh).not.toHaveBeenCalled();
    changed("auto-1");
    unmount();
    vi.advanceTimersByTime(AUTOMATION_CHANGED_DEBOUNCE_MS);
    expect(refresh).not.toHaveBeenCalled();
  });

  it("keeps refreshing through a sustained burst and once more after it stops", () => {
    const refresh = vi.fn();
    renderHook(() => useAutomationChanged("ws-1", undefined, refresh));
    const step = 200;
    for (let elapsed = 0; elapsed < 5_000; elapsed += step) {
      changed("auto-1");
      vi.advanceTimersByTime(step);
    }
    const duringBurst = refresh.mock.calls.length;
    expect(duringBurst).toBeGreaterThanOrEqual(2);
    changed("auto-1");
    vi.advanceTimersByTime(AUTOMATION_CHANGED_DEBOUNCE_MS);
    expect(refresh.mock.calls.length).toBeGreaterThan(duringBurst);
  });

  it("refreshes within the max wait while a burst keeps the debounce from settling", () => {
    const refresh = vi.fn();
    renderHook(() => useAutomationChanged("ws-1", undefined, refresh));
    const step = 100;
    for (let elapsed = 0; elapsed < AUTOMATION_EVENT_MAX_WAIT_MS; elapsed += step) {
      changed("auto-1");
      vi.advanceTimersByTime(step);
    }
    expect(refresh).toHaveBeenCalledTimes(1);
  });
});
