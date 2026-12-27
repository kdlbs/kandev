import { act, renderHook } from "@testing-library/react";
import type { SerializedDockview } from "dockview-react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { useOfficeDockviewLayout } from "./use-office-dockview-layout";

vi.mock("@/lib/state/layout-manager", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/state/layout-manager")>();
  return {
    ...actual,
    applyLayout: vi.fn(() => ({
      centerGroupId: "center",
      rightTopGroupId: "right-top",
      rightBottomGroupId: "right-bottom",
      sidebarGroupId: "sidebar",
    })),
    resolveGroupIds: vi.fn(() => ({
      centerGroupId: "center",
      rightTopGroupId: "right-top",
      rightBottomGroupId: "right-bottom",
      sidebarGroupId: "sidebar",
    })),
  };
});
vi.mock("@/components/task/dockview-layout-setup", () => ({
  setupGroupTracking: vi.fn(),
  setupPortalCleanup: vi.fn(),
}));

afterEach(() => {
  useDockviewStore.setState({ api: null as never });
});

describe("useOfficeDockviewLayout", () => {
  it("restores the desktop layout snapshot after leaving phone mode", () => {
    const snapshot = { grid: { root: { type: "leaf" } } } as unknown as SerializedDockview;
    const api = {
      toJSON: vi.fn(() => snapshot),
      fromJSON: vi.fn(),
      onDidActivePanelChange: vi.fn(),
      onDidAddPanel: vi.fn(),
      onDidRemovePanel: vi.fn(),
      getPanel: vi.fn(),
    };
    const appStore = { getState: () => ({}) } as never;
    const { result, rerender } = renderHook(
      ({ isMobile }) => useOfficeDockviewLayout({ appStore, isMobile }),
      { initialProps: { isMobile: false } },
    );

    act(() => result.current.onReady({ api } as never));
    rerender({ isMobile: true });
    expect(api.toJSON).toHaveBeenCalledTimes(1);

    rerender({ isMobile: false });
    expect(api.fromJSON).toHaveBeenCalledWith(snapshot);
  });
});
