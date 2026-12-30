import { renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { emitAutomationChanged } from "@/lib/automation-changed";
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
});
