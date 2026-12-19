import type { ReactNode } from "react";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { RecoverySummary, TaskSession } from "@/lib/types/http";

const mocks = vi.hoisted(() => ({
  handleRecover: vi.fn(),
  handleRetry: vi.fn(),
  recoveryError: null as Error | null,
  busyAction: null as string | null,
  resumingLabel: "Resuming...",
  freshConfirmation: null as null | (() => void),
}));

const START_FRESH_TEST_ID = "remote-continuity-start-fresh";
const START_FRESH_CONFIRMATION_TEST_ID = "remote-continuity-start-fresh-confirmation";
const CONFIRM_START_FRESH_TEST_ID = "remote-continuity-confirm-start-fresh";
const TASK_ID = "task-1";
const SESSION_ID = "session-1";

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({ system: { metrics: null }, connection: { status: "connected" } }),
}));

vi.mock("@/hooks/domains/session/use-session-recovery-actions", () => ({
  useSessionRecoveryActions: () => ({
    handleRecover: mocks.handleRecover,
    handleRetry: mocks.handleRetry,
    recoveryError: mocks.recoveryError,
    busyAction: mocks.busyAction,
  }),
}));

vi.mock("@/components/recovery-details-control", () => ({
  RecoveryDetailsControl: ({ children }: { children: ReactNode }) => <>{children}</>,
}));

vi.mock("@/components/confirmation/mobile-action-confirmation", () => ({
  MobileActionConfirmation: ({
    open,
    fallback,
    onConfirm,
  }: {
    open: boolean;
    fallback: ReactNode;
    onConfirm: () => void;
  }) => {
    if (open) mocks.freshConfirmation = onConfirm;
    return open ? <>{fallback}</> : null;
  },
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) =>
      ({
        "task:resume": "Resume",
        "task:resuming": mocks.resumingLabel,
        "task:recoveryStartFresh": "Start fresh",
        "task:recoveryConfirmStartFreshTitle": "Start a new session?",
        "task:recoveryConfirmStartFreshBody": "Files that were not pushed cannot be recovered.",
        "task:sessionRecoveryFailedDetail": "The session could not be recovered.",
        "task:recoveryDetailsTitle": "Session details",
        "task:recoveryDetails": "Details",
        "common:cancel": "Cancel",
      })[key] ?? key,
  }),
}));

import { RemoteContinuitySummary } from "./remote-continuity-summary";

afterEach(() => {
  cleanup();
  mocks.handleRecover.mockReset();
  mocks.handleRetry.mockReset();
  mocks.recoveryError = null;
  mocks.busyAction = null;
  mocks.freshConfirmation = null;
});

function remoteSession(
  safeAction: "none" | "resume" | "start_fresh",
  workspaceLost = false,
  taskId = TASK_ID,
  sessionId = SESSION_ID,
  generation = 1,
) {
  const recoverySummary: RecoverySummary = {
    task_id: taskId,
    session_id: sessionId,
    generation,
    revision: 1,
    workspace_lifetime: "resource",
    output_recovery: "journaled",
    offline_cancellation: "supported",
    connection: "stopped",
    history_integrity: "incomplete",
    turn_disposition: "stopped",
    safe_action: safeAction,
    ...(workspaceLost ? { workspace_lost: true } : {}),
  };
  return {
    id: sessionId,
    task_id: taskId,
    state: "FAILED",
    execution_runtime: "sprites",
    recovery_summary: recoverySummary,
  } as TaskSession;
}

describe("remote continuity recovery status", () => {
  it("shows a progress label while Resume is pending", () => {
    mocks.busyAction = "resume";
    render(<RemoteContinuitySummary session={remoteSession("resume")} />);

    const resume = screen.getByTestId("remote-continuity-resume") as HTMLButtonElement;
    expect(resume.disabled).toBe(true);
    expect(resume.textContent).toBe(mocks.resumingLabel);
    expect(resume.getAttribute("aria-label")).toBe("Resume");
    expect(screen.getByTestId("remote-continuity-warning").textContent).toContain(
      mocks.resumingLabel,
    );
  });

  it("announces pending Resume when there is no recovery notice", () => {
    mocks.busyAction = "resume";
    const session = remoteSession("resume");
    session.recovery_summary = {
      ...session.recovery_summary!,
      history_integrity: "verified",
    };

    render(<RemoteContinuitySummary session={session} />);

    const status = screen.getByTestId("remote-continuity-busy-status");
    expect(status.getAttribute("role")).toBe("status");
    expect(status.textContent).toBe(mocks.resumingLabel);
  });
});

describe("remote continuity Start fresh eligibility", () => {
  it("does not offer fresh start when ownership is unknown", () => {
    render(<RemoteContinuitySummary session={remoteSession("none")} />);

    expect(screen.queryByTestId(START_FRESH_TEST_ID)).toBeNull();
  });
});

describe("remote continuity Start fresh confirmation", () => {
  it("waits for confirmation before starting fresh after confirmed workspace loss", () => {
    render(<RemoteContinuitySummary session={remoteSession("start_fresh", true)} />);
    const startFresh = screen.getByTestId(START_FRESH_TEST_ID);

    fireEvent.click(startFresh);
    expect(screen.getByTestId(START_FRESH_CONFIRMATION_TEST_ID)).toBeTruthy();
    expect(screen.getByText("Files that were not pushed cannot be recovered.")).toBeTruthy();
    expect(mocks.handleRecover).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(mocks.handleRecover).not.toHaveBeenCalled();
    fireEvent.click(startFresh);
    fireEvent.click(screen.getByTestId(CONFIRM_START_FRESH_TEST_ID));

    expect(mocks.handleRecover).toHaveBeenCalledTimes(1);
    expect(mocks.handleRecover).toHaveBeenCalledWith("fresh_start");
  });
});

describe("remote continuity Start fresh confirmation invalidation", () => {
  it("invalidates an open fresh-start confirmation when eligibility is withdrawn", () => {
    const { rerender } = render(
      <RemoteContinuitySummary session={remoteSession("start_fresh", true)} />,
    );
    fireEvent.click(screen.getByTestId(START_FRESH_TEST_ID));
    expect(screen.getByTestId("remote-continuity-confirm-start-fresh")).toBeTruthy();

    rerender(<RemoteContinuitySummary session={remoteSession("none", false)} />);

    expect(screen.queryByTestId(START_FRESH_CONFIRMATION_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(CONFIRM_START_FRESH_TEST_ID)).toBeNull();
    expect(mocks.handleRecover).not.toHaveBeenCalled();
    expect(mocks.handleRetry).not.toHaveBeenCalled();

    rerender(<RemoteContinuitySummary session={remoteSession("start_fresh", true)} />);

    expect(screen.queryByTestId(START_FRESH_CONFIRMATION_TEST_ID)).toBeNull();
    expect(mocks.handleRecover).not.toHaveBeenCalled();
  });

  it("invalidates an open fresh-start confirmation when the session owner changes", () => {
    const { rerender } = render(
      <RemoteContinuitySummary session={remoteSession("start_fresh", true)} />,
    );
    fireEvent.click(screen.getByTestId(START_FRESH_TEST_ID));

    rerender(
      <RemoteContinuitySummary
        session={remoteSession("start_fresh", true, "task-2", "session-2")}
      />,
    );

    expect(screen.queryByTestId(START_FRESH_CONFIRMATION_TEST_ID)).toBeNull();
    expect(mocks.handleRecover).not.toHaveBeenCalled();
    expect(mocks.handleRetry).not.toHaveBeenCalled();
  });

  it("invalidates an open fresh-start confirmation when the recovery generation changes", () => {
    const { rerender } = render(
      <RemoteContinuitySummary session={remoteSession("start_fresh", true)} />,
    );
    fireEvent.click(screen.getByTestId(START_FRESH_TEST_ID));

    rerender(
      <RemoteContinuitySummary
        session={remoteSession("start_fresh", true, TASK_ID, SESSION_ID, 2)}
      />,
    );

    expect(screen.queryByTestId(START_FRESH_CONFIRMATION_TEST_ID)).toBeNull();
    expect(mocks.handleRecover).not.toHaveBeenCalled();
    expect(mocks.handleRetry).not.toHaveBeenCalled();
  });

  it("rejects a delayed confirmation callback after eligibility is withdrawn", () => {
    const { rerender } = render(
      <RemoteContinuitySummary session={remoteSession("start_fresh", true)} />,
    );
    fireEvent.click(screen.getByTestId(START_FRESH_TEST_ID));
    const delayedConfirm = mocks.freshConfirmation;
    expect(delayedConfirm).toBeTypeOf("function");

    rerender(<RemoteContinuitySummary session={remoteSession("none", false)} />);

    expect(screen.queryByTestId(START_FRESH_CONFIRMATION_TEST_ID)).toBeNull();
    act(() => delayedConfirm?.());

    expect(mocks.handleRecover).not.toHaveBeenCalled();
    expect(mocks.handleRetry).not.toHaveBeenCalled();
  });
});

describe("remote continuity Start fresh dispatch after Resume rejection", () => {
  it("dispatches the confirmed action after a Resume rejection and shows localized feedback", () => {
    mocks.recoveryError = new Error("Resume was rejected");
    render(<RemoteContinuitySummary session={remoteSession("start_fresh", true)} />);

    expect(screen.getByRole("alert").textContent).toBe("The session could not be recovered.");
    fireEvent.click(screen.getByTestId(START_FRESH_TEST_ID));
    fireEvent.click(screen.getByTestId(CONFIRM_START_FRESH_TEST_ID));

    expect(mocks.handleRecover).toHaveBeenCalledExactlyOnceWith("fresh_start");
    expect(mocks.handleRetry).not.toHaveBeenCalled();
  });
});
