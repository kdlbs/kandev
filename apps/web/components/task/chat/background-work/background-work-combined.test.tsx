import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { CommandWait, Message } from "@/lib/types/http";
import type { AgentState, AgentView } from "@/lib/subagents/subagent-views";
import { BackgroundWorkChip } from "./background-work-chip";

const SESSION_ID = "session-1";
const USER_TIME = "2026-12-30T10:00:00Z";
const LATER = "2026-12-30T10:01:00Z";
const LIST_TITLE = "Review auth changes";
const SECOND_TITLE = "Map API callers";
const JOB_TITLE = "Build watcher";
const CHIP_ID = "background-work-chip";
const SUMMARY_ID = "background-work-summary-list";
const SUMMARY_SCROLL_ID = "background-work-summary-scroll";
const AGENTS_SECTION_ID = "background-work-agents-section";
const BACKGROUND_SECTION_ID = "background-work-background-section";
const VIEW_ALL_AGENTS_ID = "background-work-view-all-agents-button";
const SUMMARY_DRAWER_ID = "background-work-summary-drawer";
const AGENTS_DRAWER_ID = "background-work-agents-drawer";
const MIN_H_11 = "min-h-11";
const MIN_W_11 = "min-w-11";

const state = vi.hoisted(() => ({
  agents: [] as AgentView[],
  workloads: [] as WorkloadRunObservation[],
  messages: {} as Record<string, Message[]>,
  addBackgroundWorkPanel: vi.fn(),
  addAgentsPanel: vi.fn(),
  agentsUseDrawer: false,
  openAgent: vi.fn(),
}));

vi.mock("@/hooks/domains/session/use-subagents", () => ({
  useSubagents: () => ({
    agents: state.agents,
    counts: { running: 0, failed: 0 },
    isInitialLoading: false,
    loadError: false,
    reload: vi.fn(),
  }),
}));

vi.mock("@/hooks/domains/session/use-background-work", () => ({
  useBackgroundWork: () => ({
    workloads: state.workloads,
    runningWorkloads: state.workloads.filter((work) => work.state === "running"),
    activeWorkloads: state.workloads.filter((work) => ["running", "waiting"].includes(work.state)),
    historyWorkloads: state.workloads.filter(
      (work) => !["running", "waiting"].includes(work.state),
    ),
    totalCount: state.workloads.filter((work) => ["running", "waiting"].includes(work.state))
      .length,
    totalJobCount: state.workloads.length,
    runningCount: state.workloads.filter((work) => work.state === "running").length,
    waitingCount: 0,
    unknownCount: 0,
    hasActiveWork: state.workloads.some((work) => work.state === "running"),
    hasHistory: state.workloads.length > 0,
    isLoading: false,
    isInitialLoading: false,
    executeAction: vi.fn(),
    setActiveWorkload: vi.fn(),
    fetchWorkloads: vi.fn(),
  }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (value: unknown) => unknown) =>
    selector({ messages: { bySession: state.messages }, taskSessions: { items: {} } }),
}));

vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: {
    getState: () => ({
      addBackgroundWorkPanel: state.addBackgroundWorkPanel,
      addAgentsPanel: state.addAgentsPanel,
    }),
  },
}));

vi.mock("../subagents/open-agent", () => ({
  useOpenAgent: () => state.openAgent,
  useAgentsUseDrawer: () => state.agentsUseDrawer,
}));

beforeEach(() => {
  vi.clearAllMocks();
  state.agents = [];
  state.workloads = [];
  state.messages = {};
  state.agentsUseDrawer = false;
});

afterEach(() => {
  cleanup();
  const width = window.innerWidth;
  Object.defineProperty(window, "innerWidth", { configurable: true, value: width });
});

function agent(id: string, agentState: AgentState, overrides: Partial<AgentView> = {}): AgentView {
  return {
    id,
    title: id,
    state: agentState,
    hasDetails: true,
    depth: 0,
    ...overrides,
  };
}

function workload(
  id: string,
  overrides: Partial<WorkloadRunObservation> = {},
): WorkloadRunObservation {
  return {
    work_id: id,
    title: JOB_TITLE,
    kind: "shell",
    state: "running",
    capabilities: {
      discovery: "snapshot",
      output: "stream",
      transcript: false,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
    },
    revision: 1,
    ...overrides,
  };
}

function userMessage(createdAt = USER_TIME): Message {
  return {
    id: `user-${createdAt}`,
    session_id: SESSION_ID as Message["session_id"],
    task_id: "task-1" as Message["task_id"],
    author_type: "user",
    type: "message",
    content: "go",
    created_at: createdAt,
  };
}

function wait(overrides: Partial<CommandWait> = {}): CommandWait {
  return {
    phase: "live",
    active: 1,
    started: 1,
    observed: 2,
    completed: 0,
    failed: 0,
    interrupted: 0,
    live_work_ids: ["job-1"],
    ...overrides,
  };
}

function renderChip(props: Record<string, unknown> = {}) {
  return render(<BackgroundWorkChip sessionId={SESSION_ID} {...props} />);
}

async function withPhoneViewport(run: () => Promise<void>) {
  const previousWidth = window.innerWidth;
  const previousHeight = window.innerHeight;
  Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 });
  Object.defineProperty(window, "innerHeight", { configurable: true, value: 844 });
  try {
    await run();
  } finally {
    cleanup();
    Object.defineProperty(window, "innerWidth", { configurable: true, value: previousWidth });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: previousHeight });
  }
}

describe("combined activity chip", () => {
  it("shows only running work when agents or jobs have also failed", () => {
    state.agents = [
      agent("running", "running", { title: LIST_TITLE }),
      agent("failed", "failed", { title: "Check migrations", finishedAt: LATER }),
    ];
    state.workloads = [
      workload("job-1"),
      workload("failed-job", { state: "failed", finished_at: LATER }),
    ];
    state.messages[SESSION_ID] = [userMessage()];
    renderChip();

    const chip = screen.getByTestId(CHIP_ID);
    expect(chip.textContent).toBe("1 agent · 1 background");
    expect(chip.getAttribute("aria-label")).toBe("1 agent · 1 background");
    expect(screen.queryByTestId("background-work-chip-failed-icon")).toBeNull();
  });

  it("keeps the old background chip wording when there are no agents or failures", () => {
    state.workloads = [workload("job-1")];
    renderChip();
    const chip = screen.getByTestId(CHIP_ID);
    expect(chip.textContent).toBe("1 background");
    expect(chip.getAttribute("aria-label")).toBe("1 background");
    expect(screen.queryByTestId("background-work-chip-failed-icon")).toBeNull();
  });

  it("combines command wait wording with agent counts", () => {
    state.agents = [agent("running", "running")];
    state.workloads = [workload("job-1")];
    renderChip({
      commandWait: wait({
        phase: "awaiting",
        active: 0,
        completed: 1,
        finished_work_ids: ["job-1"],
      }),
    });
    const chip = screen.getByTestId(CHIP_ID);
    expect(chip.textContent).toBe("1 agent · 1 finished");
  });

  it("hides the chip when only failed work remains", () => {
    state.agents = [agent("failed", "failed", { finishedAt: LATER })];
    state.workloads = [workload("failed-job", { state: "failed", finished_at: LATER })];
    state.messages[SESSION_ID] = [userMessage()];
    renderChip();
    expect(screen.queryByTestId(CHIP_ID)).toBeNull();
  });

  it("uses the activity icon for a failed command-wait result", () => {
    state.workloads = [workload("job-1", { state: "failed", finished_at: LATER })];
    renderChip({
      commandWait: wait({
        phase: "inspect",
        active: 0,
        failed: 1,
        finished_work_ids: ["job-1"],
        live_work_ids: [],
      }),
    });

    const chip = screen.getByTestId(CHIP_ID);
    expect(chip.textContent).toBe("1 failed");
    expect(chip.querySelector(".tabler-icon-activity")).toBeTruthy();
    expect(screen.queryByTestId("background-work-chip-failed-icon")).toBeNull();
  });

  it("hides the failed result when its command wait clears", () => {
    state.workloads = [workload("job-1", { state: "failed", finished_at: LATER })];
    const { rerender } = renderChip({
      commandWait: wait({
        phase: "inspect",
        active: 0,
        failed: 1,
        finished_work_ids: ["job-1"],
        live_work_ids: [],
      }),
    });
    expect(screen.getByTestId(CHIP_ID).textContent).toBe("1 failed");

    rerender(<BackgroundWorkChip sessionId={SESSION_ID} />);
    expect(screen.queryByTestId(CHIP_ID)).toBeNull();
  });
});

describe("combined summary sections", () => {
  beforeEach(() => {
    state.messages[SESSION_ID] = [userMessage()];
    state.agents = [
      agent("recent", "completed", { title: "Recent done", finishedAt: LATER }),
      agent("running", "running", { title: LIST_TITLE }),
      agent("waiting", "waiting", { title: SECOND_TITLE }),
      agent("old", "completed", { title: "Old done", finishedAt: USER_TIME }),
    ];
    state.workloads = [workload("job-1"), workload("old-job", { state: "completed" })];
  });

  it("renders Agents before Background jobs and both inside one scroll owner", async () => {
    renderChip();
    fireEvent.click(screen.getByTestId(CHIP_ID));
    const summary = await screen.findByTestId(SUMMARY_ID);
    const scroll = screen.getByTestId(SUMMARY_SCROLL_ID);
    const agentsSection = screen.getByTestId(AGENTS_SECTION_ID);
    const backgroundSection = screen.getByTestId(BACKGROUND_SECTION_ID);

    expect(summary.contains(scroll)).toBe(true);
    expect(scroll.contains(agentsSection)).toBe(true);
    expect(scroll.contains(backgroundSection)).toBe(true);
    expect(
      agentsSection.compareDocumentPosition(backgroundSection) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(scroll.tagName).not.toBe(agentsSection);
    expect(scroll.className).toContain("overflow-y-auto");
    expect(agentsSection.className).not.toContain("overflow-y-auto");
    expect(backgroundSection.className).not.toContain("overflow-y-auto");

    const agentsText = agentsSection.textContent ?? "";
    expect(agentsText).toContain("Agents");
    expect(agentsText).toContain("View all");
    expect(agentsText).toContain("Recent done");
    expect(agentsText).not.toContain("Old done");
    expect(agentsText.indexOf(LIST_TITLE)).toBeLessThan(agentsText.indexOf(SECOND_TITLE));
    expect(agentsText.indexOf(SECOND_TITLE)).toBeLessThan(agentsText.indexOf("Recent done"));
    expect(backgroundSection.textContent).toContain("Background jobs");
    expect(backgroundSection.textContent).toContain(JOB_TITLE);
    expect(backgroundSection.textContent).not.toContain("old-job");
  });

  it("omits a section without rows and keeps command wait below the background section", async () => {
    state.agents = [];
    state.workloads = [workload("job-1")];
    renderChip({ commandWait: wait() });
    fireEvent.click(screen.getByTestId(CHIP_ID));
    const summary = await screen.findByTestId(SUMMARY_ID);
    expect(screen.queryByTestId(AGENTS_SECTION_ID)).toBeNull();
    const backgroundSection = screen.getByTestId(BACKGROUND_SECTION_ID);
    const footer = screen.getByTestId("command-wait-footer");
    expect(
      backgroundSection.compareDocumentPosition(footer) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(summary.contains(footer)).toBe(true);
  });

  it("omits the background section when only agents exist", async () => {
    state.agents = [agent("running", "running", { title: LIST_TITLE })];
    state.workloads = [];
    renderChip();
    fireEvent.click(screen.getByTestId(CHIP_ID));
    expect(await screen.findByTestId(AGENTS_SECTION_ID)).toBeTruthy();
    expect(screen.queryByTestId(BACKGROUND_SECTION_ID)).toBeNull();
    expect(screen.queryByTestId("background-work-view-all-button")).toBeNull();
  });

  it("closes the summary and opens the chosen agent", async () => {
    renderChip();
    fireEvent.click(screen.getByTestId(CHIP_ID));
    await screen.findByTestId(SUMMARY_ID);
    fireEvent.click(screen.getByRole("button", { name: /Review auth changes/ }));

    expect(state.openAgent).toHaveBeenCalledWith(
      { sessionId: SESSION_ID, callId: "running", title: LIST_TITLE },
      expect.any(HTMLElement),
    );
    await waitFor(() => expect(screen.queryByTestId(SUMMARY_ID)).toBeNull());
  });

  it("opens the Agents panel from View all", async () => {
    renderChip();
    fireEvent.click(screen.getByTestId(CHIP_ID));
    fireEvent.click(await screen.findByTestId(VIEW_ALL_AGENTS_ID));
    expect(state.addAgentsPanel).toHaveBeenCalledWith({ sessionId: SESSION_ID });
    expect(screen.queryByTestId(AGENTS_DRAWER_ID)).toBeNull();
  });

  it("opens the agent list drawer from View all when the chat cannot hold panels", async () => {
    state.agentsUseDrawer = true;
    renderChip();
    fireEvent.click(screen.getByTestId(CHIP_ID));
    fireEvent.click(await screen.findByTestId(VIEW_ALL_AGENTS_ID));
    expect(await screen.findByTestId(AGENTS_DRAWER_ID)).toBeTruthy();
    expect(state.addAgentsPanel).not.toHaveBeenCalled();
  });
});

describe("combined summary resources", () => {
  beforeEach(() => {
    state.messages[SESSION_ID] = [userMessage()];
    state.agents = [agent("running", "running", { title: LIST_TITLE })];
    state.workloads = [workload("job-1")];
  });

  it.each([
    ["the background jobs section", true, BACKGROUND_SECTION_ID],
    ["the agents section when no jobs exist", false, AGENTS_SECTION_ID],
  ])("offers Resources once, in %s", async (_name, withJobs, sectionId) => {
    if (!withJobs) state.workloads = [];
    renderChip();
    fireEvent.click(screen.getByTestId(CHIP_ID));
    await screen.findByTestId(SUMMARY_ID);
    const buttons = screen.getAllByTestId("background-work-resources-button");
    expect(buttons).toHaveLength(1);
    expect(screen.getByTestId(sectionId).contains(buttons[0]!)).toBe(true);
  });
});

describe("phone combined summary", () => {
  it("keeps Close in the first section header with 44px controls and returns focus to the chip", async () => {
    await withPhoneViewport(async () => {
      state.agents = [agent("running", "running", { title: LIST_TITLE })];
      state.workloads = [workload("job-1")];
      renderChip();
      const chip = screen.getByTestId(CHIP_ID);
      chip.focus();
      fireEvent.click(chip);
      const drawer = await screen.findByTestId(SUMMARY_DRAWER_ID);
      const agentsSection = within(drawer).getByTestId(AGENTS_SECTION_ID);
      const backgroundSection = within(drawer).getByTestId(BACKGROUND_SECTION_ID);
      const close = within(drawer).getByTestId("background-work-summary-close");
      expect(agentsSection.contains(close)).toBe(true);
      expect(backgroundSection.contains(close)).toBe(false);
      expect(close.className).toContain(MIN_H_11);
      expect(close.className).toContain(MIN_W_11);
      expect(within(drawer).getByTestId(VIEW_ALL_AGENTS_ID).className).toContain(MIN_H_11);
      expect(within(drawer).getByTestId("background-work-open-button-job-1").className).toContain(
        MIN_H_11,
      );

      fireEvent.click(close);
      await waitFor(() => expect(screen.queryByTestId(SUMMARY_DRAWER_ID)).toBeNull());
      await waitFor(() => expect(document.activeElement).toBe(chip));
    });
  });

  it("opens all agents in a full-height drawer with 44px rows and Close focus return", async () => {
    await withPhoneViewport(async () => {
      state.messages[SESSION_ID] = [userMessage()];
      state.agents = [
        agent("running", "running", { title: LIST_TITLE }),
        agent("old", "completed", { title: "Old finished agent" }),
      ];
      state.workloads = [];
      renderChip();
      const chip = screen.getByTestId(CHIP_ID);
      chip.focus();
      fireEvent.click(chip);
      await screen.findByTestId(SUMMARY_DRAWER_ID);
      fireEvent.click(screen.getByTestId(VIEW_ALL_AGENTS_ID));
      const drawer = await screen.findByTestId(AGENTS_DRAWER_ID);
      expect(drawer.style.maxHeight).toBe("100dvh");
      expect(drawer.className).toContain("h-dvh");
      expect(within(drawer).getByText("Old finished agent")).toBeTruthy();
      const agentRow = within(drawer).getByTestId("agent-list-item-running");
      expect(agentRow.querySelector("button")?.className).toContain(MIN_H_11);
      const close = within(drawer).getByTestId("background-work-agents-drawer-close");
      expect(close.className).toContain(MIN_H_11);
      expect(close.className).toContain(MIN_W_11);
      expect(screen.queryByTestId(SUMMARY_ID)).toBeNull();

      fireEvent.click(close);
      await waitFor(() => expect(screen.queryByTestId(AGENTS_DRAWER_ID)).toBeNull());
      await waitFor(() => expect(document.activeElement).toBe(chip));
    });
  });
});

describe("phone combined summary focus", () => {
  it("returns focus to the composer when the chip is gone while the drawer closes", async () => {
    await withPhoneViewport(async () => {
      state.agents = [agent("running", "running", { title: LIST_TITLE })];
      const onRequestComposerFocus = vi.fn();
      const { rerender } = render(
        <BackgroundWorkChip
          sessionId={SESSION_ID}
          onRequestComposerFocus={onRequestComposerFocus}
        />,
      );
      const chip = screen.getByTestId(CHIP_ID);
      chip.focus();
      fireEvent.click(chip);
      await screen.findByTestId(SUMMARY_DRAWER_ID);
      fireEvent.click(screen.getByTestId(VIEW_ALL_AGENTS_ID));
      await screen.findByTestId(AGENTS_DRAWER_ID);

      state.agents = [];
      rerender(
        <BackgroundWorkChip
          sessionId={SESSION_ID}
          onRequestComposerFocus={onRequestComposerFocus}
        />,
      );
      expect(screen.queryByTestId(CHIP_ID)).toBeNull();
      fireEvent.click(screen.getByTestId("background-work-agents-drawer-close"));
      await waitFor(() => expect(onRequestComposerFocus).toHaveBeenCalled());
    });
  });

  it("chooses an agent from the all-agents drawer", async () => {
    await withPhoneViewport(async () => {
      state.agents = [agent("running", "running", { title: LIST_TITLE })];
      renderChip();
      fireEvent.click(screen.getByTestId(CHIP_ID));
      await screen.findByTestId(SUMMARY_DRAWER_ID);
      fireEvent.click(screen.getByTestId(VIEW_ALL_AGENTS_ID));
      const drawer = await screen.findByTestId(AGENTS_DRAWER_ID);
      fireEvent.click(within(drawer).getByRole("button", { name: /Review auth changes/ }));
      expect(state.openAgent).toHaveBeenCalledWith(
        { sessionId: SESSION_ID, callId: "running", title: LIST_TITLE },
        expect.any(HTMLElement),
      );
    });
  });
});
