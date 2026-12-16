import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  openProject: vi.fn().mockResolvedValue({}),
  mode: "kanban" as "kanban" | "office" | "unknown",
  isMobile: false,
  projectsEnabled: true,
  activeProjects: [] as Array<Record<string, unknown>>,
  archivedProjects: [] as Array<Record<string, unknown>>,
  projectListReads: [] as Array<{ archived: boolean; enabled: boolean | undefined }>,
  projectsLoaded: true,
  projectsLoading: false,
  officeProjects: [] as Array<Record<string, unknown>>,
}));

const state = {
  workspaces: { activeId: "ws-1" },
  office: { projectsByWorkspaceId: { "ws-1": mocks.officeProjects } },
  appSidebar: { sectionExpanded: {} },
  toggleAppSidebarSection: vi.fn(),
  setAppSidebarCollapsed: vi.fn(),
};

vi.mock("@/lib/api/domains/agent-projects-api", () => ({ openAgentProject: mocks.openProject }));
vi.mock("@/lib/routing/client-router", () => ({ useRouter: () => mocks }));
vi.mock("@/hooks/use-in-office", () => ({
  useInOffice: () => true,
  useOfficeModeState: () => mocks.mode,
}));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: mocks.isMobile }),
}));
vi.mock("@/hooks/domains/features/use-feature", () => ({
  useFeature: () => mocks.projectsEnabled,
}));
vi.mock("@/hooks/domains/settings/use-settings-data", () => ({ useSettingsData: vi.fn() }));
vi.mock("@/hooks/domains/agent-projects/use-agent-projects", () => ({
  useAgentProjects: (_workspaceId: string, archived: boolean, enabled?: boolean) => {
    mocks.projectListReads.push({ archived, enabled });
    return {
      projects: archived ? mocks.archivedProjects : mocks.activeProjects,
      loaded: mocks.projectsLoaded,
      loading: mocks.projectsLoading,
      error: null,
      refresh: vi.fn(),
    };
  },
  useAgentProjectMutations: () => ({ restore: vi.fn() }),
  projectWorkers: (project: {
    tasks: Array<{ id: string; parent_id?: string }>;
    main_task_id: string;
  }) => project.tasks.filter((task) => task.parent_id === project.main_task_id),
}));
vi.mock("@/components/agent-projects/agent-project-form-dialog", () => ({
  AgentProjectFormDialog: () => null,
}));
vi.mock("@/components/agent-projects/agent-project-action-dialog", () => ({
  AgentProjectActionDialog: () => null,
}));
vi.mock("@/components/agent-projects/agent-project-dialog-provider", () => ({
  useAgentProjectDialogs: () => ({
    openCreate: vi.fn(),
    editProject: vi.fn(),
    openAction: vi.fn(),
  }),
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (snapshot: typeof state) => unknown) => selector(state),
}));
vi.mock("@/components/app-sidebar/app-sidebar-section", () => ({
  AppSidebarSection: ({
    label,
    headerAction,
    children,
    defaultExpanded,
    headerActionVisibility,
  }: React.PropsWithChildren<{
    label: string;
    headerAction?: React.ReactNode;
    defaultExpanded?: boolean;
    headerActionVisibility?: string;
  }>) => (
    <section
      data-testid="projects-section"
      data-default-expanded={String(defaultExpanded)}
      data-header-action-visibility={headerActionVisibility}
    >
      <h2>{label}</h2>
      {headerAction}
      {children}
    </section>
  ),
}));
vi.mock("@kandev/ui/tooltip", () => ({
  Tooltip: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  TooltipContent: ({ children }: { children: React.ReactNode }) => <span>{children}</span>,
  TooltipTrigger: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

import { ProjectsSection } from "./projects-section";

const project = (
  id: string,
  tasks: Array<Record<string, unknown>> = [
    { id: "main-" + id, title: id, state: "IN_PROGRESS", updated_at: "" },
  ],
) =>
  ({
    id,
    name: id,
    workspace_id: "ws-1",
    main_task_id: "main-" + id,
    tasks,
    repository_ids: [],
    revision: 1,
  }) as never;

describe("ProjectsSection", () => {
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
    mocks.mode = "kanban";
    mocks.isMobile = false;
    mocks.projectsEnabled = true;
    mocks.activeProjects = [];
    mocks.archivedProjects = [];
    mocks.projectListReads = [];
    mocks.projectsLoaded = true;
    mocks.projectsLoading = false;
    mocks.officeProjects = [];
  });

  it("opens a coordinator and expands only direct worker rows", () => {
    mocks.activeProjects = [
      project("release", [
        { id: "main-release", title: "Release", state: "IN_PROGRESS", updated_at: "" },
        {
          id: "worker-1",
          title: "Update adapters",
          parent_id: "main-release",
          state: "COMPLETED",
          updated_at: "",
        },
      ]),
    ];

    render(<ProjectsSection collapsed={false} />);
    expect(screen.getByTestId("projects-section").getAttribute("data-default-expanded")).toBe(
      "true",
    );
    expect(screen.getByTestId("agent-project-expand-release").getAttribute("aria-expanded")).toBe(
      "false",
    );
    expect(screen.queryByTestId("agent-project-worker-worker-1")).toBeNull();
    fireEvent.click(screen.getByTestId("agent-project-open-release"));
    expect(mocks.push).toHaveBeenCalledWith("/t/main-release");
    expect(mocks.openProject).toHaveBeenCalledWith("ws-1", "release");
    fireEvent.click(screen.getByTestId("agent-project-expand-release"));
    expect(screen.getByTestId("agent-project-worker-worker-1")).toBeTruthy();
    fireEvent.click(screen.getByTestId("agent-project-worker-worker-1"));
    expect(mocks.push).toHaveBeenCalledWith("/t/worker-1");
  });

  it("does not render a worker disclosure for a project with no workers", () => {
    mocks.activeProjects = [project("empty")];
    render(<ProjectsSection collapsed={false} />);

    expect(screen.queryByTestId("agent-project-expand-empty")).toBeNull();
    expect(screen.getByTestId("agent-project-open-empty")).toBeTruthy();
  });

  it("starts empty and loading Projects closed while keeping create available", () => {
    mocks.projectsLoaded = false;
    mocks.projectsLoading = true;
    mocks.archivedProjects = [project("archived")];

    render(<ProjectsSection collapsed={false} />);

    expect(screen.getByTestId("projects-section").getAttribute("data-default-expanded")).toBe(
      "false",
    );
    expect(
      screen.getByTestId("projects-section").getAttribute("data-header-action-visibility"),
    ).toBe("always");
    expect(screen.getByTestId("agent-project-create-open")).toBeTruthy();
    expect(screen.queryByTestId("agent-project-archived-toggle")).toBeNull();
    expect(screen.queryByTestId("agent-project-row-archived")).toBeNull();
    expect(mocks.projectListReads).toEqual([{ archived: false, enabled: true }]);
  });

  it("keeps Office projects in the same section without mixing Agent Projects", () => {
    mocks.mode = "office";
    mocks.activeProjects = [project("agent-project")];
    mocks.officeProjects = [
      { id: "office-project", name: "Office Project", status: "active", taskCounts: { total: 2 } },
    ];
    state.office.projectsByWorkspaceId["ws-1"] = mocks.officeProjects as never;

    render(<ProjectsSection collapsed={false} />);

    expect(screen.getByText("Office Project")).toBeTruthy();
    expect(screen.queryByTestId("agent-project-open-agent-project")).toBeNull();
    expect(screen.getByRole("button", { name: "Add project" })).toBeTruthy();
    fireEvent.click(screen.getByText("Office Project"));
    expect(mocks.push).toHaveBeenCalledWith("/office/projects/office-project");
  });

  it("hides the Agent Projects section when its release flag is off", () => {
    mocks.projectsEnabled = false;
    render(<ProjectsSection collapsed={false} />);
    expect(screen.queryByText("Projects")).toBeNull();
  });

  it("keeps the mobile project create target at least 44px square", () => {
    mocks.isMobile = true;
    render(<ProjectsSection collapsed={false} />);

    const button = screen.getByTestId("agent-project-create-open");
    expect(button.className).toContain("h-11");
    expect(button.className).toContain("w-11");
  });

  it("uses a 24px desktop project create action", () => {
    render(<ProjectsSection collapsed={false} />);

    const button = screen.getByTestId("agent-project-create-open");
    expect(button.className).toContain("h-6");
    expect(button.className).toContain("w-6");
  });
});
