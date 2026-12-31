/* eslint-disable max-lines -- background-work chip regressions share one mock harness. */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { Message } from "@/lib/types/http";
import type { AgentView } from "@/lib/subagents/subagent-views";
import { BackgroundWorkChip } from "./background-work-chip";
import { BackgroundWorkMobilePanel } from "./background-work-mobile-surface";

const testStore = vi.hoisted(() => ({
  agents: [] as AgentView[],
  messages: {} as Record<string, Message[]>,
}));

vi.mock("@/hooks/domains/session/use-subagents", () => ({
  useSubagents: () => ({
    agents: testStore.agents,
    counts: { running: 0, failed: 0 },
    isInitialLoading: false,
    loadError: false,
    reload: vi.fn(),
  }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      messages: { bySession: testStore.messages },
      taskSessions: { items: {} },
    }),
}));

const copyToClipboardMock = vi.hoisted(() => vi.fn());
vi.mock("@/lib/utils/copy-to-clipboard", () => ({ copyToClipboard: copyToClipboardMock }));

const addBackgroundWorkPanel = vi.fn();
vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: {
    getState: () => ({
      addBackgroundWorkPanel,
    }),
  },
}));

const WORK_ID = "work-1";
const SESSION_ID = "session-1";
const WORK_TITLE = "Build Watcher";
const CHIP_TEST_ID = "background-work-chip";
const UNKNOWN_LABEL_TEST_ID = "background-work-unknown-label";
const PROCESS_CHIP_TEST_ID = "background-process-chip";
const SUMMARY_TEST_ID = "background-work-summary-list";
const TAB_ACTIVE_TEST_ID = "background-work-tab-active";
const TAB_HISTORY_TEST_ID = "background-work-tab-history";
const MOBILE_OVERVIEW_TEST_ID = "background-work-mobile-overview";
const RUNNING_TITLE = "Background jobs";
const WAITING_TITLE = "Waiting subagent";
const UNKNOWN_TITLE = "Unknown poller";
const CARD_WORK_1_TEST_ID = "background-workload-card-work-1";
const DETAIL_COMMAND_TEST_ID = "background-work-detail-command";
const SUMMARY_OPEN_BUTTON_TEST_ID = "background-work-open-button-work-1";
const SUMMARY_DRAWER_TEST_ID = "background-work-summary-drawer";
const DRAWER_DETAIL_TEST_ID = "background-work-drawer-detail";
const DRAWER_BACK_TEST_ID = "background-work-drawer-back";
const STOP_BUTTON_TEST_ID = "stop-workload-button";
const INTERRUPT_BUTTON_TEST_ID = "interrupt-workload-button";
const ACTIVE_TAB_STATE = "active";
const DATA_STATE_ATTR = "data-state";

let mockWorkloads: WorkloadRunObservation[] = [];
let mockUnknownJobCount = 0;
const mockLoading = false;
const executeActionMock = vi.fn().mockResolvedValue({ success: true });

vi.mock("@/hooks/domains/session/use-background-work", () => ({
  useBackgroundWork: () => {
    const active = mockWorkloads.filter((w) => ["running", "waiting"].includes(w.state)).length;
    return {
      workloads: mockWorkloads,
      runningWorkloads: mockWorkloads.filter((w) => w.state === "running"),
      activeWorkloads: mockWorkloads.filter((w) => ["running", "waiting"].includes(w.state)),
      historyWorkloads: mockWorkloads.filter((w) => !["running", "waiting"].includes(w.state)),
      totalCount: active,
      totalJobCount: mockWorkloads.length,
      runningCount: mockWorkloads.filter((w) => w.state === "running").length,
      waitingCount: mockWorkloads.filter((w) => w.state === "waiting").length,
      unknownCount: mockWorkloads.filter((w) => w.state === "unknown").length,
      unknownJobCount: mockUnknownJobCount,
      hasActiveWork: active > 0,
      hasHistory: mockWorkloads.length > 0,
      isLoading: mockLoading,
      isInitialLoading: mockLoading,
      executeAction: executeActionMock,
      setActiveWorkload: vi.fn(),
      fetchWorkloads: vi.fn(),
    };
  },
}));

function workload(overrides: Partial<WorkloadRunObservation> = {}): WorkloadRunObservation {
  return {
    work_id: WORK_ID,
    title: WORK_TITLE,
    kind: "shell",
    state: "running",
    capabilities: {
      discovery: "snapshot",
      output: "stream",
      transcript: false,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
      actions: {
        stop: { supported: true, available: true },
        write_input: { supported: true, available: true },
      },
    },
    output: "Listening for changes...",
    revision: 1,
    ...overrides,
  };
}

async function withPhoneViewport(run: () => Promise<void>) {
  const previousWidth = window.innerWidth;
  Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 });
  try {
    await run();
  } finally {
    cleanup();
    Object.defineProperty(window, "innerWidth", { configurable: true, value: previousWidth });
  }
}

beforeEach(() => {
  mockUnknownJobCount = 0;
  testStore.agents = [];
  testStore.messages = {};
});

describe("Unknown job label", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockWorkloads = [];
    mockUnknownJobCount = 0;
  });
  afterEach(cleanup);

  it("renders the recent unknown count as a plain button that opens History on desktop", () => {
    mockWorkloads = [
      workload({ work_id: "unknown-1", state: "unknown", title: "One" }),
      workload({ work_id: "unknown-2", state: "unknown", title: "Two" }),
      workload({ work_id: "unknown-3", state: "unknown", title: "Three" }),
    ];
    mockUnknownJobCount = 3;
    render(<BackgroundWorkChip sessionId={SESSION_ID} />);

    const label = screen.getByTestId(UNKNOWN_LABEL_TEST_ID);
    expect(label.tagName).toBe("BUTTON");
    expect(screen.getByRole("status").textContent).toBe("3 jobs, status unknown");
    expect(label.textContent).toBe("3 jobs, status unknown");
    expect(label.querySelector("svg[aria-hidden='true']")).toBeTruthy();
    expect(screen.queryByTestId(CHIP_TEST_ID)).toBeNull();

    fireEvent.click(label);
    expect(addBackgroundWorkPanel).toHaveBeenCalledWith({
      sessionId: SESSION_ID,
      inCenter: true,
      history: true,
    });
  });

  it("keeps the label after command wait, running jobs and process indicator", () => {
    mockUnknownJobCount = 2;
    const commandWait = {
      phase: "live" as const,
      active: 1,
      live_work_ids: [WORK_ID],
      completed: 0,
      failed: 0,
      interrupted: 0,
      started: 1,
      observed: 2,
    };
    const { rerender } = render(
      <BackgroundWorkChip sessionId={SESSION_ID} commandWait={commandWait} />,
    );
    expect(screen.queryByTestId(UNKNOWN_LABEL_TEST_ID)).toBeNull();
    expect(screen.getByTestId(CHIP_TEST_ID)).toBeTruthy();

    rerender(<BackgroundWorkChip sessionId={SESSION_ID} processDetected />);
    expect(screen.queryByTestId(UNKNOWN_LABEL_TEST_ID)).toBeNull();
    expect(screen.getByTestId(PROCESS_CHIP_TEST_ID)).toBeTruthy();

    mockWorkloads = [workload({ work_id: "running", state: "running" })];
    rerender(<BackgroundWorkChip sessionId={SESSION_ID} />);
    expect(screen.queryByTestId(UNKNOWN_LABEL_TEST_ID)).toBeNull();
    expect(screen.getByTestId(CHIP_TEST_ID)).toBeTruthy();

    mockWorkloads = [];
    rerender(<BackgroundWorkChip sessionId={SESSION_ID} />);
    expect(screen.getByTestId(UNKNOWN_LABEL_TEST_ID)).toBeTruthy();
  });

  it("removes the label when the computed count becomes zero", () => {
    mockWorkloads = [workload({ work_id: "old-unknown", state: "unknown" })];
    mockUnknownJobCount = 2;
    const { rerender } = render(<BackgroundWorkChip sessionId={SESSION_ID} />);
    expect(screen.getByTestId(UNKNOWN_LABEL_TEST_ID)).toBeTruthy();

    mockUnknownJobCount = 0;
    rerender(<BackgroundWorkChip sessionId={SESSION_ID} />);
    expect(screen.queryByTestId(UNKNOWN_LABEL_TEST_ID)).toBeNull();
  });

  it("opens the full-height History drawer on phone and returns focus after close", async () => {
    await withPhoneViewport(async () => {
      mockWorkloads = [
        workload({ work_id: "unknown-1", state: "unknown", title: "One" }),
        workload({ work_id: "unknown-2", state: "unknown", title: "Two" }),
        workload({ work_id: "unknown-3", state: "unknown", title: "Three" }),
      ];
      mockUnknownJobCount = 3;
      const requestComposerFocus = vi.fn();
      render(
        <BackgroundWorkChip sessionId={SESSION_ID} onRequestComposerFocus={requestComposerFocus} />,
      );
      const label = screen.getByTestId(UNKNOWN_LABEL_TEST_ID);
      label.focus();
      fireEvent.click(label);

      expect(await screen.findByTestId("background-work-drawer-content")).toBeTruthy();
      expect(screen.getByTestId(TAB_HISTORY_TEST_ID).getAttribute(DATA_STATE_ATTR)).toBe(
        ACTIVE_TAB_STATE,
      );
      for (const workId of ["unknown-1", "unknown-2", "unknown-3"]) {
        expect(screen.getByTestId(`background-workload-card-${workId}`)).toBeTruthy();
      }

      fireEvent.click(screen.getByTestId("background-work-overview-close"));
      await waitFor(() =>
        expect(screen.queryByTestId("background-work-drawer-content")).toBeNull(),
      );
      // Focusing the composer here would open the phone keyboard.
      await waitFor(() => expect(document.activeElement).toBe(label));
      expect(requestComposerFocus).not.toHaveBeenCalled();
    });
  });
});

describe("Process activity", () => {
  afterEach(cleanup);

  it.each([false, true])(
    "announces process activity and restores composer focus with explanation open = %s",
    async (open) => {
      mockWorkloads = [];
      const requestFocus = vi.fn();
      const { rerender } = render(
        <BackgroundWorkChip sessionId={SESSION_ID} onRequestComposerFocus={requestFocus} />,
      );
      const status = screen.getByRole("status");
      expect(status.textContent).toBe("");
      rerender(
        <BackgroundWorkChip
          sessionId={SESSION_ID}
          processDetected
          onRequestComposerFocus={requestFocus}
        />,
      );
      expect(status.textContent).toBe("Process detected");
      const trigger = screen.getByTestId(PROCESS_CHIP_TEST_ID);
      trigger.focus();
      if (open) {
        fireEvent.click(trigger);
        const dialog = await screen.findByRole("dialog");
        dialog.focus();
        expect(document.activeElement).toBe(dialog);
      }
      rerender(<BackgroundWorkChip sessionId={SESSION_ID} onRequestComposerFocus={requestFocus} />);
      expect(status.textContent).toBe("");
      expect(requestFocus).toHaveBeenCalledTimes(1);
    },
  );
});

it("opens command history with another workload still active", async () => {
  const commandWait = {
    phase: "inspect" as const,
    active: 0,
    completed: 1,
    finished_work_ids: ["finished"],
    failed: 0,
    interrupted: 0,
    started: 1,
    observed: 2,
  };
  mockWorkloads = [workload(), workload({ work_id: "finished", state: "completed" })];
  await withPhoneViewport(async () => {
    render(<BackgroundWorkChip sessionId={SESSION_ID} commandWait={commandWait} />);
    fireEvent.click(screen.getByTestId(CHIP_TEST_ID));
    expect(screen.getByTestId(CHIP_TEST_ID).textContent).toBe("1 background · 1 finished");
    fireEvent.click(await screen.findByRole("button", { name: "View all" }));
    await waitFor(() =>
      expect(screen.getByTestId(TAB_HISTORY_TEST_ID).getAttribute(DATA_STATE_ATTR)).toBe(
        ACTIVE_TAB_STATE,
      ),
    );
  });
});

describe("BackgroundWorkChip", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockWorkloads = [workload()];
  });
  afterEach(() => {
    cleanup();
  });

  // @covers AC-AGENTS-BACKGROUND-WORK-005.1 AC-AGENTS-BACKGROUND-WORK-005.8
  it("renders a running-only chip and toggles a floating popover in place", async () => {
    mockWorkloads = [
      workload({ work_id: WORK_ID, state: "running" }),
      workload({ work_id: "work-2", state: "completed", title: "Finished job" }),
    ];
    render(<BackgroundWorkChip sessionId={SESSION_ID} />);
    const chip = screen.getByTestId(CHIP_TEST_ID);
    expect(chip.getAttribute("aria-label")).toBe("1 background");
    expect(chip.getAttribute("aria-expanded")).toBe("false");
    expect(chip.textContent).toBe("1 background");

    fireEvent.click(chip);
    const summary = await screen.findByTestId(SUMMARY_TEST_ID);
    expect(screen.getByTestId(CHIP_TEST_ID)).toBe(chip);
    expect(chip.getAttribute("aria-expanded")).toBe("true");
    expect(screen.queryByTestId("background-work-summary-close")).toBeNull();
    expect(summary.textContent).toContain(RUNNING_TITLE);
    expect(summary.textContent).toContain(WORK_TITLE);
    expect(summary.textContent).not.toContain("Finished job");
    expect(screen.queryByTestId("background-work-summary-counts")).toBeNull();
    expect(screen.getByTestId(SUMMARY_OPEN_BUTTON_TEST_ID).getAttribute("aria-label")).toContain(
      WORK_TITLE,
    );
    expect(screen.getByTestId(SUMMARY_OPEN_BUTTON_TEST_ID).tagName).toBe("BUTTON");
    expect(
      screen.getByTestId(`background-work-summary-item-${WORK_ID}`).querySelectorAll("button"),
    ).toHaveLength(1);

    fireEvent.click(chip);
    await waitFor(() => expect(screen.queryByTestId(SUMMARY_TEST_ID)).toBeNull());
    expect(chip.getAttribute("aria-expanded")).toBe("false");

    fireEvent.click(chip);
    fireEvent.click(await screen.findByTestId(SUMMARY_OPEN_BUTTON_TEST_ID));
    expect(addBackgroundWorkPanel).toHaveBeenCalledWith({
      sessionId: SESSION_ID,
      workId: WORK_ID,
      title: WORK_TITLE,
      inCenter: true,
    });
    await waitFor(() => expect(screen.queryByTestId(SUMMARY_TEST_ID)).toBeNull());
  });

  // @covers AC-AGENTS-BACKGROUND-WORK-005.1 AC-AGENTS-BACKGROUND-WORK-005.8
  it("keeps disclosure local to a session and timing local to the current run", async () => {
    const clock = vi.spyOn(Date, "now").mockReturnValue(Date.parse("2026-12-01T11:02:14Z"));
    try {
      mockWorkloads = [workload({ run_id: "first", started_at: "2026-12-01T11:00:00Z" })];
      const { rerender } = render(<BackgroundWorkChip sessionId={SESSION_ID} />);
      fireEvent.click(screen.getByTestId(CHIP_TEST_ID));
      expect((await screen.findByTestId(SUMMARY_TEST_ID)).textContent).toContain("2m 14s");
      mockWorkloads = [
        workload({ run_id: "second" }),
        workload({ work_id: "numeric", started_at: "0" }),
        workload({ work_id: "invalid", started_at: "2026-02-30T00:00:00Z" }),
        workload({ work_id: "another", started_at: "2027-01-01T00:00:00Z" }),
      ];
      rerender(<BackgroundWorkChip sessionId={SESSION_ID} />);
      const summary = screen.getByTestId(SUMMARY_TEST_ID);
      expect(summary.querySelectorAll(".tabular-nums")).toHaveLength(0);
      fireEvent.keyDown(summary, { key: "Escape" });
      await waitFor(() => expect(screen.queryByTestId(SUMMARY_TEST_ID)).toBeNull());
      expect(document.activeElement).toBe(screen.getByTestId(CHIP_TEST_ID));
      fireEvent.click(screen.getByTestId(CHIP_TEST_ID));
      expect(await screen.findByTestId(SUMMARY_TEST_ID)).toBeTruthy();
      rerender(<BackgroundWorkChip sessionId="another-session" />);
      expect(screen.queryByTestId(SUMMARY_TEST_ID)).toBeNull();
    } finally {
      clock.mockRestore();
    }
  });

  it("leaves typing focus alone when the last running job finishes", () => {
    const focus = vi.fn();
    const ui = (
      <>
        <input />
        <BackgroundWorkChip sessionId={SESSION_ID} onRequestComposerFocus={focus} />
      </>
    );
    const { rerender } = render(ui);
    fireEvent.click(screen.getByTestId(CHIP_TEST_ID));
    const input = screen.getByRole("textbox");
    input.focus();
    mockWorkloads = [];
    rerender(ui);
    expect(screen.queryByTestId(SUMMARY_TEST_ID)).toBeNull();
    expect(document.activeElement).toBe(input);
    expect(focus).not.toHaveBeenCalled();
  });
});

describe("BackgroundWorkChip membership", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockWorkloads = [workload()];
  });
  afterEach(cleanup);

  it("shows a process explanation only without a running provider job", async () => {
    mockWorkloads = [];
    const { rerender } = render(<BackgroundWorkChip sessionId={SESSION_ID} processDetected />);
    fireEvent.click(screen.getByTestId(PROCESS_CHIP_TEST_ID));
    expect(await screen.findByText(/agent has not provided job details/)).toBeTruthy();
    expect(screen.queryByTestId(STOP_BUTTON_TEST_ID)).toBeNull();
    mockWorkloads = [workload()];
    rerender(<BackgroundWorkChip sessionId={SESSION_ID} processDetected />);
    expect(screen.queryByTestId(PROCESS_CHIP_TEST_ID)).toBeNull();
    expect(screen.getByTestId(CHIP_TEST_ID)).toBeTruthy();
  });

  it("hides the chip when there are no running jobs", () => {
    mockWorkloads = [workload({ state: "completed" })];
    render(<BackgroundWorkChip sessionId={SESSION_ID} />);
    expect(screen.queryByTestId(CHIP_TEST_ID)).toBeNull();
    expect(screen.queryByTestId("background-work-history-chip")).toBeNull();
  });

  it.each(["waiting", "unknown", "completed", "failed", "interrupted", "ended"] as const)(
    "hides the chip when only %s work remains",
    (state) => {
      mockWorkloads = [workload({ state })];
      render(<BackgroundWorkChip sessionId={SESSION_ID} />);
      expect(screen.queryByTestId(CHIP_TEST_ID)).toBeNull();
    },
  );

  it("keeps waiting and unknown records out of the running summary", async () => {
    mockWorkloads = [
      workload({ work_id: WORK_ID, state: "running" }),
      workload({ work_id: "work-2", state: "waiting", title: WAITING_TITLE }),
      workload({ work_id: "work-3", state: "unknown", title: UNKNOWN_TITLE }),
    ];
    render(<BackgroundWorkChip sessionId={SESSION_ID} />);
    fireEvent.click(screen.getByTestId(CHIP_TEST_ID));

    const summary = await screen.findByTestId(SUMMARY_TEST_ID);
    expect(summary.textContent).toContain(RUNNING_TITLE);
    expect(summary.textContent).not.toContain(WAITING_TITLE);
    expect(summary.textContent).not.toContain(UNKNOWN_TITLE);
    expect(screen.queryByTestId("background-work-state-work-2")).toBeNull();
    expect(screen.queryByTestId("background-work-state-work-3")).toBeNull();
  });

  it("closes the open summary and focuses the composer when the last running job leaves", async () => {
    const onRequestComposerFocus = vi.fn();
    const { rerender } = render(
      <BackgroundWorkChip sessionId={SESSION_ID} onRequestComposerFocus={onRequestComposerFocus} />,
    );
    fireEvent.click(screen.getByTestId(CHIP_TEST_ID));
    expect(await screen.findByTestId(SUMMARY_TEST_ID)).toBeTruthy();

    mockWorkloads = [workload({ state: "completed" })];
    rerender(
      <BackgroundWorkChip sessionId={SESSION_ID} onRequestComposerFocus={onRequestComposerFocus} />,
    );

    expect(screen.queryByTestId(CHIP_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(SUMMARY_TEST_ID)).toBeNull();
    expect(onRequestComposerFocus).toHaveBeenCalled();
  });

  it("opens the overview from View all without history rows in the summary", async () => {
    mockWorkloads = [workload({ state: "running" })];
    render(<BackgroundWorkChip sessionId={SESSION_ID} />);
    fireEvent.click(screen.getByTestId(CHIP_TEST_ID));
    fireEvent.click(await screen.findByTestId("background-work-view-all-button"));

    expect(addBackgroundWorkPanel).toHaveBeenCalledWith({
      sessionId: SESSION_ID,
      inCenter: true,
    });
  });
});

describe("BackgroundWorkChip phone details", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  afterEach(() => {
    cleanup();
  });

  // @covers AC-AGENTS-BACKGROUND-WORK-005.1 AC-AGENTS-BACKGROUND-WORK-005.3 AC-AGENTS-BACKGROUND-WORK-005.8
  it("opens an inset bottom drawer on phone, avoids stacking drawers, and restores summary on Back", async () => {
    await withPhoneViewport(async () => {
      mockWorkloads = [workload({ work_id: WORK_ID, state: "running" })];
      render(<BackgroundWorkChip sessionId={SESSION_ID} />);
      const chip = screen.getByTestId(CHIP_TEST_ID);
      chip.focus();
      fireEvent.click(chip);
      const summaryDrawer = await screen.findByTestId(SUMMARY_DRAWER_TEST_ID);
      expect(screen.getByTestId(CHIP_TEST_ID)).toBe(chip);
      expect(screen.getByTestId("background-work-summary-close")).toBeTruthy();
      await waitFor(() => expect(summaryDrawer.contains(document.activeElement)).toBe(true));

      fireEvent.click(screen.getByTestId(SUMMARY_OPEN_BUTTON_TEST_ID));
      expect(await screen.findByTestId(DRAWER_DETAIL_TEST_ID)).toBeTruthy();
      expect(screen.queryByTestId(SUMMARY_DRAWER_TEST_ID)).toBeNull();

      fireEvent.click(screen.getByTestId(DRAWER_BACK_TEST_ID));
      expect(await screen.findByTestId(SUMMARY_DRAWER_TEST_ID)).toBeTruthy();
      expect(screen.queryByTestId(DRAWER_DETAIL_TEST_ID)).toBeNull();
      await waitFor(() =>
        expect(document.activeElement).toBe(screen.getByTestId(SUMMARY_OPEN_BUTTON_TEST_ID)),
      );

      fireEvent.click(screen.getByTestId(SUMMARY_OPEN_BUTTON_TEST_ID));
      expect(await screen.findByTestId(DRAWER_DETAIL_TEST_ID)).toBeTruthy();
      fireEvent.click(screen.getByTestId("background-work-drawer-close"));
      await waitFor(() => expect(screen.queryByTestId(DRAWER_DETAIL_TEST_ID)).toBeNull());
      expect(screen.queryByTestId(SUMMARY_DRAWER_TEST_ID)).toBeNull();
    });
  });

  it("lands on History when the inspected detail finishes while another job keeps running", async () => {
    await withPhoneViewport(async () => {
      mockWorkloads = [
        workload({ work_id: WORK_ID, state: "running" }),
        workload({ work_id: "work-2", state: "running", title: "Second job" }),
      ];
      const { rerender } = render(<BackgroundWorkChip sessionId={SESSION_ID} />);
      fireEvent.click(screen.getByTestId(CHIP_TEST_ID));
      fireEvent.click(await screen.findByTestId(SUMMARY_OPEN_BUTTON_TEST_ID));
      expect(await screen.findByTestId(DRAWER_DETAIL_TEST_ID)).toBeTruthy();

      mockWorkloads = [
        workload({ work_id: WORK_ID, state: "completed" }),
        workload({ work_id: "work-2", state: "running", title: "Second job" }),
      ];
      rerender(<BackgroundWorkChip sessionId={SESSION_ID} />);
      fireEvent.click(screen.getByTestId(DRAWER_BACK_TEST_ID));

      await waitFor(() => {
        expect(screen.getByTestId(TAB_HISTORY_TEST_ID).getAttribute(DATA_STATE_ATTR)).toBe(
          ACTIVE_TAB_STATE,
        );
      });
      expect(screen.getByTestId("background-workload-card-work-1")).toBeTruthy();
      await waitFor(() => {
        expect(screen.getByTestId("open-workload-work-1")).toBe(document.activeElement);
      });
    });
  });

  it("falls back to History and restores row focus after a summary detail finishes", async () => {
    await withPhoneViewport(async () => {
      mockWorkloads = [workload({ work_id: WORK_ID, state: "running" })];
      const { rerender } = render(<BackgroundWorkChip sessionId={SESSION_ID} />);
      fireEvent.click(screen.getByTestId(CHIP_TEST_ID));
      fireEvent.click(await screen.findByTestId(SUMMARY_OPEN_BUTTON_TEST_ID));
      expect(await screen.findByTestId(DRAWER_DETAIL_TEST_ID)).toBeTruthy();

      mockWorkloads = [workload({ work_id: WORK_ID, state: "completed" })];
      rerender(<BackgroundWorkChip sessionId={SESSION_ID} />);
      expect(screen.getByTestId(DRAWER_DETAIL_TEST_ID)).toBeTruthy();

      fireEvent.click(screen.getByTestId(DRAWER_BACK_TEST_ID));
      await waitFor(() => {
        expect(screen.getByTestId(TAB_HISTORY_TEST_ID).getAttribute(DATA_STATE_ATTR)).toBe(
          ACTIVE_TAB_STATE,
        );
      });
      expect(screen.getByTestId("background-workload-card-work-1")).toBeTruthy();
      await waitFor(() => {
        expect(screen.getByTestId("open-workload-work-1")).toBe(document.activeElement);
      });
    });
  });
});
describe("BackgroundWorkChip phone overview", () => {
  beforeEach(() => vi.clearAllMocks());
  afterEach(() => cleanup());

  it("keeps the phone summary and full-height overview on the shared tabs", async () => {
    await withPhoneViewport(async () => {
      mockWorkloads = [
        workload({ work_id: WORK_ID, state: "running" }),
        workload({ work_id: "work-2", state: "waiting", title: WAITING_TITLE }),
        workload({ work_id: "work-3", state: "unknown", title: UNKNOWN_TITLE }),
      ];
      render(<BackgroundWorkChip sessionId={SESSION_ID} />);

      fireEvent.click(screen.getByTestId(CHIP_TEST_ID));
      const summary = await screen.findByTestId(SUMMARY_TEST_ID);
      expect(summary.textContent).toContain(RUNNING_TITLE);
      expect(summary.textContent).not.toContain(WAITING_TITLE);

      fireEvent.click(screen.getByTestId("background-work-view-all-button"));
      expect(await screen.findByTestId(MOBILE_OVERVIEW_TEST_ID)).toBeTruthy();
      expect(screen.getByTestId(TAB_ACTIVE_TEST_ID).textContent).toBe("Active (2)");
      expect(screen.getByTestId(TAB_HISTORY_TEST_ID).textContent).toBe("History (1)");

      fireEvent.mouseDown(screen.getByTestId(TAB_HISTORY_TEST_ID));
      fireEvent.click(screen.getByTestId("open-workload-work-3"));
      expect(await screen.findByTestId(DRAWER_DETAIL_TEST_ID)).toBeTruthy();
      expect(screen.getByTestId("background-work-detail-title").textContent).toContain(
        UNKNOWN_TITLE,
      );
      expect(screen.getByTestId("background-work-drawer-title").textContent).toBe(UNKNOWN_TITLE);
      expect(screen.getByTestId("background-work-drawer-title").className).toContain("truncate");

      fireEvent.click(screen.getByTestId(DRAWER_BACK_TEST_ID));
      expect(screen.getByTestId(MOBILE_OVERVIEW_TEST_ID)).toBeTruthy();
      expect(screen.getByTestId(TAB_HISTORY_TEST_ID).getAttribute(DATA_STATE_ATTR)).toBe(
        ACTIVE_TAB_STATE,
      );

      fireEvent.click(screen.getByTestId("background-work-overview-close"));
      expect(
        screen.queryByTestId("background-work-drawer-content")?.getAttribute(DATA_STATE_ATTR),
      ).not.toBe("open");
    });
  });
});

describe("BackgroundWorkChip phone actions", () => {
  beforeEach(() => vi.clearAllMocks());
  afterEach(() => cleanup());

  it("offers capability-gated stop and interrupt actions in the phone detail", async () => {
    await withPhoneViewport(async () => {
      mockWorkloads = [
        workload({
          work_id: WORK_ID,
          state: "running",
          capabilities: {
            discovery: "snapshot",
            output: "stream",
            transcript: false,
            parentage: false,
            reasoning_summary: false,
            attributable_usage: false,
            actions: {
              stop: { supported: true, available: true },
              interrupt: { supported: false, available: false },
            },
          },
        }),
      ];
      render(<BackgroundWorkChip sessionId={SESSION_ID} />);
      fireEvent.click(screen.getByTestId(CHIP_TEST_ID));
      fireEvent.click(await screen.findByTestId(SUMMARY_OPEN_BUTTON_TEST_ID));
      expect(await screen.findByTestId(DRAWER_DETAIL_TEST_ID)).toBeTruthy();
      expect(screen.queryByTestId(INTERRUPT_BUTTON_TEST_ID)).toBeNull();
      fireEvent.click(screen.getByTestId(STOP_BUTTON_TEST_ID));
      expect(executeActionMock).toHaveBeenCalledWith({ work_id: WORK_ID, action: "stop" });
    });
  });

  it("copies the full wrapped phone command with a touch-sized action", async () => {
    const command = '  printf "first line"\n  echo "last line"  ';
    copyToClipboardMock.mockResolvedValue(true);
    await withPhoneViewport(async () => {
      mockWorkloads = [
        workload({ work_id: WORK_ID, title: "Capture build output", command, state: "running" }),
      ];
      render(<BackgroundWorkChip sessionId={SESSION_ID} />);
      fireEvent.click(screen.getByTestId(CHIP_TEST_ID));
      fireEvent.click(await screen.findByTestId(SUMMARY_OPEN_BUTTON_TEST_ID));
      expect(await screen.findByTestId(DRAWER_DETAIL_TEST_ID)).toBeTruthy();
      expect(screen.getByTestId(DETAIL_COMMAND_TEST_ID).textContent).toBe(command);

      const copyButton = screen.getByRole("button", { name: "Copy command" });
      expect(copyButton.className).toContain("h-11");
      fireEvent.click(copyButton);
      await waitFor(() => expect(copyToClipboardMock).toHaveBeenCalledWith(command));
      expect((await screen.findByRole("status")).textContent).toBe("Command copied");
    });
  });
});

describe("BackgroundWorkChip phone stop feedback", () => {
  beforeEach(() => vi.clearAllMocks());
  afterEach(() => cleanup());

  it("shows failed and uncertain stops in phone details and keeps stop usable", async () => {
    executeActionMock
      .mockResolvedValueOnce({ success: false, work_id: WORK_ID, action: "stop", uncertain: true })
      .mockResolvedValueOnce({ success: false, work_id: WORK_ID, action: "stop" })
      .mockResolvedValueOnce({ success: true, work_id: WORK_ID, action: "stop" });
    try {
      await withPhoneViewport(async () => {
        mockWorkloads = [workload({ work_id: WORK_ID, state: "running" })];
        render(<BackgroundWorkChip sessionId={SESSION_ID} />);
        fireEvent.click(screen.getByTestId(CHIP_TEST_ID));
        fireEvent.click(await screen.findByTestId(SUMMARY_OPEN_BUTTON_TEST_ID));
        expect(await screen.findByTestId(DRAWER_DETAIL_TEST_ID)).toBeTruthy();
        const stopButton = screen.getByTestId(STOP_BUTTON_TEST_ID);
        const error = () => screen.getByTestId("background-work-detail-error").textContent;
        fireEvent.click(stopButton);
        await waitFor(() =>
          expect(error()).toBe(
            "The Stop result is uncertain. Check the job status before trying again.",
          ),
        );
        expect(stopButton.hasAttribute("disabled")).toBe(false);
        fireEvent.click(stopButton);
        await waitFor(() => expect(error()).toBe("Action failed"));
        fireEvent.click(stopButton);
        await waitFor(() =>
          expect(screen.queryByTestId("background-work-detail-error")).toBeNull(),
        );
        expect(executeActionMock).toHaveBeenCalledTimes(3);
      });
    } finally {
      executeActionMock.mockResolvedValue({ success: true });
    }
  });
});

describe("BackgroundWorkMobilePanel", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  afterEach(() => {
    cleanup();
  });

  it("opens the independent Panels surface on History and closes through its invoker", () => {
    mockWorkloads = [workload({ work_id: WORK_ID, state: "unknown", title: UNKNOWN_TITLE })];
    const onClose = vi.fn();
    render(<BackgroundWorkMobilePanel sessionId={SESSION_ID} onClose={onClose} />);

    expect(screen.getByTestId(MOBILE_OVERVIEW_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId(TAB_HISTORY_TEST_ID).getAttribute(DATA_STATE_ATTR)).toBe(
      ACTIVE_TAB_STATE,
    );
    expect(screen.getByTestId(CARD_WORK_1_TEST_ID)).toBeTruthy();

    fireEvent.click(screen.getByTestId("background-work-overview-close"));
    expect(onClose).toHaveBeenCalledOnce();
  });
});

describe("command wait summary", () => {
  afterEach(cleanup);

  it("uses each covered job once and discards finished rows when the wait clears", async () => {
    mockWorkloads = [
      workload(),
      workload({ work_id: "failed", state: "failed", title: "Failed build" }),
      workload({ work_id: "older", state: "completed", title: "Older result" }),
    ];
    const { rerender } = render(
      <BackgroundWorkChip
        sessionId={SESSION_ID}
        commandWait={{
          phase: "live",
          active: 1,
          live_work_ids: [WORK_ID],
          finished_work_ids: ["failed"],
          completed: 0,
          failed: 1,
          interrupted: 0,
          started: 1,
          observed: 2,
        }}
      />,
    );
    const chip = screen.getByTestId(CHIP_TEST_ID);
    expect(chip.textContent).toBe("1 background");
    fireEvent.click(chip);
    const list = await screen.findByTestId(SUMMARY_TEST_ID);
    expect(list.textContent).toContain("Failed build");
    expect(list.textContent).not.toContain("Older result");
    expect(screen.getAllByTestId(SUMMARY_OPEN_BUTTON_TEST_ID)).toHaveLength(1);
    rerender(<BackgroundWorkChip sessionId={SESSION_ID} />);
    expect(list.textContent).not.toContain("Failed build");
  });
});
