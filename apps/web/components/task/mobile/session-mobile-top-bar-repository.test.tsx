import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { StateProvider } from "@/components/state-provider";
import { ToastProvider } from "@/components/toast-provider";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { SessionMobileTopBar } from "./session-mobile-top-bar";

afterEach(cleanup);

// Git metrics are not what this file is about; stub the two session-data hooks
// so the header renders standalone.
vi.mock("@/hooks/domains/session/use-session-git-status", () => ({
  useSessionGitStatus: () => ({ files: [] }),
  useSessionGitStatusByRepo: () => [],
}));

vi.mock("@/hooks/domains/session/use-session-commits", () => ({
  useSessionCommits: () => ({ commits: [] }),
}));

// Trailing controls the header composes but this file does not exercise.
vi.mock("@/components/task/port-forward-dialog", () => ({
  PortForwardButton: () => null,
}));

vi.mock("@/components/task/task-top-bar-plugin-actions", () => ({
  TaskTopBarPluginActions: () => null,
  useHasTaskTopBarPluginActions: () => false,
}));

vi.mock("@/components/gitlab/mr-topbar-button", () => ({
  MRTopbarButton: () => null,
}));

vi.mock("@/components/task/task-unarchive-button", () => ({
  TaskUnarchiveButton: ({ mobile }: { mobile?: boolean }) =>
    mobile ? <button data-testid="mobile-unarchive-button">Unarchive</button> : null,
}));

function renderTopBar(props: Record<string, unknown> = {}) {
  return render(
    <StateProvider>
      <ToastProvider>
        <TooltipProvider>
          <SessionMobileTopBar
            taskId="task-1"
            workspaceId="ws-1"
            taskTitle="Pin the RDS engine version"
            sessionId="session-1"
            onTaskPickerClick={vi.fn()}
            taskPickerOpen={false}
            {...props}
          />
        </TooltipProvider>
      </ToastProvider>
    </StateProvider>,
  );
}

describe("SessionMobileTopBar repository", () => {
  // @covers AC-UI-MOBILE-TASK-CHROME-002.9
  it("keeps the task context trigger usable for a remote repository task", () => {
    const openContext = vi.fn();
    const repositoryName = "agent-orchestrator";
    renderTopBar({
      onContextClick: openContext,
      repositoryLabel: `owner/${repositoryName}`,
      topbarRepository: {
        displayName: repositoryName,
        fullName: `owner/${repositoryName}`,
        provider: "github",
        browserUrl: `https://github.com/owner/${repositoryName}`,
      },
    });

    const picker = screen.getByTestId("mobile-task-picker-trigger");
    expect(picker.textContent).toContain("Pin the RDS engine version");
    expect(screen.queryByText(/agent-orchestrator/)).toBeNull();
    expect(screen.queryByRole("link", { name: /agent-orchestrator/ })).toBeNull();
    fireEvent.click(picker);
    expect(openContext).toHaveBeenCalledOnce();
  });

  it("renders the existing unarchive action in the mobile top bar", () => {
    renderTopBar({ isArchived: true });

    expect(screen.getByTestId("mobile-unarchive-button")).toBeTruthy();
  });
});
