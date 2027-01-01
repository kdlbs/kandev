import { requireRootSplitview as getRootSplitview } from "@/lib/state/layout-manager/dockview-test-host.test-helpers";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { DockviewApi } from "dockview-react";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { registerDockviewRoot, unregisterDockviewRoot } from "@/lib/state/dockview-measure";
import {
  RIGHT_BOTTOM_GROUP,
  RIGHT_TOP_GROUP,
  CENTER_GROUP,
  applyLayout,
  clearAllPinnedTargets,
  getPinnedTarget,
  setPinnedTarget,
  type LayoutState,
} from "@/lib/state/layout-manager";
import {
  disposeDockview,
  mountDockview,
} from "@/lib/state/layout-manager/dockview-test-host.test-helpers";
import { getManualRightWidth, setManualRightWidth } from "@/lib/local-storage";
import {
  setupGroupTracking,
  setupPortalCleanup,
  setupSashDragCapToggle,
} from "./dockview-layout-setup";

const ENV_ID = "env-orientation";
const UNCONSTRAINED = 1_000_000;
const SESSION_ONE_PANEL_ID = "session:session-1";

const storeState = vi.hoisted(() => {
  const state = {
    isRestoringLayout: false,
    preMaximizeLayout: null,
    sidebarVisible: false,
    currentLayoutEnvId: "env-orientation" as string | null,
    pinnedWidths: new Map<string, number>(),
    setPinnedWidth: vi.fn(),
    refreshRightPaneState: vi.fn(),
    activeGroupId: null as string | null,
    scrollTarget: null as null | { sessionId: string; token: number; hostPanelId: string },
  };
  return Object.assign(state, {
    clearScrollTargetForOwner: vi.fn((sessionId: string, hostPanelId: string) => {
      if (
        state.scrollTarget?.sessionId === sessionId &&
        state.scrollTarget.hostPanelId === hostPanelId
      ) {
        state.scrollTarget = null;
      }
    }),
    exitMaximizedLayout: vi.fn(),
  });
});
const mockRelease = vi.hoisted(() => vi.fn());

vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: Object.assign(
    (selector?: (state: typeof storeState) => unknown) =>
      selector ? selector(storeState) : storeState,
    {
      getState: () => storeState,
      setState: vi.fn((patch: Partial<typeof storeState>) => Object.assign(storeState, patch)),
    },
  ),
  captureLayoutApplication: vi.fn(),
}));

vi.mock("@/lib/layout/panel-portal-manager", () => ({
  panelPortalManager: { get: vi.fn(() => undefined), release: mockRelease },
}));

let api: DockviewApi | null = null;
let cleanups: Array<() => void> = [];

beforeEach(() => {
  vi.clearAllMocks();
  clearAllPinnedTargets();
  localStorage.clear();
  sessionStorage.clear();
  storeState.isRestoringLayout = false;
  storeState.currentLayoutEnvId = ENV_ID;
  storeState.scrollTarget = null;
  storeState.pinnedWidths = new Map();
});

afterEach(() => {
  for (const cleanup of cleanups) cleanup();
  cleanups = [];
  if (api) disposeDockview(api);
  api = null;
  document.body.innerHTML = "";
  localStorage.clear();
  sessionStorage.clear();
  clearAllPinnedTargets();
});

/** Agent row above a canonical Files/Changes/plugin row carrying historical pin metadata. */
function layoutOf(rootOrientation: LayoutState["rootOrientation"]): LayoutState {
  return {
    rootOrientation,
    columns: [
      {
        id: "center",
        width: 300,
        groups: [{ id: CENTER_GROUP, panels: [{ id: "chat", component: "chat", title: "Agent" }] }],
      },
      {
        id: "right",
        pinned: true,
        width: 400,
        groups: [
          { id: RIGHT_TOP_GROUP, panels: [{ id: "files", component: "files", title: "Files" }] },
          {
            id: RIGHT_BOTTOM_GROUP,
            panels: [
              {
                id: "plugin:kandev-plugin-prompt-history:prompt-history",
                component: "plugin-panel",
                title: "Prompt History",
                tabComponent: "pluginPanelTab",
                params: { pluginId: "kandev-plugin-prompt-history", panelKey: "prompt-history" },
              },
            ],
          },
        ],
      },
    ],
  };
}

function mountLayout(rootOrientation: LayoutState["rootOrientation"]): DockviewApi {
  const dockview = mountDockview(1400, 700);
  applyLayout(dockview, layoutOf(rootOrientation), new Map(), 1400, 700);
  api = dockview;
  return dockview;
}

function rootSizes(dockview: DockviewApi): number[] {
  const sv = getRootSplitview(dockview);
  return [0, 1].map((index) => sv.getViewSize(index));
}

function nextFrame(): Promise<void> {
  return new Promise((resolve) => requestAnimationFrame(() => resolve()));
}

/** Dockview coalesces `onDidLayoutChange` asynchronously; wait for it and any frame work. */
async function settle(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextFrame();
}

let changeCount = 0;

/** Dockview emits `onDidLayoutChange` for panel changes but not for splitview resizes in jsdom. */
async function emitLayoutChange(dockview: DockviewApi): Promise<void> {
  changeCount += 1;
  dockview.getPanel("chat")!.api.setTitle(`Agent ${changeCount}`);
  await settle();
}

/** Press and release the primary button on the last root sash after moving it. */
async function dragLastRootSash(dockview: DockviewApi, resizeTo: number): Promise<void> {
  const sv = getRootSplitview(dockview);
  const sash = sv.sashes[sv.sashes.length - 1].container as HTMLElement;
  sash.dispatchEvent(new MouseEvent("mousedown", { bubbles: true, button: 0 }));
  sv.resizeView(1, resizeTo);
  sash.dispatchEvent(new MouseEvent("mouseup", { bubbles: true, button: 0 }));
  await settle();
}

/** @covers AC-UI-TASK-LAYOUT-PROFILES-002.6 */
describe("mounted setup with a VERTICAL root", () => {
  it("does not enforce a right-width target on layout changes or cap the right groups", async () => {
    const dockview = mountLayout("VERTICAL");
    setPinnedTarget("right", 250);
    cleanups.push(setupSashDragCapToggle(dockview));

    getRootSplitview(dockview).resizeView(1, 380);
    await emitLayoutChange(dockview);

    expect(rootSizes(dockview)).toEqual([320, 380]);
    expect(dockview.getPanel("files")!.group.maximumWidth).toBeGreaterThan(UNCONSTRAINED);
  });

  it("keeps the manual right width and pinned target when a vertical sash is dragged", async () => {
    const dockview = mountLayout("VERTICAL");
    cleanups.push(setupSashDragCapToggle(dockview));

    await dragLastRootSash(dockview, 380);

    expect(getManualRightWidth(ENV_ID)).toBeNull();
    expect(getPinnedTarget("right")).toBeUndefined();
    expect(rootSizes(dockview)[1]).toBe(380);
  });

  it("does not record a row extent as the tracked right width", async () => {
    setManualRightWidth(ENV_ID, 240);
    const dockview = mountLayout("VERTICAL");

    cleanups.push(setupGroupTracking(dockview));
    getRootSplitview(dockview).resizeView(1, 380);
    await emitLayoutChange(dockview);

    expect(storeState.setPinnedWidth).not.toHaveBeenCalled();
  });

  it("does not turn a window resize into a stock right-width target", async () => {
    const dockview = mountLayout("VERTICAL");
    cleanups.push(setupSashDragCapToggle(dockview));
    const { setupContainerResizeSync } = await import("./dockview-layout-setup");
    cleanups.push(setupContainerResizeSync(dockview));

    window.dispatchEvent(new Event("resize"));
    await settle();

    expect(getPinnedTarget("right")).toBeUndefined();
  });
});

/** @covers AC-UI-TASK-LAYOUT-PROFILES-001.10 */
describe.each([["HORIZONTAL" as const], [undefined]])(
  "mounted setup with a %s root",
  (rootOrientation) => {
    it("still enforces the right target and persists a dragged right width", async () => {
      const dockview = mountLayout(rootOrientation);
      setPinnedTarget("right", 250);
      cleanups.push(setupSashDragCapToggle(dockview));
      cleanups.push(setupGroupTracking(dockview));

      getRootSplitview(dockview).resizeView(1, 400);
      await emitLayoutChange(dockview);
      expect(rootSizes(dockview)[1]).toBe(250);

      await dragLastRootSash(dockview, 300);

      expect(getManualRightWidth(ENV_ID)).toBe(300);
      expect(getPinnedTarget("right")).toBe(300);
      expect(dockview.getPanel("files")!.group.maximumWidth).toBeLessThan(UNCONSTRAINED);
    });
  },
);

it("measures once before layout writes and remeasures on the next resize", () => {
  storeState.currentLayoutEnvId = null;
  const root = document.createElement("div");
  const grid = document.createElement("div");
  grid.className = "dv-dockview";
  root.appendChild(grid);
  document.body.appendChild(root);
  let width = 1200;
  const geometryReads: string[] = [];
  Object.defineProperty(grid, "clientWidth", {
    get: () => {
      geometryReads.push("read");
      return width;
    },
  });
  let onLayout = () => {};
  const resizeView = vi.fn();
  const setConstraints = vi.fn((_constraints: { maximumWidth: number; minimumWidth: number }) =>
    geometryReads.push("write"),
  );
  const rightGroup = {
    id: RIGHT_TOP_GROUP,
    panels: [{ id: "files" }],
    api: { setConstraints },
  };
  const dockview = {
    width: 2000,
    hasMaximizedGroup: () => false,
    groups: [rightGroup],
    getPanel: () => undefined,
    component: {
      gridview: {
        root: {
          children: [
            { view: { id: "group-center", panels: [{ id: "chat" }] } },
            { view: rightGroup },
          ],
          splitview: {
            length: 2,
            getViewSize: () => 300,
            resizeView,
          },
        },
      },
    },
    onDidLayoutChange: (listener: () => void) => {
      onLayout = listener;
      return { dispose: vi.fn() };
    },
  } as unknown as DockviewApi;
  registerDockviewRoot(dockview, root);
  setPinnedTarget("right", 450);
  const dispose = setupSashDragCapToggle(dockview);
  try {
    geometryReads.length = 0;
    onLayout();
    expect(geometryReads).toEqual(["read", "write"]);
    expect(resizeView).toHaveBeenLastCalledWith(1, 450);
    expect(setConstraints).toHaveBeenLastCalledWith({ maximumWidth: 720, minimumWidth: 180 });
    width = 500;
    geometryReads.length = 0;
    onLayout();
    expect(geometryReads).toEqual(["read", "write"]);
    expect(setConstraints).toHaveBeenLastCalledWith({ maximumWidth: 180, minimumWidth: 180 });
    expect(resizeView).toHaveBeenLastCalledWith(1, 180);
  } finally {
    dispose();
    unregisterDockviewRoot(dockview);
  }
});

type RemoveHandler = (panel: { id: string }) => void;

/** Builds a fake dockview API that captures removal handlers and exposes fireRemoval. */
function makeApi() {
  const handlers: RemoveHandler[] = [];
  return {
    onDidRemovePanel: (handler: RemoveHandler) => {
      handlers.push(handler);
      return { dispose: () => {} };
    },
    panels: [] as Array<{ id: string }>,
    hasMaximizedGroup: () => false,
    /** Fires every captured onDidRemovePanel handler with the given panel. */
    fireRemoval(panel: { id: string }) {
      for (const handler of handlers) handler(panel);
    },
  };
}

/** Builds a minimal zustand store whose state exposes the given active session id. */
function makeAppStore(activeSessionId: string): StoreApi<AppState> {
  return {
    getState: () => ({ tasks: { activeSessionId } }) as unknown as AppState,
  } as StoreApi<AppState>;
}

beforeEach(() => {
  vi.clearAllMocks();
  storeState.isRestoringLayout = false;
  storeState.scrollTarget = null;
});

describe("setupPortalCleanup — scroll-target teardown", () => {
  it("clears the removed session's target when a session:<id> panel is removed", () => {
    const api = makeApi();
    setupPortalCleanup(api as never, makeAppStore("session-1"));

    api.fireRemoval({ id: "session:session-7" });

    expect(storeState.clearScrollTargetForOwner).toHaveBeenCalledWith(
      "session-7",
      "session:session-7",
    );
  });

  it("clears by the active session when the canonical chat panel is removed", () => {
    const api = makeApi();
    setupPortalCleanup(api as never, makeAppStore("session-9"));

    api.fireRemoval({ id: "chat" });

    expect(storeState.clearScrollTargetForOwner).toHaveBeenCalledWith("session-9", "chat");
  });

  it("leaves targets intact when an unrelated panel is removed", () => {
    const api = makeApi();
    setupPortalCleanup(api as never, makeAppStore("session-1"));

    api.fireRemoval({ id: "files" });

    expect(storeState.clearScrollTargetForOwner).not.toHaveBeenCalled();
  });

  it("clears the removed session only, never the other sessions' targets", () => {
    const api = makeApi();
    setupPortalCleanup(api as never, makeAppStore("session-active"));

    api.fireRemoval({ id: "session:session-a" });

    expect(storeState.clearScrollTargetForOwner).toHaveBeenCalledTimes(1);
    expect(storeState.clearScrollTargetForOwner).toHaveBeenCalledWith(
      "session-a",
      "session:session-a",
    );
  });

  it("clears the latest target when its panel is removed", () => {
    // Task 03 teardown policy: removal clears by session and owner (no token),
    // so the latest target is invalidated before a stale consumer can use it.
    const api = makeApi();
    setupPortalCleanup(api as never, makeAppStore("session-1"));
    storeState.scrollTarget = {
      sessionId: "session-1",
      token: 2,
      hostPanelId: SESSION_ONE_PANEL_ID,
    };

    api.fireRemoval({ id: SESSION_ONE_PANEL_ID });

    expect(storeState.clearScrollTargetForOwner).toHaveBeenCalledWith(
      "session-1",
      SESSION_ONE_PANEL_ID,
    );
    expect(storeState.scrollTarget).toBeNull();
  });

  it("leaves the latest target intact when an unrelated session's panel is removed", () => {
    const api = makeApi();
    setupPortalCleanup(api as never, makeAppStore("session-1"));
    storeState.scrollTarget = {
      sessionId: "session-1",
      token: 2,
      hostPanelId: SESSION_ONE_PANEL_ID,
    };

    api.fireRemoval({ id: "session:session-9" });

    expect(storeState.scrollTarget).toEqual({
      sessionId: "session-1",
      token: 2,
      hostPanelId: SESSION_ONE_PANEL_ID,
    });
  });
});

describe("setupPortalCleanup — scroll-target teardown during restore", () => {
  it("runs the clear even while a layout restore is in progress (before the restore guard)", () => {
    storeState.isRestoringLayout = true;
    const api = makeApi();
    setupPortalCleanup(api as never, makeAppStore("session-1"));

    api.fireRemoval({ id: "session:session-3" });
    api.fireRemoval({ id: "chat" });

    expect(storeState.clearScrollTargetForOwner).toHaveBeenCalledWith(
      "session-3",
      "session:session-3",
    );
    expect(storeState.clearScrollTargetForOwner).toHaveBeenCalledWith("session-1", "chat");
  });

  it("clears the target during a restore detach that keeps the host portal alive", () => {
    // Task 03 persistent-portal restore: `fromJSON` DETACHES the canonical
    // chat slot but deliberately does NOT release its portal, so the
    // TaskChatPanel host stays MOUNTED and its unmount cleanup never runs.
    // The removal-path clear (before the restore guard) is the only cleanup —
    // assert both halves: the target IS cleared and the portal is NOT
    // released (host stays mounted).
    storeState.isRestoringLayout = true;
    const api = makeApi();
    setupPortalCleanup(api as never, makeAppStore("session-1"));

    api.fireRemoval({ id: "chat" });

    expect(storeState.clearScrollTargetForOwner).toHaveBeenCalledWith("session-1", "chat");
    expect(mockRelease).not.toHaveBeenCalled();
  });

  it("integration: restore detach keeps the REAL portal host mounted while the removal path clears", async () => {
    // Exercise the actual PanelPortalManager lifecycle instead of only the
    // mocked removal handler: the canonical chat host acquires a portal
    // (stays mounted), the restore detaches the slot and fires the removal,
    // and the clear must run while the portal entry survives.
    const { panelPortalManager: realManager } = await vi.importActual<
      typeof import("@/lib/layout/panel-portal-manager")
    >("@/lib/layout/panel-portal-manager");
    storeState.isRestoringLayout = true;
    const api = makeApi();
    setupPortalCleanup(api as never, makeAppStore("session-1"));

    realManager.acquire("chat", "chat", {}, { component: "chat" } as never);
    expect(realManager.has("chat")).toBe(true);

    api.fireRemoval({ id: "chat" });

    expect(storeState.clearScrollTargetForOwner).toHaveBeenCalledWith("session-1", "chat");
    // Detach without release: the portal entry (host) is retained.
    expect(mockRelease).not.toHaveBeenCalled();
    expect(realManager.has("chat")).toBe(true);
    realManager.release("chat");
  });

  it("does not clear without an active session when the canonical chat is removed", () => {
    const api = makeApi();
    setupPortalCleanup(api as never, makeAppStore(""));

    api.fireRemoval({ id: "chat" });

    expect(storeState.clearScrollTargetForOwner).not.toHaveBeenCalled();
  });
});
