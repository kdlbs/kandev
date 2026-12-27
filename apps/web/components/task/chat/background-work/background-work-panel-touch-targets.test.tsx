import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { BackgroundWorkPanel } from "./background-work-panel";

const panelState = vi.hoisted(() => ({ workloads: [] as WorkloadRunObservation[] }));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFinePointer: false }),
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
    select({ tasks: { activeSessionId: "session-1" }, taskSessions: { items: {} } }),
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
});

afterEach(cleanup);

it("keeps Activity controls touch sized on a wide coarse-pointer display", () => {
  render(<BackgroundWorkPanel panelId="background-work:work-1" params={{ workId: "work-1" }} />);

  expect(screen.getByTestId("background-work-activity-load-older").className).toContain("min-h-11");
});
