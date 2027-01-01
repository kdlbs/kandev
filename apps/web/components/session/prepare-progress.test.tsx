import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Message } from "@/lib/types/http";
import type { PrepareStepInfo } from "@/lib/state/slices/session-runtime/types";

let mockSteps: PrepareStepInfo[] = [];
let mockPrepareStatus: "preparing" | "completed" | "failed" = "preparing";
let mockSessionState: string = "STARTING";
let mockMessages: Message[] = [];
let mockPrepareError: string | undefined;
let mockExecutorName: string | undefined;
let mockExecutorProfileName: string | undefined;
let mockHasPrepareState = true;
let mockSessionError: string | undefined;
let mockSessionMetadata: Record<string, unknown> | undefined;
const CREATE_WORKTREE = "Create worktree";
const MCP_VERIFICATION_KIND = "agent_mcp_verification";
const UPLOADING_CREDENTIALS = "Uploading credentials";
const ENVIRONMENT_SETUP_FAILED = "Environment setup failed";
const PREPARED_WITH_WARNINGS = "Environment prepared with warnings";
const SHOW_PREPARATION_DETAILS = "Show preparation details";
const UNSUPPORTED_ON_DEMAND_RECOVERY =
  "This Git server does not support on-demand downloads. Set this repository to Standard and retry.";

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) =>
    selector({
      prepareProgress: {
        bySessionId: mockHasPrepareState
          ? {
              "session-1": {
                sessionId: "session-1",
                status: mockPrepareStatus,
                steps: mockSteps,
                errorMessage: mockPrepareError,
              },
            }
          : {},
      },
      taskSessions: {
        items: {
          "session-1": {
            id: "session-1",
            task_id: "task-1",
            state: mockSessionState,
            executor_name: mockExecutorName,
            executor_profile_name: mockExecutorProfileName,
            error_message: mockSessionError,
            metadata: mockSessionMetadata,
          },
        },
      },
      sessionAgentctl: {
        itemsBySessionId: {},
      },
      messages: {
        bySession: {
          "session-1": mockMessages,
        },
      },
    }),
  useAppStoreApi: () => ({
    getState: () => ({
      addUserShell: vi.fn(),
      setRightPanelActiveTab: vi.fn(),
      setMobileSessionPanel: vi.fn(),
    }),
  }),
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({
    isFinePointer: true,
    isMobile: false,
    usesDesktopWorkbench: true,
  }),
}));

vi.mock("@/lib/state/dockview-store", () => ({ useDockviewStore: () => vi.fn() }));

import { deriveStatus, PrepareProgress } from "./prepare-progress";

function resetPrepareProgressMocks() {
  cleanup();
  mockMessages = [];
  mockPrepareError = undefined;
  mockExecutorName = undefined;
  mockExecutorProfileName = undefined;
  mockSessionError = undefined;
  mockSessionMetadata = undefined;
  mockHasPrepareState = true;
}

describe("deriveStatus", () => {
  it("lets a terminal session state override an unfinished restored step", () => {
    expect(
      deriveStatus({
        prepareStatus: "preparing",
        sessionState: "FAILED",
        agentctlStatus: undefined,
        hasFailedStep: false,
        hasWarnings: false,
        hasRunningStep: true,
      }),
    ).toBe("failed");
  });

  it("lets a ready controller retire an unfinished marker after launch", () => {
    expect(
      deriveStatus({
        prepareStatus: "preparing",
        sessionState: "RUNNING",
        agentctlStatus: "ready",
        hasFailedStep: false,
        hasWarnings: false,
        hasRunningStep: true,
      }),
    ).toBe("completed");
  });

  it("keeps the active stage while a new session is still starting", () => {
    expect(
      deriveStatus({
        prepareStatus: "preparing",
        sessionState: "STARTING",
        agentctlStatus: "ready",
        hasFailedStep: false,
        hasWarnings: false,
        hasRunningStep: true,
      }),
    ).toBe("preparing");
  });
});

describe("PrepareProgress", () => {
  afterEach(resetPrepareProgressMocks);

  it("shows the recorded environment name in the preparation entry", () => {
    mockPrepareStatus = "completed";
    mockSessionState = "RUNNING";
    mockExecutorName = "K8s";
    mockExecutorProfileName = "Dev";
    mockSteps = [];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByTestId("prepare-progress-toggle").textContent).toBe(
      "Environment prepared · K8s · Dev",
    );
  });

  it("hides skipped steps that have no useful details", () => {
    mockPrepareStatus = "preparing";
    mockSessionState = "STARTING";
    mockSteps = [
      {
        name: UPLOADING_CREDENTIALS,
        status: "skipped",
      },
      {
        name: "Waiting for agent controller",
        status: "completed",
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.queryByText(UPLOADING_CREDENTIALS)).toBeNull();
    expect(screen.getByText("Waiting for agent controller")).toBeTruthy();
  });

  it("keeps the fallback notice row visible because it carries a warning", () => {
    mockPrepareStatus = "preparing";
    mockSessionState = "STARTING";
    mockSteps = [
      {
        name: "Reconnecting cloud sandbox",
        status: "skipped",
        warning:
          "Previous sandbox is no longer available; provisioning a fresh one for this branch.",
        warningDetail: "Old sandbox could not be reached.",
        output: "Old sandbox: kandev-old\nNew sandbox: kandev-new\nBranch: feature/foo",
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByText("Reconnecting cloud sandbox")).toBeTruthy();
    expect(
      screen.getByText(
        "Previous sandbox is no longer available; provisioning a fresh one for this branch.",
      ),
    ).toBeTruthy();
  });

  it("relabels the header when the only warning is the fallback notice", () => {
    mockPrepareStatus = "completed";
    mockSessionState = "RUNNING";
    mockSteps = [
      {
        name: "Reconnecting cloud sandbox",
        status: "skipped",
        warning:
          "Previous sandbox is no longer available; provisioning a fresh one for this branch.",
      },
      { name: "Creating cloud sandbox", status: "completed" },
      { name: "Waiting for agent controller", status: "completed" },
    ];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByText("Environment prepared on a fresh sandbox")).toBeTruthy();
    expect(screen.queryByText(PREPARED_WITH_WARNINGS)).toBeNull();
  });

  it("uses the generic warnings header when warnings are unrelated to fallback", () => {
    mockPrepareStatus = "completed";
    mockSessionState = "RUNNING";
    mockSteps = [
      {
        name: UPLOADING_CREDENTIALS,
        status: "completed",
        warning: "Some credentials skipped",
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByText(PREPARED_WITH_WARNINGS)).toBeTruthy();
    expect(screen.queryByText("Environment prepared on a fresh sandbox")).toBeNull();
  });
});

describe("PrepareProgress failure details", () => {
  afterEach(resetPrepareProgressMocks);

  it("shows checkout-mode recovery guidance for unsupported on-demand clones", () => {
    mockPrepareStatus = "failed";
    mockSessionState = "FAILED";
    mockSteps = [
      {
        name: "Clone repository",
        kind: "repository_clone",
        failureCode: "unsupported_filter",
        status: "failed",
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByText(UNSUPPORTED_ON_DEMAND_RECOVERY)).toBeTruthy();
  });

  it("keeps failed preparation diagnostics collapsed until requested", () => {
    mockPrepareStatus = "failed";
    mockSessionState = "FAILED";
    mockPrepareError =
      "branch feature/very-long-name not found locally or on remote: fatal: could not resolve host";
    mockSteps = [
      {
        name: CREATE_WORKTREE,
        status: "failed",
        error: "fatal: could not resolve host github.com",
        output: "git fetch origin feature/very-long-name",
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByText(ENVIRONMENT_SETUP_FAILED)).toBeTruthy();
    expect(screen.queryByText(/branch feature\/very-long-name not found/)).toBeNull();
    expect(screen.queryByText(CREATE_WORKTREE)).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: SHOW_PREPARATION_DETAILS }));

    expect(screen.getByText(/branch feature\/very-long-name not found/)).toBeTruthy();
    expect(screen.getByText("fatal: could not resolve host github.com")).toBeTruthy();
    expect(screen.getByText(CREATE_WORKTREE)).toBeTruthy();
  });

  it("keeps a distinct failure summary beside a generic credential-transfer step error", () => {
    mockPrepareStatus = "failed";
    mockSessionState = "FAILED";
    mockPrepareError = "credential source file could not be read: /tmp/source.json";
    mockSteps = [
      {
        name: UPLOADING_CREDENTIALS,
        status: "failed",
        error: "credential files could not be transferred safely",
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);
    fireEvent.click(screen.getByRole("button", { name: SHOW_PREPARATION_DETAILS }));

    expect(
      screen.getByText("credential source file could not be read: /tmp/source.json"),
    ).toBeTruthy();
    expect(screen.getByText("credential files could not be transferred safely")).toBeTruthy();
  });

  it("suppresses only a summary that duplicates the displayed failed-step error", () => {
    mockPrepareStatus = "failed";
    mockSessionState = "FAILED";
    mockPrepareError = "prepare script failed: exit status 137";
    mockSteps = [
      {
        name: "Running prepare script",
        status: "failed",
        error: "prepare script failed: exit status 137",
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);
    fireEvent.click(screen.getByRole("button", { name: SHOW_PREPARATION_DETAILS }));

    expect(screen.getAllByText("prepare script failed: exit status 137")).toHaveLength(1);
  });
});

describe("PrepareProgress failure summary rendering", () => {
  afterEach(resetPrepareProgressMocks);

  it("keeps the top-level error summary when no failed step carries its own error", () => {
    mockPrepareStatus = "failed";
    mockSessionState = "FAILED";
    mockPrepareError = "environment setup failed: no usable sandbox";
    mockSteps = [{ name: CREATE_WORKTREE, status: "failed" }];

    render(<PrepareProgress sessionId="session-1" />);
    fireEvent.click(screen.getByRole("button", { name: SHOW_PREPARATION_DETAILS }));

    expect(screen.getByText("environment setup failed: no usable sandbox")).toBeTruthy();
  });

  it("strips ANSI escapes from output, errors, warning details, and summary", () => {
    mockPrepareStatus = "failed";
    mockSessionState = "FAILED";
    mockPrepareError = "\u001b[36menvironment setup failed\u001b[0m";
    mockSteps = [
      {
        name: CREATE_WORKTREE,
        status: "failed",
        output: "\u001b[36mInstalling dependencies...\u001b[0m",
        error: "\u001b[31mexit status 137\u001b[0m",
        warning: "Check output",
        warningDetail: "\u001b[33mwarn detail\u001b[0m",
      },
    ];

    const { container } = render(<PrepareProgress sessionId="session-1" />);
    fireEvent.click(screen.getByRole("button", { name: SHOW_PREPARATION_DETAILS }));

    expect(screen.getByText("Installing dependencies...")).toBeTruthy();
    expect(screen.getByText("exit status 137")).toBeTruthy();
    expect(screen.getByText("Check output")).toBeTruthy();
    fireEvent.click(screen.getByText("Details"));
    expect(screen.getByText("warn detail")).toBeTruthy();
    expect(container.textContent).not.toContain("\u001b");
    expect(container.textContent).not.toContain("[36m");
    expect(screen.getByText("environment setup failed")).toBeTruthy();
  });

  it("strips ANSI escapes from the top summary when no step carries an error", () => {
    mockPrepareStatus = "failed";
    mockSessionState = "FAILED";
    mockPrepareError = "\u001b[36menvironment setup failed\u001b[0m";
    mockSteps = [{ name: CREATE_WORKTREE, status: "failed" }];

    const { container } = render(<PrepareProgress sessionId="session-1" />);
    fireEvent.click(screen.getByRole("button", { name: SHOW_PREPARATION_DETAILS }));

    expect(screen.getByText("environment setup failed")).toBeTruthy();
    expect(container.textContent).not.toContain("\u001b");
    expect(container.textContent).not.toContain("[36m");
  });
});

describe("PrepareProgress failed preparation reload", () => {
  afterEach(resetPrepareProgressMocks);

  it("retains a failed preparation error from the session after reload clears prepare progress", () => {
    mockHasPrepareState = false;
    mockSessionState = "FAILED";
    mockSessionError = "Sprite agent controller upload failed: HTTP 400: fixture denied";

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByTestId("prepare-progress-panel").getAttribute("data-status")).toBe("failed");
    expect(screen.getByText("Environment setup failed")).toBeTruthy();
    expect(screen.queryByText(/fixture denied/)).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: SHOW_PREPARATION_DETAILS }));

    expect(screen.getByText(/fixture denied/)).toBeTruthy();
  });

  it("hides a generic completion row for a fresh Sprite controller failure without prepare_result", () => {
    mockHasPrepareState = false;
    mockSessionState = "FAILED";
    mockSessionMetadata = {
      agent_start_attempt_id: "start-attempt-1",
      last_agent_error: {
        scope: "session",
        message: "The agent could not start.",
        phase: "bootstrap",
        causes: [
          {
            operation: "start",
            code: "unknown",
            reason: "sprite_controller_digest_mismatch",
          },
        ],
      },
    };

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.queryByTestId("prepare-progress-panel")).toBeNull();
  });
});

describe("PrepareProgress imported MCP warnings", () => {
  afterEach(resetPrepareProgressMocks);

  it("presents auth-required imported MCP verification as a warning when overall prepare completes", () => {
    mockPrepareStatus = "completed";
    mockSessionState = "RUNNING";
    mockSteps = [
      {
        name: "",
        kind: MCP_VERIFICATION_KIND,
        mcpServerId: "plugin-atlassian-atlassian",
        failureCode: "authentication_required",
        status: "failed",
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByText(PREPARED_WITH_WARNINGS)).toBeTruthy();
    expect(screen.getByText("Verify connection: plugin-atlassian-atlassian")).toBeTruthy();
    expect(screen.getByTestId("prepare-step-warning-icon")).toBeTruthy();
  });

  it("preserves error header when an auth warning coexists with a genuine step failure", () => {
    mockPrepareStatus = "completed";
    mockSessionState = "RUNNING";
    mockSteps = [
      {
        name: CREATE_WORKTREE,
        status: "failed",
      },
      {
        name: "",
        kind: MCP_VERIFICATION_KIND,
        mcpServerId: "plugin-atlassian-atlassian",
        failureCode: "authentication_required",
        status: "failed",
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByText("Environment setup finished with errors")).toBeTruthy();
  });

  it("keeps a neutral header only when the failure notice covers every failed step", () => {
    mockPrepareStatus = "failed";
    mockSessionState = "FAILED";
    mockSteps = [{ name: "Finish required steps", kind: "prepare_script", status: "failed" }];
    const { rerender } = render(<PrepareProgress sessionId="session-1" />);
    expect(screen.getByRole("status").textContent).toBe("Preparation steps");
    expect(screen.getByTestId("prepare-progress-panel").getAttribute("data-status")).toBe("failed");

    mockSteps = [...mockSteps, { name: CREATE_WORKTREE, status: "failed" }];
    rerender(<PrepareProgress sessionId="session-1" />);
    expect(screen.getByRole("status").textContent).toBe(ENVIRONMENT_SETUP_FAILED);
  });

  it("shows a failed environment script as a warning when setup continued", () => {
    mockPrepareStatus = "completed";
    mockSessionState = "RUNNING";
    mockSteps = [{ name: "Run prepare script", kind: "prepare_script", status: "failed" }];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByText(PREPARED_WITH_WARNINGS)).toBeTruthy();
    expect(screen.queryByText("Environment setup finished with errors")).toBeNull();
  });

  it("preserves error header for non-authentication MCP verification failure", () => {
    mockPrepareStatus = "completed";
    mockSessionState = "RUNNING";
    mockSteps = [
      {
        name: "",
        kind: MCP_VERIFICATION_KIND,
        mcpServerId: "plugin-atlassian-atlassian",
        failureCode: "connection_failed",
        status: "failed",
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByText("Environment setup finished with errors")).toBeTruthy();
  });

  it("shows retained command details inside the expanded failed preparation row", () => {
    mockPrepareStatus = "failed";
    mockSessionState = "FAILED";
    mockSteps = [
      {
        name: "",
        kind: "agent_mcp_approval",
        mcpServerId: "server-a",
        failureCode: "connection_failed",
        status: "failed",
        mcpDiagnostic: {
          operation: "enable",
          stage: "wait",
          kind: "output_wait_timeout",
          message: "WaitDelay expired before I/O complete",
          exitCode: 0,
        },
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);
    fireEvent.click(screen.getByRole("button", { name: SHOW_PREPARATION_DETAILS }));

    expect(screen.getByText("Native command failed during server approval.")).toBeTruthy();
    expect(screen.getByTestId("agent-mcp-diagnostic-message").textContent).toBe(
      "WaitDelay expired before I/O complete",
    );
    expect(screen.getByTestId("agent-mcp-retry")).toBeTruthy();
  });
});

describe("PrepareProgress remote helper feedback", () => {
  afterEach(resetPrepareProgressMocks);

  it("shows a localized typed helper download row with no raw step name", () => {
    mockPrepareStatus = "preparing";
    mockSessionState = "STARTING";
    mockSteps = [
      {
        name: "",
        kind: "remote_helper_download",
        remotePlatform: "linux/amd64",
        status: "running",
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByText("Downloading remote helper (linux/amd64)")).toBeTruthy();
  });

  it("shows localized helper timeout recovery and keeps the raw failure as detail", () => {
    mockPrepareStatus = "failed";
    mockSessionState = "FAILED";
    mockSteps = [
      {
        name: "",
        kind: "remote_helper_download",
        remotePlatform: "linux/amd64",
        failureCode: "timeout",
        status: "failed",
        error: "context deadline exceeded",
      },
    ];

    render(<PrepareProgress sessionId="session-1" />);
    fireEvent.click(screen.getByRole("button", { name: SHOW_PREPARATION_DETAILS }));

    expect(screen.getByText("Remote helper download timed out (linux/amd64)")).toBeTruthy();
    expect(
      screen.getByText(
        "Use the full offline runtime archive or configure an explicit helper path.",
      ),
    ).toBeTruthy();
    expect(screen.getByText("context deadline exceeded")).toBeTruthy();
  });
});

function makeSetupScriptMessage(overrides: Partial<Message["metadata"] & object> = {}): Message {
  return {
    id: "msg-1",
    task_id: "task-1" as Message["task_id"],
    session_id: "session-1" as Message["session_id"],
    author_type: "agent",
    content: "Installing deps...\nDone.",
    type: "script_execution",
    created_at: "2026-05-27T19:06:51Z",
    metadata: {
      script_type: "setup",
      command: "make install",
      status: "exited",
      exit_code: 0,
      started_at: "2026-05-27T19:06:51Z",
      completed_at: "2026-05-27T19:06:54Z",
      ...overrides,
    },
  };
}

describe("PrepareProgress per-repo setup script", () => {
  afterEach(() => {
    cleanup();
    mockMessages = [];
  });

  it("renders the per-repo setup script as a step inside the panel", () => {
    // `preparing` keeps the panel auto-expanded so step rows render.
    mockPrepareStatus = "preparing";
    mockSessionState = "STARTING";
    mockSteps = [
      { name: "Validate repository", status: "completed" },
      { name: CREATE_WORKTREE, status: "completed" },
    ];
    mockMessages = [makeSetupScriptMessage()];

    render(<PrepareProgress sessionId="session-1" />);

    expect(screen.getByTestId("prepare-progress-header-spinner")).toBeTruthy();
    expect(screen.getByText("Run repository setup script")).toBeTruthy();
    expect(screen.getByText("make install")).toBeTruthy();
  });

  it("marks a failed setup script as a failed step with an error message", () => {
    // `failed` keeps the panel auto-expanded.
    mockPrepareStatus = "failed";
    mockSessionState = "FAILED";
    mockSteps = [{ name: CREATE_WORKTREE, status: "completed" }];
    mockMessages = [makeSetupScriptMessage({ exit_code: 2 })];

    render(<PrepareProgress sessionId="session-1" />);

    fireEvent.click(screen.getByRole("button", { name: SHOW_PREPARATION_DETAILS }));
    expect(screen.getByText("Script exited with code 2")).toBeTruthy();
  });
});
