/* eslint-disable max-lines-per-function -- the hook suite shares one fake Dockview harness and frame driver. */
import { act, cleanup, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import type { DockviewApi } from "dockview-react";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import { useDockviewStore } from "@/lib/state/dockview-store";
import type { AppState } from "@/lib/state/store";
import {
  clearAgentsPanelAutoSession,
  getAgentsPanelAutoSession,
  markAgentsPanelClosedByUser,
  setAgentsPanelAutoSession,
  wasAgentsPanelClosedByUser,
} from "@/lib/agents-panel-storage";
import { CENTER_GROUP, RIGHT_TOP_GROUP } from "@/lib/state/layout-manager";
import {
  AGENTS_PANEL_ID,
  resolveAgentsPanelAction,
  syncAgentsPanel,
  useSyncAgentsPanel,
  type SyncAgentsPanelOptions,
} from "./dockview-agents-panel-sync";

const SESSION_A = "session-a";
const SESSION_B = "session-b";
const TASK_ID = "task-1";
const WORKSPACE_ID = "workspace-1";
const TITLE = "Agents";

type FakePanel = {
  id: string;
  component: string;
  title?: string;
  params?: Record<string, unknown>;
  group: { id: string; activePanel?: string };
  isActive: boolean;
  api: {
    component: string;
    close: () => void;
    setActive: () => void;
    updateParameters: (params: Record<string, unknown>) => void;
  };
};

type FakeApi = {
  api: DockviewApi;
  addPanel: ReturnType<typeof vi.fn>;
  close: ReturnType<typeof vi.fn>;
  panels: FakePanel[];
  fireRemove: (panel: FakePanel) => void;
  setGroupIds: (ids: string[]) => void;
};

function makeFakeApi(
  options: {
    panelExists?: boolean;
    groupIds?: string[];
    activePanelId?: string;
  } = {},
): FakeApi {
  const groupIds = options.groupIds ?? [CENTER_GROUP, RIGHT_TOP_GROUP];
  const groups = groupIds.map((id) => ({
    id,
    ...(id === RIGHT_TOP_GROUP ? { activePanel: "files" } : {}),
  }));
  const panels: FakePanel[] = [];
  const close = vi.fn();
  const removeListeners = new Set<(panel: FakePanel) => void>();
  let activePanel = options.activePanelId ?? "chat";
  const fakePanels = new Map<string, FakePanel>();
  if (activePanel === "chat") {
    fakePanels.set("chat", {
      id: "chat",
      component: "chat",
      group: { id: CENTER_GROUP },
      isActive: true,
      api: {
        component: "chat",
        close: vi.fn(),
        setActive: () => {
          activePanel = "chat";
        },
        updateParameters: vi.fn(),
      },
    });
  }

  function removePanel(panel: FakePanel) {
    const index = panels.indexOf(panel);
    if (index >= 0) panels.splice(index, 1);
    fakePanels.delete(panel.id);
    for (const listener of removeListeners) listener(panel);
  }

  const addPanel = vi.fn((opts: Record<string, unknown>) => {
    const position = opts.position as { referenceGroup?: string } | undefined;
    const panel: FakePanel = {
      id: String(opts.id),
      component: String(opts.component),
      title: typeof opts.title === "string" ? opts.title : undefined,
      params: { ...((opts.params as Record<string, unknown> | undefined) ?? {}) },
      group: { id: position?.referenceGroup ?? CENTER_GROUP, activePanel: "files" },
      isActive: !opts.inactive,
      api: {
        component: String(opts.component),
        close: () => {
          close();
          removePanel(panel);
        },
        setActive: () => {
          for (const item of [...panels, ...fakePanels.values()]) item.isActive = false;
          panel.isActive = true;
          activePanel = panel.id;
        },
        updateParameters: (params) => {
          panel.params = { ...panel.params, ...params };
        },
      },
    };
    panels.push(panel);
    fakePanels.set(panel.id, panel);
    return panel;
  });

  if (options.panelExists) {
    const panel: FakePanel = {
      id: AGENTS_PANEL_ID,
      component: "subagents",
      group: { id: RIGHT_TOP_GROUP, activePanel: "files" },
      isActive: false,
      api: {
        component: "subagents",
        close: () => {
          close();
          removePanel(panel);
        },
        setActive: () => {
          panel.isActive = true;
          activePanel = panel.id;
        },
        updateParameters: (params) => {
          panel.params = { ...panel.params, ...params };
        },
      },
    };
    panels.push(panel);
    fakePanels.set(panel.id, panel);
  }

  const api = {
    get panels() {
      return [...fakePanels.values(), ...panels.filter((p) => !fakePanels.has(p.id))];
    },
    get activePanel() {
      return fakePanels.get(activePanel);
    },
    get groups() {
      return groups;
    },
    getPanel: (id: string) => fakePanels.get(id),
    addPanel,
    removePanel: (panel: FakePanel) => removePanel(panel),
    onDidRemovePanel: (listener: (panel: FakePanel) => void) => {
      removeListeners.add(listener);
      return { dispose: () => removeListeners.delete(listener) };
    },
  } as unknown as DockviewApi;
  return {
    api,
    addPanel,
    close,
    panels,
    fireRemove: (panel: FakePanel) => {
      for (const listener of removeListeners) listener(panel);
    },
    setGroupIds: (ids: string[]) => {
      groups.splice(0, groups.length, ...ids.map((id) => ({ id })));
    },
  };
}

function sync(api: DockviewApi, overrides: Partial<SyncAgentsPanelOptions> = {}) {
  const agentsRunning = overrides.agentsRunning ?? true;
  return syncAgentsPanel(api, {
    sessionId: SESSION_A,
    settingsLoaded: true,
    rosterLoaded: true,
    agentsRunning,
    hasAgents: overrides.hasAgents ?? agentsRunning,
    isRestoringLayout: false,
    isMaximized: false,
    ...overrides,
  });
}

describe("resolveAgentsPanelAction", () => {
  const base = {
    settingsLoaded: true,
    rosterLoaded: true,
    hasActiveSession: true,
    agentsRunning: true,
    hasAgents: true,
    panelExists: false,
    autoSessionId: null,
    activeSessionId: SESSION_A,
    closedByUser: false,
    isRestoringLayout: false,
    isMaximized: false,
    rightGroupExists: true,
  };

  it.each([
    ["adds when the session has running agents", base, "add"],
    ["waits for settings", { ...base, settingsLoaded: false }, "none"],
    ["waits for the roster read", { ...base, rosterLoaded: false }, "none"],
    ["waits during restore", { ...base, isRestoringLayout: true }, "none"],
    ["waits while maximized", { ...base, isMaximized: true }, "none"],
    ["does nothing without a right top group", { ...base, rightGroupExists: false }, "none"],
    ["does nothing without an active session", { ...base, hasActiveSession: false }, "none"],
    ["does nothing without running agents", { ...base, agentsRunning: false }, "none"],
    ["does nothing when the session closed the panel", { ...base, closedByUser: true }, "none"],
    [
      "keeps an automatically added panel after its agents finish",
      {
        ...base,
        panelExists: true,
        autoSessionId: SESSION_A,
        agentsRunning: false,
        hasAgents: true,
      },
      "none",
    ],
    [
      "claims the automatic panel for the new running session",
      {
        ...base,
        panelExists: true,
        autoSessionId: SESSION_A,
        activeSessionId: SESSION_B,
      },
      "claim",
    ],
    [
      "removes an automatic panel on a session without agents",
      {
        ...base,
        panelExists: true,
        autoSessionId: SESSION_A,
        activeSessionId: SESSION_B,
        agentsRunning: false,
        hasAgents: false,
      },
      "remove",
    ],
    [
      "keeps a user-opened panel on a session without agents",
      {
        ...base,
        panelExists: true,
        autoSessionId: null,
        activeSessionId: SESSION_B,
        agentsRunning: false,
      },
      "none",
    ],
    [
      "does not leave an auto tab visible for a session the user closed",
      {
        ...base,
        panelExists: true,
        autoSessionId: SESSION_A,
        activeSessionId: SESSION_B,
        closedByUser: true,
      },
      "remove",
    ],
  ] as const)("%s", (_name, input, expected) => {
    expect(resolveAgentsPanelAction(input)).toBe(expected);
  });
});

describe("syncAgentsPanel", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it("adds an inactive tab to the right top group and records automatic presence", () => {
    const fake = makeFakeApi();
    expect(sync(fake.api)).toBe(true);

    expect(fake.addPanel).toHaveBeenCalledWith(
      expect.objectContaining({
        id: AGENTS_PANEL_ID,
        component: "subagents",
        title: TITLE,
        inactive: true,
        position: { referenceGroup: RIGHT_TOP_GROUP },
        params: { sessionId: SESSION_A },
      }),
    );
    expect(fake.api.activePanel?.id).toBe("chat");
    expect(getAgentsPanelAutoSession()).toBe(SESSION_A);
  });

  it("does not add while restoring, maximized, closed, loading, or without the right group", () => {
    for (const overrides of [
      { settingsLoaded: false },
      { rosterLoaded: false },
      { agentsRunning: false },
      { isRestoringLayout: true },
      { isMaximized: true },
    ]) {
      const fake = makeFakeApi();
      expect(sync(fake.api, overrides)).toBe(false);
      expect(fake.addPanel).not.toHaveBeenCalled();
    }
    const closed = makeFakeApi();
    markAgentsPanelClosedByUser(SESSION_A);
    expect(sync(closed.api)).toBe(false);
    expect(closed.addPanel).not.toHaveBeenCalled();

    const absent = makeFakeApi({ groupIds: [CENTER_GROUP] });
    expect(sync(absent.api)).toBe(false);
    expect(absent.addPanel).not.toHaveBeenCalled();
  });

  it("keeps an automatic panel when agents finish, then removes it on a session without agents", () => {
    const fake = makeFakeApi({ panelExists: true });
    setAgentsPanelAutoSession(SESSION_A);
    expect(sync(fake.api, { agentsRunning: false, hasAgents: true })).toBe(false);
    expect(fake.close).not.toHaveBeenCalled();

    expect(
      sync(fake.api, {
        sessionId: SESSION_B,
        agentsRunning: false,
        hasAgents: false,
      }),
    ).toBe(true);
    expect(fake.close).toHaveBeenCalledOnce();
    expect(getAgentsPanelAutoSession()).toBeNull();
    expect(wasAgentsPanelClosedByUser(SESSION_B)).toBe(false);
  });

  it("marks programmatic removal so the hook does not record it as a user close", () => {
    const fake = makeFakeApi({ panelExists: true });
    setAgentsPanelAutoSession(SESSION_A);
    const states: boolean[] = [];
    sync(fake.api, {
      sessionId: SESSION_B,
      agentsRunning: false,
      onProgrammaticRemovalChange: (value) => states.push(value),
    });
    expect(states).toEqual([true, false]);
    expect(fake.close).toHaveBeenCalledOnce();
  });

  it("claims the panel for a new running session without moving focus", () => {
    const fake = makeFakeApi({ panelExists: true });
    setAgentsPanelAutoSession(SESSION_A);
    expect(sync(fake.api, { sessionId: SESSION_B, agentsRunning: true })).toBe(true);
    expect(fake.close).not.toHaveBeenCalled();
    expect(fake.addPanel).not.toHaveBeenCalled();
    expect(getAgentsPanelAutoSession()).toBe(SESSION_B);
  });

  it("keeps a user-opened panel on a session without agents", () => {
    const fake = makeFakeApi({ panelExists: true });
    expect(
      sync(fake.api, {
        sessionId: SESSION_B,
        agentsRunning: false,
      }),
    ).toBe(false);
    expect(fake.close).not.toHaveBeenCalled();
  });
});

// --- Hook tests -------------------------------------------------------------

const roster = vi.hoisted(() => ({
  loaded: true,
  running: 0,
  reload: vi.fn(),
}));

vi.mock("@/hooks/domains/session/use-subagents", () => ({
  useSubagents: (sessionId: string | null) => ({
    agents: [],
    counts: { running: roster.running, failed: 0 },
    isInitialLoading: !roster.loaded,
    loadError: false,
    reload: roster.reload,
    sessionId,
  }),
}));

let appStore: StoreApi<AppState>;
function Harness() {
  appStore = useAppStoreApi();
  useSyncAgentsPanel();
  return null;
}

const pendingFrames = new Map<number, FrameRequestCallback>();
let nextFrameId = 0;

function flushFrame() {
  act(() => {
    const due = [...pendingFrames.entries()];
    for (const [id, callback] of due) {
      pendingFrames.delete(id);
      callback(0);
    }
  });
}

function flushAllFrames() {
  while (pendingFrames.size > 0) flushFrame();
}

function renderHook(overrides: Partial<AppState> = {}) {
  render(
    <StateProvider
      initialState={{
        ...defaultState,
        tasks: {
          ...defaultState.tasks,
          activeTaskId: TASK_ID,
          activeSessionId: SESSION_A,
        },
        workspaces: { ...defaultState.workspaces, activeId: WORKSPACE_ID },
        userSettings: { ...defaultState.userSettings, loaded: true },
        ...overrides,
      }}
    >
      <Harness />
    </StateProvider>,
  );
}

function setDockview(fake: FakeApi, overrides: Record<string, unknown> = {}) {
  useDockviewStore.setState({
    api: fake.api,
    centerGroupId: CENTER_GROUP,
    isRestoringLayout: false,
    preMaximizeLayout: null,
    rightTopGroupId: RIGHT_TOP_GROUP,
    ...overrides,
  });
}

describe("useSyncAgentsPanel", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    pendingFrames.clear();
    nextFrameId = 0;
    roster.loaded = true;
    roster.running = 0;
    roster.reload.mockReset();
    vi.spyOn(window, "requestAnimationFrame").mockImplementation((callback) => {
      const id = ++nextFrameId;
      pendingFrames.set(id, callback);
      return id;
    });
    vi.spyOn(window, "cancelAnimationFrame").mockImplementation((id) => {
      pendingFrames.delete(id);
    });
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    useDockviewStore.setState({ api: null, preMaximizeLayout: null });
  });

  it("auto-adds after settings and roster loading, inactive and without focus steal", () => {
    const fake = makeFakeApi();
    setDockview(fake);
    renderHook();

    flushAllFrames();
    expect(fake.addPanel).not.toHaveBeenCalled();

    roster.running = 1;
    act(() => {
      appStore.setState({
        userSettings: { ...appStore.getState().userSettings, loaded: false },
      });
    });
    flushAllFrames();
    expect(fake.addPanel).not.toHaveBeenCalled();

    act(() => {
      appStore.setState({
        userSettings: { ...appStore.getState().userSettings, loaded: true },
      });
    });
    flushAllFrames();

    expect(fake.addPanel).toHaveBeenCalledWith(
      expect.objectContaining({
        id: AGENTS_PANEL_ID,
        component: "subagents",
        inactive: true,
        position: { referenceGroup: RIGHT_TOP_GROUP },
      }),
    );
    expect(fake.api.activePanel?.id).toBe("chat");
    expect(getAgentsPanelAutoSession()).toBe(SESSION_A);
  });

  it("waits for roster loading before adding and while maximized/restoring", () => {
    const fake = makeFakeApi();
    setDockview(fake);
    roster.running = 1;
    roster.loaded = false;
    renderHook();

    flushAllFrames();
    expect(fake.addPanel).not.toHaveBeenCalled();

    roster.loaded = true;
    act(() => {
      useDockviewStore.setState({ isRestoringLayout: true });
    });
    flushAllFrames();
    expect(fake.addPanel).not.toHaveBeenCalled();

    act(() => {
      useDockviewStore.setState({
        isRestoringLayout: false,
        preMaximizeLayout: {} as never,
      });
    });
    flushAllFrames();
    expect(fake.addPanel).not.toHaveBeenCalled();

    act(() => {
      useDockviewStore.setState({ preMaximizeLayout: null });
    });
    flushAllFrames();
    expect(fake.addPanel).toHaveBeenCalledOnce();
  });

  it("removes an automatic panel for a session without agents without recording a close", () => {
    const fake = makeFakeApi();
    setDockview(fake);
    roster.running = 1;
    renderHook();
    flushAllFrames();
    expect(fake.addPanel).toHaveBeenCalledOnce();

    roster.running = 0;
    act(() => {
      appStore.setState({
        tasks: { ...appStore.getState().tasks, activeSessionId: SESSION_B },
      });
    });
    flushAllFrames();

    expect(fake.close).toHaveBeenCalledOnce();
    expect(wasAgentsPanelClosedByUser(SESSION_B)).toBe(false);
    expect(getAgentsPanelAutoSession()).toBeNull();

    // Returning to the running session can add it again; the automatic removal
    // was not a user dismissal.
    roster.running = 1;
    act(() => {
      appStore.setState({
        tasks: { ...appStore.getState().tasks, activeSessionId: SESSION_A },
      });
    });
    flushAllFrames();
    expect(fake.addPanel).toHaveBeenCalledTimes(2);
  });

  it("records a user close for the active session and does not reopen automatically", () => {
    const fake = makeFakeApi();
    setDockview(fake);
    roster.running = 1;
    renderHook();
    flushAllFrames();
    const panel = fake.api.getPanel(AGENTS_PANEL_ID) as unknown as FakePanel;
    expect(panel).toBeTruthy();

    act(() => {
      panel.api.close();
    });
    expect(wasAgentsPanelClosedByUser(SESSION_A)).toBe(true);
    expect(getAgentsPanelAutoSession()).toBeNull();

    act(() => {
      useDockviewStore.setState({ isRestoringLayout: true });
      useDockviewStore.setState({ isRestoringLayout: false });
    });
    flushAllFrames();
    expect(fake.addPanel).toHaveBeenCalledOnce();
  });

  it("keeps a user-opened panel after switching to a session without agents", () => {
    const fake = makeFakeApi({ panelExists: true });
    setDockview(fake);
    renderHook();
    flushAllFrames();

    roster.running = 0;
    act(() => {
      appStore.setState({
        tasks: { ...appStore.getState().tasks, activeSessionId: SESSION_B },
      });
    });
    flushAllFrames();
    expect(fake.close).not.toHaveBeenCalled();
  });
});

afterEach(() => {
  cleanup();
  window.sessionStorage.clear();
  clearAgentsPanelAutoSession();
});
