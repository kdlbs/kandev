import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { AgentView } from "@/lib/subagents/subagent-views";
import { BackgroundWorkPanel } from "./background-work-panel";

const panelState = vi.hoisted(() => ({
  workloads: [] as WorkloadRunObservation[],
  agents: [] as AgentView[],
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFinePointer: false }),
}));

vi.mock("@/hooks/domains/session/use-subagents", () => ({
  useSubagents: () => ({
    agents: panelState.agents,
    counts: { running: 0, failed: 0 },
    isInitialLoading: false,
    loadError: false,
    reload: vi.fn(),
  }),
}));

vi.mock("@/hooks/domains/session/use-subagent-messages", () => ({
  useSubagentMessages: () => ({
    card: null,
    messages: [],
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
vi.mock("@/hooks/domains/session/use-background-work", () => ({
  useBackgroundWork: () => ({
    workloads: panelState.workloads,
    isLoading: false,
    isInitialLoading: false,
    loadError: null,
    executeAction: vi.fn(),
    fetchWorkloads: vi.fn(async () => {}),
    turnProcessGroupHandlesByWorkId: {},
    unreportedTurnProcessGroupWorkIds: new Set<string>(),
    turnProcessGroupStatus: null,
    turnProcessGroupHoldRevision: undefined,
  }),
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (state: unknown) => unknown) =>
    select({
      tasks: { activeSessionId: "session-1" },
      taskSessions: { items: {} },
      backgroundWork: { workloadsBySessionId: {} },
      turns: { activeBySession: {} },
    }),
}));
vi.mock("@/hooks/domains/session/use-cleared-background-output", () => ({
  useClearedOutput: () => ({ displayOutput: "", clear: vi.fn() }),
}));
vi.mock("@/hooks/domains/session/use-workload-activity-history", () => ({
  useWorkloadActivityHistory: () => ({
    messages: [],
    sourceCardLoaded: false,
    loading: false,
    hasOlder: true,
    failed: false,
    loadOlder: vi.fn(),
    retry: vi.fn(),
  }),
}));
vi.mock("@/components/task/chat/message-renderer", () => ({ MessageRenderer: () => null }));
vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: { getState: () => ({ api: { getPanel: () => undefined } }) },
}));

const transcriptWorkload: WorkloadRunObservation = {
  work_id: "work-1",
  kind: "subagent",
  state: "running",
  title: "Run tests",
  source_call_id: "call-1",
  capabilities: {
    discovery: "events_only",
    output: "stream",
    transcript: true,
    parentage: false,
    reasoning_summary: false,
    attributable_usage: false,
  },
  output: "",
  revision: 1,
};

beforeEach(() => {
  panelState.workloads = [transcriptWorkload];
  panelState.agents = [
    {
      id: "call-1",
      title: "Run tests",
      state: "running",
      sourceMessageId: "source-message",
      hasDetails: true,
      depth: 0,
      workload: transcriptWorkload,
    },
  ];
});

afterEach(cleanup);

it("keeps saved subagent details actions touch sized on a wide coarse-pointer display", () => {
  render(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: "work-1" }} />);

  expect(screen.getByTestId("agent-detail-panel")).toBeTruthy();
  const showInChat = screen.getByRole("button", { name: "Show in chat" });
  expect(showInChat.className).toContain("min-h-11");
  expect(showInChat.className).toContain("min-w-11");
  expect(screen.queryByTestId("background-work-activity-load-older")).toBeNull();
});
