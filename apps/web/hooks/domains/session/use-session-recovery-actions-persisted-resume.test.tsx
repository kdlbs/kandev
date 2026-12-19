import { renderHook } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { useSessionRecoveryActions } from "./use-session-recovery-actions";
import type { TaskSession } from "@/lib/types/http";

type RecoveryAppState = {
  taskSessions: { items: Record<string, TaskSession> };
  kanban: { tasks: { id: string; isFromOffice?: boolean }[] };
  quickChat: { sessions: { kind: string; sessionId: string; taskId?: string }[] };
  agentProfiles: { items: { id: string; agent_name: string; cli_passthrough: boolean }[] };
  repositories: { itemsByWorkspaceId: Record<string, unknown[]> };
  setWorkspaceRecoveryProjection: ReturnType<typeof vi.fn>;
};

const mocks = vi.hoisted(() => ({
  requestSessionRecover: vi.fn(),
  setWorkspaceRecoveryProjection: vi.fn(),
  guidanceOwner: {},
  appState: null as unknown as RecoveryAppState,
}));

vi.mock("@/lib/services/session-recovery-service", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/services/session-recovery-service")>()),
  requestSessionRecover: mocks.requestSessionRecover,
}));

vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

vi.mock("@/components/state-provider", () => ({
  useAppStoreApi: () => mocks.guidanceOwner,
  useOptionalAppStoreApi: () => mocks.guidanceOwner,
  useAppStore: (selector: (state: never) => unknown) => selector(mocks.appState as never),
}));

const TASK_ID = "persisted-resume-task";
const SESSION_ID = "persisted-resume-session";
const SUBMISSION_ID = "prompt:message-1";

beforeEach(() => {
  vi.clearAllMocks();
  mocks.appState = appState(session("FAILED", "uncertain", false));
});

it.each(["uncertain", "reconnecting"] as const)(
  "restores the pending Resume action after reload while delivery recovery is %s",
  (phase) => {
    mocks.appState = appState(session("STARTING", phase, true));

    const { result } = renderHook(() =>
      useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
    );

    expect(result.current.busyAction).toBe("resume");
  },
);

it("keeps Resume busy when an exact interrupted prompt block remains open after recovery is restored", () => {
  mocks.appState = appState(session("STARTING", "recovered", true));

  const { result } = renderHook(() =>
    useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
  );

  expect(result.current.busyAction).toBe("resume");
});

it("does not infer a pending Resume from recovered delivery metadata with a different open block", () => {
  const starting = session("STARTING", "recovered", true);
  starting.session_recovery_blocks![0].reason = "unresolved_durable_work";
  mocks.appState = appState(starting);

  const { result } = renderHook(() =>
    useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
  );

  expect(result.current.busyAction).toBeNull();
});

it("does not infer a pending Resume from uncertain delivery metadata without an open delivery block", () => {
  mocks.appState = appState(session("STARTING", "uncertain", false));

  const { result } = renderHook(() =>
    useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
  );

  expect(result.current.busyAction).toBeNull();
});

it("does not infer a pending Resume when the open delivery block belongs to another prompt", () => {
  const starting = session("STARTING", "reconnecting", true);
  starting.session_recovery_blocks = [
    {
      ...starting.session_recovery_blocks?.[0],
      delivery_submission_id: "prompt:another-message",
    },
  ] as NonNullable<TaskSession["session_recovery_blocks"]>;
  mocks.appState = appState(starting);

  const { result } = renderHook(() =>
    useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
  );

  expect(result.current.busyAction).toBeNull();
});

it("does not restore a pending Resume without a current start-attempt identity", () => {
  const starting = session("STARTING", "reconnecting", true);
  delete starting.metadata?.agent_start_attempt_id;
  mocks.appState = appState(starting);

  const { result } = renderHook(() =>
    useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
  );

  expect(result.current.busyAction).toBeNull();
});

it("does not infer a pending Resume after the session has recorded a launch failure", () => {
  const failed = session("STARTING", "uncertain", true);
  failed.error_message = "The workflow agent could not start";
  mocks.appState = appState(failed);

  const { result } = renderHook(() =>
    useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
  );

  expect(result.current.busyAction).toBeNull();
});

it("does not restore a pending Resume for a failed fresh launch without an open delivery block", () => {
  const failed = session("FAILED", "uncertain", false);
  failed.metadata!.last_agent_error = {
    scope: "session",
    phase: "bootstrap",
    message: "The agent could not start.",
    attempt_id: "execution-1",
  };
  mocks.appState = appState(failed);

  const { result } = renderHook(() =>
    useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
  );

  expect(result.current.busyAction).toBeNull();
});

it("does not infer a pending Resume action after delivery recovery is restored", () => {
  mocks.appState = appState(session("STARTING", "restored", true));

  const { result } = renderHook(() =>
    useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
  );

  expect(result.current.busyAction).toBeNull();
});

it("does not infer a pending Resume action for a fresh start without delivery recovery metadata", () => {
  const startingSession = session("STARTING", "restored", false);
  startingSession.metadata = {};
  mocks.appState = appState(startingSession);

  const { result } = renderHook(() =>
    useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
  );

  expect(result.current.busyAction).toBeNull();
});

it("does not offer session Resume after preparation fails before an agent attempt", () => {
  const failed = session("FAILED", "restored", false);
  delete failed.metadata?.agent_start_attempt_id;
  failed.agent_execution_id = undefined;
  mocks.appState = appState(failed);

  const { result } = renderHook(() =>
    useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
  );

  expect(result.current.resumeAvailable).toBe(false);
  expect(result.current.busyAction).toBeNull();
});

it("keeps retry available for a persisted agent failure without runtime IDs", () => {
  const failed = session("FAILED", "restored", false);
  failed.metadata = { last_agent_error: { message: "Failed to start", stamp: "failure" } };
  failed.agent_execution_id = undefined;
  mocks.appState = appState(failed);
  const { result } = renderHook(() =>
    useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
  );
  expect(result.current.resumeAvailable).toBe(true);
});

it("keeps session Resume available when the failed session has agent execution identity", () => {
  const failed = session("FAILED", "restored", false);
  failed.agent_execution_id = "execution-1";
  mocks.appState = appState(failed);

  const { result } = renderHook(() =>
    useSessionRecoveryActions({ taskId: TASK_ID, sessionId: SESSION_ID }),
  );

  expect(result.current.resumeAvailable).toBe(true);
});

function session(
  state: string,
  phase: "uncertain" | "reconnecting" | "recovered" | "restored",
  hasOpenDeliveryBlock: boolean,
): TaskSession {
  return {
    id: SESSION_ID,
    task_id: TASK_ID,
    state,
    metadata: {
      agent_start_attempt_id: "attempt-1",
      agent_delivery_recovery: {
        phase,
        revision: 1,
        session_id: SESSION_ID,
        agent_execution_id: "execution-1",
        submission_id: SUBMISSION_ID,
        stream_id: "stream-1",
        incarnation_id: "incarnation-1",
        harness_generation: 7,
        prompt_generation: 1,
      },
    },
    session_recovery_blocks: hasOpenDeliveryBlock
      ? [
          {
            id: "block-1",
            incarnation_id: "incarnation-1",
            expected_generation: 7,
            reason: "unknown_prompt_outcome",
            consumer_reference: "agent_delivery",
            delivery_submission_id: SUBMISSION_ID,
            delivery_stream_id: "stream-1",
            updated_at: "2026-12-17T00:00:00Z",
          },
        ]
      : [],
  } as unknown as TaskSession;
}

function appState(activeSession: TaskSession): RecoveryAppState {
  return {
    taskSessions: { items: { [SESSION_ID]: activeSession } },
    kanban: { tasks: [{ id: TASK_ID, isFromOffice: false }] },
    quickChat: { sessions: [] },
    agentProfiles: { items: [] },
    repositories: { itemsByWorkspaceId: {} },
    setWorkspaceRecoveryProjection: mocks.setWorkspaceRecoveryProjection,
  };
}
