import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  agentctlStatus: "ready" as string | undefined,
  sessionState: "RUNNING",
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) =>
    selector({
      prepareProgress: {
        bySessionId: {
          "session-1": {
            sessionId: "session-1",
            status: "preparing",
            steps: [{ name: "Clone repository", kind: "repository_clone", status: "running" }],
          },
        },
      },
      taskSessions: {
        items: {
          "session-1": {
            id: "session-1",
            task_id: "task-1",
            state: mocks.sessionState,
          },
        },
      },
      sessionAgentctl: {
        itemsBySessionId: {
          "session-1": { status: mocks.agentctlStatus },
        },
      },
      messages: { bySession: { "session-1": [] } },
    }),
  useAppStoreApi: () => ({
    getState: () => ({
      addUserShell: vi.fn(),
      setRightPanelActiveTab: vi.fn(),
      setMobileSessionPanel: vi.fn(),
    }),
  }),
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({
    isFinePointer: true,
    isMobile: false,
    usesDesktopWorkbench: true,
  }),
}));

vi.mock("@/lib/state/dockview-store", () => ({ useDockviewStore: () => vi.fn() }));

import { PrepareProgress } from "./prepare-progress";

describe("PrepareProgress stale restored stages", () => {
  afterEach(() => {
    cleanup();
    mocks.agentctlStatus = "ready";
    mocks.sessionState = "RUNNING";
  });

  it("does not offer stale running details after the controller is ready", () => {
    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByTestId("prepare-progress-panel").getAttribute("data-status")).toBe(
      "completed",
    );
    expect(screen.getByTestId("prepare-progress-toggle").textContent).toContain(
      "Environment prepared",
    );
    expect(screen.queryByRole("button", { name: "Show preparation details" })).toBeNull();
    expect(screen.queryByText("Clone repository")).toBeNull();
  });

  it("settles an unfinished attempt when its session completed", () => {
    mocks.agentctlStatus = undefined;
    mocks.sessionState = "COMPLETED";

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByTestId("prepare-progress-panel").getAttribute("data-status")).toBe(
      "completed",
    );
    expect(screen.getByTestId("prepare-progress-toggle").textContent).toContain(
      "Environment prepared",
    );
    expect(screen.queryByRole("button", { name: "Show preparation details" })).toBeNull();
  });

  it("does not attribute a terminal session failure to a stale running clone", () => {
    mocks.agentctlStatus = undefined;
    mocks.sessionState = "FAILED";

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByTestId("prepare-progress-toggle").textContent).toContain(
      "Environment setup failed",
    );
    expect(screen.queryByText("Clone repository")).toBeNull();
  });
});
