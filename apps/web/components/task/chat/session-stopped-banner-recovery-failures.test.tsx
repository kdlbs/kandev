import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useState } from "react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import type { SessionStoppedBannerProps } from "./session-stopped-banner";
import { WebSocketRequestError } from "@/lib/ws/client";
import { guardRecoveryActions } from "./session-stopped-banner.test-helpers";

const FAILED_TO_RESUME_MESSAGE = "Failed to resume session";
const RESTORE_BUTTON_TEST_ID = "recovery-restore-workspace-button";
const MANAGED_CLONE_RELOCATE_BUTTON = "managed-clone-relocate-button";
const RESUME_BUTTON_TEST_ID = "recovery-resume-button";
const FRESH_BUTTON_TEST_ID = "recovery-fresh-button";

const mocks = vi.hoisted(() => ({
  request: vi.fn(),
  stop: vi.fn(),
  agentProfiles: [{ id: "profile-1" }],
  executionRuntime: null as string | null,
}));

vi.mock("@/components/state-provider", () => ({
  useOptionalAppStoreApi: () => mocks,
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      agentProfiles: { items: mocks.agentProfiles },
      taskSessions: {
        items: {
          "session-1": { agent_profile_id: "profile-1", execution_runtime: mocks.executionRuntime },
        },
      },
    }),
}));

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({ request: mocks.request }),
}));

vi.mock("@/hooks/domains/session/use-session-actions", () => ({
  useSessionActions: () => ({ stop: mocks.stop }),
}));

vi.mock("@/components/task/new-session-dialog", () => ({
  NewSessionDialog: ({ open, taskId }: { open: boolean; taskId: string }) =>
    open ? <div data-testid="new-session-dialog">New agent dialog for {taskId}</div> : null,
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) =>
      ({
        "task:resume": "Resume",
        "task:failedToResumeSession": FAILED_TO_RESUME_MESSAGE,
        "task:failedToStartFreshSession": "Failed to start fresh session",
        "task:failedToRestoreWorkspace": "Failed to restore workspace",
        "task:workspaceRestoreUnavailable": "Workspace restore is unavailable right now.",
        "task:managedCloneRelocationBody": "Move files to the current clone to resume.",
        "task:managedCloneRelocationConfirmTitle": "Move workspace files?",
        "task:managedCloneRelocationConfirmBody": "A snapshot will be kept.",
        "task:managedCloneRelocationConfirmWarning": "Git staging choices do not transfer.",
        "task:managedCloneRelocationConfirm": "Move files and resume",
        "common:cancel": "Cancel",
      })[key] ?? key,
  }),
}));

import { SessionStoppedBanner } from "./session-stopped-banner";

const TASK_ID = "task-1";
const SESSION_ID = "session-1";
const SESSION_RECOVER_ACTION = "session.recover";
const baseProps: Omit<SessionStoppedBannerProps, "mode" | "onShowDialog" | "showDialog"> = {
  taskId: TASK_ID,
  sessionId: SESSION_ID,
  workspaceId: "workspace-1",
};

function BannerHarness({
  mode,
  ...overrides
}: Partial<SessionStoppedBannerProps> & { mode: "completed" | "recoverable" }) {
  const [showDialog, setShowDialog] = useState(false);
  return (
    <TooltipProvider>
      <SessionStoppedBanner
        {...baseProps}
        {...overrides}
        mode={mode}
        showDialog={showDialog}
        onShowDialog={setShowDialog}
      />
    </TooltipProvider>
  );
}

beforeEach(() => {
  mocks.request.mockReset().mockResolvedValue(undefined);
  mocks.stop.mockReset().mockResolvedValue(true);
  mocks.agentProfiles.splice(0, mocks.agentProfiles.length, { id: "profile-1" });
  mocks.executionRuntime = null;
});

afterEach(cleanup);

describe("SessionStoppedBanner recovery failures", () => {
  it("keeps a typed branch error visible and offers explicit continuation", async () => {
    const branchError = new WebSocketRequestError(
      "The saved branch is no longer available.",
      "CONFLICT",
      {
        kind: "branch_unrecoverable",
        recovery_action: "resume_new_branch",
        original_branch: "feature/lost",
        base_branch: "main",
      },
    );
    mocks.request.mockRejectedValueOnce(branchError);

    render(<BannerHarness mode="recoverable" />);
    fireEvent.click(screen.getByTestId(RESUME_BUTTON_TEST_ID));

    expect(await screen.findByText("The saved branch is no longer available.")).toBeTruthy();
    expect(screen.getByTestId("recovery-new-branch-button")).toBeTruthy();
    expect(screen.getByTestId(RESTORE_BUTTON_TEST_ID)).toBeTruthy();

    fireEvent.click(screen.getByTestId("recovery-new-branch-button"));

    await waitFor(() =>
      expect(mocks.request).toHaveBeenLastCalledWith(
        SESSION_RECOVER_ACTION,
        { task_id: TASK_ID, session_id: SESSION_ID, action: "resume_new_branch" },
        30000,
      ),
    );
    expect(screen.queryByText("The saved branch is no longer available.")).toBeNull();
  });

  it("does not offer branch continuation for an ordinary resume error", async () => {
    mocks.request.mockRejectedValueOnce(new Error("Provider is unavailable"));

    render(<BannerHarness mode="recoverable" />);
    fireEvent.click(screen.getByTestId(RESUME_BUTTON_TEST_ID));

    expect(await screen.findByText("Provider is unavailable")).toBeTruthy();
    expect(screen.queryByTestId("recovery-new-branch-button")).toBeNull();
    expect(screen.getByTestId(RESTORE_BUTTON_TEST_ID)).toBeTruthy();
  });

  it("offers only confirmed relocation after a typed managed clone refusal", () => {
    const relocate = vi.fn();
    render(
      <BannerHarness
        mode="recoverable"
        recoveryActions={{
          ...guardRecoveryActions(FAILED_TO_RESUME_MESSAGE, "resume"),
          guardDetails: null,
          managedCloneRecoveryStamp: "managed-stamp",
          handleManagedCloneRelocation: relocate,
        }}
      />,
    );

    expect(screen.getByText("Move files to the current clone to resume.")).toBeTruthy();
    expect(screen.getByTestId(MANAGED_CLONE_RELOCATE_BUTTON)).toBeTruthy();
    expect(screen.queryByTestId(RESUME_BUTTON_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(FRESH_BUTTON_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(RESTORE_BUTTON_TEST_ID)).toBeNull();

    fireEvent.click(screen.getByTestId(MANAGED_CLONE_RELOCATE_BUTTON));
    expect(screen.getByTestId("managed-clone-relocation-confirm")).toBeTruthy();
    expect(document.body.textContent).toContain("Git staging choices do not transfer.");
    fireEvent.click(screen.getByTestId("managed-clone-relocation-confirm"));
    expect(relocate).toHaveBeenCalledOnce();
  });

  it("shows a retryable failure when explicit relocation is refused", () => {
    render(
      <BannerHarness
        mode="recoverable"
        recoveryActions={{
          ...guardRecoveryActions("workspace is still active", "resume"),
          guardDetails: null,
          managedCloneRecoveryStamp: "managed-stamp",
          lastFailedAction: "relocate_and_resume",
        }}
      />,
    );

    expect(screen.getByTestId("session-recovery-error").textContent).toBe(FAILED_TO_RESUME_MESSAGE);
    expect(screen.getByTestId(MANAGED_CLONE_RELOCATE_BUTTON)).toBeTruthy();
  });
});

describe("SessionStoppedBanner workspace availability", () => {
  it("explains unavailable restore when no task is available for recovery", () => {
    const recoveryActions = {
      ...guardRecoveryActions("Provider is unavailable", "fresh_start"),
      guardDetails: null,
    };

    render(
      <BannerHarness
        mode="recoverable"
        recoveryActions={recoveryActions}
        workspaceRestorable={false}
        taskId={null}
      />,
    );

    expect(screen.queryByTestId(RESTORE_BUTTON_TEST_ID)).toBeNull();
    expect(screen.getByText("Workspace restore is unavailable right now.")).toBeTruthy();
  });
});
