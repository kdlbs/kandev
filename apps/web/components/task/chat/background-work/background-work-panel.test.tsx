/* eslint-disable max-lines -- background-work panel regressions share one mock harness. */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { Message } from "@/lib/types/http";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { AgentView } from "@/lib/subagents/subagent-views";
import { BackgroundWorkPanel } from "./background-work-panel";
import { WorkloadCard } from "./background-work-overview";

const COPY_COMMAND_LABEL = "Copy command";
const SHOW_COMMAND_LABEL = "Show command";
const HIDE_COMMAND_LABEL = "Hide command";
const BUILD_RELEASE_TITLE = "Build release artifacts";
const copyToClipboardMock = vi.hoisted(() => vi.fn());
vi.mock("@/lib/utils/copy-to-clipboard", () => ({ copyToClipboard: copyToClipboardMock }));

const addBackgroundWorkPanel = vi.fn();
const getDockviewPanel = vi.fn();
const setDockviewPanelTitle = vi.fn();
vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: {
    getState: () => ({
      addBackgroundWorkPanel,
      api: { getPanel: getDockviewPanel },
    }),
  },
}));

const WORK_ID = "work-1";
const SESSION_ID = "session-1";
const WORK_TITLE = "Build Watcher";
const TAB_ACTIVE_TEST_ID = "background-work-tab-active";
const TAB_HISTORY_TEST_ID = "background-work-tab-history";
const UNKNOWN_TITLE = "Unknown poller";
const CARD_WORK_1_TEST_ID = "background-workload-card-work-1";
const DETAIL_COMMAND_TEST_ID = "background-work-detail-command";
const DETAIL_ERROR_TEST_ID = "background-work-detail-error";
const STOP_BUTTON_TEST_ID = "stop-workload-button";
const INTERRUPT_BUTTON_TEST_ID = "interrupt-workload-button";
const ACTIVE_TAB_STATE = "active";
const DATA_STATE_ATTR = "data-state";

let mockWorkloads: WorkloadRunObservation[] = [];
const mockLoading = false;
const executeActionMock = vi.fn().mockResolvedValue({ success: true });
const fetchWorkloadsMock = vi.fn().mockResolvedValue(undefined);
const subagentMocks = vi.hoisted(() => ({
  agents: [] as AgentView[],
  card: null as Message | null,
  messages: [] as Message[],
}));

vi.mock("@/hooks/domains/session/use-subagents", () => ({
  useSubagents: () => ({
    agents: subagentMocks.agents,
    counts: { running: 0, failed: 0 },
    isInitialLoading: false,
    loadError: false,
    reload: vi.fn(),
  }),
}));

vi.mock("@/hooks/domains/session/use-subagent-messages", () => ({
  useSubagentMessages: () => ({
    card: subagentMocks.card,
    messages: subagentMocks.messages,
    hasMore: false,
    isLoading: false,
    isLoadingOlder: false,
    loadError: false,
    loadOlder: vi.fn(),
    reload: vi.fn(),
  }),
}));

vi.mock("@/hooks/use-file-editors", () => ({
  useFileEditors: () => ({ openFile: vi.fn() }),
}));

vi.mock("@/components/shared/task-markdown-file-link-provider", () => ({
  TaskMarkdownFileLinkProvider: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("@/components/task/chat/messages/chat-pr-cards", () => ({
  ChatPrMarkdown: ({ content }: { content: string }) => <div>{content}</div>,
}));
let mockProcessGroupHandles: Record<string, string> = {};
let mockUnreportedProcessGroups = new Set<string>();
let mockProcessGroupStatus: "known" | "unknown" | "not_applicable" | null = null;
let mockProcessGroupHoldRevision: string | undefined;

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
      hasActiveWork: active > 0,
      hasHistory: mockWorkloads.length > 0,
      isLoading: mockLoading,
      isInitialLoading: mockLoading,
      executeAction: executeActionMock,
      setActiveWorkload: vi.fn(),
      fetchWorkloads: fetchWorkloadsMock,
      turnProcessGroupHandlesByWorkId: mockProcessGroupHandles,
      unreportedTurnProcessGroupWorkIds: mockUnreportedProcessGroups,
      turnProcessGroupStatus: mockProcessGroupStatus,
      turnProcessGroupHoldRevision: mockProcessGroupHoldRevision,
    };
  },
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      tasks: { activeSessionId: SESSION_ID },
      taskSessions: { items: {} },
      backgroundWork: { workloadsBySessionId: {} },
      turns: { activeBySession: {} },
    }),
}));

let mockSessionMessages: Message[] = [];
vi.mock("@/hooks/domains/session/use-workload-activity-history", () => ({
  useWorkloadActivityHistory: () => ({
    messages: mockSessionMessages,
    sourceCardLoaded: true,
    loading: false,
    hasOlder: false,
    failed: false,
  }),
}));
vi.mock("@/components/task/chat/message-renderer", () => ({
  MessageRenderer: ({ comment }: { comment: Message }) => (
    <div data-testid={`activity-item-${comment.id}`}>{comment.content}</div>
  ),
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

function resetPanelTestState() {
  vi.clearAllMocks();
  mockWorkloads = [workload()];
  mockProcessGroupHandles = {};
  mockUnreportedProcessGroups = new Set();
  mockProcessGroupStatus = null;
  mockProcessGroupHoldRevision = undefined;
  mockSessionMessages = [];
  subagentMocks.agents = [];
  subagentMocks.card = null;
  subagentMocks.messages = [];
}

describe("BackgroundWorkPanel overview entry", () => {
  beforeEach(resetPanelTestState);
  afterEach(cleanup);

  it("renders overview when no workId is passed", () => {
    render(<BackgroundWorkPanel panelId="background-work" params={{}} />);

    expect(screen.getByTestId("background-work-overview-panel")).toBeTruthy();
    expect(screen.getByTestId(CARD_WORK_1_TEST_ID)).toBeTruthy();
  });
});

describe("BackgroundWorkPanel detail actions", () => {
  beforeEach(resetPanelTestState);
  afterEach(cleanup);

  it("renders detail view with actions and output when workId is given", async () => {
    render(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);

    expect(screen.getByTestId("background-work-detail-work-1")).toBeTruthy();
    expect(screen.getByText("Listening for changes...")).toBeTruthy();

    const stopBtn = screen.getByTestId(STOP_BUTTON_TEST_ID);
    fireEvent.click(stopBtn);

    expect(executeActionMock).toHaveBeenCalledWith({
      work_id: WORK_ID,
      action: "stop",
    });
  });

  it("stops a process-group command with its opaque handle and refreshes the snapshot", async () => {
    const processWorkId = "turn-process-group:opaque-handle";
    mockWorkloads = [
      workload({
        work_id: processWorkId,
        title: "sleep 32",
        command: "sleep 32",
        output: "",
      }),
    ];
    mockProcessGroupHandles = { [processWorkId]: "opaque-handle" };
    mockProcessGroupHoldRevision = "hold-revision";
    mockUnreportedProcessGroups = new Set([processWorkId]);
    render(
      <BackgroundWorkPanel
        panelId="background-work:turn-process-group"
        params={{ workId: processWorkId }}
      />,
    );

    expect(screen.getByTestId(STOP_BUTTON_TEST_ID).textContent).toContain("Stop command");
    fireEvent.click(screen.getByTestId(STOP_BUTTON_TEST_ID));

    await waitFor(() => {
      expect(executeActionMock).toHaveBeenCalledWith({
        work_id: processWorkId,
        action: "stop",
        run_id: "hold-revision",
        data: "kandev_process_group:opaque-handle",
      });
      expect(fetchWorkloadsMock).toHaveBeenCalledOnce();
    });
  });
});

describe("BackgroundWorkPanel detail input and failures", () => {
  beforeEach(resetPanelTestState);
  afterEach(cleanup);

  it("keeps write input available without labeling the job read-only", () => {
    mockWorkloads = [
      workload({
        capabilities: {
          discovery: "snapshot",
          output: "stream",
          transcript: false,
          parentage: false,
          reasoning_summary: false,
          attributable_usage: false,
          actions: { write_input: { supported: true, available: true } },
        },
      }),
    ];
    render(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);

    expect(screen.getByPlaceholderText("Input...")).toBeTruthy();
    expect(screen.queryByTestId("background-work-actions-unavailable")).toBeNull();
  });

  it("keeps an explicit supported write-input control", () => {
    render(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);
    expect(screen.getByPlaceholderText("Input...")).toBeTruthy();
  });

  it("shows a failed stop and keeps the control usable", async () => {
    executeActionMock
      .mockResolvedValueOnce({ success: false, work_id: WORK_ID, action: "stop" })
      .mockResolvedValueOnce({ success: true, work_id: WORK_ID, action: "stop" });
    render(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);

    const stopButton = screen.getByTestId(STOP_BUTTON_TEST_ID);
    fireEvent.click(stopButton);
    await waitFor(() =>
      expect(screen.getByTestId(DETAIL_ERROR_TEST_ID).textContent).toBe("Action failed"),
    );
    expect(stopButton.hasAttribute("disabled")).toBe(false);

    fireEvent.click(stopButton);
    await waitFor(() => expect(screen.queryByTestId(DETAIL_ERROR_TEST_ID)).toBeNull());
    expect(executeActionMock).toHaveBeenCalledTimes(2);
    executeActionMock.mockResolvedValue({ success: true });
  });

  it("shows an uncertain stop separately and keeps the control usable", async () => {
    executeActionMock
      .mockResolvedValueOnce({
        success: false,
        work_id: WORK_ID,
        action: "stop",
        uncertain: true,
      })
      .mockResolvedValueOnce({ success: true, work_id: WORK_ID, action: "stop" });
    render(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);

    const stopButton = screen.getByTestId(STOP_BUTTON_TEST_ID);
    fireEvent.click(stopButton);
    await waitFor(() =>
      expect(screen.getByTestId(DETAIL_ERROR_TEST_ID).textContent).toBe(
        "The Stop result is uncertain. Check the job status before trying again.",
      ),
    );
    expect(stopButton.hasAttribute("disabled")).toBe(false);

    fireEvent.click(stopButton);
    await waitFor(() => expect(screen.queryByTestId(DETAIL_ERROR_TEST_ID)).toBeNull());
    expect(executeActionMock).toHaveBeenCalledTimes(2);
    executeActionMock.mockResolvedValue({ success: true });
  });
});

describe("BackgroundWorkPanel capabilities and status", () => {
  beforeEach(resetPanelTestState);
  afterEach(cleanup);

  it("hides unsupported controls instead of inferring them", () => {
    mockWorkloads = [
      workload({
        capabilities: {
          discovery: "events_only",
          output: "none",
          transcript: false,
          parentage: false,
          reasoning_summary: false,
          attributable_usage: false,
        },
        output: undefined,
      }),
    ];
    render(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);

    expect(screen.queryByTestId(STOP_BUTTON_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(INTERRUPT_BUTTON_TEST_ID)).toBeNull();
    expect(screen.getByTestId("background-work-actions-unavailable")).toBeTruthy();
    expect(screen.getByText("Output is not available for this job")).toBeTruthy();
  });

  it("shows the retained exit status for a failed job", () => {
    mockWorkloads = [
      workload({
        state: "failed",
        exit_code: 2,
        output: "checks failed",
        capabilities: {
          discovery: "snapshot",
          output: "snapshot",
          transcript: false,
          parentage: false,
          reasoning_summary: false,
          attributable_usage: false,
          actions: {
            stop: { supported: false, available: false },
          },
        },
      }),
    ];
    render(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);

    const state = screen.getByTestId("background-work-state-work-1");
    expect(state.textContent).toBe("Failed");
    expect(state.getAttribute("data-variant")).toBe("outline");
    expect(screen.getByText("Exit 2")).toBeTruthy();
    expect(screen.getByText("checks failed")).toBeTruthy();
    expect(screen.queryByTestId(STOP_BUTTON_TEST_ID)).toBeNull();
  });

  it("shows nonzero failure exit codes in history rows and keeps Failed accessible", () => {
    const workloads = [
      workload({ work_id: "exit-2", state: "failed", exit_code: 2 }),
      workload({ work_id: "no-exit", state: "failed", exit_code: undefined }),
      workload({ work_id: "exit-0", state: "failed", exit_code: 0 }),
    ];
    render(
      <ul>
        {workloads.map((work) => (
          <WorkloadCard key={work.work_id} workload={work} onOpenWorkload={vi.fn()} />
        ))}
      </ul>,
    );

    const exit2 = screen.getByTestId("background-work-state-exit-2");
    expect(exit2.textContent).toBe("Exit 2");
    expect(exit2.getAttribute("data-variant")).toBe("outline");
    expect(screen.getByTestId("background-work-state-no-exit").textContent).toBe("Failed");
    expect(screen.getByTestId("background-work-state-exit-0").textContent).toBe("Failed");
    expect(screen.getAllByRole("button", { name: /Failed/ })).toHaveLength(3);
  });
});

describe("BackgroundWorkPanel child activity", () => {
  beforeEach(resetPanelTestState);
  afterEach(cleanup);

  it("renders agent details instead of the terminal Activity for a subagent workload", () => {
    const childCallId = "child-call";
    const subagent = workload({
      kind: "subagent",
      title: "Check",
      source_call_id: childCallId,
      output: "Checking callers next.",
      capabilities: {
        discovery: "events_only",
        output: "stream",
        transcript: true,
        parentage: false,
        reasoning_summary: false,
        attributable_usage: false,
      },
    });
    mockWorkloads = [subagent];
    subagentMocks.agents = [
      {
        id: childCallId,
        title: "Check",
        state: "running",
        hasDetails: true,
        depth: 0,
        workload: subagent,
      },
    ];
    render(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);

    expect(screen.getByTestId("agent-detail-panel")).toBeTruthy();
    expect(screen.getByTestId("agent-detail-title").textContent).toBe("Check");
    expect(screen.queryByTestId("background-work-activity")).toBeNull();
    expect(screen.queryByTestId("background-work-detail-scroll")).toBeNull();
  });
});

describe("BackgroundWorkPanel restored tabs", () => {
  beforeEach(resetPanelTestState);
  afterEach(cleanup);

  it("updates a restored raw-command tab title while preserving the original detail command", async () => {
    const rawTitle = "timeout 35 sprite exec -- bash -lc 'echo original command'";
    const command = "timeout 35 sprite exec -- bash -lc 'echo exact executable command'";
    mockWorkloads = [workload({ title: rawTitle, command })];
    getDockviewPanel.mockReturnValue({
      title: rawTitle,
      api: { setTitle: setDockviewPanelTitle },
    });

    render(
      <BackgroundWorkPanel
        panelId="background-work:session-1:work-1"
        params={{ workId: WORK_ID }}
      />,
    );

    await waitFor(() =>
      expect(setDockviewPanelTitle).toHaveBeenCalledWith("sprite exec (35s limit)"),
    );
    expect(screen.getByTestId("background-work-detail-command-preview").textContent).toBe(command);
  });
});

describe("BackgroundWorkPanel initial overview state", () => {
  beforeEach(resetPanelTestState);
  afterEach(cleanup);

  it("defaults the overview to Active and separates History by state", () => {
    mockWorkloads = [
      workload({ work_id: WORK_ID, state: "running" }),
      workload({ work_id: "work-2", state: "waiting", title: "Waiting agent", kind: "subagent" }),
      workload({ work_id: "work-3", state: "unknown", title: UNKNOWN_TITLE }),
      workload({ work_id: "work-4", state: "completed", title: "Finished job" }),
    ];
    render(<BackgroundWorkPanel panelId="background-work" params={{}} />);

    expect(screen.getByTestId(TAB_ACTIVE_TEST_ID).textContent).toBe("Active (1)");
    expect(screen.getByTestId(TAB_HISTORY_TEST_ID).textContent).toBe("History (2)");
    expect(screen.getByTestId(CARD_WORK_1_TEST_ID)).toBeTruthy();
    expect(screen.queryByTestId("background-workload-card-work-2")).toBeNull();
    expect(screen.queryByTestId("background-workload-card-work-3")).toBeNull();
    expect(screen.queryByTestId("background-workload-card-work-4")).toBeNull();

    fireEvent.mouseDown(screen.getByTestId(TAB_HISTORY_TEST_ID));
    expect(screen.getByTestId("background-workload-card-work-4")).toBeTruthy();
    expect(screen.getByTestId("background-work-state-work-3").textContent).toBe("Unknown");
    expect(screen.getByTestId("background-work-state-work-4").textContent).toBe("Completed");
  });

  it("opens History first when no active work exists", () => {
    mockWorkloads = [
      workload({ work_id: WORK_ID, state: "unknown", title: UNKNOWN_TITLE }),
      workload({ work_id: "work-2", state: "failed", title: "Failed job" }),
    ];
    render(<BackgroundWorkPanel panelId="background-work" params={{}} />);

    expect(screen.getByTestId(TAB_HISTORY_TEST_ID).getAttribute(DATA_STATE_ATTR)).toBe(
      ACTIVE_TAB_STATE,
    );
    expect(screen.getByTestId(CARD_WORK_1_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId("background-workload-card-work-2")).toBeTruthy();
  });
});

describe("BackgroundWorkPanel overview updates", () => {
  beforeEach(resetPanelTestState);
  afterEach(cleanup);

  it("shows the inspection notice only when process-group coverage is unknown", () => {
    mockProcessGroupStatus = "unknown";
    const { rerender } = render(<BackgroundWorkPanel panelId="background-work" params={{}} />);

    expect(
      screen.getByTestId("background-work-overview").getAttribute("data-process-groups-status"),
    ).toBe("unknown");
    expect(screen.getByTestId("turn-process-groups-unknown")).toBeTruthy();

    mockProcessGroupStatus = "known";
    rerender(<BackgroundWorkPanel panelId="background-work" params={{}} />);

    expect(
      screen.getByTestId("background-work-overview").getAttribute("data-process-groups-status"),
    ).toBe("known");
    expect(screen.queryByTestId("turn-process-groups-unknown")).toBeNull();
  });

  it("searches the selected tab and keeps counts independent from the query", () => {
    mockWorkloads = [
      workload({ work_id: WORK_ID, state: "running", title: "Build watcher" }),
      workload({ work_id: "work-2", state: "running", title: "Review auth", kind: "monitor" }),
      workload({ work_id: "work-3", state: "completed", title: "Build once more" }),
    ];
    render(<BackgroundWorkPanel panelId="background-work" params={{}} />);

    fireEvent.change(screen.getByTestId("background-work-search"), {
      target: { value: "review" },
    });

    expect(screen.getByTestId(TAB_ACTIVE_TEST_ID).textContent).toBe("Active (2)");
    expect(screen.getByTestId(TAB_HISTORY_TEST_ID).textContent).toBe("History (1)");
    expect(screen.getByTestId("background-workload-card-work-2")).toBeTruthy();
    expect(screen.queryByTestId(CARD_WORK_1_TEST_ID)).toBeNull();

    fireEvent.change(screen.getByTestId("background-work-search"), {
      target: { value: "missing" },
    });
    expect(screen.getByTestId("background-work-empty").textContent).toBe(
      "No matching background work.",
    );
  });

  it("keeps the selected tab after live membership changes", () => {
    mockWorkloads = [workload({ work_id: WORK_ID, state: "running" })];
    const { rerender } = render(<BackgroundWorkPanel panelId="background-work" params={{}} />);
    fireEvent.mouseDown(screen.getByTestId(TAB_HISTORY_TEST_ID));
    expect(screen.getByTestId("background-work-empty").textContent).toBe(
      "No background work history.",
    );

    mockWorkloads = [workload({ work_id: WORK_ID, state: "completed" })];
    rerender(<BackgroundWorkPanel panelId="background-work" params={{}} />);

    expect(screen.getByTestId(TAB_HISTORY_TEST_ID).getAttribute(DATA_STATE_ATTR)).toBe(
      ACTIVE_TAB_STATE,
    );
    expect(screen.getByTestId(CARD_WORK_1_TEST_ID)).toBeTruthy();
  });

  it("clears the empty-output notice when readable output arrives", () => {
    mockWorkloads = [workload({ output: undefined })];
    const { rerender } = render(<BackgroundWorkPanel panelId="background-work" params={{}} />);

    expect(screen.getByTestId(CARD_WORK_1_TEST_ID).textContent).toContain("No output");

    mockWorkloads = [workload({ output: "Build started" })];
    rerender(<BackgroundWorkPanel panelId="background-work" params={{}} />);

    expect(screen.getByTestId(CARD_WORK_1_TEST_ID).textContent).not.toContain("No output");
  });
});

describe("BackgroundWorkPanel command controls", () => {
  beforeEach(resetPanelTestState);
  afterEach(cleanup);

  it("previews, expands, and copies the original shell command", async () => {
    const command = '  npm run build --watch --filter="long-package"\necho done  ';
    copyToClipboardMock.mockResolvedValue(true);
    mockWorkloads = [workload({ title: BUILD_RELEASE_TITLE, command, state: "running" })];
    render(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);

    const commandPreview = screen.getByTestId("background-work-detail-command-preview");
    expect(commandPreview.textContent).toBe(command);
    expect(commandPreview.className).toContain("truncate");
    expect(screen.getByTestId("background-work-detail-toolbar")).toBeTruthy();
    expect(screen.getByRole("button", { name: SHOW_COMMAND_LABEL })).toBeTruthy();
    expect(screen.getByRole("button", { name: COPY_COMMAND_LABEL })).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: COPY_COMMAND_LABEL }));
    await waitFor(() => expect(copyToClipboardMock).toHaveBeenNthCalledWith(1, command));
    expect((await screen.findByRole("status")).textContent).toBe("Command copied");

    fireEvent.click(screen.getByRole("button", { name: SHOW_COMMAND_LABEL }));
    const detailCommand = screen.getByTestId(DETAIL_COMMAND_TEST_ID);
    expect(detailCommand.textContent).toBe(command);
    expect(detailCommand.className).toContain("[overflow-wrap:anywhere]");
    const scroll = screen.getByTestId("background-work-detail-scroll");
    expect(scroll.contains(detailCommand)).toBe(true);
    expect(screen.getByRole("button", { name: HIDE_COMMAND_LABEL })).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: COPY_COMMAND_LABEL }));
    await waitFor(() => expect(copyToClipboardMock).toHaveBeenNthCalledWith(2, command));
  });

  it("resets disclosure and ignores late copy feedback when a run changes", async () => {
    const firstCommand = "npm run build --watch";
    const nextCommand = "npm run verify";
    let finishFirstCopy: ((copied: boolean) => void) | undefined;
    copyToClipboardMock
      .mockImplementationOnce(
        () =>
          new Promise<boolean>((resolve) => {
            finishFirstCopy = resolve;
          }),
      )
      .mockResolvedValueOnce(true);
    mockWorkloads = [workload({ run_id: "run-first", command: firstCommand })];
    const { rerender } = render(
      <BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />,
    );

    fireEvent.click(screen.getByRole("button", { name: SHOW_COMMAND_LABEL }));
    expect(screen.getByRole("button", { name: HIDE_COMMAND_LABEL })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: COPY_COMMAND_LABEL }));
    await waitFor(() => expect(copyToClipboardMock).toHaveBeenNthCalledWith(1, firstCommand));

    mockWorkloads = [workload({ run_id: "run-next", title: "Replacement job" })];
    rerender(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);
    expect(screen.queryByRole("status")).toBeNull();
    expect(screen.queryByRole("button", { name: COPY_COMMAND_LABEL })).toBeNull();

    mockWorkloads = [
      workload({ run_id: "run-next", title: "Replacement job", command: nextCommand }),
    ];
    rerender(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);
    expect(screen.getByRole("button", { name: SHOW_COMMAND_LABEL })).toBeTruthy();
    expect(screen.queryByRole("button", { name: HIDE_COMMAND_LABEL })).toBeNull();
    expect(screen.queryByRole("status")).toBeNull();

    await act(async () => finishFirstCopy?.(true));
    expect(screen.queryByRole("status")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: COPY_COMMAND_LABEL }));
    await waitFor(() => expect(copyToClipboardMock).toHaveBeenNthCalledWith(2, nextCommand));
    expect((await screen.findByRole("status")).textContent).toBe("Command copied");
  });

  it("reports copy failures and omits command controls for non-shell work", async () => {
    const command = "npm run check";
    copyToClipboardMock.mockResolvedValue(false);
    mockWorkloads = [
      workload({ title: "Run package checks", command, kind: "shell", state: "running" }),
    ];
    const { rerender } = render(
      <BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />,
    );

    fireEvent.click(screen.getByRole("button", { name: COPY_COMMAND_LABEL }));
    expect((await screen.findByRole("status")).textContent).toBe("Could not copy command");

    mockWorkloads = [workload({ title: "Review child result", kind: "monitor" })];
    rerender(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);
    expect(screen.queryByRole("button", { name: COPY_COMMAND_LABEL })).toBeNull();
    expect(screen.queryByRole("button", { name: SHOW_COMMAND_LABEL })).toBeNull();
  });

  it("does not offer to copy a legacy shell title without an exact command", () => {
    mockWorkloads = [workload({ title: BUILD_RELEASE_TITLE, kind: "shell", state: "running" })];
    render(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: WORK_ID }} />);

    expect(screen.getByTestId("background-work-detail-title").textContent).toBe(
      BUILD_RELEASE_TITLE,
    );
    expect(screen.queryByRole("button", { name: COPY_COMMAND_LABEL })).toBeNull();
    expect(screen.queryByRole("button", { name: SHOW_COMMAND_LABEL })).toBeNull();
  });
});

describe("BackgroundWorkPanel tab semantics", () => {
  beforeEach(resetPanelTestState);
  afterEach(cleanup);

  it("links each tab to its panel and supports keyboard navigation", async () => {
    mockWorkloads = [
      workload({ work_id: WORK_ID, state: "running" }),
      workload({ work_id: "work-2", state: "completed" }),
    ];
    render(<BackgroundWorkPanel panelId="background-work" params={{}} />);

    const activeTab = screen.getByTestId(TAB_ACTIVE_TEST_ID);
    const activePanelId = activeTab.getAttribute("aria-controls");
    expect(activePanelId).toBeTruthy();
    const activePanel = document.getElementById(activePanelId!);
    expect(activePanel?.getAttribute("role")).toBe("tabpanel");
    expect(activePanel?.getAttribute("aria-labelledby")).toBe(activeTab.id);

    activeTab.focus();
    fireEvent.keyDown(activeTab, { key: "ArrowRight" });

    const historyTab = screen.getByTestId(TAB_HISTORY_TEST_ID);
    await waitFor(() => {
      expect(historyTab.getAttribute("data-state")).toBe(ACTIVE_TAB_STATE);
    });
    const historyPanelId = historyTab.getAttribute("aria-controls");
    expect(historyPanelId).toBeTruthy();
    const historyPanel = document.getElementById(historyPanelId!);
    expect(historyPanel?.getAttribute("role")).toBe("tabpanel");
    expect(historyPanel?.getAttribute("aria-labelledby")).toBe(historyTab.id);
  });
});
