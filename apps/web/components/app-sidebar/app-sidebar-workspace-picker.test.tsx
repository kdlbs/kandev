import { describe, it, expect, beforeEach, vi, afterEach } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { StartupPage } from "@/lib/types/http-user-settings";
import {
  clearNavigationBlockerForTests,
  setNavigationBlocker,
} from "@/lib/routing/navigation-guard";

// The sidebar write path scopes names with the API-origin port; pin it so the
// captured write assertions are deterministic.
vi.mock("@/lib/config", () => ({
  getBackendConfig: () => ({ apiBaseUrl: "http://localhost:8443" }),
}));

const navigationMock = vi.hoisted(() => ({ push: vi.fn(), pathname: "/" }));

vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ push: navigationMock.push }),
  usePathname: () => navigationMock.pathname,
}));

// Radix dropdown primitives rely on pointer/portal behaviour that jsdom doesn't
// model well. Render them as plain elements so the focus stays on the picker's
// routing logic: `onSelect` fires on click of the item.
vi.mock("@kandev/ui/dropdown-menu", () => ({
  DropdownMenu: ({ children, open }: { children: React.ReactNode; open?: boolean }) => (
    <div data-testid="dropdown-root" data-open={String(open)}>
      {children}
    </div>
  ),
  DropdownMenuTrigger: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  DropdownMenuContent: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  DropdownMenuItem: ({
    children,
    onSelect,
    disabled,
    "data-testid": testId,
  }: {
    children: React.ReactNode;
    onSelect?: () => void;
    disabled?: boolean;
    "data-testid"?: string;
  }) => (
    <button type="button" disabled={disabled} data-testid={testId} onClick={() => onSelect?.()}>
      {children}
    </button>
  ),
  DropdownMenuSeparator: () => <hr />,
}));

const WORKSPACE_TRIGGER = "sidebar-workspace-trigger";
const DEFAULT_WORKSPACE_NAME = "Default Workspace";
const OFFICE_WORKSPACE_NAME = "Office Workspace";
const ALTERNATE_WORKSPACE_NAME = "Alternate Workspace";
const KANBAN_OVERVIEW_LABEL = "Kanban overview";
const OVERVIEW_ITEM = "workspace-picker-workspace-overview";
const INTEGRATED_CONTROL_ITEM = "workspace-picker-integrated-control";
const KANBAN_WORKSPACE_HOME = "/?home=overview&workspaceId=w1";

function defaultWorkspaceItems() {
  return [
    { id: "w1", name: DEFAULT_WORKSPACE_NAME, office_workflow_id: "" },
    { id: "w2", name: OFFICE_WORKSPACE_NAME, office_workflow_id: "wf-office" },
    { id: "w3", name: ALTERNATE_WORKSPACE_NAME, office_workflow_id: "" },
  ];
}

const storeState = {
  features: { office: false, integratedControl: false },
  userSettings: { startupPage: "task_overview" as StartupPage },
  workspaces: {
    items: defaultWorkspaceItems(),
    activeId: "w1",
  },
  setActiveWorkspace: vi.fn(),
  resetKanbanWorkspaceContext: vi.fn(),
  adjustWorkspacePickerSurfaceCount: vi.fn(),
  workspaceRunningTaskCounts: {
    byWorkspaceId: {} as Record<
      string,
      { status: "ready" | "unavailable"; runningTasks: number | null }
    >,
  },
};
const KANBAN_WORKSPACE_ITEM = "sidebar-workspace-item-w1";
const OFFICE_WORKSPACE_ITEM = "sidebar-workspace-item-w2";
const ALTERNATE_KANBAN_WORKSPACE_ITEM = "sidebar-workspace-item-w3";
// jsdom over http drops `secure` cookies, so intercept the setter to capture
// the write directly rather than reading `document.cookie` back.
let cookieWrites: string[] = [];
let cookieDescriptor: PropertyDescriptor | undefined;

function resetWorkspaceSelectTest() {
  navigationMock.push = vi.fn();
  navigationMock.pathname = "/";
  storeState.features.integratedControl = false;
  storeState.features.office = false;
  storeState.userSettings.startupPage = "task_overview";
  storeState.workspaces.items = defaultWorkspaceItems();
  storeState.workspaces.activeId = "w1";
  storeState.resetKanbanWorkspaceContext = vi.fn();
  storeState.workspaceRunningTaskCounts.byWorkspaceId = {};
  storeState.setActiveWorkspace = vi.fn(() => {
    storeState.resetKanbanWorkspaceContext();
  });
  cookieWrites = [];
  cookieDescriptor = Object.getOwnPropertyDescriptor(Document.prototype, "cookie");
  Object.defineProperty(document, "cookie", {
    configurable: true,
    get: () => cookieWrites.join("; "),
    set: (value: string) => {
      cookieWrites.push(value);
    },
  });
}

function cleanupWorkspaceSelectTest() {
  storeState.features.integratedControl = false;
  navigationMock.pathname = "/";
  storeState.workspaces.items = defaultWorkspaceItems();
  clearNavigationBlockerForTests();
  if (cookieDescriptor) {
    Object.defineProperty(document, "cookie", cookieDescriptor);
  }
  cleanup();
}

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof storeState) => unknown) => selector(storeState),
}));

import { AppSidebarWorkspacePicker } from "./app-sidebar-workspace-picker";

describe("AppSidebarWorkspacePicker — Add workspace routing", () => {
  beforeEach(() => {
    navigationMock.push = vi.fn();
    storeState.features.office = false;
    storeState.userSettings.startupPage = "task_overview";
    storeState.workspaces.activeId = "w1";
    storeState.setActiveWorkspace = vi.fn();
    storeState.workspaceRunningTaskCounts.byWorkspaceId = {};
  });

  afterEach(() => {
    cleanup();
  });

  it("routes to the office setup wizard when the office feature is enabled", () => {
    storeState.features.office = true;
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByText("New office workspace"));

    expect(navigationMock.push).toHaveBeenCalledWith("/office/setup?mode=new");
  });

  it("routes to the settings workspaces page for a new kanban workspace", () => {
    storeState.features.office = true;
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByText("New kanban workspace"));

    expect(navigationMock.push).toHaveBeenCalledWith("/settings/workspaces?new=1");
  });

  it("keeps the legacy add-workspace route when the office feature is disabled", () => {
    storeState.features.office = false;
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByText("Add workspace"));

    expect(navigationMock.push).toHaveBeenCalledWith("/settings/workspaces");
  });

  it("calls onActionComplete after navigating to add a workspace", () => {
    const onActionComplete = vi.fn();
    storeState.features.office = false;
    render(<AppSidebarWorkspacePicker onActionComplete={onActionComplete} />);

    fireEvent.click(screen.getByText("Add workspace"));

    expect(onActionComplete).toHaveBeenCalledOnce();
  });
});

describe("AppSidebarWorkspacePicker — workspace select", () => {
  beforeEach(resetWorkspaceSelectTest);

  afterEach(cleanupWorkspaceSelectTest);

  it("does nothing when selecting the already active workspace", () => {
    storeState.features.office = false;
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByTestId(KANBAN_WORKSPACE_ITEM));

    expect(cookieWrites).toEqual([]);
    expect(storeState.setActiveWorkspace).not.toHaveBeenCalled();
    expect(navigationMock.push).not.toHaveBeenCalled();
  });

  it("writes the active office workspace cookie and updates the store on office select", () => {
    storeState.features.office = false;
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByTestId(OFFICE_WORKSPACE_ITEM));

    expect(cookieWrites.some((c) => c.startsWith("office-active-workspace_8443=w2"))).toBe(true);
    expect(storeState.setActiveWorkspace).toHaveBeenCalledWith("w2");
    expect(navigationMock.push).not.toHaveBeenCalled();
  });

  it("waits for the navigation guard before changing the active workspace", () => {
    let proceed: (() => void) | undefined;
    const unregister = setNavigationBlocker((intent) => {
      proceed = intent.proceed;
    });
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByTestId(OFFICE_WORKSPACE_ITEM));

    expect(storeState.setActiveWorkspace).not.toHaveBeenCalled();
    expect(navigationMock.push).not.toHaveBeenCalled();
    expect(cookieWrites).toEqual([]);

    proceed?.();
    expect(storeState.setActiveWorkspace).toHaveBeenCalledWith("w2");
    unregister();
  });

  it("clears stale kanban context and routes to another kanban workspace with office disabled", () => {
    storeState.features.office = false;
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByTestId(ALTERNATE_KANBAN_WORKSPACE_ITEM));

    expect(storeState.resetKanbanWorkspaceContext).toHaveBeenCalledOnce();
    expect(storeState.setActiveWorkspace).toHaveBeenCalledWith("w3");
    expect(navigationMock.push).toHaveBeenCalledWith("/?home=overview&workspaceId=w3");
  });

  // Contract coverage for the saved Home default on workspace selection.
  it("uses the Threads default in the selected workspace", () => {
    storeState.userSettings.startupPage = "threads";
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByTestId(ALTERNATE_KANBAN_WORKSPACE_ITEM));

    expect(navigationMock.push).toHaveBeenCalledWith("/threads?workspace=w3");
  });

  it("keeps Office priority over the Threads default", () => {
    storeState.features.office = true;
    storeState.userSettings.startupPage = "threads";
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByTestId(OFFICE_WORKSPACE_ITEM));

    expect(navigationMock.push).toHaveBeenCalledWith("/office?workspaceId=w2");
  });

  // @covers AC-UI-WORKSPACE-APPS-001.1
  it("selects the workspace without opening Office when the runtime is unavailable", () => {
    const onActionComplete = vi.fn();
    storeState.features.office = false;
    render(<AppSidebarWorkspacePicker onActionComplete={onActionComplete} />);

    fireEvent.click(screen.getByTestId(OFFICE_WORKSPACE_ITEM));

    expect(onActionComplete).toHaveBeenCalledOnce();
    expect(storeState.setActiveWorkspace).toHaveBeenCalledWith("w2");
    expect(navigationMock.push).not.toHaveBeenCalled();
  });

  it("navigates to the office workspace when the office feature is enabled", () => {
    storeState.features.office = true;
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByTestId(OFFICE_WORKSPACE_ITEM));

    expect(storeState.setActiveWorkspace).toHaveBeenCalledWith("w2");
    expect(navigationMock.push).toHaveBeenCalledWith("/office?workspaceId=w2");
  });

  it("opens Kanban Home and preserves the Office workspace cookie", () => {
    storeState.features.office = true;
    storeState.workspaces.activeId = "w2";
    // Written when w2 was selected. A workspace is recorded on the way in, not
    // on the way out, so leaving it must simply not disturb this.
    cookieWrites = ["office-active-workspace_8443=w2; path=/"];
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByTestId(KANBAN_WORKSPACE_ITEM));

    expect(cookieWrites.some((c) => c.startsWith("office-active-workspace_8443=w1"))).toBe(false);
    expect(cookieWrites.some((c) => c.startsWith("office-active-workspace_8443=w2"))).toBe(true);
    expect(storeState.setActiveWorkspace).toHaveBeenCalledWith("w1");
    expect(navigationMock.push).toHaveBeenCalledWith(KANBAN_WORKSPACE_HOME);
  });
});

describe("AppSidebarWorkspacePicker — active workspace display and routing", () => {
  beforeEach(resetWorkspaceSelectTest);

  afterEach(cleanupWorkspaceSelectTest);

  it("labels workspace types in the menu without using trigger space", () => {
    storeState.workspaces.activeId = "w1";
    render(<AppSidebarWorkspacePicker />);

    expect(screen.getByTestId(WORKSPACE_TRIGGER).textContent).not.toContain("Kanban");
    expect(screen.getByTestId(KANBAN_WORKSPACE_ITEM).textContent).toContain("Kanban");
    expect(screen.getByTestId(OFFICE_WORKSPACE_ITEM).textContent).toContain("Office");
  });

  it("shows each workspace running count after its type badge", () => {
    storeState.workspaces.activeId = "w1";
    storeState.workspaceRunningTaskCounts.byWorkspaceId = {
      w1: { status: "ready", runningTasks: 0 },
      w2: { status: "ready", runningTasks: 2 },
    };
    render(<AppSidebarWorkspacePicker />);

    const activeRow = screen.getByTestId(KANBAN_WORKSPACE_ITEM);
    const officeRow = screen.getByTestId(OFFICE_WORKSPACE_ITEM);
    expect(screen.getByTestId("workspace-running-task-count-w1").textContent).toContain("0");
    expect(screen.getByTestId("workspace-running-task-count-w2").textContent).toContain("2");
    const activeText = activeRow.textContent ?? "";
    expect(activeText.indexOf("Kanban")).toBeLessThan(activeText.lastIndexOf("0"));
    expect((officeRow.textContent ?? "").indexOf("Office")).toBeLessThan(
      (officeRow.textContent ?? "").lastIndexOf("2"),
    );
  });

  it("uses a placeholder for an unavailable running count", () => {
    storeState.workspaceRunningTaskCounts.byWorkspaceId = {
      w1: { status: "unavailable", runningTasks: null },
    };
    render(<AppSidebarWorkspacePicker />);

    expect(screen.getByTestId("workspace-running-task-count-w1").textContent).toContain("\u2013");
  });

  it("marks the active workspace with the Active badge between its name and its type", () => {
    storeState.workspaces.activeId = "w1";
    render(<AppSidebarWorkspacePicker />);

    const activeRow = screen.getByTestId(KANBAN_WORKSPACE_ITEM).textContent ?? "";
    expect(activeRow).toContain("Active");
    expect(activeRow.indexOf("Active")).toBeGreaterThan(activeRow.indexOf(DEFAULT_WORKSPACE_NAME));
    expect(activeRow.indexOf("Active")).toBeLessThan(activeRow.indexOf("Kanban"));
  });

  it("leaves non-active workspace rows unbadged and drops the check icon", () => {
    storeState.workspaces.activeId = "w1";
    const { container } = render(<AppSidebarWorkspacePicker />);

    expect(screen.getByTestId(OFFICE_WORKSPACE_ITEM).textContent).not.toContain("Active");
    expect(screen.getByTestId(ALTERNATE_KANBAN_WORKSPACE_ITEM).textContent).not.toContain("Active");
    expect(container.querySelector(".tabler-icon-check")).toBeNull();
  });

  it("renders the trigger as an obvious selector", () => {
    render(<AppSidebarWorkspacePicker />);

    const trigger = screen.getByTestId(WORKSPACE_TRIGGER);
    expect(trigger.getAttribute("aria-label")).toBe("Switch workspace");
    expect(trigger.textContent).toContain(DEFAULT_WORKSPACE_NAME);
    expect(screen.getByTestId("sidebar-workspace-trigger-chevron")).not.toBeNull();
  });

  it("routes to the active kanban workspace home when office routing is enabled", () => {
    storeState.features.office = true;
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByTestId(KANBAN_WORKSPACE_ITEM));

    expect(cookieWrites.some((c) => c.startsWith("kandev-active-workspace_8443=w1"))).toBe(true);
    // Re-selecting the workspace that is already active goes through the same
    // one selection path as any other pick; the store action ignores a
    // no-op change, so there is no reason for this branch to skip it.
    expect(storeState.setActiveWorkspace).toHaveBeenCalledWith("w1");
    expect(navigationMock.push).toHaveBeenCalledWith(KANBAN_WORKSPACE_HOME);
  });

  it("does not route when selecting the active office workspace", () => {
    storeState.features.office = true;
    storeState.workspaces.activeId = "w2";
    render(<AppSidebarWorkspacePicker />);

    fireEvent.click(screen.getByTestId(OFFICE_WORKSPACE_ITEM));

    expect(cookieWrites).toEqual([]);
    expect(storeState.setActiveWorkspace).not.toHaveBeenCalled();
    expect(navigationMock.push).not.toHaveBeenCalled();
  });

  it("calls onActionComplete when re-selecting the active workspace", () => {
    const onActionComplete = vi.fn();
    storeState.features.office = false;
    render(<AppSidebarWorkspacePicker onActionComplete={onActionComplete} />);

    fireEvent.click(screen.getByTestId(KANBAN_WORKSPACE_ITEM));

    expect(onActionComplete).toHaveBeenCalledOnce();
  });
});

function menuOpenState(): string | null {
  return screen.getByTestId("dropdown-root").getAttribute("data-open");
}

describe("AppSidebarWorkspacePicker — controlled open state", () => {
  beforeEach(resetWorkspaceSelectTest);

  afterEach(cleanupWorkspaceSelectTest);

  it("stays closed and self-managed when no open prop is passed", () => {
    render(<AppSidebarWorkspacePicker />);

    expect(menuOpenState()).toBe("false");
  });

  it("passes a controlled open prop straight through to the menu", () => {
    render(<AppSidebarWorkspacePicker open onOpenChange={vi.fn()} />);

    expect(menuOpenState()).toBe("true");
  });

  it("keeps the controlled value when the picker asks to close", () => {
    // A controlled owner that ignores the request keeps the menu open — proof
    // the component does not fall back to its internal state.
    render(<AppSidebarWorkspacePicker open onOpenChange={vi.fn()} />);

    fireEvent.click(screen.getByTestId(ALTERNATE_KANBAN_WORKSPACE_ITEM));

    expect(menuOpenState()).toBe("true");
  });

  it("reports the close request to the controlled owner on workspace select", () => {
    const onOpenChange = vi.fn();
    render(<AppSidebarWorkspacePicker open onOpenChange={onOpenChange} />);

    fireEvent.click(screen.getByTestId(ALTERNATE_KANBAN_WORKSPACE_ITEM));

    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("reports open changes while still self-managing state", () => {
    const onOpenChange = vi.fn();
    render(<AppSidebarWorkspacePicker onOpenChange={onOpenChange} />);

    fireEvent.click(screen.getByTestId(ALTERNATE_KANBAN_WORKSPACE_ITEM));

    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(menuOpenState()).toBe("false");
  });
});

describe("AppSidebarWorkspacePicker — Kanban overview admission", () => {
  beforeEach(resetWorkspaceSelectTest);
  afterEach(cleanupWorkspaceSelectTest);

  it("offers Kanban overview with two Kanban workspaces even when Integrated control is off", () => {
    render(<AppSidebarWorkspacePicker />);

    expect(screen.getByTestId(OVERVIEW_ITEM).textContent).toContain(KANBAN_OVERVIEW_LABEL);
    expect(screen.queryByTestId(INTEGRATED_CONTROL_ITEM)).toBeNull();
  });

  it.each([
    [
      "no readable Kanban workspace",
      [{ id: "w2", name: OFFICE_WORKSPACE_NAME, office_workflow_id: "wf-office" }],
    ],
    [
      "one Kanban workspace and one Office workspace",
      [
        { id: "w1", name: DEFAULT_WORKSPACE_NAME, office_workflow_id: "" },
        { id: "w2", name: OFFICE_WORKSPACE_NAME, office_workflow_id: "wf-office" },
      ],
    ],
  ])("hides Kanban overview with %s", (_label, items) => {
    storeState.workspaces.items = items;
    render(<AppSidebarWorkspacePicker />);

    expect(screen.queryByTestId(OVERVIEW_ITEM)).toBeNull();
  });

  it("offers Kanban overview and keeps Integrated control behind its own flag", () => {
    storeState.features.integratedControl = true;
    storeState.workspaces.items = [
      { id: "w1", name: DEFAULT_WORKSPACE_NAME, office_workflow_id: "" },
      { id: "w2", name: OFFICE_WORKSPACE_NAME, office_workflow_id: "wf-office" },
      { id: "w3", name: "Alternate Workspace", office_workflow_id: "" },
    ];
    render(<AppSidebarWorkspacePicker />);

    expect(screen.getByTestId(OVERVIEW_ITEM)).toBeTruthy();
    expect(screen.getByTestId(INTEGRATED_CONTROL_ITEM)).toBeTruthy();
  });

  it("keeps ordinary active-workspace behavior on a control URL when the flag is off", () => {
    navigationMock.pathname = "/control/overview";
    render(<AppSidebarWorkspacePicker />);

    expect(screen.queryByTestId(INTEGRATED_CONTROL_ITEM)).toBeNull();
    expect(screen.getByTestId(WORKSPACE_TRIGGER).textContent).toContain(DEFAULT_WORKSPACE_NAME);
    fireEvent.click(screen.getByTestId(KANBAN_WORKSPACE_ITEM));
    expect(storeState.setActiveWorkspace).not.toHaveBeenCalled();
    expect(navigationMock.push).not.toHaveBeenCalled();
  });

  it("titles the picker as Kanban overview on its deep link with Integrated control off", () => {
    navigationMock.pathname = "/control/workspace-overview";
    render(<AppSidebarWorkspacePicker />);

    expect(screen.getByTestId(WORKSPACE_TRIGGER).textContent).toContain(KANBAN_OVERVIEW_LABEL);
    fireEvent.click(screen.getByTestId(KANBAN_WORKSPACE_ITEM));
    expect(storeState.setActiveWorkspace).toHaveBeenCalledWith("w1");
    expect(navigationMock.push).toHaveBeenCalledWith(KANBAN_WORKSPACE_HOME);
  });

  it("enters opted-in control without changing the ordinary active workspace", () => {
    storeState.features.integratedControl = true;
    const onActionComplete = vi.fn();
    render(<AppSidebarWorkspacePicker onActionComplete={onActionComplete} />);

    fireEvent.click(screen.getByTestId(INTEGRATED_CONTROL_ITEM));
    expect(navigationMock.push).toHaveBeenCalledExactlyOnceWith("/control");
    expect(storeState.setActiveWorkspace).not.toHaveBeenCalled();
    expect(storeState.resetKanbanWorkspaceContext).not.toHaveBeenCalled();
    expect(storeState.workspaces.activeId).toBe("w1");
    expect(onActionComplete).toHaveBeenCalledOnce();
  });

  it("leaves control for the original active workspace when its row is selected", () => {
    storeState.features.integratedControl = true;
    navigationMock.pathname = "/control/history";
    render(<AppSidebarWorkspacePicker />);

    expect(screen.getByTestId(WORKSPACE_TRIGGER).textContent).toContain("Integrated control");
    fireEvent.click(screen.getByTestId(KANBAN_WORKSPACE_ITEM));
    expect(storeState.setActiveWorkspace).toHaveBeenCalledExactlyOnceWith("w1");
    expect(navigationMock.push).toHaveBeenCalledExactlyOnceWith(KANBAN_WORKSPACE_HOME);
  });
});
