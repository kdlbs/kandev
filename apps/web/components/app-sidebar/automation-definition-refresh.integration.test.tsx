import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { AUTOMATION_CHANGED_DEBOUNCE_MS } from "@/components/runs/use-automation-changed";
import { LIVE_REFRESH_INTERVAL_MS } from "@/components/runs/use-live-refresh";
import { emitAutomationChanged } from "@/lib/automation-changed";
import { defaultSettingsState } from "@/lib/state/slices/settings/settings-slice";
import type { Automation, AutomationRun, AutomationSummary } from "@/lib/types/automation";
import type { SidebarLayoutApi } from "@/lib/types/http-user-settings";
import { SidebarLayoutNavigation } from "./sidebar-layout-navigation";

const transport = vi.hoisted(() => ({ list: vi.fn(), summaries: vi.fn(), settings: vi.fn() }));
vi.mock("@/lib/api/domains/automation-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/automation-api")>()),
  listAutomations: transport.list,
  listAutomationSummaries: transport.summaries,
}));
vi.mock("@/lib/api/domains/settings-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/settings-api")>()),
  updateUserSettings: transport.settings,
}));
vi.mock("@/hooks/domains/features/use-feature", () => ({ useFeature: () => false }));
vi.mock("@/hooks/use-in-office", () => ({ useOfficeModeState: () => "kanban" }));
vi.mock("@/hooks/use-app-destinations", () => ({
  useStaticDestinations: () => [],
  useAppDestinations: () => [],
}));
vi.mock("@/hooks/use-quick-chat-launcher", () => ({ useQuickChatLauncher: () => vi.fn() }));
vi.mock("@/hooks/use-quick-terminal-launcher", () => ({ useQuickTerminalLauncher: () => vi.fn() }));
vi.mock("./app-sidebar-new-task-item", () => ({ AppSidebarNewTaskItem: () => null }));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false }),
}));

const A_ROW = "sidebar-automation-a-row";
const PINNED = "sidebar-shortcut-pin-a";
const PINNED_LABEL = "aria-label";
const AUTOMATIONS_SECTION = "sidebar-section-automations";

let store: ReturnType<typeof useAppStoreApi>;
function StoreProbe() {
  store = useAppStoreApi();
  return null;
}
function row(workspace: string, name: string): Automation {
  return {
    id: `${workspace}-row`,
    workspace_id: workspace,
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
    created_at: "2026-10-23T00:00:00Z",
    updated_at: "2026-10-23T00:00:00Z",
    triggers: [],
  };
}
function summary(workspace: string, openRuns: number): AutomationSummary {
  return { automation_id: `${workspace}-row`, open_runs: openRuns };
}
function mkRun(): AutomationRun {
  return {
    id: "run-1",
    automation_id: "a-row",
    trigger_id: "",
    trigger_type: "manual",
    task_id: "",
    status: "succeeded",
    dedup_key: "",
    trigger_data: {},
    error_message: "",
    created_at: "2026-10-23T00:00:00Z",
  };
}
function layout(visible: boolean, pinned = false): SidebarLayoutApi {
  return {
    version: 1,
    revision: 7,
    nodes: [
      { id: "automations", kind: "builtin", destination_id: "automations", visible },
      {
        id: "other",
        kind: "shortcuts",
        name: "Pinned",
        visible: pinned,
        shortcuts: pinned ? [{ id: "pin-a", target: { kind: "automation", id: "a-row" } }] : [],
      },
    ],
  };
}
function openSection() {
  const header = screen.queryByRole("button", { name: /^Automations/ });
  if (header && header.getAttribute("aria-expanded") !== "true") fireEvent.click(header);
}
function mount(visible = true, pinned = false) {
  const view = render(
    <StateProvider
      initialState={{
        workspaces: { activeId: "a", items: [] },
        userSettings: {
          ...defaultSettingsState.userSettings,
          sidebarLayoutsByWorkspace: { a: layout(visible, pinned), b: layout(visible, pinned) },
        },
      }}
    >
      <TooltipProvider>
        <StoreProbe />
        <SidebarLayoutNavigation collapsed={false} inOffice={false} />
      </TooltipProvider>
    </StateProvider>,
  );
  if (visible) openSection();
  return view;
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
function pinnedIndicatorState(): string[] {
  return screen
    .getAllByTestId("sidebar-shortcut-activity-indicator")
    .map((node) => node.getAttribute("data-state") ?? "");
}
async function settleInitial(names: { list: string; openRuns: number }) {
  transport.list.mockResolvedValue([row("a", names.list)]);
  transport.summaries.mockResolvedValue([summary("a", names.openRuns)]);
  mount(true, true);
  await screen.findByTestId(A_ROW);
  await waitFor(() => expect(transport.list).toHaveBeenCalledTimes(1));
  await waitFor(() => expect(transport.summaries).toHaveBeenCalledTimes(1));
  await waitFor(() =>
    expect(screen.getByTestId(PINNED).getAttribute(PINNED_LABEL)).toBe(names.list),
  );
}

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  transport.list.mockReset().mockResolvedValue([row("a", "Before")]);
  transport.summaries.mockReset().mockResolvedValue([summary("a", 0)]);
  transport.settings.mockReset();
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-001.1 AC-PLATFORM-IDLE-LIVE-UPDATES-003.2
it("sends no periodic automation requests while connected with idle summaries", async () => {
  await settleInitial({ list: "Idle", openRuns: 0 });

  await act(async () => {
    await vi.advanceTimersByTimeAsync(60_000);
  });

  expect(transport.list).toHaveBeenCalledTimes(1);
  expect(transport.summaries).toHaveBeenCalledTimes(1);
});

// @covers AC-OFFICE-AUTOMATION-RUNS-001.10 AC-OFFICE-AUTOMATION-RUNS-001.12
// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-001.4 AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
it("refreshes the built-in section and pinned shortcut through one owner read", async () => {
  await settleInitial({ list: "Before", openRuns: 1 });
  const section = document.getElementById(AUTOMATIONS_SECTION);
  expect(screen.getByTestId(A_ROW).textContent).toContain("Before");
  expect(pinnedIndicatorState()).toContain("running");
  const settings = store.getState().userSettings.sidebarLayoutsByWorkspace;
  const expansion = store.getState().appSidebar.sectionExpanded;

  transport.list.mockResolvedValue([row("a", "Renamed externally")]);
  transport.summaries.mockResolvedValue([{ ...summary("a", 0), last_run: mkRun() }]);
  await act(async () => {
    emitAutomationChanged({ workspace_id: "a", automation_id: "a-row" });
    await vi.advanceTimersByTimeAsync(AUTOMATION_CHANGED_DEBOUNCE_MS);
  });

  await waitFor(() => expect(transport.list).toHaveBeenCalledTimes(2));
  await waitFor(() => expect(transport.summaries).toHaveBeenCalledTimes(2));
  expect(screen.getByTestId(A_ROW).textContent).toContain("Renamed externally");
  expect(screen.getByTestId(PINNED).getAttribute(PINNED_LABEL)).toBe("Renamed externally");
  await waitFor(() => expect(pinnedIndicatorState()).toContain("idle"));
  expect(document.getElementById(AUTOMATIONS_SECTION)).toBe(section);
  expect(store.getState().userSettings.sidebarLayoutsByWorkspace).toEqual(settings);
  expect(store.getState().appSidebar.sectionExpanded).toEqual(expansion);
  expect(transport.settings).not.toHaveBeenCalled();
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-002.1
it("keeps the pinned label and activity stable while the refresh is pending", async () => {
  await settleInitial({ list: "Before", openRuns: 1 });

  const pendingList = deferred<Automation[]>();
  const pendingSummaries = deferred<AutomationSummary[]>();
  transport.list.mockReturnValue(pendingList.promise);
  transport.summaries.mockReturnValue(pendingSummaries.promise);
  await act(async () => {
    emitAutomationChanged({ workspace_id: "a", automation_id: "a-row" });
    await vi.advanceTimersByTimeAsync(AUTOMATION_CHANGED_DEBOUNCE_MS);
  });
  await waitFor(() => expect(transport.list).toHaveBeenCalledTimes(2));
  await waitFor(() => expect(transport.summaries).toHaveBeenCalledTimes(2));

  expect(screen.getByTestId(A_ROW).textContent).toContain("Before");
  expect(screen.getByTestId(PINNED).getAttribute(PINNED_LABEL)).toBe("Before");
  expect(pinnedIndicatorState()).toContain("running");
  expect(pinnedIndicatorState()).not.toContain("unknown");

  await act(async () => {
    pendingList.resolve([row("a", "After")]);
    pendingSummaries.resolve([summary("a", 0)]);
  });
  await waitFor(() => expect(screen.getByTestId(A_ROW).textContent).toContain("After"));
  await waitFor(() => expect(screen.getByTestId(PINNED).getAttribute(PINNED_LABEL)).toBe("After"));
  await waitFor(() => expect(pinnedIndicatorState()).toContain("idle"));
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-002.2
it("keeps loaded lists, shows activity unknown on failure, and retries within ten seconds", async () => {
  await settleInitial({ list: "Before", openRuns: 1 });

  transport.list.mockRejectedValueOnce(new Error("offline"));
  transport.summaries.mockRejectedValueOnce(new Error("offline"));
  await act(async () => {
    emitAutomationChanged({ workspace_id: "a", automation_id: "a-row" });
    await vi.advanceTimersByTimeAsync(AUTOMATION_CHANGED_DEBOUNCE_MS);
  });
  await waitFor(() => expect(transport.list).toHaveBeenCalledTimes(2));
  await waitFor(() => expect(transport.summaries).toHaveBeenCalledTimes(2));
  await waitFor(() => expect(pinnedIndicatorState()).toContain("unknown"));

  expect(screen.getByTestId(A_ROW).textContent).toContain("Before");
  expect(screen.getByTestId(PINNED).getAttribute(PINNED_LABEL)).toBe("Before");
  expect(pinnedIndicatorState()).not.toContain("idle");
  expect(screen.queryByText("Idle")).toBeNull();

  transport.list.mockResolvedValue([row("a", "Recovered")]);
  transport.summaries.mockResolvedValue([summary("a", 0)]);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  await waitFor(() => expect(transport.list).toHaveBeenCalledTimes(3));
  await waitFor(() => expect(transport.summaries).toHaveBeenCalledTimes(3));
  await waitFor(() => expect(screen.getByTestId(A_ROW).textContent).toContain("Recovered"));
  await waitFor(() =>
    expect(screen.getByTestId(PINNED).getAttribute(PINNED_LABEL)).toBe("Recovered"),
  );
  await waitFor(() => expect(pinnedIndicatorState()).toContain("idle"));

  await act(async () => {
    await vi.advanceTimersByTimeAsync(60_000);
  });
  expect(transport.list).toHaveBeenCalledTimes(3);
  expect(transport.summaries).toHaveBeenCalledTimes(3);
});

// @covers AC-OFFICE-AUTOMATION-RUNS-001.12
// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-001.4
it("keeps a saved hidden builtin hidden when the owner gains a definition", async () => {
  transport.list.mockResolvedValue([]);
  mount(false, false);
  await act(async () => {});
  await waitFor(() => expect(transport.list).toHaveBeenCalledTimes(1));
  expect(transport.summaries).not.toHaveBeenCalled();
  const settings = store.getState().userSettings.sidebarLayoutsByWorkspace;
  transport.list.mockResolvedValue([row("a", "External creation")]);
  await act(async () => {
    emitAutomationChanged({ workspace_id: "a", automation_id: "a-row" });
    await vi.advanceTimersByTimeAsync(AUTOMATION_CHANGED_DEBOUNCE_MS);
  });
  await waitFor(() => expect(transport.list).toHaveBeenCalledTimes(2));
  expect(document.getElementById(AUTOMATIONS_SECTION)).toBeNull();
  expect(transport.summaries).not.toHaveBeenCalled();
  expect(store.getState().userSettings.sidebarLayoutsByWorkspace).toEqual(settings);
  expect(transport.settings).not.toHaveBeenCalled();
  // Positive control: the same real projection can render the builtin when visible.
  await act(async () =>
    store.setState((state) => ({
      userSettings: {
        ...state.userSettings,
        sidebarLayoutsByWorkspace: { ...settings, a: layout(true, true) },
      },
    })),
  );
  await waitFor(() => expect(document.getElementById(AUTOMATIONS_SECTION)).not.toBeNull());
  openSection();
  expect(screen.getByTestId(A_ROW).textContent).toContain("External creation");
});

// @covers AC-OFFICE-AUTOMATION-RUNS-001.11
it("keeps the real navigation in A after late B responses", async () => {
  await settleInitial({ list: "Current A", openRuns: 0 });
  const releaseB = deferred<Automation[]>();
  transport.list.mockImplementation((workspace: string) =>
    workspace === "b" ? releaseB.promise : Promise.resolve([row("a", "Current A")]),
  );
  try {
    await act(async () => store.getState().setActiveWorkspace("b"));
    expect(screen.queryByTestId(A_ROW)).toBeNull();
    expect(screen.queryByTestId(PINNED)?.getAttribute(PINNED_LABEL)).not.toBe("Current A");
    await act(async () => store.getState().setActiveWorkspace("a"));
    await act(async () => releaseB.resolve([row("b", "Foreign B")]));
    expect(screen.queryByTestId("sidebar-automation-b-row")).toBeNull();
    expect(screen.getByTestId(A_ROW).textContent).toContain("Current A");
    expect(screen.getByTestId(PINNED).getAttribute(PINNED_LABEL)).toBe("Current A");
  } finally {
    await act(async () => releaseB.resolve([]));
  }
});
