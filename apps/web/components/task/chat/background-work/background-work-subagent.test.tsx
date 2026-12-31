import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { Message } from "@/lib/types/http";
import type { AgentView } from "@/lib/subagents/subagent-views";
import { BackgroundWorkPanel } from "./background-work-panel";
import { BackgroundWorkMobilePanel } from "./background-work-mobile-surface";

const SESSION = "session-1";
const SUBAGENT_WORK = "sub-work";
const SHELL_WORK = "shell-work";
const SHELL_TITLE = "Build watcher";
const REVIEW_TITLE = "Review auth";

const store = vi.hoisted(() => ({
  workloads: [] as WorkloadRunObservation[],
  agents: [] as AgentView[],
  card: null as Message | null,
  messages: [] as Message[],
}));

vi.mock("@/hooks/domains/session/use-background-work", () => ({
  useBackgroundWork: () => ({
    workloads: store.workloads,
    runningWorkloads: store.workloads.filter((work) => work.state === "running"),
    activeWorkloads: store.workloads.filter((work) => ["running", "waiting"].includes(work.state)),
    historyWorkloads: store.workloads.filter(
      (work) => !["running", "waiting"].includes(work.state),
    ),
    totalCount: 0,
    totalJobCount: store.workloads.length,
    runningCount: store.workloads.filter((work) => work.state === "running").length,
    waitingCount: 0,
    unknownCount: 0,
    hasActiveWork: true,
    hasHistory: store.workloads.length > 0,
    isLoading: false,
    isInitialLoading: false,
    loadError: false,
    executeAction: vi.fn().mockResolvedValue({ success: true }),
    setActiveWorkload: vi.fn(),
    fetchWorkloads: vi.fn().mockResolvedValue(undefined),
    turnProcessGroupHandlesByWorkId: {},
    unreportedTurnProcessGroupWorkIds: new Set<string>(),
    turnProcessGroupStatus: null,
    turnProcessGroupHoldRevision: undefined,
  }),
}));

vi.mock("@/hooks/domains/session/use-subagents", () => ({
  useSubagents: () => ({
    agents: store.agents,
    counts: { running: 0, failed: 0 },
    isInitialLoading: false,
    loadError: false,
    reload: vi.fn(),
  }),
}));

vi.mock("@/hooks/domains/session/use-subagent-messages", () => ({
  useSubagentMessages: () => ({
    card: store.card,
    messages: store.messages,
    hasMore: false,
    isLoading: false,
    isLoadingOlder: false,
    loadError: false,
    loadOlder: vi.fn(),
    reload: vi.fn(),
  }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      tasks: { activeSessionId: SESSION },
      taskSessions: { items: {} },
      backgroundWork: { workloadsBySessionId: {} },
      turns: { activeBySession: {} },
    }),
}));

vi.mock("@/components/task/chat/message-renderer", () => ({
  MessageRenderer: ({ comment }: { comment: Message }) => (
    <div data-testid={`agent-message-${comment.id}`}>{comment.content}</div>
  ),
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

vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: {
    getState: () => ({ api: undefined }),
  },
}));

function workload(overrides: Partial<WorkloadRunObservation> = {}): WorkloadRunObservation {
  return {
    work_id: SHELL_WORK,
    title: SHELL_TITLE,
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

function subagentWorkload(overrides: Partial<WorkloadRunObservation> = {}): WorkloadRunObservation {
  return workload({
    work_id: SUBAGENT_WORK,
    title: REVIEW_TITLE,
    kind: "subagent",
    source_call_id: "call-sub",
    output: "terminal output that should not render",
    capabilities: {
      discovery: "events_only",
      output: "stream",
      transcript: true,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
    },
    ...overrides,
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  store.workloads = [
    workload(),
    workload({ work_id: "shell-history", title: "Old build", state: "completed" }),
    subagentWorkload(),
    subagentWorkload({ work_id: "sub-waiting", state: "waiting", title: "Waiting agent" }),
  ];
  store.agents = [
    {
      id: "call-sub",
      title: REVIEW_TITLE,
      state: "running",
      hasDetails: true,
      depth: 0,
      workload: subagentWorkload(),
    },
  ];
  store.card = {
    id: "card",
    session_id: SESSION as Message["session_id"],
    task_id: "task-1" as Message["task_id"],
    author_type: "agent",
    type: "tool_call",
    content: REVIEW_TITLE,
    created_at: "2026-12-30T10:00:00Z",
    metadata: {
      tool_call_id: "call-sub",
      normalized: {
        subagent_task: {
          description: REVIEW_TITLE,
          prompt: "Inspect the auth flow",
        },
      },
    } as Message["metadata"],
  };
  store.messages = [
    {
      id: "child-message",
      session_id: SESSION as Message["session_id"],
      task_id: "task-1" as Message["task_id"],
      author_type: "agent",
      type: "message",
      content: "Child detail from agent",
      created_at: "2026-12-30T10:00:01Z",
      metadata: { parent_tool_call_id: "call-sub" },
    },
  ];
});

afterEach(cleanup);

describe("background work excludes subagent workloads", () => {
  it("does not list or count subagent workloads in the desktop overview", () => {
    render(<BackgroundWorkPanel panelId="background-work" params={{ sessionId: SESSION }} />);

    expect(screen.getByTestId("background-workload-card-shell-work")).toBeTruthy();
    expect(screen.queryByTestId("background-workload-card-shell-history")).toBeNull();
    expect(screen.queryByTestId(`background-workload-card-${SUBAGENT_WORK}`)).toBeNull();
    expect(screen.queryByTestId("background-workload-card-sub-waiting")).toBeNull();
    expect(screen.getByTestId("background-work-tab-active").textContent).toBe("Active (1)");
    expect(screen.getByTestId("background-work-tab-history").textContent).toBe("History (1)");
    fireEvent.mouseDown(screen.getByTestId("background-work-tab-history"));
    expect(screen.getByTestId("background-workload-card-shell-history")).toBeTruthy();
    expect(screen.queryByTestId("background-workload-card-sub-waiting")).toBeNull();
  });

  it("does not list or count subagent workloads in the phone overview", () => {
    render(<BackgroundWorkMobilePanel sessionId={SESSION} onClose={vi.fn()} />);

    expect(screen.getByTestId(`open-workload-${SHELL_WORK}`)).toBeTruthy();
    expect(screen.queryByTestId(`open-workload-${SUBAGENT_WORK}`)).toBeNull();
    expect(screen.queryByTestId("open-workload-sub-waiting")).toBeNull();
    expect(screen.getByTestId("background-work-tab-active").textContent).toBe("Active (1)");
    expect(screen.getByTestId("background-work-tab-history").textContent).toBe("History (1)");
  });

  it("shows agent details instead of the terminal view in a saved subagent tab", () => {
    store.workloads = [subagentWorkload()];
    render(
      <BackgroundWorkPanel
        panelId={`background-work:${SESSION}:${SUBAGENT_WORK}`}
        params={{ sessionId: SESSION, workId: SUBAGENT_WORK }}
      />,
    );

    expect(screen.getByTestId("agent-detail-panel")).toBeTruthy();
    expect(screen.getByTestId("agent-detail-title").textContent).toBe(REVIEW_TITLE);
    expect(screen.getByRole("button", { name: "Prompt" })).toBeTruthy();
    expect(screen.getByText("Child detail from agent")).toBeTruthy();
    expect(screen.getByTestId(`agent-detail-output`).textContent).toBe(
      "terminal output that should not render",
    );
    expect(screen.queryByTestId(`background-work-detail-${SUBAGENT_WORK}`)).toBeNull();
    expect(screen.queryByTestId("background-work-detail-scroll")).toBeNull();
    expect(screen.queryByTestId("background-work-activity")).toBeNull();
    expect(document.querySelector("pre")).toBeNull();
  });
});
