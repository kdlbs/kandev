import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { JSX } from "react";
import type { Automation, AutomationRun } from "@/lib/types/automation";
import { defaultState } from "@/lib/state/default-state";
import { AppNavSheet } from "./app-nav-sheet";
import { AppNavSections, useAppNavDialogs } from "./app-nav-sections";

vi.mock("@/components/settings/prompt-conflict-indicator", () => ({
  PromptConflictIndicator: () => null,
}));

const mocks = vi.hoisted(() => ({
  routerPush: vi.fn(),
  openStatusDrawer: vi.fn(),
  openHealthDialog: vi.fn(),
  setTheme: vi.fn(),
}));

const automationApi = vi.hoisted(() => ({
  listAutomations: vi.fn().mockResolvedValue([]),
  listAutomationSummaries: vi.fn().mockResolvedValue([]),
}));
vi.mock("@/lib/api/domains/automation-api", () => automationApi);

let pathname = "/settings";
let inOffice = false;

let resolvedTheme: "light" | "dark" = "light";
const THEME_TOGGLE_TEST_ID = "mobile-theme-toggle-button";
const NAV_TRIGGER = "app-nav-trigger";
const ARIA_LABEL = "aria-label";
const OFFICE_WORKFLOW_ID = "office-workflow";

const state = {
  ...defaultState,
  features: { ...defaultState.features, canvases: false, coordinator: true },
  workspaces: {
    activeId: "ws-1" as string | null,
    items: [{ id: "ws-1", name: "Workspace", office_workflow_id: null as string | null }],
  },
  userSettings: { ...defaultState.userSettings },
};
const appStoreApi = {
  getState: () => ({
    ...state,
    setUserSettings: (userSettings: typeof state.userSettings) => {
      state.userSettings = userSettings;
    },
  }),
  setState: vi.fn(),
  subscribe: vi.fn(() => () => {}),
};

beforeEach(() => {
  pathname = "/settings";
  inOffice = false;
  state.userSettings = { ...defaultState.userSettings };
  state.workspaces.items[0].office_workflow_id = null;
});

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: true, isFinePointer: false }),
}));

let healthHasIssues = false;
let statusSeverity: "none" | "unstable" | "lost" = "none";
let workspaceActionsRegistrations: Array<{
  registrationId: string;
  pluginId: string;
  Component: (props: { slotProps?: unknown }) => JSX.Element;
}> = [];

vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ push: mocks.routerPush }),
  usePathname: () => pathname,
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (s: typeof state) => unknown) => selector(state),
  useAppStoreApi: () => appStoreApi,
}));

vi.mock("@/components/app-sidebar/sections/projects-section", () => ({
  ProjectsSection: () => null,
}));

vi.mock("@/hooks/use-select-workspace", () => ({ useSelectWorkspace: () => vi.fn() }));
vi.mock("@/hooks/use-quick-chat-launcher", () => ({ useQuickChatLauncher: () => vi.fn() }));
vi.mock("@/hooks/use-quick-terminal-launcher", () => ({ useQuickTerminalLauncher: () => vi.fn() }));
vi.mock("@/components/quick-chat/use-quick-chat-activity", () => ({
  useQuickChatActivity: () => ({ activity: null, label: "Quick Chat" }),
}));

vi.mock("@/hooks/use-in-office", () => ({
  useInOffice: () => inOffice,
  useOfficeModeState: () => (inOffice ? "office" : "kanban"),
}));

type NavRegistration = {
  pluginId: string;
  id: string;
  label: string;
  path: string;
  section?: string;
};

// Mutable so a specific test can inject plugin registrations (e.g. an
// `insights`-section item) without affecting the rest of the suite, which
// exercises the default no-plugins case.
let navRegistrations: NavRegistration[] = [];

vi.mock("@/lib/plugins/registry", () => ({
  usePluginRegistry: () => ({
    getNavRegistrations: () => navRegistrations,
    getSlotRegistrations: (name: string) =>
      name === "sidebar-workspace-actions" ? workspaceActionsRegistrations : [],
  }),
}));

vi.mock("@/hooks/use-nav-availability", () => ({
  useNavAvailability: () => ({
    availability: {
      github: false,
      gitlab: false,
      jira: false,
      linear: false,
    },
    hideDisabled: false,
    scopedWorkspaceId: null,
  }),
}));

vi.mock("@/components/app-status-bar/app-status-surface-provider", () => ({
  useAppStatusDrawer: () => ({
    enabled: true,
    issueSeverity: statusSeverity,
    openStatusDrawer: mocks.openStatusDrawer,
  }),
}));

vi.mock("@/components/system-metrics/status-surface-metrics", () => ({
  StatusSurfaceMetrics: ({ drawerOpen }: { drawerOpen: boolean }) => (
    <div role="region" aria-label="System metrics" data-open={drawerOpen} />
  ),
}));

vi.mock("@/hooks/use-system-health-indicator", () => ({
  useSystemHealthIndicator: () => ({
    hasIssues: healthHasIssues,
    issues: [],
    dialogOpen: false,
    openDialog: mocks.openHealthDialog,
    closeDialog: vi.fn(),
  }),
}));

vi.mock("@/components/improve-kandev-dialog", () => ({
  ImproveKandevDialog: ({ open }: { open: boolean }) => (
    <div data-testid="improve-dialog" data-open={open} />
  ),
}));

vi.mock("@/components/system-health/health-indicator", () => ({
  HealthIssuesDialog: () => <div data-testid="health-dialog" />,
}));

vi.mock("@/components/integrations/integrations-menu", () => ({
  MobileIntegrationsSection: ({
    pluginDestinations = [],
    collapsible = false,
  }: {
    collapsible?: boolean;
    pluginDestinations?: { id: string; label: string; href: string }[];
  }) => (
    <div data-testid="mobile-integrations-section" data-collapsible={String(collapsible)}>
      {pluginDestinations.map((item) => (
        <a key={item.id} href={item.href}>
          {item.label}
        </a>
      ))}
    </div>
  ),
}));

vi.mock("./mobile-coordinators-section", () => ({
  MobileCoordinatorsSection: () => <section data-testid="mobile-coordinators-section" />,
}));

vi.mock("@/components/theme/app-theme", () => ({
  useTheme: () => ({ resolvedTheme, setTheme: mocks.setTheme }),
}));

type SectionsProps = Parameters<typeof AppNavSections>[0];

function SectionsHost({
  omitSections,
  omitDestinations,
  phoneNavigation,
}: {
  phoneNavigation?: boolean;
  omitSections?: SectionsProps["omitSections"];
  omitDestinations?: SectionsProps["omitDestinations"];
}) {
  const controls = useAppNavDialogs(() => {});
  return (
    <>
      <AppNavSections
        onNavigate={() => {}}
        omitSections={omitSections}
        omitDestinations={omitDestinations}
        controls={controls}
        phoneNavigation={phoneNavigation}
      />
      {controls.dialogs}
    </>
  );
}

function verifyMenuOrder() {
  render(<AppNavSheet pageNav={<span data-testid="page-nav" />} />);
  fireEvent.click(screen.getByTestId(NAV_TRIGGER));
  const precedes = (first: Element, second: Element) =>
    Boolean(first.compareDocumentPosition(second) & Node.DOCUMENT_POSITION_FOLLOWING);
  expect(
    precedes(
      screen.getByRole("link", { name: "Home" }),
      screen.getByTestId("mobile-quick-chat-button"),
    ),
  ).toBe(true);
  expect(
    precedes(screen.getByTestId("mobile-quick-terminal-button"), screen.getByTestId("page-nav")),
  ).toBe(true);
  expect(
    precedes(
      screen.getByRole("link", { name: "Settings" }),
      screen.getByRole("link", { name: "Stats" }),
    ),
  ).toBe(true);
}

function resetAppNavMocks() {
  healthHasIssues = false;
  resolvedTheme = "light";
  navRegistrations = [];
  workspaceActionsRegistrations = [];
  vi.clearAllMocks();
}

describe("AppNavSheet", () => {
  beforeEach(resetAppNavMocks);
  afterEach(cleanup);

  // @covers AC-UI-MOBILE-MENU-007.1 AC-UI-MOBILE-MENU-007.2
  it("puts quick actions before local navigation and Settings before Stats", () => {
    verifyMenuOrder();
  });

  it("offers task views for Kanban, not Office workspaces", () => {
    const host = render(<SectionsHost />);
    expect(screen.getByRole("button", { name: "Task views" })).not.toBeNull();
    state.workspaces.items[0].office_workflow_id = OFFICE_WORKFLOW_ID;
    host.rerender(<SectionsHost />);
    expect(screen.queryByRole("button", { name: "Task views" })).toBeNull();
  });
});

describe("AppNavSheet navigation", () => {
  beforeEach(resetAppNavMocks);
  afterEach(cleanup);

  it("opens from the trigger and offers the manifest destinations plus pageNav", () => {
    render(<AppNavSheet pageNav={<span data-testid="page-nav" />} />);

    fireEvent.click(screen.getByTestId(NAV_TRIGGER));

    const sheet = screen.getByTestId("app-nav-sheet");
    expect(sheet).not.toBeNull();
    expect(screen.getByTestId("page-nav")).not.toBeNull();
    for (const label of ["Home", "Stats", "Settings"]) {
      expect(screen.getByRole("link", { name: label })).not.toBeNull();
    }
    // Global layout destinations have a stable position before local navigation.
    expect(
      screen
        .getByTestId("mobile-sidebar-layout-navigation")
        .compareDocumentPosition(screen.getByTestId("page-nav")) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  // @covers AC-UI-MOBILE-MENU-001.1, AC-UI-MOBILE-MENU-001.5
  it("opens phone navigation in a bottom drawer", () => {
    render(<AppNavSheet />);
    fireEvent.click(screen.getByTestId(NAV_TRIGGER));
    expect(screen.getByTestId("app-nav-sheet").getAttribute("data-vaul-drawer-direction")).toBe(
      "bottom",
    );
  });

  it("gives the fixed workspace picker top spacing above the navigation scroller", () => {
    render(<AppNavSheet />);
    fireEvent.click(screen.getByTestId(NAV_TRIGGER));
    const workspaceHeader = screen.getByTestId("mobile-navigation-workspace-section");
    expect(workspaceHeader.classList.contains("items-center")).toBe(true);
    expect(workspaceHeader.compareDocumentPosition(screen.getByRole("navigation"))).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    const customize = screen.getByRole("button", { name: "Customize sidebar" });
    expect(workspaceHeader.contains(customize)).toBe(true);
    expect(screen.getByRole("button", { name: "Close" })).toBeTruthy();
  });

  // @covers AC-UI-MOBILE-MENU-001.2
  it("identifies the active destination", () => {
    render(<AppNavSheet />);
    fireEvent.click(screen.getByTestId(NAV_TRIGGER));
    expect(screen.getByRole("link", { name: "Settings" }).getAttribute("aria-current")).toBe(
      "page",
    );
    expect(screen.queryByRole("link", { name: "Tasks" })).toBeNull();
  });

  it.each(["/", "/tasks", "/threads"])("marks Home current for %s", (path) => {
    pathname = path;
    render(<AppNavSheet />);
    fireEvent.click(screen.getByTestId(NAV_TRIGGER));
    expect(screen.getByRole("link", { name: "Home" }).getAttribute("aria-current")).toBe("page");
  });

  it("does not offer Kanban destinations from an Office workspace on a shared page", () => {
    inOffice = true;
    state.workspaces.items[0].office_workflow_id = OFFICE_WORKFLOW_ID;
    render(<AppNavSheet />);
    fireEvent.click(screen.getByTestId(NAV_TRIGGER));
    expect(screen.queryByRole("link", { name: "Tasks" })).toBeNull();
    expect(screen.queryByRole("link", { name: "Threads" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Task views" })).toBeNull();
  });

  // @covers AC-UI-TASK-LISTING-DISPLAY-PREFERENCES-003.4
  it.each([
    ["task_overview", "/?home=overview&workspaceId=ws-1"],
    ["threads", "/threads?workspace=ws-1"],
  ] as const)("routes the Home row through the manifest href for %s", (startupPage, href) => {
    state.userSettings.startupPage = startupPage;
    render(<AppNavSheet />);

    fireEvent.click(screen.getByTestId(NAV_TRIGGER));

    expect(screen.getByRole("link", { name: "Home" }).getAttribute("href")).toBe(href);
  });
});

describe("AppNavSheet workspace actions", () => {
  beforeEach(resetAppNavMocks);
  afterEach(cleanup);

  it("exposes workspace actions through the shared phone navigation sheet", () => {
    let captured: unknown;
    workspaceActionsRegistrations = [
      {
        registrationId: "workspace-action",
        pluginId: "plugin-1",
        Component: ({ slotProps }) => {
          captured = slotProps;
          return <button type="button" data-testid="mobile-workspace-action" />;
        },
      },
    ];

    render(<AppNavSheet />);
    fireEvent.click(screen.getByTestId(NAV_TRIGGER));

    expect(screen.getByTestId("mobile-workspace-action")).not.toBeNull();
    expect(
      screen
        .getByRole("region", { name: "Plugins" })
        .contains(screen.getByTestId("mobile-workspace-action")),
    ).toBe(true);
    expect(captured).toEqual({
      workspaceId: "ws-1",
      workspaceLabel: "Workspace",
      presentation: "mobile",
    });
  });
});

describe("AppNavSheet coordinators", () => {
  afterEach(() => cleanup());

  // @covers AC-COORDINATOR-NEEDS-YOU-006.1
  it("offers the Coordinators section above Automations on the default phone layout", () => {
    render(<AppNavSheet />);
    fireEvent.click(screen.getByTestId(NAV_TRIGGER));

    const coordinators = screen.getByTestId("mobile-coordinators-section");
    const automations = screen.getByTestId("mobile-automations-section");
    expect(
      Boolean(coordinators.compareDocumentPosition(automations) & Node.DOCUMENT_POSITION_FOLLOWING),
    ).toBe(true);
  });
});

describe("AppNavSheet metrics", () => {
  beforeEach(resetAppNavMocks);
  afterEach(cleanup);

  it.each([false, true])("respects app status bar enabled = %s", (enabled) => {
    state.userSettings.appStatusBarEnabled = enabled;
    render(<AppNavSheet />);
    fireEvent.click(screen.getByTestId(NAV_TRIGGER));

    expect(screen.queryAllByRole("region", { name: "System metrics" })).toHaveLength(
      enabled ? 0 : 1,
    );
    if (!enabled) {
      expect(screen.getByRole("region", { name: "System metrics" }).getAttribute("data-open")).toBe(
        "true",
      );
    }
  });
});

describe("AppNavSheet plugin actions", () => {
  beforeEach(resetAppNavMocks);
  afterEach(cleanup);

  it("places page-scoped actions in the shared Plugins section", () => {
    render(
      <AppNavSheet
        pluginActions={<button data-testid="session-plugin-action">Session action</button>}
      />,
    );
    fireEvent.click(screen.getByTestId(NAV_TRIGGER));

    const section = screen.getByRole("region", { name: "Plugins" });
    expect(section.contains(screen.getByTestId("session-plugin-action"))).toBe(true);
    expect(screen.getAllByText("Plugins")).toHaveLength(1);
  });
});

describe("AppNavSections", () => {
  beforeEach(() => {
    healthHasIssues = false;
    statusSeverity = "none";
    navRegistrations = [];
    workspaceActionsRegistrations = [];
    vi.clearAllMocks();
  });
  afterEach(cleanup);

  // Office renders its own Tasks row (pointing inside Office) above these
  // sections, so the manifest's kanban-bound Tasks has to go without taking
  // Home — the only other primary destination — with it.
  it("drops a single named destination and keeps the rest of its section", () => {
    render(<SectionsHost omitDestinations={["tasks"]} />);

    expect(screen.queryByRole("link", { name: "Tasks" })).toBeNull();
    expect(screen.getByRole("link", { name: "Home" })).not.toBeNull();
    expect(screen.getByTestId("mobile-sidebar-layout-navigation")).not.toBeNull();
  });

  it.each([
    ["unstable", "Connection unstable. Reconnecting to Kandev."],
    ["lost", "Connection lost for at least 10 seconds. Live updates may be stale."],
  ] as const)("keeps Status in the button's accessible name while %s", (severity, description) => {
    statusSeverity = severity;
    render(<SectionsHost />);

    // A bare aria-label of the connection sentence would replace the visible
    // "Status" and break label-in-name for voice control.
    const status = screen.getByTestId("mobile-home-status-button");
    const name = status.getAttribute(ARIA_LABEL) ?? "";
    expect(name).toContain("Status");
    expect(name).toContain(description);
    expect(screen.getByRole("button", { name: /Status/ })).toBe(status);
  });

  it("leaves the Status button's name as the visible text while healthy", () => {
    render(<SectionsHost />);

    const status = screen.getByTestId("mobile-home-status-button");
    expect(status.getAttribute(ARIA_LABEL)).toBeNull();
    expect(status.textContent).toContain("Status");
  });

  it("drops primary layout entries when the caller omits the primary section", () => {
    render(<SectionsHost omitSections={["primary"]} />);

    expect(screen.queryByRole("link", { name: "Home" })).toBeNull();
    expect(screen.queryByTestId("mobile-new-task-button")).toBeNull();
    // The utility tail stays.
    expect(screen.getByTestId("mobile-improve-kandev-button")).not.toBeNull();
  });

  it("omits regular-workspace integrations from an Office layout", () => {
    inOffice = true;
    state.workspaces.items[0].office_workflow_id = OFFICE_WORKFLOW_ID;

    render(<SectionsHost />);

    expect(screen.queryByTestId("mobile-integrations-section")).toBeNull();
    expect(screen.queryByRole("link", { name: "Integrations" })).toBeNull();
  });

  it("hides the health row while the system is healthy", () => {
    render(<SectionsHost />);

    expect(screen.queryByTestId("app-nav-health-button")).toBeNull();
  });

  it("shows the health row when issues exist", () => {
    healthHasIssues = true;
    render(<SectionsHost />);

    expect(screen.getByTestId("app-nav-health-button")).not.toBeNull();
  });

  it("renders sidebar-footer plugin destinations in the layout before Utilities", () => {
    navRegistrations = [
      {
        pluginId: "acme",
        id: "board",
        label: "Acme Board",
        path: "/plugins/acme",
        section: "sidebar-footer",
      },
    ];

    render(<SectionsHost />);

    const links = screen.getAllByRole("link").map((link) => link.textContent);
    const stats = links.indexOf("Stats");
    const settings = links.indexOf("Settings");
    const plugin = links.indexOf("Acme Board");

    expect(plugin).toBeGreaterThanOrEqual(0);
    expect(stats).toBeGreaterThan(plugin);
    expect(settings).toBeGreaterThan(stats);
    const pluginRows = screen.getAllByRole("link", { name: /^Acme Board$/ });
    expect(pluginRows).toHaveLength(1);
    expect(
      pluginRows[0].closest('[data-testid="mobile-sidebar-layout-navigation"]'),
    ).not.toBeNull();
  });

  // Sidebar-footer plugin destinations stay direct rows on phones, unlike the
  // desktop footer's Utilities menu; every entry stays visible without overflow.
  it("renders every plugin sidebar-footer item as a row, uncapped, with no overflow menu", () => {
    navRegistrations = Array.from({ length: 8 }, (_, i) => ({
      pluginId: "acme",
      id: `board-${i}`,
      label: `Acme Board ${i}`,
      path: `/plugins/acme-${i}`,
      section: "sidebar-footer",
    }));

    render(<SectionsHost />);

    for (let i = 0; i < 8; i++) {
      const pluginRows = screen.getAllByRole("link", {
        name: new RegExp(`^Acme Board ${i}$`),
      });
      expect(pluginRows).toHaveLength(1);
      expect(
        pluginRows[0].closest('[data-testid="mobile-sidebar-layout-navigation"]'),
      ).not.toBeNull();
    }
    expect(screen.queryByTestId("sidebar-footer-more-button")).toBeNull();
  });
});

describe("AppNavSections theme toggle", () => {
  beforeEach(() => {
    healthHasIssues = false;
    resolvedTheme = "light";
    navRegistrations = [];
    workspaceActionsRegistrations = [];
    vi.clearAllMocks();
  });
  afterEach(cleanup);

  // #2514 shipped this on the kanban drawer's own utility rows. That surface
  // draws the shared block now, so the row has to live here or the feature
  // disappears from every mobile menu.
  it("switches to dark from a light theme", () => {
    render(<SectionsHost />);

    const toggle = screen.getByTestId(THEME_TOGGLE_TEST_ID);
    expect(toggle.getAttribute(ARIA_LABEL)).toBe("Switch to Dark Mode");
    expect(toggle.getAttribute("aria-pressed")).toBe("false");

    fireEvent.click(toggle);
    expect(mocks.setTheme).toHaveBeenCalledWith("dark");
  });

  it("switches back to light from a dark theme", () => {
    resolvedTheme = "dark";
    render(<SectionsHost />);

    const toggle = screen.getByTestId(THEME_TOGGLE_TEST_ID);
    expect(toggle.getAttribute(ARIA_LABEL)).toBe("Switch to Light Mode");
    expect(toggle.getAttribute("aria-pressed")).toBe("true");

    fireEvent.click(toggle);
    expect(mocks.setTheme).toHaveBeenCalledWith("light");
  });
});

vi.mock("@/components/navigation/mobile-task-search-action", () => ({
  MobileTaskSearchAction: () => null,
}));

describe("integration plugin grouping", () => {
  afterEach(cleanup);
  it.each([true, false])(
    "limits the collapsed disclosure to phoneNavigation=%s",
    (phoneNavigation) => {
      render(<SectionsHost phoneNavigation={phoneNavigation} />);
      expect(
        screen.getByTestId("mobile-integrations-section").getAttribute("data-collapsible"),
      ).toBe(String(phoneNavigation));
    },
  );
  // @covers AC-UI-SIDEBAR-CUSTOMIZATION-001.10
  it.each([false, true])("places an original integration plugin once with Office=%s", (office) => {
    inOffice = office;
    state.workspaces.items[0].office_workflow_id = office ? OFFICE_WORKFLOW_ID : null;
    navRegistrations = [
      {
        pluginId: "youtrack",
        id: "issues",
        label: "YouTrack",
        path: "/youtrack",
        section: "integrations",
      },
    ];
    render(<SectionsHost />);
    const links = screen.getAllByRole("link", { name: "YouTrack" });
    expect(links).toHaveLength(1);
    if (office) {
      expect(screen.queryByTestId("mobile-integrations-section")).toBeNull();
    } else {
      expect(links[0].closest('[data-testid="mobile-integrations-section"]')).not.toBeNull();
    }
  });
});

// @covers AC-OFFICE-AUTOMATION-RUNS-001.22
describe("saved-layout automation outcomes", () => {
  afterEach(() => {
    cleanup();
    automationApi.listAutomations.mockReset().mockResolvedValue([]);
    automationApi.listAutomationSummaries.mockReset().mockResolvedValue([]);
  });
  it("saved-layout automation row exposes latest failure through the real activity projection", async () => {
    automationApi.listAutomations.mockResolvedValue([
      {
        id: "failed-automation",
        workspace_id: "ws-1",
        name: "Nightly audit",
        enabled: true,
        max_concurrent_runs: 1,
        triggers: [],
        description: "",
        workflow_id: "",
        workflow_step_id: "",
        agent_profile_id: "",
        executor_profile_id: "",
        repository_ids: [],
        prompt: "",
        task_title_template: "",
        last_triggered_at: null,
        created_at: "2026-11-05T10:00:00Z",
        updated_at: "2026-11-05T10:00:00Z",
      } satisfies Automation,
    ]);
    automationApi.listAutomationSummaries.mockResolvedValue([
      {
        automation_id: "failed-automation",
        open_runs: 0,
        last_run: {
          id: "failed-run",
          automation_id: "failed-automation",
          trigger_id: "",
          trigger_type: "manual",
          task_id: "",
          status: "failed",
          dedup_key: "",
          trigger_data: {},
          error_message: "",
          created_at: "2026-11-05T10:00:00Z",
        } satisfies AutomationRun,
      },
    ]);
    render(<AppNavSheet />);
    fireEvent.click(screen.getByTestId(NAV_TRIGGER));
    fireEvent.click(screen.getByRole("button", { name: "Automations" }));
    const row = await screen.findByRole("link", { name: "Nightly audit" });
    await waitFor(() => expect(row.textContent).toContain("Failed"));
    expect(row.querySelector(".bg-red-500")).not.toBeNull();
    const description = document.getElementById(row.getAttribute("aria-describedby")!);
    expect(description?.textContent).toContain("Failed");
    expect(description?.textContent).not.toContain("Idle");
    expect(row.closest('[data-testid="mobile-sidebar-layout-navigation"]')).not.toBeNull();
    expect(row.getAttribute("href")).toBe("/automations/failed-automation");
    fireEvent.click(row);
    await waitFor(() =>
      expect(screen.getByTestId(NAV_TRIGGER).getAttribute("aria-expanded")).toBe("false"),
    );
  });
});
