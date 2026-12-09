import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render } from "@testing-library/react";
import type { DockviewApi } from "dockview-react";
import { StateProvider, useAppStore, useAppStoreApi } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import type { AppState, HydrationState } from "@/lib/state/store";
import type { TaskSession } from "@/lib/types/http";
import type { StoreApi } from "zustand";
import * as dockviewStore from "@/lib/state/dockview-store";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { getEnvLayout } from "@/lib/local-storage";
import {
  disposeDockview,
  mountDockview,
} from "@/lib/state/layout-manager/dockview-test-host.test-helpers";
import { useEnvSwitchCleanup } from "./dockview-desktop-layout";
import { useOwnedDockviewSessionId } from "./dockview-desktop-layout-hooks";
import { useAutoSessionTab } from "./dockview-session-tabs";
import { setupLayoutPersistence } from "./dockview-layout-setup";

const TASK_A = "task-a";
const TASK_B = "task-b";
const SESSION_A = "session-a";
const SESSION_B = "session-b";
const ENV_A = "env-a";
const ENV_B = "env-b";
const ENV_LAYOUT_PREFIX = "kandev.dockview.env-layout-v3.";

let appStore: StoreApi<AppState> | null = null;
let api: DockviewApi | null = null;

function Workbench() {
  appStore = useAppStoreApi();
  const activeTaskId = useAppStore((state) => state.tasks.activeTaskId);
  const effectiveSessionId = useOwnedDockviewSessionId(activeTaskId, null);
  const effectiveEnvId = useAppStore((state) =>
    effectiveSessionId ? (state.environmentIdBySessionId[effectiveSessionId] ?? null) : null,
  );
  useEnvSwitchCleanup(effectiveSessionId, effectiveEnvId, activeTaskId);
  useAutoSessionTab(effectiveSessionId);
  return null;
}

function session(taskId: string, id: string): TaskSession {
  return { id, task_id: taskId } as TaskSession;
}

function initialState(): HydrationState {
  return {
    ...defaultState,
    tasks: {
      ...defaultState.tasks,
      activeTaskId: TASK_A,
      activeSessionId: SESSION_A,
    },
    taskSessions: {
      ...defaultState.taskSessions,
      items: {
        [SESSION_A]: session(TASK_A, SESSION_A),
      },
    },
    taskSessionsByTask: {
      ...defaultState.taskSessionsByTask,
      itemsByTaskId: { [TASK_A]: [session(TASK_A, SESSION_A)] },
      loadedByTaskId: { [TASK_A]: true },
    },
    environmentIdBySessionId: { [SESSION_A]: ENV_A },
  };
}

function buildTaskAGrid(): DockviewApi {
  const mounted = mountDockview(1200, 700);
  mounted.addPanel({
    id: `session:${SESSION_A}`,
    component: "chat",
    tabComponent: "sessionTab",
    title: "Agent",
  });
  mounted.addPanel({
    id: "files",
    component: "files",
    title: "Files",
    position: { referencePanel: `session:${SESSION_A}`, direction: "right" },
  });
  mounted.addPanel({
    id: "changes",
    component: "changes",
    title: "Changes",
    position: { referenceGroup: mounted.getPanel("files")!.group.id },
  });
  return mounted;
}

function setWorkbenchOwner(envId: string | null): void {
  useDockviewStore.setState({
    api,
    currentLayoutEnvId: envId,
    isRestoringLayout: false,
    preMaximizeLayout: null,
    maximizedGroupId: null,
    hiddenRightPane: null,
  });
}

async function flushRestoreFrames(): Promise<void> {
  await act(async () => {
    await new Promise<void>((resolve) => {
      requestAnimationFrame(() => requestAnimationFrame(() => resolve()));
    });
  });
}

function savedPanelIds(envId: string): string[] {
  const layout = getEnvLayout(envId) as { panels?: Record<string, unknown> } | null;
  return Object.keys(layout?.panels ?? {});
}

function expectSavedSplit(envId: string, sessionId: string): void {
  const layout = getEnvLayout(envId) as {
    grid?: { root?: { type?: string; data?: unknown[] } };
    panels?: Record<string, unknown>;
  } | null;
  const panels = Object.keys(layout?.panels ?? {});
  expect(panels).toEqual(expect.arrayContaining([`session:${sessionId}`, "files", "changes"]));
  expect(layout?.grid?.root?.type).toBe("branch");
  expect(layout?.grid?.root?.data).toHaveLength(2);
}

function expectLiveSplit(sessionId: string): void {
  const agent = api!.getPanel(`session:${sessionId}`);
  const files = api!.getPanel("files");
  const changes = api!.getPanel("changes");
  expect(agent).not.toBeNull();
  expect(files).not.toBeNull();
  expect(changes).not.toBeNull();
  expect(agent!.group.id).not.toBe(files!.group.id);
  expect(changes!.group.id).toBe(files!.group.id);
}

/** Existing hydration-only guard for the backup switch. */
function HydrationHarness({ taskId, envId }: { taskId: string; envId: string }) {
  appStore = useAppStoreApi();
  useEnvSwitchCleanup(`session-${taskId}`, envId, taskId);
  return null;
}

afterEach(() => {
  cleanup();
  if (api) disposeDockview(api);
  api = null;
  appStore = null;
  vi.restoreAllMocks();
  vi.useRealTimers();
  window.sessionStorage.clear();
  useDockviewStore.setState({
    api: null,
    currentLayoutEnvId: null,
    isRestoringLayout: false,
    preMaximizeLayout: null,
    maximizedGroupId: null,
    hiddenRightPane: null,
    pendingChatInitialPlacement: null,
  });
});

describe("useEnvSwitchCleanup", () => {
  it("keeps sessions with empty environment mappings unknown until hydration", () => {
    useDockviewStore.setState({ api: null, currentLayoutEnvId: null });
    const switchLayout = vi
      .spyOn(dockviewStore, "performLayoutSwitch")
      .mockImplementation(() => undefined);
    const initialStateWithEmptyMapping = {
      ...defaultState,
      taskSessionsByTask: {
        ...defaultState.taskSessionsByTask,
        itemsByTaskId: {
          [TASK_B]: [{ id: SESSION_B } as TaskSession],
        },
        loadedByTaskId: { [TASK_B]: false },
      },
    };

    const view = render(
      <StateProvider initialState={initialStateWithEmptyMapping}>
        <HydrationHarness taskId={TASK_A} envId="env-old" />
      </StateProvider>,
    );
    act(() => {
      appStore?.setState({ environmentIdBySessionId: { "session-unmapped": "" } });
    });
    view.rerender(
      <StateProvider initialState={initialStateWithEmptyMapping}>
        <HydrationHarness taskId={TASK_B} envId="env-new" />
      </StateProvider>,
    );

    expect(switchLayout).toHaveBeenCalledTimes(1);
    const options = switchLayout.mock.calls[0]?.[4];
    expect(options?.sessionListRestoreState?.knownForeignSessionIds).toEqual(new Set());
  });
});

function selectTaskWithoutOwnedSession(): void {
  act(() => {
    appStore!.setState((state) => ({
      tasks: { ...state.tasks, activeTaskId: TASK_B },
      taskSessionsByTask: {
        ...state.taskSessionsByTask,
        itemsByTaskId: {
          ...state.taskSessionsByTask.itemsByTaskId,
          [TASK_B]: [session(TASK_B, SESSION_B)],
        },
        loadedByTaskId: { ...state.taskSessionsByTask.loadedByTaskId, [TASK_B]: true },
      },
    }));
  });
}

function selectOwnedSession(): void {
  act(() => {
    appStore!.setState((state) => ({
      tasks: { ...state.tasks, activeSessionId: SESSION_B },
      taskSessions: {
        ...state.taskSessions,
        items: { ...state.taskSessions.items, [SESSION_B]: session(TASK_B, SESSION_B) },
      },
    }));
  });
}

function selectTaskAndSessionTogether(): void {
  act(() => {
    appStore!.setState((state) => ({
      tasks: {
        ...state.tasks,
        activeTaskId: TASK_B,
        activeSessionId: SESSION_B,
      },
      taskSessions: {
        ...state.taskSessions,
        items: { ...state.taskSessions.items, [SESSION_B]: session(TASK_B, SESSION_B) },
      },
      taskSessionsByTask: {
        ...state.taskSessionsByTask,
        itemsByTaskId: {
          ...state.taskSessionsByTask.itemsByTaskId,
          [TASK_B]: [session(TASK_B, SESSION_B)],
        },
        loadedByTaskId: { ...state.taskSessionsByTask.loadedByTaskId, [TASK_B]: true },
      },
    }));
  });
}

function publishSessionEnvironment(sessionId: string, envId: string): void {
  act(() => {
    appStore!.setState((state) => ({
      environmentIdBySessionId: {
        ...state.environmentIdBySessionId,
        [sessionId]: envId,
      },
    }));
  });
}

function returnToTaskA(): void {
  act(() => {
    appStore!.setState((state) => ({
      tasks: {
        ...state.tasks,
        activeTaskId: TASK_A,
        activeSessionId: SESSION_A,
      },
    }));
  });
}

async function renderWorkbench(): Promise<void> {
  render(
    <StateProvider initialState={initialState()}>
      <Workbench />
    </StateProvider>,
  );
  act(() => {
    appStore!.setState({ environmentIdBySessionId: { [SESSION_A]: ENV_A } });
  });
  await flushRestoreFrames();
}

describe("useEnvSwitchCleanup task handoff", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    api = buildTaskAGrid();
    setWorkbenchOwner(ENV_A);
  });

  it("keeps the previous task's tabs when the incoming session hydration is late", async () => {
    await renderWorkbench();

    selectTaskWithoutOwnedSession();
    await flushRestoreFrames();
    expect(useDockviewStore.getState().currentLayoutEnvId).toBeNull();
    expectSavedSplit(ENV_A, SESSION_A);
    expect(savedPanelIds(ENV_A)).not.toContain(`session:${SESSION_B}`);

    selectOwnedSession();
    await flushRestoreFrames();
    expect(api!.getPanel(`session:${SESSION_B}`)).not.toBeNull();
    expectSavedSplit(ENV_A, SESSION_A);
    expect(savedPanelIds(ENV_A)).not.toContain(`session:${SESSION_B}`);

    publishSessionEnvironment(SESSION_B, ENV_B);
    await flushRestoreFrames();
    expect(useDockviewStore.getState().currentLayoutEnvId).toBe(ENV_B);
    expect(savedPanelIds(ENV_A)).not.toContain(`session:${SESSION_B}`);

    returnToTaskA();
    await flushRestoreFrames();
    expect(useDockviewStore.getState().currentLayoutEnvId).toBe(ENV_A);
    expectLiveSplit(SESSION_A);
    expectSavedSplit(ENV_A, SESSION_A);
  });

  it("keeps the previous task's separate group through a task selection with a pending session", async () => {
    // @covers AC-UI-TASK-LAYOUT-PROFILES-001.12
    await renderWorkbench();

    selectTaskAndSessionTogether();
    await flushRestoreFrames();
    expect(useDockviewStore.getState().currentLayoutEnvId).toBeNull();
    expectSavedSplit(ENV_A, SESSION_A);
    expect(savedPanelIds(ENV_A)).not.toContain(`session:${SESSION_B}`);

    publishSessionEnvironment(SESSION_B, ENV_B);
    await flushRestoreFrames();
    expect(useDockviewStore.getState().currentLayoutEnvId).toBe(ENV_B);
    expectSavedSplit(ENV_A, SESSION_A);
    expect(savedPanelIds(ENV_A)).not.toContain(`session:${SESSION_B}`);
  });
});

describe("setupLayoutPersistence ownership", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    api = buildTaskAGrid();
    setWorkbenchOwner(ENV_A);
  });

  it("discards a pending save when the layout application changes", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    const saveTimerRef = { current: null } as React.MutableRefObject<ReturnType<
      typeof setTimeout
    > | null>;
    const setItem = vi.spyOn(window.sessionStorage, "setItem");
    const dispose = setupLayoutPersistence(api!, saveTimerRef);
    const layoutWrites = () =>
      setItem.mock.calls
        .filter(([key]) => String(key).startsWith(ENV_LAYOUT_PREFIX))
        .map(([key]) => String(key).slice(ENV_LAYOUT_PREFIX.length));

    // Schedule a save owned by A, then leave and return to A so neither the
    // API nor the environment id alone can qualify the stale callback.
    api!.addPanel({ id: "pending-save-panel", component: "files", title: "Pending" });
    await act(async () => {
      vi.advanceTimersByTime(0);
      await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));
    });
    expect(saveTimerRef.current).not.toBeNull();
    act(() => {
      useDockviewStore.getState().switchEnvLayout(ENV_A, ENV_B, null);
      useDockviewStore.getState().switchEnvLayout(ENV_B, ENV_A, null);
    });
    setItem.mockClear();
    vi.advanceTimersByTime(300);
    expect(layoutWrites()).toEqual([]);

    // A new layout application on A can still save.
    api!.addPanel({ id: "fresh-save-panel", component: "changes", title: "Fresh" });
    await act(async () => {
      vi.advanceTimersByTime(0);
      await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));
    });
    vi.advanceTimersByTime(300);
    expect(layoutWrites()).toEqual([ENV_A]);

    // A pending save also flushes on unload for the current application.
    api!.addPanel({ id: "unload-save-panel", component: "plan", title: "Unload" });
    await act(async () => {
      vi.advanceTimersByTime(0);
      await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));
    });
    setItem.mockClear();
    window.dispatchEvent(new Event("beforeunload"));
    expect(layoutWrites()).toEqual([ENV_A]);
    dispose();
  });
});
