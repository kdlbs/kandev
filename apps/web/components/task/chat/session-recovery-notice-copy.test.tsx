import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import type { TaskSession } from "@/lib/types/http";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { SessionRecoveryCard } from "./session-recovery-card";

vi.mock("@/components/toast-provider", () => ({ useToast: () => ({ toast: vi.fn() }) }));
afterEach(cleanup);

const actions = {
  busyAction: null,
  recoveryError: null,
  guardDetails: null,
  branchDetails: null,
  recoveryNotice: null,
  managedCloneRecoveryStamp: null,
  handleRecover: vi.fn(),
  handleManagedCloneRelocation: vi.fn(),
} as unknown as SessionRecoveryActions;

const failedResume = {
  recoveryError: new Error("Resume failed"),
  manualRecoveryFailure: {
    operation: "resume",
    sessionId: "session",
    errorStamp: "failure",
    requestKey: "request",
    operationId: 1,
  },
};

function renderNotice(input: {
  attempt?: Record<string, unknown>;
  session?: Record<string, unknown>;
}) {
  const session = {
    id: "session",
    task_id: "task",
    state: "FAILED",
    agent_profile_id: "profile",
    metadata: {},
    ...input.session,
  } as unknown as TaskSession;
  render(
    <StateProvider
      initialState={
        {
          taskSessions: { items: { session } },
          agentProfiles: { items: [{ id: "profile" }] },
        } as unknown as Partial<AppState>
      }
    >
      <SessionRecoveryCard
        model={{ sessionId: "session", stamp: "failure", kind: "generic" }}
        actions={{ ...actions, ...input.attempt } as unknown as SessionRecoveryActions}
        onNewSession={vi.fn()}
      />
    </StateProvider>,
  );
}

describe("recovery notice reason", () => {
  it("says the branch is gone when a resume is refused for a lost branch", () => {
    renderNotice({
      attempt: {
        ...failedResume,
        branchDetails: { kind: "branch_unrecoverable", recovery_action: "resume_new_branch" },
      },
    });
    expect(screen.getByTestId("session-recovery-error").textContent).toBe(
      "Branch is no longer available",
    );
  });

  it("translates the route reason in the combined notice", () => {
    renderNotice({
      session: {
        route_generation: 3,
        route_state: "action_required",
        route_reason: "provider_unavailable",
      },
    });
    expect(screen.getByTestId("session-recovery-notice").textContent).toContain(
      "Provider unavailable",
    );
  });
});
