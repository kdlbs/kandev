import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { WorkspaceUnavailable } from "./workspace-unavailable";

const WORKSPACE_RETRY_ID = "workspace-retry";
const UNAVAILABLE_TITLE = "Workspace unavailable";
const DETAILS_LABEL = "Technical details";
const FILES_SENTENCE = "Files appear when the session resumes.";
const CHANGES_SENTENCE = "Changes appear when the session resumes.";
const TERMINAL_SENTENCE = "The terminal appears when the session resumes.";

const ownerContext = vi.hoisted(() => ({ current: null as unknown }));
vi.mock("./task-launch-error-context", () => ({
  useTaskLaunchErrorContext: () => ownerContext.current,
}));

afterEach(() => {
  cleanup();
  ownerContext.current = null;
});

describe("WorkspaceUnavailable", () => {
  it("keeps the raw session error behind a collapsed disclosure", () => {
    render(
      <WorkspaceUnavailable error="fatal: unable to access github.com: Could not resolve host" />,
    );

    expect(screen.getByText(UNAVAILABLE_TITLE)).toBeTruthy();
    expect(screen.queryByText("Session failed")).toBeNull();
    const details = screen.getByText(DETAILS_LABEL).closest("details");
    expect(details?.open).toBe(false);

    fireEvent.click(screen.getByText(DETAILS_LABEL));
    expect(details?.open).toBe(true);
    const error = screen.getByText(/Could not resolve host/);
    expect(error).toBeTruthy();
    expect(error.className).not.toContain("max-h-48");
    expect(error.className).not.toContain("overflow-y-auto");
  });

  it("shows a retry action and scoped diagnostics for workspace restoration", () => {
    const onRetry = vi.fn();
    render(
      <WorkspaceUnavailable
        restoration={{
          taskId: "task-1",
          sessionId: "session-1",
          environmentId: "environment-1",
          revision: 1,
          status: "error",
          details: "workspace admission failed",
        }}
        onRetry={onRetry}
      />,
    );

    expect(screen.getByText("Couldn't reconnect to this task's workspace.")).toBeTruthy();
    fireEvent.click(screen.getByTestId(WORKSPACE_RETRY_ID));
    expect(onRetry).toHaveBeenCalledTimes(1);
    expect(screen.getByText(DETAILS_LABEL)).toBeTruthy();
  });

  it("disables retry while restoration is pending", () => {
    render(
      <WorkspaceUnavailable
        restoration={{
          taskId: "task-1",
          sessionId: "session-1",
          environmentId: "environment-1",
          revision: 1,
          status: "pending",
        }}
        onRetry={vi.fn()}
        retryDisabled
      />,
    );

    expect(screen.getByText("Reconnecting to this workspace...")).toBeTruthy();
    expect(screen.getByTestId(WORKSPACE_RETRY_ID)).toHaveProperty("disabled", true);
  });
});

it("shows one muted files sentence while a visible owner owns a correlated restore failure", async () => {
  ownerContext.current = {
    taskId: "task-1",
    automaticRecovery: {
      recoveryFailure: {
        outcome: "recovery_failed",
        workspaceAttemptId: "attempt-1",
      },
    },
  };
  const restoration = {
    taskId: "task-1",
    sessionId: "session-1",
    environmentId: "env-1",
    attemptId: "attempt-1",
    revision: 1,
    status: "error" as const,
    details: "restore failed",
  };
  const context = ownerContext.current;
  const { container, rerender } = render(
    <>
      <div id="session-recovery-owner-attempt-1" tabIndex={-1}>
        Recovery owner
      </div>
      <WorkspaceUnavailable restoration={restoration} onRetry={vi.fn()} />
    </>,
  );
  expect(await screen.findByText(FILES_SENTENCE)).toBeTruthy();
  expect(screen.queryByText(UNAVAILABLE_TITLE)).toBeNull();
  expect(screen.queryByRole("link")).toBeNull();
  expect(screen.queryByRole("button")).toBeNull();
  expect(screen.queryByTestId(WORKSPACE_RETRY_ID)).toBeNull();
  expect(screen.queryByText(DETAILS_LABEL)).toBeNull();
  expect(container.querySelector("svg")).toBeNull();
  const owner = document.getElementById("session-recovery-owner-attempt-1")!;
  Object.defineProperty(owner, "checkVisibility", { value: () => false });
  ownerContext.current = { ...(context as object) };
  rerender(
    <>
      <div id="session-recovery-owner-attempt-1" tabIndex={-1}>
        Recovery owner
      </div>
      <WorkspaceUnavailable restoration={restoration} onRetry={vi.fn()} />
    </>,
  );
  expect(await screen.findByTestId(WORKSPACE_RETRY_ID)).toBeTruthy();
  expect(screen.getByText(UNAVAILABLE_TITLE)).toBeTruthy();
  expect(screen.getByText(DETAILS_LABEL)).toBeTruthy();
});

it.each([
  ["files", FILES_SENTENCE],
  ["changes", CHANGES_SENTENCE],
  ["terminal", TERMINAL_SENTENCE],
] as const)(
  "shows the muted %s sentence for a dependent failed session",
  (contentKind, sentence) => {
    ownerContext.current = {
      taskId: "task-1",
      statusSummary: {
        active_error: { scope: "session", session_id: "session-1", stamp: "current" },
      },
    };
    const { container, rerender } = render(
      <WorkspaceUnavailable
        failedSessionId="session-1"
        error="dependent failure"
        contentKind={contentKind}
      />,
    );
    expect(screen.getByText(sentence)).toBeTruthy();
    expect(screen.queryByText(UNAVAILABLE_TITLE)).toBeNull();
    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByText(DETAILS_LABEL)).toBeNull();
    expect(container.querySelector("svg")).toBeNull();
    rerender(<WorkspaceUnavailable failedSessionId="session-2" error="independent failure" />);
    expect(screen.queryByText(sentence)).toBeNull();
    expect(screen.getByText(UNAVAILABLE_TITLE)).toBeTruthy();
    expect(screen.getByText(DETAILS_LABEL)).toBeTruthy();
  },
);

it("keeps reconnecting progress for a dependent pane while restoration is pending", () => {
  ownerContext.current = {
    taskId: "task-1",
    statusSummary: {
      active_error: { scope: "session", session_id: "session-1", stamp: "current" },
    },
  };
  render(
    <WorkspaceUnavailable
      failedSessionId="session-1"
      error="dependent failure"
      contentKind="files"
      restoration={{
        taskId: "task-1",
        sessionId: "session-1",
        environmentId: "environment-1",
        revision: 1,
        status: "pending",
      }}
      onRetry={vi.fn()}
      retryDisabled
    />,
  );
  expect(screen.getByText("Reconnecting to this workspace...")).toBeTruthy();
  expect(screen.queryByText(FILES_SENTENCE)).toBeNull();
  expect(screen.queryByRole("link")).toBeNull();
});

it("routes automatic restore failure to the composer without bootstrap metadata", async () => {
  ownerContext.current = {
    taskId: "task-1",
    automaticRecoveryOwnerSessionId: "session-1",
    automaticRecovery: {
      recoveryFailure: { outcome: "recovery_failed", workspaceAttemptId: "restore-2" },
    },
  };
  const restoration = {
    taskId: "task-1",
    sessionId: "session-1",
    environmentId: "env-1",
    attemptId: "restore-2",
    revision: 1,
    status: "error" as const,
    details: "Restore failed",
  };
  const { rerender } = render(<WorkspaceUnavailable restoration={restoration} onRetry={vi.fn()} />);
  expect(await screen.findByText(FILES_SENTENCE)).toBeTruthy();
  expect(screen.queryByRole("link")).toBeNull();
  expect(screen.queryByTestId(WORKSPACE_RETRY_ID)).toBeNull();
  rerender(
    <WorkspaceUnavailable
      restoration={{ ...restoration, attemptId: "unrelated" }}
      onRetry={vi.fn()}
    />,
  );
  expect(screen.getByTestId(WORKSPACE_RETRY_ID)).toBeTruthy();
  expect(screen.getByText(UNAVAILABLE_TITLE)).toBeTruthy();
});

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.9
it("keeps the automatic session owner when workspace restoration no longer owns the pane", () => {
  ownerContext.current = {
    taskId: "task-1",
    automaticRecoveryOwnerSessionId: "session-1",
    automaticRecovery: {
      recoveryFailure: { outcome: "recovery_failed", workspaceAttemptId: "restore-2" },
    },
  };
  const { rerender } = render(
    <WorkspaceUnavailable
      failedSessionId="session-1"
      error="dependent failure"
      contentKind="changes"
    />,
  );
  expect(screen.getByText(CHANGES_SENTENCE)).toBeTruthy();
  expect(screen.queryByRole("link")).toBeNull();
  expect(screen.queryByText(DETAILS_LABEL)).toBeNull();
  rerender(<WorkspaceUnavailable failedSessionId="session-2" error="independent failure" />);
  expect(screen.queryByText(CHANGES_SENTENCE)).toBeNull();
  expect(screen.getByText(UNAVAILABLE_TITLE)).toBeTruthy();
  expect(screen.getByText(DETAILS_LABEL)).toBeTruthy();
});
