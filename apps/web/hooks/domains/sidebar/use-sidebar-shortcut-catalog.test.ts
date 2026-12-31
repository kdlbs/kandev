import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { IconList } from "@tabler/icons-react";
import type { Canvas } from "@/lib/api/domains/canvas-api";
import type { Automation } from "@/lib/types/automation";
import { emitAutomationChanged } from "@/lib/automation-changed";
import { AUTOMATION_CHANGED_DEBOUNCE_MS } from "@/components/runs/use-automation-changed";

const CANVAS_ERROR = "canvas unavailable";
const PINNED_CANVAS = "Pinned canvas";
const RECOVERED_CANVAS = "Recovered canvas";

const mocks = vi.hoisted(() => {
  const workspaceId = "workspace-1";
  return {
    workspaceId,
    state: {
      workspaces: { activeId: workspaceId as string | undefined },
      automations: { items: [] },
      connection: { status: "connected" as string },
      auth: { user: null as { id: string } | null },
    },
    canvasesEnabled: false,
    canvases: vi.fn(),
    listAutomations: vi.fn(),
    listAutomationSummaries: vi.fn(),
  };
});
const WORKSPACE_ID = mocks.workspaceId;

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof mocks.state) => unknown) => selector(mocks.state),
}));

vi.mock("@/hooks/domains/features/use-feature", () => ({
  useFeature: () => mocks.canvasesEnabled,
}));

vi.mock("@/hooks/use-app-destinations", () => ({
  useStaticDestinations: () => [
    { id: "home", label: "Home", icon: IconList, section: "primary", href: "/" },
  ],
  useAppDestinations: () => [],
}));

vi.mock("@/lib/api/domains/automation-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/automation-api")>()),
  listAutomations: mocks.listAutomations,
  listAutomationSummaries: mocks.listAutomationSummaries,
}));

vi.mock("@/lib/api/domains/canvas-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/canvas-api")>()),
  listWorkspaceCanvases: (...args: unknown[]) => mocks.canvases(...args),
}));

vi.mock("@/lib/canvas-lifecycle", () => ({
  useCanvasLifecycleRevision: () => 0,
}));

vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

import { useSidebarShortcutCatalog } from "./use-sidebar-shortcut-catalog";
import { LIVE_REFRESH_INTERVAL_MS } from "@/components/runs/use-live-refresh";

function setVisibility(value: DocumentVisibilityState) {
  Object.defineProperty(document, "visibilityState", { configurable: true, value });
}

function canvas(id: string, title = id): Canvas {
  return {
    id,
    plugin_instance_id: "plugin-instance-1",
    plugin_id: "plugin-1",
    workspace_id: WORKSPACE_ID,
    scope_kind: "workspace",
    title,
    status: "active",
    active_release_status: "valid",
  };
}

function automation(id: string, name = id): Automation {
  return {
    id,
    workspace_id: WORKSPACE_ID,
    name,
    description: "",
    workflow_id: "",
    workflow_step_id: "",
    agent_profile_id: "",
    executor_profile_id: "",
    repository_ids: [],
    prompt: "",
    task_title_template: "",
    enabled: true,
    max_concurrent_runs: 1,
    last_triggered_at: null,
    created_at: "2026-07-01T00:00:00Z",
    updated_at: "2026-07-01T00:00:00Z",
    triggers: [],
  };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((yes, no) => {
    resolve = yes;
    reject = no;
  });
  return { promise, resolve, reject };
}

function canvasLabels(catalog: ReturnType<typeof useSidebarShortcutCatalog>["catalog"]): string[] {
  return catalog.filter((entry) => entry.target.kind === "canvas").map((entry) => entry.label);
}

beforeEach(() => {
  mocks.state.workspaces.activeId = WORKSPACE_ID;
  mocks.state.connection.status = "connected";
  mocks.canvasesEnabled = false;
  mocks.canvases.mockReset();
  mocks.listAutomations.mockReset().mockResolvedValue([]);
  mocks.listAutomationSummaries.mockReset().mockResolvedValue([]);
  setVisibility("visible");
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  setVisibility("visible");
  vi.clearAllMocks();
});

describe("useSidebarShortcutCatalog", () => {
  it("settles the disabled canvas source without hiding built-in choices", async () => {
    const { result } = renderHook(() => useSidebarShortcutCatalog());

    await waitFor(() => expect(result.current.loading).toBe(false));

    expect(mocks.canvases).not.toHaveBeenCalled();
    expect(result.current.canvasLoading).toBe(false);
    expect(result.current.canvasError).toBeNull();
    expect(result.current.catalog.some((entry) => entry.target.id === "home")).toBe(true);
    expect(result.current.definitionsError).toBeNull();
  });

  it("keeps a canvas failure independent from automation definitions", async () => {
    mocks.canvasesEnabled = true;
    mocks.canvases.mockRejectedValue(new Error(CANVAS_ERROR));

    const { result } = renderHook(() => useSidebarShortcutCatalog());

    await waitFor(() => expect(result.current.canvasError).toBe(CANVAS_ERROR));

    expect(result.current.error).toBeNull();
    expect(result.current.loading).toBe(false);
    expect(result.current.catalog.some((entry) => entry.target.id === "home")).toBe(true);
  });

  it("does not fetch canvases while the navigation surface is inactive", async () => {
    mocks.canvasesEnabled = true;

    const { result } = renderHook(() => useSidebarShortcutCatalog({ active: false }));

    await waitFor(() => expect(result.current.canvasLoading).toBe(false));

    expect(mocks.canvases).not.toHaveBeenCalled();
    expect(mocks.listAutomations).not.toHaveBeenCalled();
    expect(result.current.canvasError).toBeNull();
  });

  it("keeps a pinned canvas available and settled while a refresh is pending", async () => {
    mocks.canvasesEnabled = true;
    mocks.canvases.mockResolvedValueOnce({ canvases: [canvas("canvas-1", PINNED_CANVAS)] });

    const { result } = renderHook(() => useSidebarShortcutCatalog());
    await waitFor(() => expect(canvasLabels(result.current.catalog)).toEqual([PINNED_CANVAS]));
    expect(result.current.canvasLoading).toBe(false);

    const pending = deferred<{ canvases: Canvas[] }>();
    mocks.canvases.mockReturnValueOnce(pending.promise);
    act(() => {
      void result.current.refresh();
    });

    expect(result.current.canvasLoading).toBe(false);
    expect(canvasLabels(result.current.catalog)).toEqual([PINNED_CANVAS]);

    await act(async () => pending.resolve({ canvases: [canvas("canvas-2", "Updated canvas")] }));
    await waitFor(() => expect(canvasLabels(result.current.catalog)).toEqual(["Updated canvas"]));
  });

  it("keeps loaded canvases after a failed read and retries on the timer until recovery", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    mocks.canvasesEnabled = true;
    mocks.canvases.mockResolvedValueOnce({ canvases: [canvas("canvas-1", PINNED_CANVAS)] });

    const { result } = renderHook(() => useSidebarShortcutCatalog());
    await waitFor(() => expect(canvasLabels(result.current.catalog)).toEqual([PINNED_CANVAS]));

    mocks.canvases.mockRejectedValueOnce(new Error(CANVAS_ERROR));
    act(() => {
      void result.current.refresh();
    });
    await waitFor(() => expect(result.current.canvasError).toBe(CANVAS_ERROR));
    expect(result.current.canvasLoading).toBe(false);
    expect(canvasLabels(result.current.catalog)).toEqual([PINNED_CANVAS]);

    mocks.canvases.mockResolvedValueOnce({ canvases: [canvas("canvas-2", RECOVERED_CANVAS)] });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
    });

    await waitFor(() => expect(canvasLabels(result.current.catalog)).toEqual([RECOVERED_CANVAS]));
    expect(result.current.canvasError).toBeNull();
  });

  it.each(["focus", "online", "visibilitychange"])(
    "recovers automation definitions on %s before the next interval",
    async (event) => {
      mocks.listAutomations
        .mockResolvedValueOnce([])
        .mockResolvedValueOnce([automation("a1", "Foreground name")]);
      const { result } = renderHook(() => useSidebarShortcutCatalog());
      await waitFor(() => expect(mocks.listAutomations).toHaveBeenCalledTimes(1));

      await act(async () => {
        if (event === "visibilitychange") document.dispatchEvent(new Event(event));
        else window.dispatchEvent(new Event(event));
      });

      await waitFor(() => expect(mocks.listAutomations).toHaveBeenCalledTimes(2));
      await waitFor(() =>
        expect(
          result.current.catalog.find((entry) => entry.target.kind === "automation")?.label,
        ).toBe("Foreground name"),
      );
    },
  );
});

it("retries a failed definitions read once at a time and stops after recovery", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  mocks.listAutomations.mockRejectedValueOnce(new Error("offline"));

  const { result } = renderHook(() => useSidebarShortcutCatalog());
  await waitFor(() => expect(result.current.definitionsError).toBe("offline"));
  expect(mocks.listAutomations).toHaveBeenCalledTimes(1);

  let resolve!: (rows: Automation[]) => void;
  const pending = new Promise<Automation[]>((yes) => {
    resolve = yes;
  });
  mocks.listAutomations.mockReturnValueOnce(pending);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  await waitFor(() => expect(mocks.listAutomations).toHaveBeenCalledTimes(2));

  await act(async () => {
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS * 2);
  });
  expect(mocks.listAutomations).toHaveBeenCalledTimes(2);

  await act(async () => resolve([automation("a1", "Slow definition")]));
  await waitFor(() => expect(result.current.definitionsError).toBeNull());
  await waitFor(() =>
    expect(result.current.catalog.find((entry) => entry.target.kind === "automation")?.label).toBe(
      "Slow definition",
    ),
  );
  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  expect(mocks.listAutomations).toHaveBeenCalledTimes(2);
});

it("lets a slow canvas failure retry settle before another automatic refresh", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  mocks.canvasesEnabled = true;
  mocks.canvases.mockResolvedValueOnce({ canvases: [canvas("canvas-1", PINNED_CANVAS)] });

  const { result } = renderHook(() => useSidebarShortcutCatalog());
  await waitFor(() => expect(canvasLabels(result.current.catalog)).toEqual([PINNED_CANVAS]));

  mocks.canvases.mockRejectedValueOnce(new Error(CANVAS_ERROR));
  act(() => {
    void result.current.refresh();
  });
  await waitFor(() => expect(result.current.canvasError).toBe(CANVAS_ERROR));

  let resolve!: (value: { canvases: Canvas[] }) => void;
  const pendingRetry = new Promise<{ canvases: Canvas[] }>((yes) => {
    resolve = yes;
  });
  mocks.canvases.mockReturnValueOnce(pendingRetry);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  await waitFor(() => expect(mocks.canvases).toHaveBeenCalledTimes(3));

  await act(async () => {
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS * 2);
  });
  expect(mocks.canvases).toHaveBeenCalledTimes(3);

  await act(async () => resolve({ canvases: [canvas("canvas-2", RECOVERED_CANVAS)] }));
  await waitFor(() => expect(canvasLabels(result.current.catalog)).toEqual([RECOVERED_CANVAS]));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  expect(mocks.canvases).toHaveBeenCalledTimes(3);
});

it("stops reads while inactive and resumes on activation", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  mocks.canvasesEnabled = true;
  mocks.canvases.mockResolvedValue({ canvases: [] });
  const { result, rerender, unmount } = renderHook(
    ({ active }: { active: boolean }) => useSidebarShortcutCatalog({ active }),
    { initialProps: { active: false } },
  );

  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS * 3);
  });
  window.dispatchEvent(new Event("focus"));
  expect(mocks.canvases).not.toHaveBeenCalled();
  expect(mocks.listAutomations).not.toHaveBeenCalled();

  rerender({ active: true });
  await waitFor(() => expect(mocks.canvases).toHaveBeenCalledTimes(1));
  await waitFor(() => expect(mocks.listAutomations).toHaveBeenCalledTimes(1));
  expect(result.current.canvasLoading).toBe(false);

  unmount();
  const canvasCalls = mocks.canvases.mock.calls.length;
  const automationCalls = mocks.listAutomations.mock.calls.length;
  await act(async () => {
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS * 3);
  });
  expect(mocks.canvases).toHaveBeenCalledTimes(canvasCalls);
  expect(mocks.listAutomations).toHaveBeenCalledTimes(automationCalls);
});

it("sends no timer requests while hidden and performs one recovery read on foreground and reconnect", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  mocks.canvasesEnabled = true;
  mocks.canvases.mockResolvedValue({ canvases: [canvas("canvas-1", PINNED_CANVAS)] });
  mocks.listAutomations.mockResolvedValue([]);

  const { result, rerender } = renderHook(() => useSidebarShortcutCatalog());
  await waitFor(() => expect(canvasLabels(result.current.catalog)).toEqual([PINNED_CANVAS]));
  await waitFor(() => expect(mocks.listAutomations).toHaveBeenCalledTimes(1));
  const canvasCalls = mocks.canvases.mock.calls.length;
  const automationCalls = mocks.listAutomations.mock.calls.length;

  setVisibility("hidden");
  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS * 6);
  });
  expect(mocks.canvases).toHaveBeenCalledTimes(canvasCalls);
  expect(mocks.listAutomations).toHaveBeenCalledTimes(automationCalls);

  setVisibility("visible");
  await act(async () => {
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await waitFor(() => expect(mocks.canvases).toHaveBeenCalledTimes(canvasCalls + 1));
  await waitFor(() => expect(mocks.listAutomations).toHaveBeenCalledTimes(automationCalls + 1));

  mocks.state.connection.status = "disconnected";
  rerender();
  expect(mocks.canvases).toHaveBeenCalledTimes(canvasCalls + 1);
  expect(mocks.listAutomations).toHaveBeenCalledTimes(automationCalls + 1);

  mocks.state.connection.status = "connected";
  rerender();
  await waitFor(() => expect(mocks.canvases).toHaveBeenCalledTimes(canvasCalls + 2));
  await waitFor(() => expect(mocks.listAutomations).toHaveBeenCalledTimes(automationCalls + 2));
});

it("refreshes definitions once for a burst of workspace automation changes", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  renderHook(() => useSidebarShortcutCatalog());
  await waitFor(() => expect(mocks.listAutomations).toHaveBeenCalledTimes(1));

  act(() => {
    emitAutomationChanged({ workspace_id: WORKSPACE_ID, automation_id: "a" });
    emitAutomationChanged({ workspace_id: WORKSPACE_ID, automation_id: "b" });
  });

  await waitFor(() => expect(mocks.listAutomations).toHaveBeenCalledTimes(2));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(AUTOMATION_CHANGED_DEBOUNCE_MS * 4);
  });
  expect(mocks.listAutomations).toHaveBeenCalledTimes(2);
});
