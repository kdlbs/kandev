import { afterEach, describe, expect, it, vi } from "vitest";
import type { TFunction } from "i18next";
import { renderHook } from "@testing-library/react";
import {
  recoveryCopy,
  useRecoveryChoices,
  useRecoveryPresentation,
} from "./session-recovery-model";
import { selectActiveSessionRecovery } from "@/lib/active-session-recovery";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";

vi.mock("./messages/action-message-recovery", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./messages/action-message-recovery")>()),
  sessionRecoveryAction: vi.fn(),
}));

const storeSession = vi.hoisted(() => ({
  current: undefined as Record<string, unknown> | undefined,
}));

vi.mock("@/components/state-provider", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/components/state-provider")>()),
  useOptionalAppStore: (selector: (state: unknown) => unknown, fallback: unknown) =>
    storeSession.current
      ? selector({ taskSessions: { items: { session: storeSession.current } } })
      : fallback,
}));

const translate = ((key: string) => `localized:${key}`) as TFunction;
const WORKSPACE_UNAVAILABLE = "Workspace restore is unavailable right now.";

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.18
describe("recovery choices without a restorable workspace", () => {
  const actions = {
    busyAction: null,
    recoveryError: new Error("Worktree setup failed"),
    handleRecover: vi.fn(),
    handleRestore: vi.fn(),
  } as unknown as SessionRecoveryActions;
  const model = (workspaceRestorable?: boolean) => ({
    sessionId: "session",
    kind: "generic",
    error: { message: "Worktree setup failed", phase: "bootstrap" },
    ...(workspaceRestorable === undefined
      ? {}
      : { metadata: { workspace_restorable: workspaceRestorable } }),
  });
  const choices = (workspaceRestorable?: boolean) =>
    renderHook(() =>
      useRecoveryChoices({
        model: model(workspaceRestorable),
        actions,
        profileExists: true,
        onNewSession: vi.fn(),
        onRelocateRequested: vi.fn(),
      }),
    ).result.current;

  it("omits workspace restore and explains its prerequisite on a fresh setup failure", () => {
    const { result } = renderHook(() => useRecoveryPresentation(model(false), actions, null));

    expect(choices(false).map((choice) => choice.kind)).not.toContain("restore");
    expect(result.current.copy.prerequisite).toBe(WORKSPACE_UNAVAILABLE);
  });

  it("keeps the existing restore choice when availability is unknown", () => {
    expect(choices().map((choice) => choice.kind)).toContain("restore");
  });

  it("omits Resume when preparation failed before an agent launch", () => {
    const { result } = renderHook(() =>
      useRecoveryChoices({
        model: model(),
        actions: { ...actions, resumeAvailable: false } as SessionRecoveryActions,
        profileExists: true,
        onNewSession: vi.fn(),
        onRelocateRequested: vi.fn(),
      }),
    );

    expect(result.current.map((choice) => choice.kind)).not.toContain("resume");
    expect(result.current.map((choice) => choice.kind)).toContain("fresh_start");
  });

  it("uses the fresh-start label after a fresh-start request fails", () => {
    const { result } = renderHook(() =>
      useRecoveryPresentation(
        model(false),
        {
          ...actions,
          manualRecoveryFailure: {
            operation: "fresh_start",
            sessionId: "session",
            errorStamp: null,
            requestKey: "request",
            operationId: 1,
          },
        } as SessionRecoveryActions,
        null,
      ),
    );

    expect(result.current.failure).toBe("Failed to start fresh session");
  });
});

describe("fresh setup recovery copy without a restorable workspace", () => {
  const actions = {
    busyAction: null,
    recoveryError: null,
    resumeAvailable: false,
    handleRecover: vi.fn(),
    handleRestore: vi.fn(),
  } as unknown as SessionRecoveryActions;

  it("omits restore advice from the summary when workspace restoration is unavailable", () => {
    const { result } = renderHook(() =>
      useRecoveryPresentation(
        {
          sessionId: "session",
          kind: "generic",
          error: {
            message: "The agent stopped unexpectedly.",
            phase: "bootstrap",
            executionId: "execution-1",
          },
          metadata: { workspace_restorable: false },
        },
        actions,
        null,
      ),
    );

    expect(result.current.copy.summary).toBe("Resume the session to try again.");
    expect(result.current.copy.summary).not.toContain("restore the workspace");
    expect(result.current.copy.prerequisite).toBe(WORKSPACE_UNAVAILABLE);
  });

  it("explains fresh setup failure and labels retry setup when no workspace exists", () => {
    const freshModel = {
      sessionId: "session",
      kind: "generic",
      error: {
        message: "Environment setup failed.",
        phase: "bootstrap",
        code: "generic_launch_failure",
      },
      metadata: {
        workspace_restorable: false,
        has_resume_token: false,
      },
    };
    const { result } = renderHook(() => useRecoveryPresentation(freshModel, actions, null));
    const choicesResult = renderHook(() =>
      useRecoveryChoices({
        model: freshModel,
        actions,
        profileExists: true,
        onNewSession: vi.fn(),
        onRelocateRequested: vi.fn(),
      }),
    );

    expect(result.current.copy.summary).toBe(
      "Environment setup failed before the agent started. Retry setup to provision a new sandbox.",
    );
    expect(result.current.copy.summary).not.toContain("restore the workspace");
    expect(result.current.copy.prerequisite).toBe(WORKSPACE_UNAVAILABLE);
    expect(
      choicesResult.result.current.find((choice) => choice.kind === "fresh_start")?.label,
    ).toBe("Retry setup");
  });

  it("keeps fresh setup copy for an initial start failure with an assigned execution", () => {
    const freshModel = {
      sessionId: "session",
      kind: "generic",
      error: {
        message: "Environment setup failed.",
        phase: "bootstrap",
        executionId: "execution-1",
        causes: [{ operation: "start", code: "unknown" }],
      },
      metadata: {
        workspace_restorable: false,
        has_resume_token: false,
      },
    };
    const { result } = renderHook(() => useRecoveryPresentation(freshModel, actions, null));
    const choices = renderHook(() =>
      useRecoveryChoices({
        model: freshModel,
        actions,
        profileExists: true,
        onNewSession: vi.fn(),
        onRelocateRequested: vi.fn(),
      }),
    ).result.current;

    expect(result.current.copy.summary).toBe(
      "Environment setup failed before the agent started. Retry setup to provision a new sandbox.",
    );
    expect(result.current.copy.prerequisite).toBe(WORKSPACE_UNAVAILABLE);
    expect(choices.find((choice) => choice.kind === "fresh_start")?.label).toBe("Retry setup");
  });
});

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.12
it.each([
  ["manual", "inspection_busy"],
  ["automatic", "inspection_busy"],
  ["manual", null],
  ["automatic", null],
] as const)("keeps cleanup evidence with a %s notice of kind %s", (owner, noticeKind) => {
  const notice = "Another recovery inspection is in progress.";
  const model = {
    sessionId: "session",
    stamp: "cleanup-error",
    kind: "generic_launch_failure",
    error: {
      message: "Cleanup failed",
      phase: "bootstrap",
      causes: [{ operation: "resume", code: "runtime_cleanup_failed", prompt_not_sent: true }],
    },
  };
  const actions = {
    busyAction: null,
    recoveryError: null,
    recoveryNotice: owner === "manual" ? notice : null,
    recoveryNoticeKind: owner === "manual" ? noticeKind : null,
  } as SessionRecoveryActions;
  const automaticRecovery = {
    requestIdentity: { taskId: "task", sessionId: "session", generation: 1, attemptId: 1 },
    resumptionState: "error" as const,
    error: null,
    notice,
    noticeKind,
    recoveryFailure: null,
    resumeSession: vi.fn(),
  };
  const { result } = renderHook(() =>
    useRecoveryPresentation(model, actions, {
      taskId: "task",
      workspaceId: "workspace",
      automaticRecovery: owner === "automatic" ? automaticRecovery : null,
    }),
  );
  expect(result.current.copy.summary).toBe(
    noticeKind === "inspection_busy"
      ? notice
      : "The previous runtime could not be stopped. Check executor connectivity, then retry Resume.",
  );
  expect(result.current.detailFields).toContainEqual(
    expect.objectContaining({ value: "runtime_cleanup_failed" }),
  );
});

describe("manual provider recovery copy", () => {
  // @covers AC-PLATFORM-INTERRUPTION-CONTINUATION-003.2
  it("uses localized neutral copy instead of a retained exhaustion claim", () => {
    const copy = recoveryCopy(
      {
        sessionId: "session",
        kind: "provider_interrupted",
        summary: "The agent connection kept dropping after several retries.",
      },
      translate,
    );
    expect(copy.summary).toBe("localized:chat:providerManualRecoveryBody");
    expect(copy.title).toBe("localized:task:sessionRecoveryFailed");
  });

  it("preserves ordinary readable failure summaries", () => {
    expect(
      recoveryCopy(
        { sessionId: "session", kind: "generic", summary: "Provider stopped." },
        translate,
      ).summary,
    ).toBe("Provider stopped.");
  });

  it("localizes the matching persisted recovery while retaining its technical detail", () => {
    const model = selectActiveSessionRecovery(
      {
        id: "session",
        state: "WAITING_FOR_INPUT",
        error_message: "Error: RetriableError: Connection stalled",
        metadata: {
          last_agent_error: {
            stamp: "failure",
            message: "Error: RetriableError: Connection stalled",
          },
        },
      },
      [
        {
          id: "recovery",
          session_id: "session",
          created_at: "2026-10-02T09:29:36Z",
          metadata: {
            recovery_actions: true,
            error_stamp: "failure",
            failure_kind: "provider_interrupted",
            error_output: "HTTP/2 stream closed with error code CANCEL (0x8)",
          },
        },
      ],
    );
    expect(model).not.toBeNull();
    expect(recoveryCopy(model!, translate).summary).toBe(
      "localized:chat:providerManualRecoveryBody",
    );
    expect(model?.details).toBe("HTTP/2 stream closed with error code CANCEL (0x8)");
  });

  it("retains quota reset guidance when the reset timestamp is invalid", () => {
    const copy = recoveryCopy(
      { sessionId: "session", kind: "provider_quota_limited", metadata: { reset_at: "invalid" } },
      translate,
    );
    expect(copy.summary).toBe("localized:chat:providerQuotaResetUnknown");
  });
});

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.1
// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.3
describe("recovery choices while a dynamic route is pending", () => {
  const actions = {
    busyAction: null,
    recoveryError: new Error("Provider unavailable"),
    continuationDetails: { reason: "context" },
    branchDetails: { branch: "feature" },
    handleRecover: vi.fn(),
    handleRestore: vi.fn(),
  } as unknown as SessionRecoveryActions;
  const kinds = (
    routeState: string,
    options: { kind?: string; overrides?: object; profileExists?: boolean } = {},
  ) => {
    storeSession.current = { id: "session", route_state: routeState, route_generation: 2 };
    return renderHook(() =>
      useRecoveryChoices({
        model: {
          sessionId: "session",
          kind: options.kind ?? "generic",
          error: { message: "Provider unavailable", phase: "bootstrap" },
        },
        actions: { ...actions, ...options.overrides } as SessionRecoveryActions,
        profileExists: options.profileExists ?? true,
        onNewSession: vi.fn(),
        onRelocateRequested: vi.fn(),
      }),
    ).result.current.map((choice) => choice.kind);
  };

  afterEach(() => {
    storeSession.current = undefined;
  });

  it("keeps only the actions the route accepts and restores the rest when it is active", () => {
    expect(kinds("action_required")).toEqual(["restore", "continue_from_history"]);
    expect(kinds("waiting")).toEqual(["restore"]);
    expect(kinds("active")).toEqual([
      "resume",
      "fresh_start",
      "restore",
      "resume_new_branch",
      "continue_from_history",
    ]);
  });

  it("omits the inspection retry that resumes the same session", () => {
    const busy = { kind: "recovery_inspection_busy" };
    expect(kinds("action_required", busy)).toEqual([]);
    expect(kinds("active", busy)).toEqual(["resume"]);
  });

  it("keeps Start fresh session when it opens a different session", () => {
    expect(kinds("action_required", { profileExists: false })).toContain("fresh_start");
  });
});
