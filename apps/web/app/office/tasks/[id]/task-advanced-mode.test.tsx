import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import type { Task } from "./types";
import { StateProvider } from "@/components/state-provider";
import {
  OfficeTopbarChromeProvider,
  useOfficeTopbarChrome,
} from "../../components/office-topbar-context";

vi.mock("@/lib/routing/client-dynamic", () => ({
  default: () =>
    function MockOfficeDockviewLayout() {
      return null;
    },
}));

vi.mock("@/components/routing/app-link", () => ({
  default: ({ children, href, ...props }: { children: React.ReactNode; href: string }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}));

vi.mock("./status-icon", () => ({
  StatusIcon: () => null,
}));

vi.mock("./use-advanced-session", () => ({
  useAdvancedSession: () => ({ sessionId: null, isSessionEnded: false }),
}));

vi.mock("../../components/execution-indicator", () => ({
  ExecutionIndicator: ({ status, isRunning }: { status: string; isRunning: boolean }) => (
    <div data-testid="execution-indicator" data-running={isRunning}>
      {status}
    </div>
  ),
}));

vi.mock("@kandev/ui/label", () => ({
  Label: ({ children }: { children: React.ReactNode }) => <label>{children}</label>,
}));

vi.mock("@kandev/ui/switch", () => ({
  Switch: () => null,
}));

import { TaskAdvancedMode } from "./task-advanced-mode";

const baseTask: Task = {
  id: "task-1",
  workspaceId: "workspace-1",
  identifier: "E2E-1",
  title: "Advanced mode task",
  status: "todo",
  priority: "medium",
  labels: [],
  blockedBy: [],
  blocking: [],
  children: [],
  reviewers: [],
  approvers: [],
  decisions: [],
  createdBy: "",
  createdAt: "2026-05-01T10:00:00Z",
  updatedAt: "2026-05-01T10:00:00Z",
};

afterEach(() => cleanup());

function TopbarActions() {
  const chrome = useOfficeTopbarChrome();
  return <>{chrome?.actions}</>;
}

function renderAdvanced(task: Task) {
  render(
    <StateProvider>
      <OfficeTopbarChromeProvider>
        <TaskAdvancedMode task={task} onToggleSimple={() => {}} />
        <TopbarActions />
      </OfficeTopbarChromeProvider>
    </StateProvider>,
  );
}

describe("TaskAdvancedMode ExecutionIndicator wiring", () => {
  it("uses the workflow status independently of running activity", () => {
    renderAdvanced({ ...baseTask, status: "in_review" });
    expect(screen.getByTestId("execution-indicator").textContent).toBe("in_review");
    expect(screen.getByTestId("execution-indicator").getAttribute("data-running")).toBe("false");
  });

  it("uses runtime evidence to show activity while in review", () => {
    renderAdvanced({
      ...baseTask,
      status: "in_review",
      statusSummary: { revision: 1, updated_at: baseTask.updatedAt, has_running_session: true },
    });
    expect(screen.getByTestId("execution-indicator").getAttribute("data-running")).toBe("true");
  });
});
