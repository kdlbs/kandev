import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import type { JSX } from "react";

const mocks = vi.hoisted(() => ({
  routerPush: vi.fn(),
  setActiveTask: vi.fn(),
  setActiveSession: vi.fn(),
  openQuickChat: vi.fn(),
  setImproveDialogOpen: vi.fn(),
  openQuickTerminal: vi.fn(),
  dialogTaskSessionId: null as string | null,
  dialogWillNavigate: false,
  dialogAutoFocus: true,
}));

function renderItem(collapsed: boolean) {
  return render(
    <TooltipProvider delayDuration={0}>
      <AppSidebarNewTaskItem collapsed={collapsed} />
    </TooltipProvider>,
  );
}

const WORKSPACE_ID = "ws-1";
const WORKSPACE_NAME = "Default Workspace";

const state = {
  userSettings: {
    sidebarFastActionsEnabled: true,
    sidebarNewTaskStyle: "compact" as "simple" | "compact",
    keyboardShortcuts: {} as Record<string, { key: string }>,
  },
  workspaces: {
    activeId: WORKSPACE_ID as string | null,
    items: [{ id: WORKSPACE_ID, name: WORKSPACE_NAME }],
  },
  appSidebar: { improveDialogOpen: false },
  kanban: {
    workflowId: "wf-1" as string | null,
    steps: [{ id: "s1", title: "Todo" }],
  },
  quickChat: {
    isOpen: false,
    sessions: [] as Array<{
      sessionId: string;
      workspaceId: string;
      kind: "chat";
      taskId?: string;
    }>,
    unseenIdleByWorkspace: {} as Record<string, Record<string, true>>,
  },
  taskSessions: { items: {} as Record<string, { state: string; task_id: string }> },
  prepareProgress: { bySessionId: {} as Record<string, { status: string }> },
  setActiveTask: mocks.setActiveTask,
  setActiveSession: mocks.setActiveSession,
  setImproveDialogOpen: mocks.setImproveDialogOpen,
};
const CREATE_TASK_TEST_ID = "create-task-button";
const QUICK_ACTIONS_GROUP_TEST_ID = "sidebar-quick-actions";
const QUICK_TERMINAL_TEST_ID = "sidebar-quick-terminal-shortcut";
const QUICK_CHAT_TEST_ID = "sidebar-quick-chat-shortcut";
const UTILITIES_LABEL = "Utilities";
const ARIA_LABEL_ATTRIBUTE = "aria-label";
let officeEnabled = false;
let pathname = "/";
let workspaceMode: "office" | "kanban" | "unknown" = "kanban";

// sidebar-workspace-actions plugin slot registrations (A1-A5). Empty by
// default so the existing dialog-routing/row-action tests above are
// unaffected; individual tests below set this before rendering.
let workspaceActionsRegistrations: Array<{
  registrationId: string;
  pluginId: string;
  Component: (props: { slotProps?: unknown }) => JSX.Element;
}> = [];

vi.mock("@/lib/plugins/registry", () => ({
  usePluginRegistry: () => ({
    getSlotRegistrations: (name: string) =>
      name === "sidebar-workspace-actions" ? workspaceActionsRegistrations : [],
  }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (s: typeof state) => unknown) => selector(state),
}));
vi.mock("@/hooks/use-quick-chat-launcher", () => ({
  useQuickChatLauncher: () => mocks.openQuickChat,
}));
vi.mock("@/hooks/use-quick-terminal-launcher", () => ({
  useQuickTerminalLauncher: () => mocks.openQuickTerminal,
}));
vi.mock("@/hooks/domains/features/use-feature", () => ({
  useFeature: () => officeEnabled,
}));
// Mode follows the active workspace, not the route: the dialog choice is
// about which workspace the task will land in.
vi.mock("@/components/workspace-scope-provider", () => ({
  useWorkspaceScope: () => ({ mode: workspaceMode, workspaceId: state.workspaces.activeId }),
}));
vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ push: mocks.routerPush }),
  usePathname: () => pathname,
}));
vi.mock("@/app/office/components/new-task-dialog", () => ({
  NewTaskDialog: () => <div data-testid="office-new-task-dialog" />,
}));
vi.mock("@/components/task-create-dialog", () => ({
  TaskCreateDialog: ({
    open,
    onSuccess,
  }: {
    open?: boolean;
    onSuccess?: (
      task: { id: string },
      mode: "create" | "edit",
      meta?: { taskSessionId?: string | null; willNavigate?: boolean; autoFocus?: boolean },
    ) => void;
  }) => (
    <button
      type="button"
      data-testid="regular-task-create-dialog"
      data-open={open ? "true" : "false"}
      onClick={() =>
        onSuccess?.({ id: "t-new" }, "create", {
          taskSessionId: mocks.dialogTaskSessionId,
          willNavigate: mocks.dialogWillNavigate,
          autoFocus: mocks.dialogAutoFocus,
        })
      }
    >
      regular dialog
    </button>
  ),
}));
import { AppSidebarNewTaskItem, AppSidebarWorkspaceUtilities } from "./app-sidebar-new-task-item";
import { requestNewTaskCreation } from "@/lib/desktop/new-task-request";

const OFFICE_DIALOG_TESTID = "office-new-task-dialog";
const REGULAR_DIALOG_TESTID = "regular-task-create-dialog";

function setImproveWorkspaceActive() {
  state.workspaces.activeId = "ws-improve";
  state.workspaces.items = [
    { id: WORKSPACE_ID, name: WORKSPACE_NAME },
    { id: "ws-improve", name: "Improve Kandev" },
  ];
}

function resetTestState() {
  state.userSettings.sidebarFastActionsEnabled = true;
  state.userSettings.sidebarNewTaskStyle = "compact";
  workspaceMode = "kanban";
  state.workspaces.activeId = WORKSPACE_ID;
  state.workspaces.items = [{ id: WORKSPACE_ID, name: WORKSPACE_NAME }];
  state.appSidebar.improveDialogOpen = false;
  state.kanban.workflowId = "wf-1";
  state.kanban.steps = [{ id: "s1", title: "Todo" }];
  state.quickChat.isOpen = false;
  state.quickChat.sessions = [];
  state.quickChat.unseenIdleByWorkspace = {};
  state.taskSessions.items = {};
  state.prepareProgress.bySessionId = {};
  mocks.routerPush.mockClear();
  mocks.setActiveTask.mockClear();
  mocks.setActiveSession.mockClear();
  mocks.openQuickChat.mockClear();
  mocks.setImproveDialogOpen.mockClear();
  mocks.openQuickTerminal.mockClear();
  mocks.dialogTaskSessionId = null;
  mocks.dialogWillNavigate = false;
  mocks.dialogAutoFocus = true;
  officeEnabled = false;
  pathname = "/";
  workspaceActionsRegistrations = [];
}

beforeEach(resetTestState);
afterEach(() => cleanup());

describe("AppSidebarNewTaskItem dialog routing", () => {
  it("omits the shortcut hint for configured and unbound actions", () => {
    state.userSettings.keyboardShortcuts = { NEW_TASK: { key: "x" } };
    const view = renderItem(false);
    expect(screen.getByTestId(CREATE_TASK_TEST_ID).querySelector("kbd")).toBeNull();
    state.userSettings.keyboardShortcuts = { NEW_TASK: { key: "" } };
    view.rerender(
      <TooltipProvider>
        <AppSidebarNewTaskItem collapsed={false} />
      </TooltipProvider>,
    );
    expect(screen.getByTestId(CREATE_TASK_TEST_ID).querySelector("kbd")).toBeNull();
  });

  it("opens a queued New Task request after its listener remounts", () => {
    act(() => requestNewTaskCreation());

    renderItem(false);

    expect(screen.getByTestId(REGULAR_DIALOG_TESTID).dataset.open).toBe("true");
  });

  it("opens its existing task-create flow for a shared New Task request", () => {
    renderItem(false);

    act(() => requestNewTaskCreation());

    expect(screen.getByTestId(REGULAR_DIALOG_TESTID).dataset.open).toBe("true");
  });

  it("uses the regular task-create dialog when office is disabled", () => {
    officeEnabled = false;
    renderItem(false);
    expect(screen.getByTestId(REGULAR_DIALOG_TESTID)).toBeTruthy();
    expect(screen.queryByTestId(OFFICE_DIALOG_TESTID)).toBeNull();
  });

  it("uses the regular dialog on a kanban workspace even with office enabled", () => {
    // The bug: office-on alone routed to the Office dialog in Kanban mode.
    // Gating is on the active workspace, so a kanban workspace keeps the
    // Kanban dialog no matter which route it is reached from.
    officeEnabled = true;
    workspaceMode = "kanban";
    pathname = "/office";
    renderItem(false);
    expect(screen.getByTestId(REGULAR_DIALOG_TESTID)).toBeTruthy();
    expect(screen.queryByTestId(OFFICE_DIALOG_TESTID)).toBeNull();
  });

  it("uses the office new-issue dialog on an office workspace, whatever the route", async () => {
    officeEnabled = true;
    workspaceMode = "office";
    pathname = "/settings";
    renderItem(false);
    // NewTaskDialog is lazy-loaded by the SPA dynamic adapter, so it resolves asynchronously.
    expect(await screen.findByTestId(OFFICE_DIALOG_TESTID)).toBeTruthy();
    expect(screen.queryByTestId(REGULAR_DIALOG_TESTID)).toBeNull();
  });

  it("renders no dialog when there is no active workspace", () => {
    state.workspaces.activeId = null;
    renderItem(false);
    expect(screen.queryByTestId(REGULAR_DIALOG_TESTID)).toBeNull();
    expect(screen.queryByTestId(OFFICE_DIALOG_TESTID)).toBeNull();
  });

  it("opens the shared Improve Kandev dialog inside the dedicated Improve Kandev workspace", () => {
    setImproveWorkspaceActive();
    renderItem(false);
    // The item does not mount a dialog itself in the improve workspace — the
    // footer-hosted Improve Kandev dialog opens via the shared store flag.
    expect(screen.queryByTestId(REGULAR_DIALOG_TESTID)).toBeNull();

    screen.getByTestId(CREATE_TASK_TEST_ID).click();

    expect(mocks.setImproveDialogOpen).toHaveBeenCalledWith(true);
  });

  it("routes the shared New Task request to the Improve Kandev dialog in the improve workspace", () => {
    setImproveWorkspaceActive();
    renderItem(false);

    act(() => requestNewTaskCreation());

    expect(mocks.setImproveDialogOpen).toHaveBeenCalledWith(true);
    expect(mocks.setImproveDialogOpen).toHaveBeenCalledTimes(1);
  });

  it("keeps the regular dialog in a non-improve workspace", () => {
    renderItem(false);
    expect(screen.getByTestId(REGULAR_DIALOG_TESTID)).toBeTruthy();
    expect(mocks.setImproveDialogOpen).not.toHaveBeenCalled();
  });
});

describe("AppSidebarNewTaskItem row actions", () => {
  it("keeps icon-only Terminal and Quick Chat actions beside New Task", () => {
    renderItem(false);

    const create = screen.getByTestId(CREATE_TASK_TEST_ID);
    const actions = screen.getByTestId(QUICK_ACTIONS_GROUP_TEST_ID);
    const terminal = screen.getByTestId(QUICK_TERMINAL_TEST_ID);
    const quickChat = screen.getByTestId(QUICK_CHAT_TEST_ID);
    expect(create.parentElement).toBe(actions.parentElement);
    expect(actions.parentElement?.firstElementChild).toBe(create);
    expect(actions.getAttribute(ARIA_LABEL_ATTRIBUTE)).toBe(UTILITIES_LABEL);
    expect(Array.from(actions.querySelectorAll("button"))).toEqual([terminal, quickChat]);
    expect(terminal.getAttribute(ARIA_LABEL_ATTRIBUTE)).toBe("Quick terminal");
    expect(quickChat.getAttribute(ARIA_LABEL_ATTRIBUTE)).toBe("Quick Chat");
    expect(terminal.textContent).toBe("");
    expect(quickChat.textContent).toBe("");

    terminal.click();
    expect(mocks.openQuickTerminal).toHaveBeenCalledOnce();
  });

  it.each([QUICK_CHAT_TEST_ID, QUICK_TERMINAL_TEST_ID])(
    "%s exposes its name on keyboard focus and hover",
    (testId) => {
      renderItem(false);

      const action = screen.getByTestId(testId);
      fireEvent.focus(action);
      expect(screen.getByRole("tooltip").textContent).toBe(
        action.getAttribute(ARIA_LABEL_ATTRIBUTE),
      );

      fireEvent.pointerEnter(action);
      expect(screen.getByRole("tooltip").textContent).toBe(
        action.getAttribute(ARIA_LABEL_ATTRIBUTE),
      );
      fireEvent.pointerLeave(action);
      expect(screen.queryByRole("tooltip")).toBeNull();
    },
  );

  it("opens quick chat from its labelled secondary action", () => {
    renderItem(false);
    screen.getByTestId(QUICK_CHAT_TEST_ID).click();
    expect(mocks.openQuickChat).toHaveBeenCalledOnce();
  });

  it("shows a running activity bubble on the Quick Chat shortcut", () => {
    state.quickChat.sessions = [
      { sessionId: "session-1", workspaceId: WORKSPACE_ID, kind: "chat", taskId: "task-1" },
    ];
    state.taskSessions.items = {
      "session-1": { state: "RUNNING", task_id: "task-1" },
    };

    renderItem(false);

    const quickChat = screen.getByRole("button", { name: "Quick Chat, agent working" });
    expect(
      quickChat
        .querySelector('[data-testid="quick-chat-activity-indicator"]')
        ?.getAttribute("data-state"),
    ).toBe("running");
  });

  it("shows a finished activity bubble for an unseen response", () => {
    state.quickChat.sessions = [
      { sessionId: "session-1", workspaceId: WORKSPACE_ID, kind: "chat", taskId: "task-1" },
    ];
    state.taskSessions.items = {
      "session-1": { state: "COMPLETED", task_id: "task-1" },
    };
    state.quickChat.unseenIdleByWorkspace = { [WORKSPACE_ID]: { "session-1": true } };

    renderItem(false);

    const quickChat = screen.getByRole("button", { name: "Quick Chat, new response" });
    expect(
      quickChat
        .querySelector('[data-testid="quick-chat-activity-indicator"]')
        ?.getAttribute("data-state"),
    ).toBe("finished");
  });

  it("hides the quick chat shortcut when the rail is collapsed", () => {
    renderItem(true);
    expect(screen.queryByTestId(QUICK_CHAT_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(QUICK_TERMINAL_TEST_ID)).toBeNull();
  });

  it("hides the quick chat shortcut when there is no active workspace", () => {
    state.workspaces.activeId = null;
    renderItem(false);
    expect(screen.queryByTestId(QUICK_CHAT_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(QUICK_TERMINAL_TEST_ID)).toBeNull();
  });
});

const PLUGIN_TEST_ID = "plugin-workspace-action";

function registerPlugin(Component: (props: { slotProps?: unknown }) => JSX.Element) {
  workspaceActionsRegistrations = [{ registrationId: "reg-1", pluginId: "plugin-1", Component }];
}

function registerPlugins(components: Array<(props: { slotProps?: unknown }) => JSX.Element>) {
  workspaceActionsRegistrations = components.map((Component, index) => ({
    registrationId: `reg-${index + 1}`,
    pluginId: `plugin-${index + 1}`,
    Component,
  }));
}

describe("AppSidebarNewTaskItem sidebar-workspace-actions plugin slot", () => {
  it.each([true, false])(
    "retains plugin actions without duplicating pinned shortcuts (terminal pinned %s)",
    (hideTerminal) => {
      registerPlugin(() => <button type="button" data-testid={PLUGIN_TEST_ID} />);
      render(
        <TooltipProvider>
          <AppSidebarWorkspaceUtilities hideChat hideTerminal={hideTerminal} />
        </TooltipProvider>,
      );
      expect(screen.getByTestId(PLUGIN_TEST_ID)).toBeTruthy();
      expect(screen.queryByTestId(QUICK_CHAT_TEST_ID)).toBeNull();
      expect(Boolean(screen.queryByTestId(QUICK_TERMINAL_TEST_ID))).toBe(!hideTerminal);
    },
  );

  it("A1: renders a registered component after Quick Terminal and Quick Chat", () => {
    registerPlugin(() => <button type="button" data-testid={PLUGIN_TEST_ID} />);
    renderItem(false);

    const terminal = screen.getByTestId(QUICK_TERMINAL_TEST_ID);
    const quickChat = screen.getByTestId(QUICK_CHAT_TEST_ID);
    const plugin = screen.getByTestId(PLUGIN_TEST_ID);
    const pluginSlot = plugin.parentElement;
    expect(pluginSlot?.getAttribute("data-plugin-slot")).toBe("sidebar-workspace-actions");
    expect(
      Array.from(screen.getByTestId(QUICK_ACTIONS_GROUP_TEST_ID).querySelectorAll("button")),
    ).toEqual([terminal, quickChat]);
    expect(screen.getByTestId(QUICK_ACTIONS_GROUP_TEST_ID).nextElementSibling).toBe(pluginSlot);
  });

  it("renders plugin controls after the labelled utilities when fast actions are disabled", () => {
    state.userSettings.sidebarFastActionsEnabled = false;
    registerPlugin(() => <button type="button" data-testid={PLUGIN_TEST_ID} />);
    renderItem(false);

    const utilities = screen.getByTestId("sidebar-labelled-utilities");
    const plugin = screen.getByTestId(PLUGIN_TEST_ID);
    const pluginSlot = plugin.parentElement;
    const utilitiesPosition = utilities.compareDocumentPosition(pluginSlot!);

    expect(utilitiesPosition & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(pluginSlot?.getAttribute("data-plugin-slot")).toBe("sidebar-workspace-actions");
  });

  it("A2: forwards the active workspace id and label as slotProps", () => {
    let captured: unknown;
    registerPlugin(({ slotProps }) => {
      captured = slotProps;
      return <button type="button" data-testid={PLUGIN_TEST_ID} />;
    });
    renderItem(false);

    expect(captured).toEqual({
      workspaceId: WORKSPACE_ID,
      workspaceLabel: WORKSPACE_NAME,
      presentation: "desktop",
    });
  });

  it("A3: keeps multiple plugin actions from overlapping the task label", () => {
    registerPlugins([
      () => <button type="button" data-testid={`${PLUGIN_TEST_ID}-one`} />,
      () => <button type="button" data-testid={`${PLUGIN_TEST_ID}-two`} />,
    ]);
    renderItem(false);

    const firstPlugin = screen.getByTestId(`${PLUGIN_TEST_ID}-one`);
    const secondPlugin = screen.getByTestId(`${PLUGIN_TEST_ID}-two`);
    const pluginSlot = firstPlugin.parentElement;
    expect(pluginSlot).toBe(secondPlugin.parentElement);
    expect(screen.getByTestId(QUICK_ACTIONS_GROUP_TEST_ID).nextElementSibling).toBe(pluginSlot);
    expect(pluginSlot?.className).toContain("flex-wrap");
    expect(pluginSlot?.className).toContain("max-w-full");
    expect(firstPlugin.nextElementSibling).toBe(secondPlugin);
  });

  it("A4: renders no plugin markup when the sidebar is collapsed or no workspace is active", () => {
    registerPlugin(() => <button type="button" data-testid={PLUGIN_TEST_ID} />);

    renderItem(true);
    expect(screen.queryByTestId(PLUGIN_TEST_ID)).toBeNull();
    cleanup();

    state.workspaces.activeId = null;
    renderItem(false);
    expect(screen.queryByTestId(PLUGIN_TEST_ID)).toBeNull();
  });

  it("A5: a throwing plugin component leaves Quick Terminal and Quick Chat functional", () => {
    registerPlugin(() => {
      throw new Error("boom");
    });
    const consoleError = vi.spyOn(console, "error").mockImplementation(() => {});
    renderItem(false);

    expect(screen.queryByTestId(PLUGIN_TEST_ID)).toBeNull();
    const terminal = screen.getByTestId(QUICK_TERMINAL_TEST_ID);
    terminal.click();
    expect(mocks.openQuickTerminal).toHaveBeenCalledOnce();
    screen.getByTestId(QUICK_CHAT_TEST_ID).click();
    expect(mocks.openQuickChat).toHaveBeenCalledOnce();

    consoleError.mockRestore();
  });
});

describe("AppSidebarNewTaskItem creation success", () => {
  it("focuses the created task after regular sidebar task creation succeeds", () => {
    renderItem(false);
    screen.getByTestId(REGULAR_DIALOG_TESTID).click();
    expect(mocks.setActiveTask).toHaveBeenCalledWith("t-new");
    expect(mocks.setActiveSession).not.toHaveBeenCalled();
    expect(mocks.routerPush).toHaveBeenCalledWith("/t/t-new");
  });

  it("focuses the created session after starting a sidebar task with an agent", () => {
    mocks.dialogTaskSessionId = "s-new";
    renderItem(false);
    screen.getByTestId(REGULAR_DIALOG_TESTID).click();
    expect(mocks.setActiveSession).toHaveBeenCalledWith("t-new", "s-new");
    expect(mocks.setActiveTask).not.toHaveBeenCalled();
    expect(mocks.routerPush).toHaveBeenCalledWith("/t/t-new");
  });

  it("does not push twice when the regular task dialog already navigates", () => {
    mocks.dialogWillNavigate = true;
    renderItem(false);
    screen.getByTestId(REGULAR_DIALOG_TESTID).click();
    expect(mocks.setActiveTask).toHaveBeenCalledWith("t-new");
    expect(mocks.routerPush).not.toHaveBeenCalled();
  });

  it("focuses the created session without pushing when the dialog already navigates", () => {
    mocks.dialogTaskSessionId = "s-new";
    mocks.dialogWillNavigate = true;
    renderItem(false);
    screen.getByTestId(REGULAR_DIALOG_TESTID).click();
    expect(mocks.setActiveSession).toHaveBeenCalledWith("t-new", "s-new");
    expect(mocks.setActiveTask).not.toHaveBeenCalled();
    expect(mocks.routerPush).not.toHaveBeenCalled();
  });
});

it("retains the current task after background sidebar creation", () => {
  mocks.dialogAutoFocus = false;
  mocks.dialogTaskSessionId = "s-new";
  renderItem(false);
  screen.getByTestId(REGULAR_DIALOG_TESTID).click();
  expect(mocks.setActiveTask).not.toHaveBeenCalled();
  expect(mocks.setActiveSession).not.toHaveBeenCalled();
  expect(mocks.routerPush).not.toHaveBeenCalled();
});

it.each([
  { fast: false, style: "simple" as const },
  { fast: true, style: "simple" as const },
  { fast: false, style: "compact" as const },
  { fast: true, style: "compact" as const },
])("keeps launch actions available for $style with fast actions $fast", ({ fast, style }) => {
  state.userSettings.sidebarFastActionsEnabled = fast;
  state.userSettings.sidebarNewTaskStyle = style;
  renderItem(false);
  expect(Boolean(screen.queryByTestId(QUICK_ACTIONS_GROUP_TEST_ID))).toBe(fast);
  expect(Boolean(screen.queryByTestId("sidebar-labelled-utilities"))).toBe(!fast);
  fireEvent.click(screen.getByTestId(QUICK_CHAT_TEST_ID));
  fireEvent.click(screen.getByTestId(QUICK_TERMINAL_TEST_ID));
  expect(mocks.openQuickChat).toHaveBeenCalledOnce();
  expect(mocks.openQuickTerminal).toHaveBeenCalledOnce();
});
