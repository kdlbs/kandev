/* eslint-disable max-lines-per-function, sonarjs/no-duplicate-string -- scenario fixtures share one setup snapshot. */
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type {
  EnvironmentSetupCheck,
  EnvironmentSetupRevision,
  EnvironmentSetupSecretBinding,
  EnvironmentSetupSnapshot,
} from "@/lib/api/domains/environment-setup-api";

const mocks = vi.hoisted(() => ({
  actions: {
    loadRevisions: vi.fn(async () => {}),
    selectRevision: vi.fn(),
    clearError: vi.fn(),
    createRevision: vi.fn(async () => ({ id: "rev-new" })),
    removeSetup: vi.fn(async () => ({})),
    startRun: vi.fn(async () => ({ id: "run-1" })),
    cancelRun: vi.fn(async () => ({ cancelled: true })),
    retryRunCleanup: vi.fn(async () => ({ id: "run-1", cleanup_error: "" })),
    approve: vi.fn(async () => ({ check: { id: "check-1" } })),
    requestChanges: vi.fn(async () => ({ ok: true })),
    startCheck: vi.fn(async () => ({ id: "check-1" })),
    cancelCheck: vi.fn(async () => ({ id: "check-1" })),
    retryCleanup: vi.fn(async () => ({ id: "check-1" })),
    evaluateReadiness: vi.fn(),
  },
  hook: {
    snapshot: null as EnvironmentSetupSnapshot | null,
    revisions: [] as EnvironmentSetupRevision[],
    revisionsLoaded: false,
    loading: false,
    loaded: true,
    error: null as string | null,
  },
}));

vi.mock("./use-environment-setup", () => ({
  useEnvironmentSetup: () => ({
    ...mocks.hook,
    actions: mocks.actions,
  }),
}));
vi.mock("@/hooks/domains/settings/use-secrets", () => ({
  useSecrets: () => ({ items: [{ id: "secret-1", name: "NPM token" }] }),
}));
vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: vi.fn() }),
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({ agentProfiles: { items: [] } }),
}));
vi.mock("@/components/routing/app-link", () => ({
  default: ({ href, children, ...props }: { href: string; children: React.ReactNode }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}));
vi.mock("@/components/settings/settings-card", () => ({
  SettingsCard: ({ children, ...props }: { children: React.ReactNode }) => (
    <div {...props}>{children}</div>
  ),
}));
vi.mock("@/components/settings/settings-card-header", () => ({
  SettingsCardHeader: ({
    title,
    actions,
  }: {
    title: React.ReactNode;
    actions?: React.ReactNode;
  }) => (
    <div>
      <div>{title}</div>
      <div>{actions}</div>
    </div>
  ),
}));
vi.mock("./start-setup-dialog", () => ({
  StartSetupDialog: ({ open }: { open: boolean }) =>
    open ? <div data-testid="start-dialog-open" /> : null,
}));
vi.mock("./setup-script-editor", () => ({
  SetupScriptEditor: ({
    open,
    initialTarget,
    missingRepositoryScript,
  }: {
    open: boolean;
    initialTarget?: { kind: string; repositoryId?: string };
    missingRepositoryScript?: boolean;
  }) =>
    open ? (
      <div
        data-testid="editor-open"
        data-script-kind={initialTarget?.kind}
        data-repository-id={initialTarget?.repositoryId}
        data-missing-repository={missingRepositoryScript}
      />
    ) : null,
}));
vi.mock("./agent-results-table", () => ({
  AgentResultsTable: () => <div data-testid="agent-results-table" />,
}));
vi.mock("@/components/task/environment-setup/proposal-review", () => ({
  ProposalReview: ({
    revision,
    onApprove,
    readOnly,
  }: {
    revision: {
      id: string;
      digest: string;
      secret_bindings: EnvironmentSetupSecretBinding[];
    };
    onApprove?: (digest: string, bindings: EnvironmentSetupSecretBinding[]) => void;
    readOnly?: boolean;
  }) => (
    <div data-testid="proposal-review">
      {revision.id}
      {onApprove && (
        <button
          type="button"
          disabled={readOnly}
          data-testid="mock-proposal-approve"
          onClick={() => onApprove(revision.digest, revision.secret_bindings)}
        >
          Approve
        </button>
      )}
    </div>
  ),
}));
vi.mock("@/components/task/environment-setup/clean-check-progress", () => ({
  CleanCheckProgress: ({ check }: { check: { id: string } }) => (
    <div data-testid="clean-check-progress">{check.id}</div>
  ),
}));

import { EnvironmentSetupSection } from "./environment-setup-section";

function emptySnapshot(
  overrides: Partial<EnvironmentSetupSnapshot> = {},
): EnvironmentSetupSnapshot {
  return {
    eligible: true,
    executor_profile_id: "profile-1",
    agent_results: [],
    history_count: 0,
    ...overrides,
  };
}

function activeRevision(
  overrides: Partial<EnvironmentSetupRevision> = {},
): EnvironmentSetupRevision {
  return {
    id: "rev-active",
    executor_profile_id: "profile-1",
    source: "agent" as const,
    status: "active" as const,
    shared_script: "mise install go",
    repositories: [
      {
        repository_id: "repo-1",
        repository_name: "kandev",
        base_branch: "main",
        script: "pnpm install",
        check_command: "pnpm test",
      },
    ],
    required_secrets: [],
    secret_bindings: [],
    summary: "Ready",
    digest: "digest-active",
    created_at: "2026-12-20T10:00:00Z",
    updated_at: "2026-12-20T10:00:00Z",
    ...overrides,
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  mocks.hook.snapshot = emptySnapshot();
  mocks.hook.loading = false;
  mocks.hook.loaded = true;
  mocks.hook.error = null;
  mocks.hook.revisions = [];
  mocks.hook.revisionsLoaded = false;
});
afterEach(cleanup);

describe("EnvironmentSetupSection", () => {
  it("opens the linked saved repository script after the profile page loads", () => {
    mocks.hook.snapshot = emptySnapshot({ active_revision: activeRevision() });
    window.history.replaceState(null, "", "/settings/executors/profile-1?setup_script=repo-1");
    render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );
    expect(screen.getByTestId("editor-open").getAttribute("data-script-kind")).toBe("repository");
    expect(screen.getByTestId("editor-open").getAttribute("data-repository-id")).toBe("repo-1");
    window.history.replaceState(null, "", "/");
  });

  it("opens the saved setup and explains when a linked repository was removed", () => {
    mocks.hook.snapshot = emptySnapshot({
      active_revision: activeRevision({
        repositories: [{ repository_id: "repo-1", repository_name: "kandev", removed: true }],
      }),
    });
    window.history.replaceState(null, "", "/settings/executors/profile-1?setup_script=repo-1");
    render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );
    expect(screen.getByTestId("editor-open").getAttribute("data-script-kind")).toBe("shared");
    expect(screen.getByTestId("editor-open").getAttribute("data-missing-repository")).toBe("true");
    window.history.replaceState(null, "", "/");
  });

  it("shows the not-set-up path and opens the agent and manual editors", () => {
    render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );
    expect(screen.getByTestId("environment-setup-status").textContent).toContain("Not set up");
    expect(screen.getByTestId("environment-setup-not-set-up")).toBeTruthy();
    fireEvent.click(screen.getByTestId("environment-setup-start-with-agent"));
    expect(screen.getByTestId("start-dialog-open")).toBeTruthy();
    fireEvent.click(screen.getByTestId("environment-setup-write-manually"));
    expect(screen.getByTestId("editor-open")).toBeTruthy();
  });

  it("shows a failed setup launch and opens a retry", async () => {
    mocks.hook.snapshot = emptySnapshot({
      latest_run: {
        id: "run-failed",
        executor_profile_id: "profile-1",
        workspace_id: "ws-1",
        task_id: "task-setup",
        session_id: "",
        agent_profile_ids: ["agent-1"],
        status: "failed",
        error_message: "remote launcher unavailable",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
    });
    render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );

    expect(screen.getByTestId("environment-setup-run-launch-error").textContent).toContain(
      "remote launcher unavailable",
    );
    expect(screen.getByTestId("environment-setup-open-run-task").getAttribute("href")).toBe(
      "/t/task-setup",
    );
    fireEvent.click(screen.getByTestId("environment-setup-run-retry"));
    expect(screen.getByTestId("start-dialog-open")).toBeTruthy();
    fireEvent.click(screen.getByTestId("environment-setup-write-manually"));
    expect(screen.getByTestId("editor-open")).toBeTruthy();
  });

  it("links no task when the failed setup's task is gone", () => {
    mocks.hook.snapshot = emptySnapshot({
      latest_run: {
        id: "run-failed",
        executor_profile_id: "profile-1",
        workspace_id: "ws-1",
        task_id: "",
        session_id: "",
        agent_profile_ids: [],
        status: "failed",
        error_message: "remote launcher unavailable",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
    });
    render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );
    expect(screen.getByTestId("environment-setup-run-launch-error")).toBeTruthy();
    expect(screen.queryByTestId("environment-setup-open-run-task")).toBeNull();
  });

  it.each([
    ["after", "2026-12-20T11:00:00Z", "Verified"],
    ["before", "2026-12-20T09:00:00Z", "Needs attention"],
  ])("shows the right status for a setup saved %s a failed launch", (_, createdAt, status) => {
    mocks.hook.snapshot = emptySnapshot({
      active_revision: activeRevision({ created_at: createdAt }),
      latest_run: {
        id: "run-failed",
        executor_profile_id: "profile-1",
        workspace_id: "ws-1",
        task_id: "task-setup",
        session_id: "",
        agent_profile_ids: [],
        status: "failed",
        error_message: "remote launcher unavailable",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
    });
    render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );
    expect(screen.getByTestId("environment-setup-status").textContent).toContain(status);
  });

  it.each(["failed", "cancelled"] as const)("shows cleanup retry for a %s run", async (status) => {
    mocks.hook.snapshot = emptySnapshot({
      latest_run: {
        id: `run-${status}-cleanup`,
        executor_profile_id: "profile-1",
        workspace_id: "ws-1",
        task_id: "task-setup",
        session_id: "",
        agent_profile_ids: ["agent-1"],
        status,
        ...(status === "failed" ? { error_message: "remote launcher unavailable" } : {}),
        cleanup_error: "task deletion failed",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
    });
    render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );

    expect(screen.getByTestId("environment-setup-run-cleanup-error")).toBeTruthy();
    if (status === "failed") {
      expect(screen.getByTestId("environment-setup-run-launch-error").textContent).toContain(
        "remote launcher unavailable",
      );
    }
    fireEvent.click(screen.getByTestId("environment-setup-run-retry-cleanup"));
    await waitFor(() =>
      expect(mocks.actions.retryRunCleanup).toHaveBeenCalledWith(`run-${status}-cleanup`),
    );
  });

  it("retries release of a saved setup environment", async () => {
    mocks.hook.snapshot = emptySnapshot({
      active_revision: activeRevision(),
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
    render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );

    expect(screen.getByTestId("environment-setup-run-cleanup-error").textContent).toContain(
      "Could not remove the setup environment.",
    );
    expect(screen.getByTestId("environment-setup-run-cleanup-error").textContent).not.toContain(
      "sandbox release failed",
    );
    fireEvent.click(screen.getByTestId("environment-setup-run-retry-cleanup"));
    await waitFor(() => expect(mocks.actions.retryRunCleanup).toHaveBeenCalledWith("run-finished"));
  });

  it("shows the active setup summary and verifies again", async () => {
    mocks.hook.snapshot = emptySnapshot({
      active_revision: activeRevision(),
      history_count: 2,
    });
    render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );
    expect(screen.getByTestId("environment-setup-status").textContent).toContain("Verified");
    expect(screen.getByTestId("environment-setup-active").textContent).toContain("kandev");
    expect(screen.queryByText("mise install go")).toBeNull();
    fireEvent.click(screen.getByTestId("environment-setup-script-toggle"));
    expect(screen.getByText("mise install go")).toBeTruthy();
    fireEvent.click(screen.getByTestId("environment-setup-verify-again"));
    await waitFor(() => expect(mocks.actions.startCheck).toHaveBeenCalledWith({ kind: "verify" }));
  });

  it("requires confirmation before removing the active setup", async () => {
    mocks.hook.snapshot = emptySnapshot({ active_revision: activeRevision() });
    render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );
    fireEvent.click(screen.getByTestId("environment-setup-remove"));
    expect(mocks.actions.removeSetup).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("environment-setup-remove-confirm"));
    await waitFor(() => expect(mocks.actions.removeSetup).toHaveBeenCalledTimes(1));
  });

  it("shows the Setting up badge and setup task link during review and clean check", () => {
    const activeRun = {
      id: "run-1",
      executor_profile_id: "profile-1",
      workspace_id: "ws-1",
      task_id: "task-setup",
      session_id: "session-1",
      agent_profile_ids: [],
      status: "active" as const,
      created_at: "2026-12-20T10:00:00Z",
      updated_at: "2026-12-20T10:00:00Z",
    };
    const expectTaskLink = () =>
      expect(
        screen
          .getAllByTestId("environment-setup-open-run-task")
          .map((link) => link.getAttribute("href")),
      ).toEqual(["/t/task-setup"]);
    mocks.hook.snapshot = emptySnapshot({
      active_run: activeRun,
      open_revision: activeRevision({ id: "rev-open", status: "proposed", source: "agent" }),
    });
    const { rerender } = render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );
    expect(screen.getByTestId("environment-setup-status").textContent).toContain("Setting up");
    expectTaskLink();
    mocks.hook.snapshot = emptySnapshot({
      active_run: activeRun,
      open_revision: activeRevision({ id: "rev-open", status: "checking", source: "agent" }),
      latest_check: {
        id: "check-1",
        executor_profile_id: "profile-1",
        revision_id: "rev-open",
        kind: "candidate",
        status: "running",
        steps: [],
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
    });
    rerender(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );
    expect(screen.getByTestId("environment-setup-status").textContent).toContain("Setting up");
    expectTaskLink();
  });

  it("blocks manual script edits while a setup run is active", () => {
    mocks.hook.snapshot = emptySnapshot({
      active_revision: activeRevision(),
      active_run: {
        id: "run-1",
        executor_profile_id: "profile-1",
        workspace_id: "ws-1",
        task_id: "task-setup",
        session_id: "session-1",
        agent_profile_ids: [],
        status: "active",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
    });
    render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );
    expect(
      (screen.getByTestId("environment-setup-write-manually") as HTMLButtonElement).disabled,
    ).toBe(true);
    expect(screen.getByTestId("environment-setup-edit-blocked").textContent).toContain(
      "Stop setup",
    );
  });

  it("shows the open proposal review with the SSH notice before approval", () => {
    mocks.hook.snapshot = emptySnapshot({
      open_revision: activeRevision({
        id: "rev-open",
        status: "proposed",
        source: "agent",
      }),
    });
    render(
      <EnvironmentSetupSection profileId="profile-1" profileName="SSH dev" executorType="ssh" />,
    );
    expect(screen.getByTestId("proposal-review").textContent).toContain("rev-open");
  });

  it.each(["cancelled", "interrupted"] as const)(
    "allows a %s candidate check proposal to be approved again",
    async (status) => {
      mocks.hook.snapshot = emptySnapshot({
        open_revision: activeRevision({
          id: "rev-open",
          status: "proposed",
          source: "agent",
        }),
        latest_check: {
          id: `check-${status}`,
          executor_profile_id: "profile-1",
          revision_id: "rev-open",
          kind: "candidate",
          status,
          steps: [],
          created_at: "2026-12-20T10:00:00Z",
          updated_at: "2026-12-20T10:00:00Z",
        } satisfies EnvironmentSetupCheck,
      });
      render(
        <EnvironmentSetupSection
          profileId="profile-1"
          profileName="Cloud dev"
          executorType="mock_remote"
        />,
      );

      fireEvent.click(screen.getByTestId("environment-setup-proposal-toggle"));
      const approve = screen.getByTestId("mock-proposal-approve") as HTMLButtonElement;
      expect(approve.disabled).toBe(false);
      fireEvent.click(approve);
      await waitFor(() =>
        expect(mocks.actions.approve).toHaveBeenCalledWith("rev-open", "digest-active", []),
      );
    },
  );

  it("loads history on demand", async () => {
    mocks.hook.snapshot = emptySnapshot({ active_revision: activeRevision(), history_count: 1 });
    mocks.hook.revisions = [activeRevision()];
    render(
      <EnvironmentSetupSection
        profileId="profile-1"
        profileName="Cloud dev"
        executorType="mock_remote"
      />,
    );
    fireEvent.click(screen.getByTestId("environment-setup-history-toggle"));
    await waitFor(() => expect(mocks.actions.loadRevisions).toHaveBeenCalledTimes(1));
  });
});
