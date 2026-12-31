import { afterEach, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { StateProvider } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import type { ActiveSessionRecovery } from "@/lib/active-session-recovery";
import type { TaskSession } from "@/lib/types/http";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { SessionRecoveryCard } from "./session-recovery-card";
import { openRecoveryTechnicalDetails } from "./recovery-notice.test-helpers";

vi.mock("@/components/toast-provider", () => ({ useToast: () => ({ toast: vi.fn() }) }));
afterEach(cleanup);

const RECOVERY_CARD = "session-recovery-card";
const RESUME_BUTTON = "recovery-resume-button";
const CONNECTION_LOST = "Connection lost";
const RUNTIME_RETRY_BUTTON = "managed-runtime-npm-retry-button";
const MISE_SUMMARY = "mise did not trust this workspace's configuration.";
const EXIT_CODE_ONE = "Exit code: 1";
const PREREQUISITE = "session-recovery-prerequisite";
const resume = vi.fn();
const relocate = vi.fn().mockResolvedValue(true);
const actions = {
  busyAction: null,
  recoveryError: null,
  guardDetails: null,
  branchDetails: null,
  recoveryNotice: null,
  managedCloneRecoveryStamp: null,
  handleRecover: resume,
  handleManagedCloneRelocation: relocate,
} as unknown as SessionRecoveryActions;
const session = {
  id: "session",
  task_id: "task",
  state: "FAILED",
  agent_profile_id: "profile",
  error_message: CONNECTION_LOST,
  metadata: { last_agent_error: { message: CONNECTION_LOST, stamp: "failure" } },
} as unknown as TaskSession;

function processExitModel(
  reason: string,
  exitCode: number,
  kind = "managed_runtime_startup",
): ActiveSessionRecovery {
  return {
    sessionId: "session",
    stamp: "failure",
    kind,
    error: {
      message: "The agent exited before startup completed.",
      occurredAt: "2026-11-07T12:00:00Z",
      phase: "bootstrap",
      attemptId: "resume-1",
      executionId: "exec-1",
      causes: [
        {
          operation: "start",
          code: "process_exited",
          reason,
          exit_code: exitCode,
        },
      ],
    },
  };
}

function renderProcessExitCard(
  reason: string,
  exitCode: number,
  extraActions: Partial<SessionRecoveryActions> = {},
  kind = "managed_runtime_startup",
) {
  const view = render(
    <StateProvider
      initialState={
        {
          agentProfiles: { items: [{ id: "profile" }] },
          taskSessions: { items: { session } },
        } as unknown as Partial<AppState>
      }
    >
      <SessionRecoveryCard
        model={processExitModel(reason, exitCode, kind)}
        actions={{ ...actions, ...extraActions } as SessionRecoveryActions}
        onNewSession={vi.fn()}
      />
    </StateProvider>,
  );
  openRecoveryTechnicalDetails();
  return view;
}

it("renders the final process exit for a managed runtime retry failure", () => {
  renderProcessExitCard("mise_config_untrusted", 1);
  const card = screen.getByTestId(RECOVERY_CARD);
  expect(screen.getByRole("heading", { name: "Agent startup blocked by mise" })).toBeTruthy();
  expect(card.textContent).toContain(MISE_SUMMARY);
  expect(screen.getByTestId(PREREQUISITE)).toBeTruthy();
  expect(card.textContent).toContain(EXIT_CODE_ONE);
  expect(screen.getByTestId(RUNTIME_RETRY_BUTTON)).toBeTruthy();
  expect(screen.queryByTestId(RESUME_BUTTON)).toBeNull();
});

it("keeps managed runtime copy while showing an unknown final process exit in details", () => {
  renderProcessExitCard("unclassified", 3, {}, "managed_runtime_npm_resolution");
  const card = screen.getByTestId(RECOVERY_CARD);
  expect(screen.getByRole("heading", { name: "npm could not prepare the runtime" })).toBeTruthy();
  expect(screen.queryByTestId(PREREQUISITE)).toBeNull();
  expect(card.textContent).toContain("Cause: process_exited");
  expect(card.textContent).toContain("Exit code: 3");
  expect(screen.getByTestId(RUNTIME_RETRY_BUTTON)).toBeTruthy();
});

it("keeps a later branch refusal visible over the earlier process cause", () => {
  renderProcessExitCard("mise_config_untrusted", 1, {
    branchDetails: {
      kind: "branch_unrecoverable",
      recovery_action: "resume_new_branch",
      original_branch: "feature/gone",
    } as never,
  });
  const card = screen.getByTestId(RECOVERY_CARD);
  expect(card.textContent).toContain("Branch is no longer available");
  expect(card.textContent).not.toContain(MISE_SUMMARY);
  expect(screen.queryByTestId(PREREQUISITE)).toBeNull();
  expect(card.textContent).toContain(EXIT_CODE_ONE);
});

it("keeps a later guard refusal visible over the earlier process cause", () => {
  renderProcessExitCard("mise_config_untrusted", 1, {
    guardDetails: { kind: "session_recovery_in_progress", retryable: true } as never,
    recoveryError: new Error("Recovery refused for a different reason"),
  });
  const card = screen.getByTestId(RECOVERY_CARD);
  expect(screen.getByRole("heading", { name: "Couldn't resume the session" })).toBeTruthy();
  expect(screen.getByTestId("session-recovery-error").textContent).toBe(
    "Recovery refused for a different reason",
  );
  expect(screen.getByTestId("session-recovery-original-cause").textContent).toContain(MISE_SUMMARY);
  expect(screen.queryByTestId(PREREQUISITE)).toBeNull();
  expect(card.textContent).toContain(EXIT_CODE_ONE);
});

it("keeps a later inspection-busy notice visible over the earlier process cause", () => {
  renderProcessExitCard("mise_config_untrusted", 1, {
    recoveryNotice: "Workspace recovery inspection is still running",
    recoveryNoticeKind: "inspection_busy",
  });
  const card = screen.getByTestId(RECOVERY_CARD);
  expect(card.textContent).toContain("Workspace recovery inspection is still running");
  expect(card.textContent).not.toContain(MISE_SUMMARY);
  expect(screen.queryByTestId(PREREQUISITE)).toBeNull();
  expect(card.textContent).toContain(EXIT_CODE_ONE);
});

it("keeps a later manual recovery failure visible over the earlier process cause", () => {
  renderProcessExitCard("mise_config_untrusted", 1, {
    manualRecoveryFailure: {
      operation: "resume",
      sessionId: "session",
      errorStamp: "failure",
      requestKey: "request",
      operationId: 1,
    },
    recoveryError: new Error("A different resume failure"),
  });
  const card = screen.getByTestId(RECOVERY_CARD);
  expect(screen.getByRole("heading", { name: "Couldn't resume the session" })).toBeTruthy();
  expect(screen.getByTestId("session-recovery-error").textContent).toBe(
    "Open Technical details to see why.",
  );
  expect(screen.getByTestId("session-recovery-original-cause").textContent).toContain(
    "mise did not trust this workspace's configuration.",
  );
  expect(screen.queryByTestId(PREREQUISITE)).toBeNull();
  expect(card.textContent).toContain(EXIT_CODE_ONE);
});

it("keeps the lost conversation readable beside a visible fresh start", () => {
  const consequence =
    "Starting fresh uses the same workspace without previous conversation context.";
  render(
    <StateProvider
      initialState={{ taskSessions: { items: { session } } } as unknown as Partial<AppState>}
    >
      <SessionRecoveryCard
        model={{
          sessionId: "session",
          stamp: "failure",
          kind: "generic",
          metadata: {
            actions: [
              {
                type: "ws_request",
                label: "Start fresh session",
                tooltip: consequence,
                params: {
                  method: "session.recover",
                  payload: { task_id: "task", session_id: "session", action: "fresh_start" },
                },
              },
            ],
          },
        }}
        actions={{ ...actions, resumeAvailable: false } as SessionRecoveryActions}
        onNewSession={vi.fn()}
      />
    </StateProvider>,
  );
  expect(screen.getByTestId("recovery-fresh-button")).toBeTruthy();
  expect(screen.getByTestId("recovery-action-consequence").textContent).toBe(consequence);
});
