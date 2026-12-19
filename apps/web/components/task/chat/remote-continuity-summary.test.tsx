import type { ReactNode } from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { RecoverySummary, TaskSession } from "@/lib/types/http";

const mocks = vi.hoisted(() => ({
  handleRecover: vi.fn(),
  handleRetry: vi.fn(),
  recoveryError: null as Error | null,
  busyAction: null as string | null,
  resumingLabel: "Resuming...",
}));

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
  MobileActionConfirmation: ({ open, fallback }: { open: boolean; fallback: ReactNode }) =>
    open ? <>{fallback}</> : null,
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
});

function remoteSession(safeAction: "none" | "resume" | "start_fresh", workspaceLost = false) {
  const recoverySummary: RecoverySummary = {
    task_id: "task-1",
    session_id: "session-1",
    generation: 1,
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
    id: "session-1",
    task_id: "task-1",
    state: "FAILED",
    execution_runtime: "sprites",
    recovery_summary: recoverySummary,
  } as TaskSession;
}

describe("remote continuity recovery actions", () => {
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

  it("does not offer fresh start when ownership is unknown", () => {
    render(<RemoteContinuitySummary session={remoteSession("none")} />);

    expect(screen.queryByTestId("remote-continuity-start-fresh")).toBeNull();
  });

  it("waits for confirmation before starting fresh after confirmed workspace loss", () => {
    render(<RemoteContinuitySummary session={remoteSession("start_fresh", true)} />);
    const startFresh = screen.getByTestId("remote-continuity-start-fresh");

    fireEvent.click(startFresh);
    expect(screen.getByTestId("remote-continuity-start-fresh-confirmation")).toBeTruthy();
    expect(screen.getByText("Files that were not pushed cannot be recovered.")).toBeTruthy();
    expect(mocks.handleRecover).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(mocks.handleRecover).not.toHaveBeenCalled();
    fireEvent.click(startFresh);
    fireEvent.click(screen.getByTestId("remote-continuity-confirm-start-fresh"));

    expect(mocks.handleRecover).toHaveBeenCalledTimes(1);
    expect(mocks.handleRecover).toHaveBeenCalledWith("fresh_start");
  });
});
