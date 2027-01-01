import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render } from "@testing-library/react";
import type { DockviewApi } from "dockview-react";
import { StateProvider, useAppStore, useAppStoreApi } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import type { AppState, HydrationState } from "@/lib/state/store";
import type { TaskPlan, TaskSession } from "@/lib/types/http";
import type { StoreApi } from "zustand";
import * as dockviewStore from "@/lib/state/dockview-store";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { getEnvLayout, setEnvLayout } from "@/lib/local-storage";
import {
  disposeDockview,
  mountDockview,
} from "@/lib/state/layout-manager/dockview-test-host.test-helpers";
import { usePlanPanelAutoOpen } from "@/hooks/use-plan-panel-auto-open";
import { setupReadyDockview, useEnvSwitchCleanup } from "./dockview-desktop-layout";
import { useOwnedDockviewSessionId } from "./dockview-desktop-layout-hooks";
import { useAutoSessionTab } from "./dockview-session-tabs";

const TASK_A = "task-a";
const TASK_B = "task-b";
const SESSION_A = "session-a";
const SESSION_B = "session-b";
const ENV_A = "env-a";
const ENV_B = "env-b";

let appStore: StoreApi<AppState> | null = null;
let api: DockviewApi | null = null;

function session(taskId: string, id: string): TaskSession {
  return { id, task_id: taskId } as TaskSession;
}

function baseState(): HydrationState {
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
        [SESSION_B]: session(TASK_B, SESSION_B),
      },
    },
    taskSessionsByTask: {
      ...defaultState.taskSessionsByTask,
      itemsByTaskId: {
        [TASK_A]: [session(TASK_A, SESSION_A)],
        [TASK_B]: [session(TASK_B, SESSION_B)],
      },
      loadedByTaskId: { [TASK_A]: true, [TASK_B]: true },
    },
  };
}

function RouteWorkbench({
  routeTaskId,
  routeSessionId,
}: {
  routeTaskId: string;
  routeSessionId: string | null;
}) {
  appStore = useAppStoreApi();
  const activeTaskId = useAppStore((state) => state.tasks.activeTaskId);
  const effectiveSessionId = useOwnedDockviewSessionId(routeTaskId, routeSessionId);
  const effectiveEnvId = useAppStore((state) =>
    effectiveSessionId ? (state.environmentIdBySessionId[effectiveSessionId] ?? null) : null,
  );
  useEnvSwitchCleanup(effectiveSessionId, effectiveEnvId, activeTaskId, null, routeTaskId);
  useAutoSessionTab(effectiveSessionId);
  usePlanPanelAutoOpen();
  return null;
}

function StoreProbe() {
  appStore = useAppStoreApi();
  return null;
}

function buildTaskGrid(sessionId: string): DockviewApi {
  const mounted = mountDockview(1200, 700);
  mounted.addPanel({
    id: `session:${sessionId}`,
    component: "chat",
    tabComponent: "sessionTab",
    title: "Agent",
  });
  mounted.addPanel({
    id: "files",
    component: "files",
    title: "Files",
    position: { referencePanel: `session:${sessionId}`, direction: "right" },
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

function agentPlan(taskId: string): TaskPlan {
  return {
    id: `plan-${taskId}`,
    task_id: taskId,
    title: "Plan",
    content: "# Plan",
    created_by: "agent",
    created_at: "2026-12-08T00:00:00Z",
    updated_at: "2026-12-08T01:00:00Z",
  };
}

afterEach(() => {
  cleanup();
  if (api) disposeDockview(api);
  api = null;
  appStore = null;
  vi.restoreAllMocks();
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

describe("retained route handoff", () => {
  it("does not release an adopted environment grid while the route still renders the previous task", async () => {
    // @covers AC-UI-TASK-LAYOUT-PROFILES-001.12
    api = buildTaskGrid(SESSION_A);
    setWorkbenchOwner(ENV_A);
    const view = render(
      <StateProvider initialState={baseState()}>
        <RouteWorkbench routeTaskId={TASK_A} routeSessionId={SESSION_A} />
      </StateProvider>,
    );
    act(() => {
      appStore!.setState({ environmentIdBySessionId: { [SESSION_A]: ENV_A } });
    });
    await flushRestoreFrames();

    const releaseSpy = vi.spyOn(dockviewStore, "releaseLayoutToDefault");
    const switchSpy = vi.spyOn(dockviewStore, "performLayoutSwitch");

    // Sidebar switch: B's known environment is adopted immediately, while the
    // route (and its owned A session) stays on A until navigation completes.
    act(() => {
      api!.getPanel(`session:${SESSION_A}`)!.api.close();
      useDockviewStore.setState({ currentLayoutEnvId: ENV_B });
      appStore!.setState((state) => ({
        tasks: { ...state.tasks, activeTaskId: TASK_B, activeSessionId: SESSION_B },
        environmentIdBySessionId: { [SESSION_A]: ENV_A, [SESSION_B]: ENV_B },
      }));
    });
    await flushRestoreFrames();

    expect(useDockviewStore.getState().currentLayoutEnvId).toBe(ENV_B);
    expect(releaseSpy).not.toHaveBeenCalled();
    expect(switchSpy).not.toHaveBeenCalled();
    // The retained A session must not be re-added to B's Agent-less grid.
    expect(api!.getPanel(`session:${SESSION_A}`)).toBeFalsy();

    view.rerender(
      <StateProvider initialState={baseState()}>
        <RouteWorkbench routeTaskId={TASK_B} routeSessionId={null} />
      </StateProvider>,
    );
    await flushRestoreFrames();

    expect(useDockviewStore.getState().currentLayoutEnvId).toBe(ENV_B);
    expect(releaseSpy).not.toHaveBeenCalled();
    expect(switchSpy).not.toHaveBeenCalled();
    expect(api!.getPanel(`session:${SESSION_B}`)).not.toBeNull();
  });

  it("keeps a shared environment grid live through the retained route", async () => {
    api = buildTaskGrid(SESSION_A);
    setWorkbenchOwner(ENV_A);
    const view = render(
      <StateProvider initialState={baseState()}>
        <RouteWorkbench routeTaskId={TASK_A} routeSessionId={SESSION_A} />
      </StateProvider>,
    );
    act(() => {
      appStore!.setState({
        environmentIdBySessionId: { [SESSION_A]: ENV_A, [SESSION_B]: ENV_A },
      });
    });
    await flushRestoreFrames();

    const releaseSpy = vi.spyOn(dockviewStore, "releaseLayoutToDefault");
    const switchSpy = vi.spyOn(dockviewStore, "performLayoutSwitch");

    act(() => {
      api!.getPanel(`session:${SESSION_A}`)!.api.close();
      appStore!.setState((state) => ({
        tasks: { ...state.tasks, activeTaskId: TASK_B, activeSessionId: SESSION_B },
      }));
    });
    await flushRestoreFrames();

    expect(useDockviewStore.getState().currentLayoutEnvId).toBe(ENV_A);
    expect(releaseSpy).not.toHaveBeenCalled();
    expect(switchSpy).not.toHaveBeenCalled();
    expect(api!.getPanel(`session:${SESSION_A}`)).toBeFalsy();

    view.rerender(
      <StateProvider initialState={baseState()}>
        <RouteWorkbench routeTaskId={TASK_B} routeSessionId={null} />
      </StateProvider>,
    );
    await flushRestoreFrames();

    expect(useDockviewStore.getState().currentLayoutEnvId).toBe(ENV_A);
    expect(releaseSpy).not.toHaveBeenCalled();
    expect(switchSpy).not.toHaveBeenCalled();
    expect(api!.getPanel(`session:${SESSION_B}`)).not.toBeNull();
  });
});

describe("task-scoped auto-open ordering", () => {
  it("saves the outgoing layout before the incoming task's unseen plan opens", async () => {
    api = buildTaskGrid(SESSION_A);
    setWorkbenchOwner(ENV_A);
    const view = render(
      <StateProvider initialState={baseState()}>
        <RouteWorkbench routeTaskId={TASK_A} routeSessionId={SESSION_A} />
      </StateProvider>,
    );
    act(() => {
      appStore!.setState({ environmentIdBySessionId: { [SESSION_A]: ENV_A } });
    });
    await flushRestoreFrames();

    view.rerender(
      <StateProvider initialState={baseState()}>
        <RouteWorkbench routeTaskId={TASK_B} routeSessionId={null} />
      </StateProvider>,
    );
    act(() => {
      appStore!.setState((state) => ({
        tasks: { ...state.tasks, activeTaskId: TASK_B, activeSessionId: SESSION_B },
        taskPlans: {
          ...state.taskPlans,
          byTaskId: { [TASK_B]: agentPlan(TASK_B) },
          loadedByTaskId: { [TASK_B]: true },
          lastSeenUpdatedAtByTaskId: {},
        },
      }));
    });
    await flushRestoreFrames();

    const saved = getEnvLayout(ENV_A) as { panels?: Record<string, unknown> } | null;
    const savedPanels = Object.keys(saved?.panels ?? {});
    expect(savedPanels).toEqual(
      expect.arrayContaining([`session:${SESSION_A}`, "files", "changes"]),
    );
    expect(savedPanels).not.toContain("plan");
    expect(api!.getPanel("plan")).not.toBeNull();
  });
});

describe("owner replacement restore state", () => {
  it("renders a saved layout after the previous owner unmounts during a default build", async () => {
    render(
      <StateProvider initialState={baseState()}>
        <StoreProbe />
      </StateProvider>,
    );

    const scratch = mountDockview(1200, 700);
    scratch.addPanel({ id: "chat", component: "chat", title: "Agent" });
    scratch.addPanel({
      id: "files",
      component: "files",
      title: "Files",
      position: { referencePanel: "chat", direction: "right" },
    });
    setEnvLayout(ENV_B, scratch.toJSON());
    disposeDockview(scratch);

    const first = buildTaskGrid(SESSION_A);
    useDockviewStore.setState({ api: first, currentLayoutEnvId: ENV_A });
    useDockviewStore.getState().buildDefaultLayout(first);
    expect(useDockviewStore.getState().isRestoringLayout).toBe(true);

    // Teardown before the default-build frame settles.
    useDockviewStore.getState().setApi(null);
    disposeDockview(first);
    expect(useDockviewStore.getState().isRestoringLayout).toBe(false);

    api = mountDockview(1200, 700);
    const refs = {
      envIdRef: { current: ENV_B },
      readyDisposersRef: { current: [] as Array<() => void> },
      saveTimerRef: { current: null as ReturnType<typeof setTimeout> | null },
      setApi: useDockviewStore.getState().setApi,
      layoutRootRef: { current: null as HTMLDivElement | null },
    };
    act(() => {
      setupReadyDockview({
        api: api!,
        appStore: appStore!,
        layout: {
          buildDefaultLayout: useDockviewStore.getState().buildDefaultLayout,
          compact: false,
          initialLayout: null,
          userDefaultLayout: null,
          userDefaultLayoutProfile: useDockviewStore.getState().userDefaultLayoutProfile,
        },
        refs,
      });
    });

    expect(useDockviewStore.getState().isRestoringLayout).toBe(false);
    expect(api.getPanel("chat")).not.toBeNull();
    expect(api.getPanel("files")).not.toBeNull();
    await flushRestoreFrames();
    expect(useDockviewStore.getState().isRestoringLayout).toBe(false);
    expect(api.getPanel("files")).not.toBeNull();
    expect(() =>
      api!.addPanel({ id: "usable-probe", component: "changes", title: "Usable" }),
    ).not.toThrow();

    for (const dispose of refs.readyDisposersRef.current.splice(0)) dispose();
  });
});
