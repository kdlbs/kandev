/* eslint-disable max-lines -- continuity cases share one recovery-summary fixture. */
import { TaskCloudAvailabilityProvider } from "../task-cloud-availability";
import type { ReactNode } from "react";
import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { RecoverySummary, TaskSession } from "@/lib/types/http";
import { useSessionRecoveryIndicator } from "../session-recovery-indicator";
import { sessionRecoveryIndicator, summarizeRecoveryView } from "./remote-continuity-view";

const mocks = vi.hoisted(() => ({
  handleRecover: vi.fn(),
  handleRetry: vi.fn(),
  recoveryError: null as Error | null,
  busyAction: null as string | null,
  resumingLabel: "Resuming...",
  freshConfirmation: null as null | (() => void),
  recoveryStateKeys: [] as Array<string | null>,
}));

const START_FRESH_TEST_ID = "remote-continuity-start-fresh";
const START_FRESH_CONFIRMATION_TEST_ID = "remote-continuity-start-fresh-confirmation";
const CONFIRM_START_FRESH_TEST_ID = "remote-continuity-confirm-start-fresh";
const REMOTE_CONTINUITY_WARNING_TEST_ID = "remote-continuity-warning";
const REMOTE_CONTINUITY_RESUME_TEST_ID = "remote-continuity-resume";
const TASK_ID = "task-1";
const SESSION_ID = "session-1";
const EXECUTION_ID = "execution-1";
const SPRITE_UPLOAD_FAILURE_MESSAGE = "The agent controller could not be uploaded to Sprites.";
const SPRITE_DIGEST_FAILURE_DETAIL = "The agent controller checksum did not match after upload.";
const SPRITE_START_FAILURE_MESSAGE = "The agent could not start.";
const REMOTE_CONTINUITY_SUMMARY_TEST_ID = "remote-continuity-summary";
const CHECK_AGAIN_TEST_ID = "remote-continuity-check-again";
const PROGRESS_ATTR = "data-progress";

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      taskSessions: { items: {} },
      system: { metrics: null },
      connection: { status: "connected" },
    }),
}));

vi.mock("@/hooks/domains/session/use-session-recovery-actions", () => ({
  useSessionRecoveryActions: (options: { recoveryStateKey?: string | null }) => {
    mocks.recoveryStateKeys.push(options.recoveryStateKey ?? null);
    return {
      handleRecover: mocks.handleRecover,
      handleRetry: mocks.handleRetry,
      recoveryError: mocks.recoveryError,
      busyAction: mocks.busyAction,
    };
  },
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
        "task:recoveryHistoryIncompleteAdvice":
          "Some messages are missing. Check recent changes before continuing.",
        "task:recoveryStageChecking": "Checking saved messages",
        "task:recoveryStageWaking": "Waking Sprite",
        "task:recoverySlowChecking": "Still checking saved messages",
        "task:recoveryStalledChecking": "Still checking saved messages after 60 seconds.",
        "task:recoveryCheckAgain": "Check again",
        "task:recoveryCheckingAgain": "Checking again...",
        "task:recoveryNextStepCheckAgain": "Select Check again to retry.",
        "task:recoveryNextStepOwner": "Ask the workspace owner to restore access.",
        "task:recoveryNextStepWait": "Wait for the current check to finish.",
        "task:recoveryReasonOwnerMismatch": "The saved session belongs to a different owner.",
        "task:recoveryStoppedAdvice": "Agent stopped.",
        "task:sessionFallbackLabel": "Session",
        "common:cancel": "Cancel",
      })[key] ?? key,
  }),
}));

import { RemoteContinuitySummary } from "./remote-continuity-summary";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  window.sessionStorage.clear();
  mocks.handleRecover.mockReset();
  mocks.handleRetry.mockReset();
  mocks.recoveryError = null;
  mocks.busyAction = null;
  mocks.freshConfirmation = null;
  mocks.recoveryStateKeys = [];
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
    history_integrity: "unverified",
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
  it("hides recovery controls during an active initial preparation", () => {
    const preparing = {
      ...remoteSession("none"),
      state: "CREATED",
      metadata: {
        prepare_attempt: {
          preparation_id: "preparation-1",
          preparation_started_at: "2026-12-20T18:00:00Z",
        },
      },
      recovery_summary: {
        ...remoteSession("none").recovery_summary!,
        connection: "preparing",
        history_integrity: "unknown",
        turn_disposition: "running",
        safe_action: "none",
      },
    } as TaskSession;

    render(<RemoteContinuitySummary session={preparing} />);

    expect(screen.queryByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID)).toBeNull();
    expect(screen.queryByTestId("remote-continuity-details")).toBeNull();
    expect(screen.queryByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeNull();
  });

  it("keeps recovery ownership stable through startup progress and retires it when healthy", () => {
    const failed = remoteSession("resume");
    const rendered = render(<RemoteContinuitySummary session={failed} />);
    const failedKey = mocks.recoveryStateKeys.at(-1);

    const starting = {
      ...remoteSession("none", false, TASK_ID, SESSION_ID, 1),
      state: "STARTING",
      metadata: { agent_start_attempt_id: "attempt-1" },
      recovery_summary: {
        ...failed.recovery_summary!,
        revision: 2,
        connection: "reconnecting",
        safe_action: "none",
      },
    } as TaskSession;
    rendered.rerender(<RemoteContinuitySummary session={starting} />);
    expect(mocks.recoveryStateKeys.at(-1)).toBe(failedKey);

    const healthy = {
      ...starting,
      state: "RUNNING",
      metadata: {},
      recovery_summary: {
        ...starting.recovery_summary!,
        revision: 3,
        connection: "connected",
        history_integrity: "verified",
        turn_disposition: "running",
        safe_action: "none",
      },
    } as TaskSession;
    rendered.rerender(<RemoteContinuitySummary session={healthy} />);
    expect(mocks.recoveryStateKeys.at(-1)).not.toBe(failedKey);
  });
});

describe("Sprite controller setup failure continuity", () => {
  it("hides unverified disconnect advice after a confirmed fresh Sprite controller setup failure", () => {
    const failed = {
      ...remoteSession("resume"),
      recovery_summary: {
        ...remoteSession("resume").recovery_summary!,
        history_integrity: "unverified",
      },
      execution_runtime: null,
      error_message: SPRITE_UPLOAD_FAILURE_MESSAGE,
      metadata: {
        prepare_result: {
          success: false,
          error_message: SPRITE_UPLOAD_FAILURE_MESSAGE,
        },
        last_agent_error: {
          message: SPRITE_START_FAILURE_MESSAGE,
          causes: [
            {
              operation: "start",
              code: "unknown",
              reason: "sprite_controller_digest_mismatch",
              detail: SPRITE_DIGEST_FAILURE_DETAIL,
            },
          ],
        },
      },
    } as TaskSession;

    render(<RemoteContinuitySummary session={failed} />);

    expect(screen.queryByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID)).toBeNull();
    expect(screen.queryByTestId("remote-continuity-details")).toBeNull();
    expect(screen.queryByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeNull();
  });

  it("keeps a genuine missing-message warning without a duplicate Resume after setup failure", () => {
    const failed = {
      ...remoteSession("resume"),
      recovery_summary: {
        ...remoteSession("resume").recovery_summary!,
        history_integrity: "incomplete",
      },
      execution_runtime: null,
      error_message: SPRITE_UPLOAD_FAILURE_MESSAGE,
      metadata: {
        prepare_result: {
          success: false,
          error_message: SPRITE_UPLOAD_FAILURE_MESSAGE,
        },
        last_agent_error: {
          message: SPRITE_START_FAILURE_MESSAGE,
          causes: [
            {
              operation: "start",
              code: "unknown",
              reason: "sprite_controller_digest_mismatch",
              detail: SPRITE_DIGEST_FAILURE_DETAIL,
            },
          ],
        },
      },
    } as TaskSession;

    render(<RemoteContinuitySummary session={failed} />);

    expect(screen.getByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
      "Some messages are missing. Check recent changes before continuing.",
    );
    expect(screen.queryByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeNull();
  });
});

describe("mixed remote evidence beside Sprite setup failure", () => {
  it.each([
    {
      name: "open recovery block",
      session: {
        ...remoteSession("resume"),
        session_recovery_blocks: [
          {
            id: "old:g1",
            incarnation_id: "old",
            expected_generation: 1,
            reason: "unknown_prompt_outcome",
            consumer_reference: "agent_delivery",
            delivery_submission_id: "previous-delivery",
            delivery_stream_id: "old:g1",
            updated_at: "2026-12-21T00:00:00Z",
          },
        ],
      },
      expectedWarning: "task:recoveryReconnectingAdvice",
    },
    {
      name: "lost workspace",
      session: remoteSession("start_fresh", true),
      expectedWarning: "task:recoveryWorkspaceLostAdvice",
    },
    {
      name: "unavailable storage",
      session: {
        ...remoteSession("none"),
        recovery_summary: {
          ...remoteSession("none").recovery_summary!,
          send_blocked: true,
          output_recovery: "unavailable",
          safe_action: "storage",
        },
      },
      expectedWarning: "task:recoveryOutputUnavailableAdvice",
    },
  ])(
    "retains $name evidence beside setup recovery without a duplicate action",
    ({ session, expectedWarning }) => {
      const failed = {
        ...session,
        execution_runtime: null,
        error_message: SPRITE_UPLOAD_FAILURE_MESSAGE,
        metadata: {
          prepare_result: {
            success: false,
            error_message: SPRITE_UPLOAD_FAILURE_MESSAGE,
          },
          last_agent_error: {
            message: SPRITE_START_FAILURE_MESSAGE,
            causes: [
              {
                operation: "start",
                code: "unknown",
                reason: "sprite_controller_digest_mismatch",
                detail: SPRITE_DIGEST_FAILURE_DETAIL,
              },
            ],
          },
        },
      } as TaskSession;

      render(<RemoteContinuitySummary session={failed} />);

      expect(screen.getByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeTruthy();
      expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
        expectedWarning,
      );
      expect(screen.queryByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeNull();
      expect(screen.queryByTestId("remote-continuity-start-fresh")).toBeNull();
    },
  );
});

describe("fresh pre-attachment failure continuity", () => {
  it("hides unverified history advice and Resume for a fresh failed setup", () => {
    const failed = {
      ...remoteSession("resume"),
      agent_execution_id: "",
      error_message: "prepare script failed: exit status 137",
      metadata: {
        last_agent_error: {
          message: SPRITE_START_FAILURE_MESSAGE,
          phase: "bootstrap",
          causes: [{ operation: "start", code: "unknown", reason: "unclassified" }],
        },
      },
    } as TaskSession;

    render(<RemoteContinuitySummary session={failed} />);

    expect(screen.queryByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID)).toBeNull();
    expect(screen.queryByTestId("remote-continuity-details")).toBeNull();
    expect(screen.queryByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeNull();
  });

  it("hides the banner for a fresh prepare failure without a bootstrap error record", () => {
    const failed = {
      ...remoteSession("resume"),
      error_message: "Environment preparation failed",
      metadata: {
        prepare_result: { status: "failed", success: false },
      },
    } as TaskSession;

    render(<RemoteContinuitySummary session={failed} />);

    expect(screen.queryByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeNull();
  });

  it("hides the banner for an initial start bootstrap failure after execution assignment", () => {
    const failed = {
      ...remoteSession("resume"),
      agent_execution_id: EXECUTION_ID,
      error_message: SPRITE_START_FAILURE_MESSAGE,
      metadata: {
        last_agent_error: {
          message: SPRITE_START_FAILURE_MESSAGE,
          phase: "bootstrap",
          execution_id: EXECUTION_ID,
          causes: [{ operation: "start", code: "unknown", reason: "unclassified" }],
        },
      },
    } as TaskSession;

    render(<RemoteContinuitySummary session={failed} />);

    expect(screen.queryByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeNull();
  });
});

describe("post-start failure continuity keeps recovery", () => {
  it("keeps recovery for a post-start resume failure with an execution id", () => {
    const failed = {
      ...remoteSession("resume"),
      agent_execution_id: EXECUTION_ID,
      error_message: "The agent could not resume.",
      metadata: {
        last_agent_error: {
          message: "The agent could not resume.",
          phase: "bootstrap",
          execution_id: EXECUTION_ID,
          causes: [{ operation: "resume", code: "unknown", reason: "unclassified" }],
        },
      },
    } as TaskSession;

    render(<RemoteContinuitySummary session={failed} />);

    expect(screen.getByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeTruthy();
  });

  it("keeps recovery when a provider session token exists on a failed session", () => {
    const failed = {
      ...remoteSession("resume"),
      agent_execution_id: EXECUTION_ID,
      error_message: SPRITE_START_FAILURE_MESSAGE,
      metadata: {
        acp: { session_id: "acp-session-1" },
        last_agent_error: {
          message: SPRITE_START_FAILURE_MESSAGE,
          phase: "bootstrap",
          execution_id: EXECUTION_ID,
        },
      },
    } as TaskSession;

    render(<RemoteContinuitySummary session={failed} />);

    expect(screen.getByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeTruthy();
  });

  it("keeps recovery when a downstream session identity exists on a failed session", () => {
    const failed = {
      ...remoteSession("resume"),
      downstream_acp_session_id: "downstream-session-1",
      agent_execution_id: EXECUTION_ID,
      error_message: SPRITE_START_FAILURE_MESSAGE,
      metadata: {
        last_agent_error: {
          message: SPRITE_START_FAILURE_MESSAGE,
          phase: "bootstrap",
          execution_id: EXECUTION_ID,
        },
      },
    } as TaskSession;

    render(<RemoteContinuitySummary session={failed} />);

    expect(screen.getByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeTruthy();
  });

  it("keeps recovery when delivered evidence exists on a failed session", () => {
    const failed = {
      ...remoteSession("resume"),
      metadata: {
        agent_delivery_recovery: {
          phase: "uncertain",
          revision: 1,
          session_id: SESSION_ID,
          agent_execution_id: EXECUTION_ID,
          submission_id: "submission-1",
          stream_id: "stream-1",
          incarnation_id: "incarnation-1",
          harness_generation: 1,
          prompt_generation: 1,
        },
      },
    } as TaskSession;

    render(<RemoteContinuitySummary session={failed} />);

    expect(screen.getByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeTruthy();
  });
});

describe("Sprite controller setup failure after attachment", () => {
  it("keeps Resume for a Sprite failure that happened during an existing session", () => {
    const interrupted = {
      ...remoteSession("resume"),
      metadata: {
        last_agent_error: {
          message: "The agent could not resume.",
          causes: [
            {
              operation: "resume",
              code: "unknown",
              reason: "sprite_controller_digest_mismatch",
            },
          ],
        },
      },
    } as TaskSession;

    render(<RemoteContinuitySummary session={interrupted} />);

    expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeTruthy();
  });
});

describe("remote continuity recovery status", () => {
  it("shows a progress label while Resume is pending", () => {
    mocks.busyAction = "resume";
    render(<RemoteContinuitySummary session={remoteSession("resume")} />);

    const resume = screen.getByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID) as HTMLButtonElement;
    expect(resume.disabled).toBe(true);
    expect(resume.textContent).toBe(mocks.resumingLabel);
    expect(resume.getAttribute("aria-label")).toBe("Resume");
    expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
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

const START = new Date("2026-12-23T10:00:00Z").getTime();
const activeSummary = (overrides: Partial<RecoverySummary> = {}): RecoverySummary => ({
  task_id: TASK_ID,
  session_id: SESSION_ID,
  generation: 1,
  revision: 1,
  workspace_lifetime: "resource",
  output_recovery: "journaled",
  offline_cancellation: "supported",
  connection: "reconnecting",
  history_integrity: "unverified",
  turn_disposition: "unknown",
  safe_action: "none",
  stage: "checking",
  recheck_allowed: true,
  ...overrides,
});
const activeSession = (
  summary: RecoverySummary,
  state: TaskSession["state"] = "WAITING_FOR_INPUT",
) =>
  ({
    ...remoteSession("none"),
    state,
    execution_runtime: "sprites",
    recovery_summary: summary,
  }) as TaskSession;

describe("remote continuity progress timing", () => {
  it("updates session markers without a store notification at the attention deadline", () => {
    vi.useFakeTimers();
    vi.setSystemTime(START);
    const session = activeSession(activeSummary());
    const marker = renderHook(() => useSessionRecoveryIndicator(session));
    expect(marker.result.current).toBe("progress");
    act(() => {
      vi.advanceTimersByTime(15_000);
    });
    expect(marker.result.current).toBe("progress");
    act(() => {
      vi.advanceTimersByTime(45_000);
    });
    expect(marker.result.current).toBe("attention");
  });

  it("explains slow checks at 15 seconds and offers one safe recheck at 60 seconds", () => {
    vi.useFakeTimers();
    vi.setSystemTime(START);
    const session = activeSession(activeSummary());
    const rendered = render(<RemoteContinuitySummary session={session} />);
    const summary = screen.getByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID);
    expect(summary.getAttribute(PROGRESS_ATTR)).toBe("progress");
    expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
      "Checking saved messages",
    );
    expect(screen.queryByTestId(CHECK_AGAIN_TEST_ID)).toBeNull();

    act(() => {
      vi.advanceTimersByTime(10_000);
    });
    rendered.rerender(
      <RemoteContinuitySummary session={activeSession(activeSummary({ revision: 2 }))} />,
    );
    act(() => {
      vi.advanceTimersByTime(5_000);
    });
    expect(summary.getAttribute(PROGRESS_ATTR)).toBe("slow");
    expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
      "Still checking saved messages",
    );
    expect(screen.queryByTestId(CHECK_AGAIN_TEST_ID)).toBeNull();

    act(() => {
      vi.advanceTimersByTime(45_000);
    });
    expect(summary.getAttribute(PROGRESS_ATTR)).toBe("blocked");
    expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
      "Still checking saved messages after 60 seconds.",
    );
    expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
      "Select Check again to retry.",
    );
    expect(within(summary).getAllByRole("status")).toHaveLength(1);
    fireEvent.click(screen.getByTestId(CHECK_AGAIN_TEST_ID));
    expect(mocks.handleRecover).toHaveBeenCalledExactlyOnceWith("retry_connection");
  });
});

describe("pending verification recovery alignment", () => {
  it.each(["reconnecting", "uncertain"] as const)(
    "shows one actionable stalled state for active %s metadata",
    (phase) => {
      vi.useFakeTimers();
      vi.setSystemTime(START);
      const summary = activeSummary({
        connection: "reconnecting",
        history_integrity: "verified",
        output_recovery: "journaled",
        safe_action: "none",
        stage: "checking",
        recheck_allowed: true,
        last_progress_at: new Date(START - 66_000).toISOString(),
      });
      const session = {
        ...activeSession(summary),
        metadata: { agent_delivery_recovery: { phase } },
      } as TaskSession;

      const view = summarizeRecoveryView(session, summary, true, { now: START });
      expect(view.phase).toBe("blocked");
      expect(view.warning).toBe(true);
      expect(view.showSpinner).toBe(false);
      expect(view.showCheckAgain).toBe(true);
      expect(view.nextStepKey).toBe("task:recoveryNextStepCheckAgain");
      expect(view.indicator).toBe("attention");
      expect(sessionRecoveryIndicator(session)).toBe("attention");

      render(<RemoteContinuitySummary session={session} />);
      const container = screen.getByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID);
      expect(container.getAttribute(PROGRESS_ATTR)).toBe("blocked");
      const checkAgain = screen.getByTestId(CHECK_AGAIN_TEST_ID);
      expect((checkAgain as HTMLButtonElement).disabled).toBe(false);
      expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
        "Still checking saved messages after 60 seconds.",
      );
      expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
        "Select Check again to retry.",
      );
      expect(
        screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).querySelector(".animate-spin"),
      ).toBeNull();
    },
  );
});

describe("pending verification neutral progress and guards", () => {
  it.each(["reconnecting", "uncertain"] as const)(
    "keeps normal %s waking neutral while pending verification continues",
    (phase) => {
      vi.useFakeTimers();
      vi.setSystemTime(START);
      const summary = activeSummary({
        connection: "reconnecting",
        history_integrity: "unverified",
        output_recovery: "journaled",
        safe_action: "none",
        stage: "waking",
        recheck_allowed: true,
        last_progress_at: new Date(START).toISOString(),
      });
      const session = {
        ...activeSession(summary),
        metadata: { agent_delivery_recovery: { phase } },
      } as TaskSession;

      const view = summarizeRecoveryView(session, summary, true, { now: START });
      expect(view.phase).toBe("progress");
      expect(view.warning).toBe(false);
      expect(view.showSpinner).toBe(true);
      expect(view.showCheckAgain).toBe(false);
      expect(view.indicator).toBe("progress");
      expect(sessionRecoveryIndicator(session)).toBe("progress");

      render(<RemoteContinuitySummary session={session} />);
      const container = screen.getByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID);
      expect(container.className).not.toContain("amber");
      expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
        "Waking Sprite",
      );
      expect(
        screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).querySelector(".animate-spin"),
      ).not.toBeNull();
      expect(screen.queryByTestId(CHECK_AGAIN_TEST_ID)).toBeNull();
    },
  );

  it("preserves guards when the stalled summary cannot be safely rechecked", () => {
    const blocked = activeSummary({
      connection: "reconnecting",
      history_integrity: "verified",
      output_recovery: "journaled",
      safe_action: "none",
      stage: "checking",
      recheck_allowed: false,
      last_progress_at: new Date(START - 66_000).toISOString(),
    });
    const session = {
      ...activeSession(blocked),
      metadata: { agent_delivery_recovery: { phase: "reconnecting" } },
    } as TaskSession;
    const view = summarizeRecoveryView(session, blocked, true, { now: START });
    expect(view.phase).toBe("blocked");
    expect(view.showSpinner).toBe(false);
    expect(view.showCheckAgain).toBe(false);
    expect(view.nextStepKey).toBe("task:recoveryNextStepWait");
    expect(view.showResume).toBe(false);
    expect(view.sendBlocked).toBe(true);
    expect(view.canEditDraft).toBe(true);
  });
});

describe("remote continuity definitive blockers", () => {
  it("shows a definitive blocker immediately and only offers a safe repeatable check", () => {
    vi.useFakeTimers();
    vi.setSystemTime(START);
    const blocked = render(
      <RemoteContinuitySummary
        session={activeSession(
          activeSummary({
            stage: "verifying",
            reason: "owner_mismatch",
            recheck_allowed: false,
            last_progress_at: new Date(START).toISOString(),
          }),
        )}
      />,
    );
    const summary = screen.getByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID);
    expect(summary.getAttribute(PROGRESS_ATTR)).toBe("blocked");
    expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
      "The saved session belongs to a different owner.",
    );
    expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
      "Ask the workspace owner to restore access.",
    );
    expect(screen.queryByTestId(CHECK_AGAIN_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeNull();
    blocked.unmount();

    render(
      <RemoteContinuitySummary
        session={activeSession(
          activeSummary({
            stage: "waking",
            last_progress_at: new Date(START).toISOString(),
            recheck_allowed: true,
          }),
        )}
      />,
    );
    expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
      "Waking Sprite",
    );
    expect(screen.queryByTestId(CHECK_AGAIN_TEST_ID)).toBeNull();
  });
});

describe("remote continuity recovery eligibility", () => {
  it("does not offer Check again on an old-server summary or Resume on an active recovery", () => {
    vi.useFakeTimers();
    vi.setSystemTime(START);
    const session = activeSession({
      task_id: TASK_ID,
      session_id: SESSION_ID,
      generation: 1,
      revision: 1,
      workspace_lifetime: "resource",
      output_recovery: "journaled",
      offline_cancellation: "supported",
      connection: "reconnecting",
      history_integrity: "verified",
      turn_disposition: "unknown",
      safe_action: "resume",
    });
    render(<RemoteContinuitySummary session={session} />);
    expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
      "task:recoveryReconnectingAdvice",
    );
    expect(screen.queryByTestId(CHECK_AGAIN_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeNull();
    act(() => {
      vi.advanceTimersByTime(60_000);
    });
    expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
      "Wait for the current check to finish.",
    );
    expect(screen.queryByTestId(CHECK_AGAIN_TEST_ID)).toBeNull();
  });

  it("offers Resume only for an eligible stopped recovery", () => {
    render(<RemoteContinuitySummary session={remoteSession("resume")} />);
    expect(screen.getByTestId(REMOTE_CONTINUITY_RESUME_TEST_ID)).toBeTruthy();
    expect(screen.queryByTestId(CHECK_AGAIN_TEST_ID)).toBeNull();
  });
});

const baseSummary: RecoverySummary = {
  task_id: "task-1",
  session_id: "session-1",
  generation: 2,
  revision: 4,
  workspace_lifetime: "resource",
  output_recovery: "journaled",
  offline_cancellation: "supported",
  connection: "connected",
  history_integrity: "verified",
  turn_disposition: "running",
  safe_action: "none",
};

function startingSession(
  overrides: Partial<TaskSession> = {},
): Pick<TaskSession, "state" | "metadata" | "error_message"> &
  Partial<Pick<TaskSession, "session_recovery_blocks">> {
  return {
    state: "STARTING",
    metadata: { agent_start_attempt_id: "attempt-1" },
    error_message: "",
    ...overrides,
  };
}

// @covers AC-PLATFORM-REMOTE-CONTINUITY-005.4, AC-PLATFORM-REMOTE-CONTINUITY-005.5
describe("remote continuity view", () => {
  it("defers preparing summaries to the existing startup progress", () => {
    const summary = { ...baseSummary, connection: "preparing" } as RecoverySummary;
    const view = summarizeRecoveryView(startingSession(), summary, true);
    expect(view.shouldRender).toBe(false);
    expect(view.showResume).toBe(false);
    expect(view.showDetails).toBe(false);
  });

  it("suppresses stale stopped, unverified advice and Resume during a fresh launch", () => {
    const stale = {
      ...baseSummary,
      launch_attempt_id: "attempt-old",
      connection: "stopped",
      history_integrity: "unverified",
      safe_action: "resume",
    } as RecoverySummary;
    const view = summarizeRecoveryView(startingSession(), stale, true);
    expect(view.shouldRender).toBe(false);
    expect(view.showResume).toBe(false);
    expect(view.adviceKey).toBeNull();
  });

  it("suppresses a launch-tagged recovery summary before a CREATED session's first launch", () => {
    const freshSession = startingSession({ state: "CREATED", metadata: {} });
    const stale = {
      ...baseSummary,
      launch_attempt_id: "previous-launch",
      connection: "stopped",
      history_integrity: "unverified",
      safe_action: "resume",
    } as RecoverySummary;

    const view = summarizeRecoveryView(freshSession, stale, true);

    expect(view.shouldRender).toBe(false);
    expect(view.showResume).toBe(false);
    expect(view.showDetails).toBe(false);
  });

  it("does not reuse a prior launch's Resume after setup fails before an agent attempt", () => {
    const failedPreparation = startingSession({
      state: "FAILED",
      metadata: {},
      error_message: "Environment preparation failed",
    });
    const stale = {
      ...baseSummary,
      launch_attempt_id: "previous-launch",
      connection: "stopped",
      history_integrity: "unverified",
      safe_action: "resume",
    } as RecoverySummary;

    const view = summarizeRecoveryView(failedPreparation, stale, true);

    expect(view.shouldRender).toBe(false);
    expect(view.showResume).toBe(false);
  });
});

describe("remote continuity attempt association", () => {
  it("keeps a previous attempt summary hidden after the fresh session attaches", () => {
    const stale = {
      ...baseSummary,
      launch_attempt_id: "attempt-old",
      connection: "stopped",
      history_integrity: "unverified",
      safe_action: "resume",
    } as RecoverySummary;
    const attachedSession = startingSession({ state: "WAITING_FOR_INPUT" });
    const staleView = summarizeRecoveryView(attachedSession, stale, true);
    expect(staleView.shouldRender).toBe(false);
    expect(staleView.showResume).toBe(false);

    const current = { ...stale, launch_attempt_id: "attempt-1" };
    const currentView = summarizeRecoveryView(attachedSession, current, true);
    expect(currentView.shouldRender).toBe(true);
    expect(currentView.showResume).toBe(true);
  });

  it("keeps current recovery visible during a start and avoids duplicate Resume", () => {
    const recovering = startingSession({
      metadata: {
        agent_start_attempt_id: "attempt-1",
        agent_delivery_recovery: { phase: "reconnecting" },
      },
    });
    const stale = {
      ...baseSummary,
      launch_attempt_id: "attempt-old",
      connection: "stopped",
      safe_action: "resume",
    } as RecoverySummary;
    const view = summarizeRecoveryView(recovering, stale, true);
    expect(view.shouldRender).toBe(true);
    expect(view.adviceKey).toBe("task:recoveryReconnectingAdvice");
    expect(view.showDetails).toBe(true);
    expect(view.showResume).toBe(false);
  });

  it("preserves explicit data loss while a new agent is starting", () => {
    const lost = {
      ...baseSummary,
      connection: "stopped",
      workspace_lost: true,
      safe_action: "start_fresh",
    } as RecoverySummary;
    const view = summarizeRecoveryView(startingSession(), lost, true);
    expect(view.shouldRender).toBe(true);
    expect(view.adviceKey).toBe("task:recoveryWorkspaceLostAdvice");
    expect(view.showStartFresh).toBe(false);
  });

  it("hides healthy chat status when the cloud is available and uses Connected as fallback", () => {
    const session = startingSession({ state: "RUNNING", metadata: {} });
    expect(summarizeRecoveryView(session, baseSummary, true).shouldRender).toBe(false);
    expect(summarizeRecoveryView(session, baseSummary, false)).toMatchObject({
      shouldRender: true,
      connectedFallback: true,
      showDetails: true,
    });
  });

  it("keeps terminal launch errors visible", () => {
    const failedSession = startingSession({ state: "FAILED", error_message: "Launch failed" });
    expect(summarizeRecoveryView(failedSession, null, true).shouldRender).toBe(true);
  });
});

it("keeps routine checks in the available cloud and shows one actionable recovery notice", () => {
  vi.useFakeTimers();
  vi.setSystemTime(START);
  const renderSession = (summary: RecoverySummary) => (
    <TaskCloudAvailabilityProvider available sessionId={SESSION_ID}>
      <RemoteContinuitySummary session={activeSession(summary)} />
    </TaskCloudAvailabilityProvider>
  );
  const view = render(renderSession(activeSummary()));
  expect(screen.queryByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeNull();
  view.rerender(renderSession(activeSummary({ reason: "missing_submission", revision: 2 })));
  expect(screen.getByTestId(REMOTE_CONTINUITY_WARNING_TEST_ID).textContent).toContain(
    "task:recoveryReviewPrompt",
  );
  expect(screen.getByTestId(CHECK_AGAIN_TEST_ID)).toBeTruthy();
});

it("keeps recovery details for a different visible session", () => {
  const summary = activeSummary();
  render(
    <TaskCloudAvailabilityProvider available sessionId="other">
      <RemoteContinuitySummary session={activeSession(summary)} />
    </TaskCloudAvailabilityProvider>,
  );
  expect(screen.getByTestId(REMOTE_CONTINUITY_SUMMARY_TEST_ID)).toBeTruthy();
});
