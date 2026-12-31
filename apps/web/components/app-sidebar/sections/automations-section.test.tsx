import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Automation, AutomationRun, AutomationSummary } from "@/lib/types/automation";
import { AutomationsSection } from "./automations-section";

const WORKSPACE_ID = "workspace-1";
const AUTOMATION_ID = "automation-1";
const AUTOMATIONS_SECTION = "automations";
const OPEN_AUTOMATIONS = "Open automations";
const NEW_AUTOMATION = "New Automation";
const NEW_AUTOMATION_LINK = "sidebar-new-automation";
const NEW_AUTOMATION_HREF = `/settings/workspaces/${WORKSPACE_ID}/automations/new`;
const COLLAPSED_SUMMARY = "sidebar-section-collapsed-summary";

const mocks = vi.hoisted(() => ({
  listAutomations: vi.fn(),
  listAutomationSummaries: vi.fn(),
  activeWorkspaceId: { current: "workspace-1" as string | undefined },
  sectionExpanded: { current: {} as Record<string, boolean> },
  toggleSection: vi.fn(),
  setCollapsed: vi.fn(),
}));

type MockState = {
  workspaces: { activeId: string | undefined };
  appSidebar: { sectionExpanded: Record<string, boolean> };
  toggleAppSidebarSection: typeof mocks.toggleSection;
  setAppSidebarCollapsed: typeof mocks.setCollapsed;
};

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: MockState) => unknown) =>
    selector({
      workspaces: { activeId: mocks.activeWorkspaceId.current },
      appSidebar: { sectionExpanded: mocks.sectionExpanded.current },
      toggleAppSidebarSection: mocks.toggleSection,
      setAppSidebarCollapsed: mocks.setCollapsed,
    }),
}));

vi.mock("@/lib/api/domains/automation-api", () => ({
  listAutomations: mocks.listAutomations,
  listAutomationSummaries: mocks.listAutomationSummaries,
}));

vi.mock("@/lib/routing/client-router", () => ({
  usePathname: () => `/automations/${AUTOMATION_ID}`,
  useRouter: () => ({ push: vi.fn() }),
}));

function mkAutomation(overrides: Partial<Automation> = {}): Automation {
  return {
    id: AUTOMATION_ID,
    workspace_id: WORKSPACE_ID,
    name: "Nightly drift",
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
    ...overrides,
  };
}

function mkRun(overrides: Partial<AutomationRun> = {}): AutomationRun {
  return {
    id: "run-failed",
    automation_id: AUTOMATION_ID,
    trigger_id: "",
    trigger_type: "manual",
    task_id: "",
    status: "failed",
    dedup_key: "",
    trigger_data: {},
    error_message: "",
    created_at: new Date().toISOString(),
    ...overrides,
  };
}

type RenderSectionOptions = {
  collapsed?: boolean;
  automations?: Automation[];
  summaries?: AutomationSummary[];
  summariesLoading?: boolean;
  summariesError?: string | null;
};

function renderSection({
  collapsed = false,
  automations = [mkAutomation()],
  summaries = [],
  summariesLoading,
  summariesError,
}: RenderSectionOptions = {}) {
  return render(
    <TooltipProvider>
      <AutomationsSection
        collapsed={collapsed}
        automations={automations}
        summaries={summaries}
        summariesLoading={summariesLoading}
        summariesError={summariesError}
      />
    </TooltipProvider>,
  );
}

function renderOpenSection(options: Omit<RenderSectionOptions, "collapsed"> = {}) {
  mocks.sectionExpanded.current = { [AUTOMATIONS_SECTION]: true };
  return renderSection(options);
}

beforeEach(() => {
  mocks.activeWorkspaceId.current = WORKSPACE_ID;
  mocks.sectionExpanded.current = {};
  mocks.listAutomations.mockReset();
  mocks.listAutomationSummaries.mockReset();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe("AutomationsSection", () => {
  it("lists the supplied workspace automations, each linking to its own history", async () => {
    renderOpenSection();

    const row = await screen.findByTestId(`sidebar-automation-${AUTOMATION_ID}`);
    expect(row.getAttribute("href")).toBe(`/automations/${AUTOMATION_ID}`);
    expect(row.textContent).toContain("Nightly drift");
    expect(mocks.listAutomations).not.toHaveBeenCalled();
    expect(mocks.listAutomationSummaries).not.toHaveBeenCalled();
  });

  it("starts folded — automations run whether or not anyone is watching them", () => {
    renderSection();

    expect(screen.getByText("Automations")).toBeTruthy();
    expect(screen.queryByTestId(`sidebar-automation-${AUTOMATION_ID}`)).toBeNull();
    expect(screen.queryByRole("link", { name: OPEN_AUTOMATIONS })).toBeNull();
  });

  it("says how many it is hiding while folded, so it does not read as empty", () => {
    renderSection({
      automations: [mkAutomation(), mkAutomation({ id: "automation-2", name: "Dependency audit" })],
    });

    expect(screen.getByTestId(COLLAPSED_SUMMARY).textContent).toBe("2");
  });

  it("drops the count once the section is open, where the rows speak for themselves", async () => {
    renderOpenSection();

    await screen.findByTestId(`sidebar-automation-${AUTOMATION_ID}`);
    expect(screen.queryByTestId(COLLAPSED_SUMMARY)).toBeNull();
  });

  it("shows when each automation last ran, in the runs rail's own phrasing", async () => {
    renderOpenSection({
      summaries: [
        {
          automation_id: AUTOMATION_ID,
          open_runs: 0,
          last_run: mkRun({
            id: "run-1",
            status: "succeeded",
            created_at: new Date(Date.now() - 2 * 60_000).toISOString(),
          }),
        },
      ],
    });

    const age = await screen.findByTestId(`sidebar-automation-last-run-${AUTOMATION_ID}`);
    expect(age.textContent).toBe("2m ago");
  });

  it("says nothing about a last run for an automation that has never run", async () => {
    renderOpenSection();

    await screen.findByTestId(`sidebar-automation-${AUTOMATION_ID}`);
    expect(screen.queryByTestId(`sidebar-automation-last-run-${AUTOMATION_ID}`)).toBeNull();
  });

  it("marks the automation currently being read", async () => {
    renderOpenSection();

    const row = await screen.findByTestId(`sidebar-automation-${AUTOMATION_ID}`);
    expect(row.className).toContain("before:bg-primary");
  });

  it("shows health from the same derivation the runs list uses", async () => {
    renderOpenSection({
      summaries: [{ automation_id: AUTOMATION_ID, open_runs: 1 }],
    });

    await waitFor(() => expect(screen.getByText("Running.")).toBeTruthy());
  });

  it("reads a disabled automation as paused, not idle", async () => {
    renderOpenSection({ automations: [mkAutomation({ enabled: false })] });

    await waitFor(() => expect(screen.getByText("Paused.")).toBeTruthy());
  });

  it("offers creation alongside open automations when the workspace has none", async () => {
    renderOpenSection({ automations: [] });

    const create = await screen.findByTestId(NEW_AUTOMATION_LINK);
    expect(create.getAttribute("href")).toBe(NEW_AUTOMATION_HREF);
    expect(create.textContent).toBe(NEW_AUTOMATION);
    expect(screen.getByRole("link", { name: OPEN_AUTOMATIONS }).getAttribute("href")).toBe(
      "/automations",
    );
  });

  it("does not issue its own reads while collapsed to the rail", () => {
    renderSection({ collapsed: true });

    expect(screen.getByLabelText("Automations")).toBeTruthy();
    expect(mocks.listAutomations).not.toHaveBeenCalled();
    expect(mocks.listAutomationSummaries).not.toHaveBeenCalled();
  });

  it("does not issue reads when supplied rows update", async () => {
    const view = renderOpenSection({ automations: [] });
    await screen.findByTestId(NEW_AUTOMATION_LINK);

    view.rerender(
      <TooltipProvider>
        <AutomationsSection collapsed={false} automations={[mkAutomation()]} summaries={[]} />
      </TooltipProvider>,
    );

    expect(screen.getByTestId(`sidebar-automation-${AUTOMATION_ID}`)).toBeTruthy();
    expect(mocks.listAutomations).not.toHaveBeenCalled();
    expect(mocks.listAutomationSummaries).not.toHaveBeenCalled();
  });
});

describe("AutomationsSection creation links", () => {
  it("follows the active workspace", async () => {
    mocks.activeWorkspaceId.current = "workspace-other";

    renderOpenSection();

    const create = await screen.findByRole("link", { name: NEW_AUTOMATION });
    expect(create.getAttribute("href")).toBe(
      "/settings/workspaces/workspace-other/automations/new",
    );
    expect(mocks.listAutomations).not.toHaveBeenCalled();
  });

  it("omits creation when no workspace is resolved", async () => {
    mocks.activeWorkspaceId.current = undefined;

    renderOpenSection();

    await screen.findByRole("link", { name: OPEN_AUTOMATIONS });
    expect(screen.queryByRole("link", { name: NEW_AUTOMATION })).toBeNull();
  });

  it("keeps one create link as definitions change", async () => {
    const view = renderOpenSection({ automations: [] });
    const createLink = () => {
      const links = screen.getAllByRole("link", { name: NEW_AUTOMATION });
      expect(links).toHaveLength(1);
      expect(links[0].getAttribute("href")).toBe(NEW_AUTOMATION_HREF);
      return links[0];
    };
    const first = createLink();
    const open = screen.getByRole("link", { name: OPEN_AUTOMATIONS });
    expect(open.compareDocumentPosition(first) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

    const rerender = (automations: Automation[]) =>
      view.rerender(
        <TooltipProvider>
          <AutomationsSection collapsed={false} automations={automations} summaries={[]} />
        </TooltipProvider>,
      );

    rerender([mkAutomation()]);
    createLink();
    expect(screen.getByTestId(`sidebar-automation-${AUTOMATION_ID}`)).toBeTruthy();

    rerender([mkAutomation(), mkAutomation({ id: "automation-2", name: "Second" })]);
    createLink();

    rerender([]);
    createLink();
    expect(screen.getByRole("link", { name: OPEN_AUTOMATIONS })).toBeTruthy();
  });
});

it("places the labelled cross-automation destination after the expanded rows", async () => {
  renderOpenSection();

  const row = await screen.findByTestId(`sidebar-automation-${AUTOMATION_ID}`);
  const shortcut = screen.getByRole("link", { name: OPEN_AUTOMATIONS });
  expect(shortcut.getAttribute("href")).toBe("/automations");
  expect(shortcut.textContent).toBe(OPEN_AUTOMATIONS);
  expect(shortcut.closest("#sidebar-section-automations")).toBe(
    row.closest("#sidebar-section-automations"),
  );
  expect(row.compareDocumentPosition(shortcut) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

describe("AutomationsSection live running state", () => {
  it("swaps the indicator when supplied summaries change", async () => {
    const view = renderOpenSection({
      summaries: [{ automation_id: AUTOMATION_ID, open_runs: 0 }],
    });
    await screen.findByTestId(`sidebar-automation-${AUTOMATION_ID}`);

    view.rerender(
      <TooltipProvider>
        <AutomationsSection
          collapsed={false}
          automations={[mkAutomation()]}
          summaries={[{ automation_id: AUTOMATION_ID, open_runs: 1 }]}
        />
      </TooltipProvider>,
    );
    const runningIndicator = await screen.findByTestId(
      `sidebar-automation-running-${AUTOMATION_ID}`,
    );
    expect(runningIndicator.classList).toContain("animate-spin");
    expect(runningIndicator.getAttribute("aria-hidden")).toBe("true");
    expect(screen.getByText("Running.")).toBeTruthy();

    view.rerender(
      <TooltipProvider>
        <AutomationsSection
          collapsed={false}
          automations={[mkAutomation()]}
          summaries={[
            {
              automation_id: AUTOMATION_ID,
              open_runs: 0,
              last_run: mkRun({
                id: "run-1",
                status: "succeeded",
                created_at: new Date().toISOString(),
              }),
            },
          ]}
        />
      </TooltipProvider>,
    );
    await waitFor(() =>
      expect(screen.queryByTestId(`sidebar-automation-running-${AUTOMATION_ID}`)).toBeNull(),
    );
    expect(screen.getByText("Succeeded.")).toBeTruthy();
  });
});

describe("AutomationsSection empty state", () => {
  it("keeps an empty section folded until the user opens it", () => {
    renderSection({ automations: [] });

    const header = screen.getByRole("button", { name: "Automations" });
    expect(header.getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByTestId(NEW_AUTOMATION_LINK)).toBeNull();
  });
});

describe("AutomationsSection last-run age", () => {
  it("keeps the age honest as time passes, with nothing pushing an update", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    renderOpenSection({
      summaries: [
        {
          automation_id: AUTOMATION_ID,
          open_runs: 0,
          last_run: mkRun({
            id: "run-1",
            status: "succeeded",
            created_at: new Date(Date.now() - 2 * 60_000).toISOString(),
          }),
        },
      ],
    });
    const age = await screen.findByTestId(`sidebar-automation-last-run-${AUTOMATION_ID}`);
    expect(age.textContent).toBe("2m ago");

    await act(async () => {
      vi.setSystemTime(new Date(Date.now() + 3 * 60_000));
      await vi.advanceTimersByTimeAsync(30_000);
    });
    expect(screen.getByTestId(`sidebar-automation-last-run-${AUTOMATION_ID}`).textContent).toBe(
      "5m ago",
    );
  });
});

// @covers AC-OFFICE-AUTOMATION-RUNS-001.20
it.each([
  { enabled: false, openRuns: 0, status: "failed", activity: "Paused", outcome: "Failed" },
  { enabled: true, openRuns: 1, status: "skipped", activity: "Running", outcome: "Skipped" },
] as const)(
  "keeps $activity separate from newest $outcome",
  async ({ enabled, openRuns, status, activity, outcome }) => {
    renderOpenSection({
      automations: [mkAutomation({ enabled })],
      summaries: [
        {
          automation_id: AUTOMATION_ID,
          open_runs: openRuns,
          last_run: mkRun({ id: "newest", status }),
        },
      ],
    });
    await waitFor(() =>
      expect(
        screen.getByTestId(`sidebar-automation-last-run-${AUTOMATION_ID}`).textContent,
      ).toContain(outcome),
    );
    const row = screen.getByTestId(`sidebar-automation-${AUTOMATION_ID}`);
    expect(row.textContent).toContain(activity);
    expect(row.querySelector(".bg-red-500")).toBeNull();
  },
);

it.each([
  { name: "fails to load", summariesError: "offline", label: "Failed to load automation activity" },
  { name: "is loading", summariesLoading: true, label: "Unknown" },
])("shows unknown instead of the last status while activity $name", ({ label, ...activity }) => {
  renderOpenSection({
    summaries: [{ automation_id: AUTOMATION_ID, open_runs: 1, last_run: mkRun() }],
    ...activity,
  });

  const row = screen.getByTestId(`sidebar-automation-${AUTOMATION_ID}`);
  expect(row.textContent).toContain(label);
  expect(row.textContent).not.toContain("Running");
  expect(screen.queryByTestId(`sidebar-automation-running-${AUTOMATION_ID}`)).toBeNull();
  expect(screen.queryByTestId(`sidebar-automation-last-run-${AUTOMATION_ID}`)).toBeNull();
});
