import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SessionRecoveryFeedback } from "./ensure-session-error";

const mocks = vi.hoisted(() => ({ recoveryActive: false }));

vi.mock("@/components/state-provider", () => ({
  useOptionalAppStore: () => mocks.recoveryActive,
}));

const GUARD_MESSAGE =
  "Kandev is checking the agent after a restart. Wait for this check to finish before resuming.";

beforeEach(() => {
  mocks.recoveryActive = false;
});

afterEach(cleanup);

describe("SessionRecoveryFeedback correlated guard suppression", () => {
  it("suppresses a correlated guard refusal while remote recovery is active", () => {
    mocks.recoveryActive = true;
    render(
      <SessionRecoveryFeedback
        sessionId="session-1"
        error={GUARD_MESSAGE}
        notice={null}
        onRetry={vi.fn()}
      />,
    );
    expect(screen.queryByTestId("session-recovery-error")).toBeNull();
    expect(screen.queryByText(GUARD_MESSAGE)).toBeNull();
  });

  it("keeps non-guard failures and status failures visible beside active recovery", () => {
    mocks.recoveryActive = true;
    const rendered = render(
      <SessionRecoveryFeedback
        sessionId="session-1"
        error="The agent could not resume."
        notice={null}
        onRetry={vi.fn()}
      />,
    );
    expect(screen.getByTestId("session-recovery-error")).toBeTruthy();
    expect(screen.queryByText(GUARD_MESSAGE)).toBeNull();
    rendered.unmount();

    render(
      <SessionRecoveryFeedback
        sessionId="session-1"
        error={GUARD_MESSAGE}
        notice={null}
        onRetry={vi.fn()}
        recoveryFailure={{
          outcome: "status_unavailable",
          kind: "timeout",
          statusError: "task.session.status timed out",
        }}
      />,
    );
    expect(screen.getByText("Session status is unavailable.")).toBeTruthy();
  });

  it("shows the guard refusal when remote recovery is inactive", () => {
    render(
      <SessionRecoveryFeedback
        sessionId="session-1"
        error={GUARD_MESSAGE}
        notice={null}
        onRetry={vi.fn()}
      />,
    );
    expect(screen.getByTestId("session-recovery-error")).toBeTruthy();
    expect(screen.getByText(GUARD_MESSAGE)).toBeTruthy();
  });
});
