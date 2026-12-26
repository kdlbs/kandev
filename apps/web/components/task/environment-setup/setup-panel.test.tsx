/* eslint-disable max-lines-per-function, sonarjs/no-duplicate-string -- scenario fixtures share one setup snapshot. */
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type {
  EnvironmentSetupCheck,
  EnvironmentSetupRevision,
  EnvironmentSetupSnapshot,
} from "@/lib/api/domains/environment-setup-api";

const mocks = vi.hoisted(() => ({
  actions: {
    cancelRun: vi.fn(async () => ({ cancelled: true })),
    approve: vi.fn(async () => ({ check: { id: "check-1" } })),
    requestChanges: vi.fn(async () => ({ ok: true })),
    cancelCheck: vi.fn(async () => ({ id: "check-1" })),
    retryCleanup: vi.fn(async () => ({ id: "check-1" })),
    retryRunCleanup: vi.fn(async () => ({ id: "run-1", cleanup_error: "" })),
  },
  snapshot: null as EnvironmentSetupSnapshot | null,
}));

vi.mock("@/components/settings/environment-setup/use-environment-setup", () => ({
  useEnvironmentSetup: () => ({
    snapshot: mocks.snapshot,
    loaded: true,
    loading: false,
    error: null,
    actions: mocks.actions,
  }),
}));
vi.mock("@/hooks/domains/features/use-feature", () => ({ useFeature: () => true }));
vi.mock("@/hooks/domains/settings/use-secrets", () => ({
  useSecrets: () => ({ items: [] }),
}));
vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: vi.fn() }),
}));

import { SetupPanel } from "./setup-panel";

function revision(overrides: Partial<EnvironmentSetupRevision> = {}): EnvironmentSetupRevision {
  return {
    id: "rev-1",
    executor_profile_id: "profile-1",
    run_id: "run-open",
    source: "agent",
    status: "proposed",
    shared_script: "mise install go@1.26",
    repositories: [
      {
        repository_id: "repo-1",
        repository_name: "kandev",
        base_branch: "main",
        script: "pnpm install",
        check_command: "pnpm test",
      },
    ],
    required_secrets: [{ key: "NPM_TOKEN", purpose: "Install packages", configured: false }],
    secret_bindings: [],
    summary: "Installs Go and Node",
    digest: "digest-1",
    created_at: "2026-12-20T10:00:00Z",
    updated_at: "2026-12-20T10:00:00Z",
    ...overrides,
  };
}

function snapshot(overrides: Partial<EnvironmentSetupSnapshot> = {}): EnvironmentSetupSnapshot {
  return {
    enabled: true,
    eligible: true,
    executor_profile_id: "profile-1",
    agent_results: [],
    history_count: 0,
    ...overrides,
  };
}

function failedCheck(): EnvironmentSetupCheck {
  return {
    id: "check-1",
    executor_profile_id: "profile-1",
    revision_id: "rev-1",
    kind: "candidate",
    status: "failed",
    steps: [
      {
        name: "Shared tools",
        kind: "shared",
        status: "passed",
        output: "installed",
      },
      {
        name: "Repository check: docs-site",
        kind: "check",
        status: "failed",
        command: "pnpm build",
        exit_code: 1,
        output: "docs-site build failed",
        error: "exit status 1",
      },
    ],
    error_message: "repository check failed",
    created_at: "2026-12-20T10:00:00Z",
    updated_at: "2026-12-20T10:01:00Z",
  };
}

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

describe("SetupPanel", () => {
  it("shows the working stage and stops an active setup run", async () => {
    mocks.snapshot = snapshot({
      active_run: {
        id: "run-1",
        executor_profile_id: "profile-1",
        workspace_id: "ws-1",
        task_id: "task-setup",
        session_id: "session-1",
        agent_profile_ids: ["agent-1"],
        status: "active",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
    });
    render(<SetupPanel profileId="profile-1" taskId="task-setup" />);
    expect(screen.getByTestId("environment-setup-panel-agent")).toBeTruthy();
    fireEvent.click(screen.getByTestId("environment-setup-panel-stop-run"));
    await waitFor(() => expect(mocks.actions.cancelRun).toHaveBeenCalledWith("run-1"));
  });

  it("explains a failed launch and links to the profile", () => {
    mocks.snapshot = snapshot({
      latest_run: {
        id: "run-failed",
        executor_profile_id: "profile-1",
        workspace_id: "ws-1",
        task_id: "task-setup",
        session_id: "session-1",
        agent_profile_ids: [],
        status: "failed",
        error_message: "prepare script failed",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
    });
    render(<SetupPanel profileId="profile-1" taskId="task-setup" />);
    expect(screen.getByTestId("environment-setup-panel-launch-error").textContent).toContain(
      "prepare script failed",
    );
    expect(screen.queryByTestId("environment-setup-panel-stop-run")).toBeNull();
    expect(screen.getByTestId("environment-setup-open-profile").getAttribute("href")).toContain(
      "profile-1",
    );
  });

  it("keeps a slow setup launch visible as starting and lets the user stop it", () => {
    mocks.snapshot = snapshot({
      active_run: {
        id: "run-starting",
        executor_profile_id: "profile-1",
        workspace_id: "ws-1",
        task_id: "task-setup",
        session_id: "",
        agent_profile_ids: ["agent-1"],
        status: "starting",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
    });
    render(<SetupPanel profileId="profile-1" taskId="task-setup" />);

    expect(screen.getByTestId("environment-setup-panel-agent").textContent).toContain(
      "Agent is starting",
    );
    expect(screen.getByTestId("environment-setup-panel-stop-run")).toBeTruthy();
  });

  it("shows saved-run cleanup failures and retries release", async () => {
    mocks.snapshot = snapshot({
      active_revision: revision({ status: "active" }),
      latest_run: {
        id: "run-finished",
        executor_profile_id: "profile-1",
        workspace_id: "ws-1",
        task_id: "task-setup",
        session_id: "session-1",
        agent_profile_ids: ["agent-1"],
        status: "finished",
        cleanup_error: "sandbox release failed",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
    });
    render(<SetupPanel profileId="profile-1" taskId="task-setup" />);

    expect(screen.getByTestId("environment-setup-panel-cleanup-error").textContent).toContain(
      "Could not remove the setup environment.",
    );
    expect(screen.getByTestId("environment-setup-panel-cleanup-error").textContent).not.toContain(
      "sandbox release failed",
    );
    fireEvent.click(screen.getByTestId("environment-setup-panel-retry-cleanup"));
    await waitFor(() => expect(mocks.actions.retryRunCleanup).toHaveBeenCalledWith("run-finished"));
  });

  it("renders the proposal and requires missing secret bindings", () => {
    mocks.snapshot = snapshot({
      open_revision: revision(),
      active_run: {
        id: "run-open",
        executor_profile_id: "profile-1",
        workspace_id: "ws-1",
        task_id: "task-setup",
        session_id: "session-1",
        agent_profile_ids: ["agent-1"],
        status: "active",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
    });
    render(<SetupPanel profileId="profile-1" taskId="task-setup" />);
    expect(screen.getByTestId("environment-setup-proposal-review")).toBeTruthy();
    expect(screen.getByText("Installs Go and Node")).toBeTruthy();
    fireEvent.click(screen.getByTestId("environment-setup-proposal-tab-repo-0"));
    expect(screen.getByText("pnpm test")).toBeTruthy();
    expect((screen.getByTestId("environment-setup-approve") as HTMLButtonElement).disabled).toBe(
      true,
    );
    fireEvent.click(screen.getByTestId("environment-setup-request-changes"));
    fireEvent.change(screen.getByLabelText("Request changes message"), {
      target: { value: "Use Node 24" },
    });
    fireEvent.click(screen.getByTestId("environment-setup-send-request-changes"));
    return waitFor(() =>
      expect(mocks.actions.requestChanges).toHaveBeenCalledWith("rev-1", "Use Node 24"),
    );
  });

  it("shows failed check output and retries the exact approved revision", async () => {
    const open = revision({ status: "failed" });
    mocks.snapshot = snapshot({ open_revision: open, latest_check: failedCheck() });
    render(<SetupPanel profileId="profile-1" taskId="task-setup" />);
    expect(screen.getAllByText(/Clean check failed/).length).toBeGreaterThan(0);
    expect(screen.getByTestId("environment-setup-step-output").textContent).toContain(
      "docs-site build failed",
    );
    fireEvent.click(screen.getByTestId("environment-setup-check-again"));
    await waitFor(() =>
      expect(mocks.actions.approve).toHaveBeenCalledWith("rev-1", "digest-1", []),
    );
  });

  it.each(["cancelled", "interrupted"] as const)(
    "returns a %s proposal to review so it can be approved again",
    async (status) => {
      mocks.snapshot = snapshot({
        open_revision: revision({ status: "proposed", required_secrets: [] }),
        latest_check: { ...failedCheck(), status },
      });
      render(<SetupPanel profileId="profile-1" taskId="task-setup" />);

      fireEvent.click(screen.getByTestId("environment-setup-proposal-toggle"));
      const approve = screen.getByTestId("environment-setup-approve") as HTMLButtonElement;
      expect(approve.disabled).toBe(false);
      expect(screen.getByTestId("environment-setup-check-again")).toBeTruthy();
      fireEvent.click(screen.getByTestId("environment-setup-check-again"));
      await waitFor(() =>
        expect(mocks.actions.approve).toHaveBeenCalledWith("rev-1", "digest-1", []),
      );
    },
  );

  it("keeps the Saved panel and profile link after the setup run finishes", () => {
    mocks.snapshot = snapshot({
      active_revision: revision({ status: "active" }),
      latest_run: {
        id: "run-1",
        executor_profile_id: "profile-1",
        workspace_id: "ws-1",
        task_id: "task-setup",
        session_id: "session-1",
        agent_profile_ids: ["agent-1"],
        status: "finished",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:05:00Z",
      },
    });
    render(<SetupPanel profileId="profile-1" taskId="task-setup" />);
    expect(screen.getByTestId("environment-setup-panel-saved")).toBeTruthy();
    expect(screen.queryByTestId("environment-setup-panel-stop-run")).toBeNull();
    expect(screen.getByTestId("environment-setup-open-profile").getAttribute("href")).toBe(
      "/settings/executors/profile-1",
    );
  });

  it("shows one stop control while a clean check is running", () => {
    const open = revision({ status: "checking" });
    mocks.snapshot = snapshot({
      open_revision: open,
      active_run: {
        id: "run-open",
        executor_profile_id: "profile-1",
        workspace_id: "ws-1",
        task_id: "task-setup",
        session_id: "session-1",
        agent_profile_ids: ["agent-1"],
        status: "active",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
      latest_check: {
        ...failedCheck(),
        status: "running",
        steps: [
          { name: "Shared tools", kind: "shared", status: "running", output: "installing" },
          { name: "Repository check: docs-site", kind: "check", status: "passed" },
        ],
      },
    });
    render(<SetupPanel profileId="profile-1" taskId="task-setup" />);
    expect(screen.getByTestId("environment-setup-stop-check")).toBeTruthy();
    expect(screen.queryByTestId("environment-setup-panel-stop-run")).toBeNull();
    const steps = screen.getByTestId("environment-setup-check-steps");
    expect(steps.textContent).toContain("Shared tools");
    expect(steps.textContent).toContain("Running");
    expect(steps.textContent).toContain("Repository check: docs-site");
  });

  it("tells the user when there is no environment setup for the task", () => {
    mocks.snapshot = null;
    render(<SetupPanel profileId="profile-1" taskId="task-setup" />);
    expect(screen.queryByTestId("environment-setup-panel")).toBeNull();
  });
});
