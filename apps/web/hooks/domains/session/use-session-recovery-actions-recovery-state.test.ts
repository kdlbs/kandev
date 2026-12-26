import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { WebSocketRequestError } from "@/lib/ws/client";
import { useSessionRecoveryActions } from "./use-session-recovery-actions";

const TASK_ID = "task-recovery-state";
const SESSION_ID = "session-recovery-state";
const PROVIDER_UNAVAILABLE = "provider unavailable";

const mocks = vi.hoisted(() => ({
  requestSessionRecover: vi.fn(),
  restoreSessionWorkspace: vi.fn(),
  getWorkspaceRecoveryStatus: vi.fn(),
  setWorkspaceRecoveryProjection: vi.fn(),
  state: {
    taskSessions: { items: {} },
    kanban: { tasks: [] },
    quickChat: { sessions: [] },
    agentProfiles: { items: [] },
    setWorkspaceRecoveryProjection: vi.fn(),
  },
}));

vi.mock("@/lib/services/session-recovery-service", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/services/session-recovery-service")>()),
  asRecoveryError: (error: unknown, fallback: string) =>
    error instanceof Error ? error : new Error(fallback),
  branchRecoveryDetails: () => null,
  managedCloneRelocationRecoveryDetails: () => null,
  recoveryInspectionBusyDetails: () => null,
  recoveryInspectionBusyMessage: () => "",
  sessionRecoveryGuardDetails: () => null,
  sessionRecoveryGuardMessage: () => "",
  contextContinuationDetails: () => null,
  requestSessionRecover: mocks.requestSessionRecover,
  restoreSessionWorkspace: mocks.restoreSessionWorkspace,
  getWorkspaceRecoveryStatus: mocks.getWorkspaceRecoveryStatus,
}));

vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

vi.mock("@/components/state-provider", () => ({
  useAppStoreApi: () => ({}),
  useOptionalAppStoreApi: () => ({}),
  useAppStore: (selector: (state: unknown) => unknown) => selector(mocks.state),
}));

beforeEach(() => {
  vi.clearAllMocks();
  mocks.state = {
    taskSessions: { items: {} },
    kanban: { tasks: [] },
    quickChat: { sessions: [] },
    agentProfiles: { items: [] },
    setWorkspaceRecoveryProjection: mocks.setWorkspaceRecoveryProjection,
  };
});

describe("useSessionRecoveryActions recovery state", () => {
  it("retires a current Resume failure when a healthy summary arrives", async () => {
    mocks.requestSessionRecover.mockRejectedValueOnce(new Error(PROVIDER_UNAVAILABLE));
    const { result, rerender } = renderHook(
      ({ recoveryStateKey }: { recoveryStateKey: string }) =>
        useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID, recoveryStateKey }),
      { initialProps: { recoveryStateKey: "stopped:resume" } },
    );

    await act(async () => {
      await result.current.handleRecover("resume");
    });
    expect(result.current.recoveryError?.message).toBe(PROVIDER_UNAVAILABLE);
    expect(result.current.manualRecoveryFailure).not.toBeNull();

    rerender({ recoveryStateKey: "connected:verified:none:send-enabled" });

    expect(result.current.recoveryError).toBeNull();
    expect(result.current.manualRecoveryFailure).toBeNull();
  });

  it("keeps a current rejection through same-owner startup progress", async () => {
    const response = Promise.withResolvers<void>();
    mocks.requestSessionRecover.mockReturnValueOnce(response.promise);
    const ownerRecoveryState = JSON.stringify({ generation: 2, recoveryComplete: false });
    const { result, rerender } = renderHook(
      ({ recoveryStateKey }: { recoveryStateKey: string }) =>
        useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID, recoveryStateKey }),
      { initialProps: { recoveryStateKey: ownerRecoveryState } },
    );
    let pending!: Promise<boolean>;
    act(() => {
      pending = result.current.handleRecover("resume");
    });

    // STARTING/reconnecting updates keep the same owner and are not a successful recovery.
    rerender({ recoveryStateKey: ownerRecoveryState });
    await act(async () => {
      response.reject(new Error(PROVIDER_UNAVAILABLE));
      await pending;
    });

    expect(result.current.recoveryError?.message).toBe(PROVIDER_UNAVAILABLE);
    expect(result.current.manualRecoveryFailure).not.toBeNull();

    rerender({
      recoveryStateKey: JSON.stringify({ generation: 2, recoveryComplete: true }),
    });
    expect(result.current.recoveryError).toBeNull();
    expect(result.current.manualRecoveryFailure).toBeNull();
  });

  it("ignores a late failure stamped for the current server state", async () => {
    const response = Promise.withResolvers<void>();
    const currentErrorStamp = "server-error-stamp";
    mocks.requestSessionRecover.mockReturnValueOnce(response.promise);
    const { result, rerender } = renderHook(
      ({ recoveryStateKey }: { recoveryStateKey: string }) =>
        useSessionRecoveryActions({
          taskId: TASK_ID,
          sessionId: SESSION_ID,
          errorStamp: currentErrorStamp,
          recoveryStateKey,
        }),
      { initialProps: { recoveryStateKey: "stopped:resume" } },
    );
    let pending!: Promise<boolean>;
    act(() => {
      pending = result.current.handleRecover("resume");
    });

    rerender({ recoveryStateKey: "connected:verified:none:send-enabled" });
    await act(async () => {
      response.reject(
        new WebSocketRequestError("late recovery failure", "INTERNAL_ERROR", {
          kind: "runtime_cleanup_failed",
          session_id: SESSION_ID,
          error_stamp: currentErrorStamp,
          causes: [{ operation: "resume", code: "runtime_cleanup_failed" }],
        }),
      );
      await pending;
    });

    expect(result.current.recoveryError).toBeNull();
    expect(result.current.manualRecoveryFailure).toBeNull();
    expect(result.current.busyAction).toBeNull();
  });
});
