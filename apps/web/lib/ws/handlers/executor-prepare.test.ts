import { describe, expect, it } from "vitest";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { registerExecutorPrepareHandlers } from "./executor-prepare";

const REMOTE_HELPER_PLATFORM = "linux/amd64";
const ACTION_PROGRESS = "executor.prepare.progress";
const ACTION_COMPLETED = "executor.prepare.completed";
const EXECUTION_ID = "execution-1";
const TASK_ID = "task-1";
const SESSION_ID = "session-1";
const PREPARATION_TIMESTAMP = "2026-09-25T10:00:00Z";
const OLD_ATTEMPT_ID = "attempt-old";
const NEW_ATTEMPT_ID = "attempt-new";
const BASE_ATTEMPT_STARTED_AT = "2026-09-28T18:00:00Z";
const OLD_PRECISE_ATTEMPT_STARTED_AT = "2026-09-28T18:00:00.123456788Z";
const NEW_PRECISE_ATTEMPT_STARTED_AT = "2026-09-28T18:00:00.123456789Z";
const STALE_ATTEMPT_STARTED_AT = "2026-09-28T18:00:00.123456787Z";

function makePrepareStore() {
  let state = {
    prepareProgress: { bySessionId: {} },
  } as unknown as AppState;
  const store = {
    getState: () => state,
    setState: (updater: unknown) => {
      state =
        typeof updater === "function"
          ? (updater as (current: AppState) => AppState)(state)
          : ({ ...state, ...(updater as object) } as AppState);
    },
  } as unknown as StoreApi<AppState>;
  return { store, getState: () => state };
}

describe("executor.prepare progress mapping", () => {
  it("retains the newest transfer sample when delivery is reordered", () => {
    const fixture = makePrepareStore();
    const handlers = registerExecutorPrepareHandlers(fixture.store);
    for (const sequence of [2, 1]) {
      handlers[ACTION_PROGRESS]?.({
        id: "clone",
        type: "notification",
        action: ACTION_PROGRESS,
        payload: {
          task_id: TASK_ID,
          session_id: SESSION_ID,
          execution_id: EXECUTION_ID,
          preparation_id: "clone",
          preparation_started_at: PREPARATION_TIMESTAMP,
          step_name: "Clone",
          step_kind: "repository_clone",
          step_index: 0,
          total_steps: 1,
          status: "running",
          timestamp: PREPARATION_TIMESTAMP,
          sequence,
          transfer: { percent: sequence * 20, bytes: sequence * 1024 },
        },
      } as never);
    }
    expect(fixture.getState().prepareProgress.bySessionId[SESSION_ID]?.steps[0]).toMatchObject({
      transfer: { percent: 40, bytes: 2048 },
    });
  });
  it("maps live progress and completion fields into PrepareStepInfo", () => {
    const fixture = makePrepareStore();
    const handlers = registerExecutorPrepareHandlers(fixture.store);

    handlers[ACTION_PROGRESS]?.({
      id: "progress-1",
      type: "notification",
      action: ACTION_PROGRESS,
      payload: {
        task_id: TASK_ID,
        session_id: SESSION_ID,
        execution_id: EXECUTION_ID,
        step_name: "",
        step_kind: "remote_helper_download",
        remote_platform: REMOTE_HELPER_PLATFORM,
        failure_code: "timeout",
        step_index: 0,
        total_steps: 1,
        status: "failed",
        error: "context deadline exceeded",
        timestamp: PREPARATION_TIMESTAMP,
      },
    } as never);

    expect(fixture.getState().prepareProgress.bySessionId[SESSION_ID]?.steps[0]).toMatchObject({
      name: "",
      kind: "remote_helper_download",
      remotePlatform: REMOTE_HELPER_PLATFORM,
      failureCode: "timeout",
      status: "failed",
      error: "context deadline exceeded",
    });

    handlers[ACTION_COMPLETED]?.({
      id: "completed-1",
      type: "notification",
      action: ACTION_COMPLETED,
      payload: {
        task_id: TASK_ID,
        session_id: SESSION_ID,
        execution_id: EXECUTION_ID,
        success: false,
        duration_ms: 1000,
        steps: [
          {
            name: "",
            kind: "remote_helper_download",
            remote_platform: REMOTE_HELPER_PLATFORM,
            failure_code: "timeout",
            status: "failed",
            error: "context deadline exceeded",
          },
        ],
        timestamp: PREPARATION_TIMESTAMP,
      },
    } as never);

    expect(fixture.getState().prepareProgress.bySessionId[SESSION_ID]?.steps[0]).toMatchObject({
      kind: "remote_helper_download",
      remotePlatform: REMOTE_HELPER_PLATFORM,
      failureCode: "timeout",
    });
  });
});

describe("executor.prepare MCP diagnostic mapping", () => {
  it("maps only bounded MCP diagnostics from live progress and completion payloads", () => {
    const fixture = makePrepareStore();
    const handlers = registerExecutorPrepareHandlers(fixture.store);
    const diagnostic = {
      operation: "enable",
      stage: "wait",
      kind: "output_wait_timeout",
      message: "exec: WaitDelay expired before I/O complete",
      exit_code: 0,
    };

    handlers[ACTION_PROGRESS]?.({
      id: "progress-diagnostic",
      type: "notification",
      action: ACTION_PROGRESS,
      payload: {
        task_id: TASK_ID,
        session_id: SESSION_ID,
        execution_id: EXECUTION_ID,
        step_name: "raw name",
        step_kind: "agent_mcp_approval",
        mcp_server_id: "server-a",
        mcp_provider: "cursor",
        step_index: 0,
        total_steps: 1,
        status: "failed",
        output: "raw stdout",
        error: "raw stderr",
        mcp_diagnostic: diagnostic,
        timestamp: PREPARATION_TIMESTAMP,
      },
    } as never);

    expect(fixture.getState().prepareProgress.bySessionId[SESSION_ID]?.steps[0]).toMatchObject({
      name: "",
      kind: "agent_mcp_approval",
      status: "failed",
      mcpDiagnostic: {
        operation: "enable",
        stage: "wait",
        kind: "output_wait_timeout",
        message: "exec: WaitDelay expired before I/O complete",
        exitCode: 0,
      },
      output: undefined,
      error: undefined,
    });

    handlers[ACTION_COMPLETED]?.({
      id: "completed-diagnostic",
      type: "notification",
      action: ACTION_COMPLETED,
      payload: {
        task_id: TASK_ID,
        session_id: SESSION_ID,
        execution_id: EXECUTION_ID,
        success: false,
        duration_ms: 1000,
        steps: [
          {
            name: "raw name",
            kind: "agent_mcp_approval",
            mcp_server_id: "server-a",
            status: "failed",
            output: "raw stdout",
            error: "raw stderr",
            mcp_diagnostic: diagnostic,
          },
        ],
        timestamp: PREPARATION_TIMESTAMP,
      },
    } as never);

    expect(fixture.getState().prepareProgress.bySessionId[SESSION_ID]?.steps[0]).toMatchObject({
      mcpDiagnostic: {
        operation: "enable",
        stage: "wait",
        kind: "output_wait_timeout",
        message: "exec: WaitDelay expired before I/O complete",
        exitCode: 0,
      },
      output: undefined,
      error: undefined,
    });
  });
});

describe("executor.prepare malformed MCP diagnostics", () => {
  it("drops an unknown operation without exposing legacy fields", () => {
    const fixture = makePrepareStore();
    const handlers = registerExecutorPrepareHandlers(fixture.store);
    handlers[ACTION_PROGRESS]?.({
      id: "progress-invalid-diagnostic",
      type: "notification",
      action: ACTION_PROGRESS,
      payload: {
        task_id: TASK_ID,
        session_id: SESSION_ID,
        execution_id: EXECUTION_ID,
        step_name: "Approve server",
        step_kind: "agent_mcp_approval",
        mcp_server_id: "server-a",
        step_index: 0,
        total_steps: 1,
        status: "failed",
        preparation_id: "invalid-diagnostic-attempt",
        preparation_started_at: "2026-09-25T10:01:00Z",
        error: "raw error",
        output: "raw output",
        mcp_diagnostic: {
          operation: "shell",
          stage: "wait",
          kind: "wait_failed",
          message: "command failed",
        },
        timestamp: "2026-09-25T10:01:00Z",
      },
    } as never);

    const step = fixture.getState().prepareProgress.bySessionId[SESSION_ID]?.steps[0];
    expect(step?.mcpDiagnostic).toBeUndefined();
    expect(step).toMatchObject({
      error: undefined,
      output: undefined,
    });
  });
});

describe("executor.prepare retry stage reset", () => {
  it("clears stale checkout rows when a retry starts with worktree creation", () => {
    const fixture = makePrepareStore();
    const handlers = registerExecutorPrepareHandlers(fixture.store);
    const base = {
      task_id: TASK_ID,
      session_id: SESSION_ID,
      execution_id: EXECUTION_ID,
      total_steps: 2,
      timestamp: PREPARATION_TIMESTAMP,
    };

    handlers[ACTION_PROGRESS]?.({
      id: "old-clone",
      type: "notification",
      action: ACTION_PROGRESS,
      payload: {
        ...base,
        preparation_id: OLD_ATTEMPT_ID,
        preparation_started_at: BASE_ATTEMPT_STARTED_AT,
        step_name: "Clone repository",
        step_kind: "repository_clone",
        step_index: 0,
        status: "completed",
        sequence: 1,
      },
    } as never);
    handlers[ACTION_PROGRESS]?.({
      id: "old-fetch",
      type: "notification",
      action: ACTION_PROGRESS,
      payload: {
        ...base,
        preparation_id: OLD_ATTEMPT_ID,
        preparation_started_at: BASE_ATTEMPT_STARTED_AT,
        step_name: "Fetch repository",
        step_kind: "repository_fetch",
        step_index: 1,
        status: "failed",
        failure_code: "authentication",
        sequence: 2,
      },
    } as never);
    handlers[ACTION_PROGRESS]?.({
      id: "new-worktree",
      type: "notification",
      action: ACTION_PROGRESS,
      payload: {
        ...base,
        preparation_id: NEW_ATTEMPT_ID,
        preparation_started_at: "2026-09-28T18:00:01Z",
        step_name: "Create worktree",
        step_kind: "worktree_create",
        step_index: 0,
        status: "running",
      },
    } as never);

    expect(fixture.getState().prepareProgress.bySessionId[SESSION_ID]?.steps).toEqual([
      expect.objectContaining({
        name: "Create worktree",
        kind: "worktree_create",
        status: "running",
      }),
    ]);
  });
});

describe("executor.prepare newer attempt MCP replacement", () => {
  it("replaces only MCP rows for a newer attempt and rejects unseen stale completions", () => {
    const fixture = makePrepareStore();
    const handlers = registerExecutorPrepareHandlers(fixture.store);
    const progress = (
      attemptId: string,
      startedAt: string,
      stepName: string,
      mcpDiagnostic?: Record<string, unknown>,
    ) =>
      handlers[ACTION_PROGRESS]?.({
        id: `progress-${attemptId}`,
        type: "notification",
        action: ACTION_PROGRESS,
        payload: {
          task_id: TASK_ID,
          session_id: SESSION_ID,
          execution_id: EXECUTION_ID,
          step_name: stepName,
          step_kind: stepName === "Environment" ? "executor_environment" : "agent_mcp_verification",
          mcp_server_id: stepName === "Environment" ? undefined : "server-a",
          mcp_provider: stepName === "Environment" ? undefined : "cursor",
          step_command: stepName === "Environment" ? undefined : "must-not-be-stored",
          step_index: stepName === "Environment" ? 0 : 1,
          total_steps: 2,
          status: mcpDiagnostic ? "failed" : "completed",
          output: stepName === "Environment" ? undefined : "secret output",
          error: stepName === "Environment" ? undefined : "raw error",
          mcp_diagnostic: mcpDiagnostic,
          preparation_id: attemptId,
          preparation_started_at: startedAt,
          timestamp: startedAt,
        },
      } as never);

    progress(OLD_ATTEMPT_ID, OLD_PRECISE_ATTEMPT_STARTED_AT, "Environment");
    progress(OLD_ATTEMPT_ID, OLD_PRECISE_ATTEMPT_STARTED_AT, "Old verification");
    progress(NEW_ATTEMPT_ID, NEW_PRECISE_ATTEMPT_STARTED_AT, "New verification", {
      operation: "list_tools",
      stage: "wait",
      kind: "wait_failed",
      message: "current attempt cause",
    });

    handlers[ACTION_COMPLETED]?.({
      id: "stale-completion",
      type: "notification",
      action: ACTION_COMPLETED,
      payload: {
        task_id: TASK_ID,
        session_id: SESSION_ID,
        execution_id: EXECUTION_ID,
        preparation_id: "attempt-unseen-old",
        preparation_started_at: STALE_ATTEMPT_STARTED_AT,
        success: false,
        duration_ms: 100,
        steps: [
          {
            name: "stale",
            kind: "agent_mcp_verification",
            status: "failed",
            mcp_diagnostic: {
              operation: "list_tools",
              stage: "wait",
              kind: "wait_failed",
              message: "stale attempt cause",
            },
          },
        ],
        timestamp: STALE_ATTEMPT_STARTED_AT,
      },
    } as never);

    const prepare = fixture.getState().prepareProgress.bySessionId[SESSION_ID];
    expect(prepare).toMatchObject({
      preparationId: NEW_ATTEMPT_ID,
      preparationStartedAt: NEW_PRECISE_ATTEMPT_STARTED_AT,
      status: "preparing",
    });
    expect(prepare?.steps).toMatchObject([
      { name: "Environment", kind: "executor_environment", status: "completed" },
      {
        name: "",
        kind: "agent_mcp_verification",
        mcpServerId: "server-a",
        mcpProvider: "cursor",
        status: "failed",
        mcpDiagnostic: { message: "current attempt cause" },
      },
    ]);
    expect(prepare?.steps[1]?.command).toBeUndefined();
    expect(prepare?.steps[1]?.output).toBeUndefined();
    expect(prepare?.steps[1]?.error).toBeUndefined();
  });
});

describe("executor.prepare retry sequence reset", () => {
  it("accepts a retry event when its sequence restarts at an inherited step index", () => {
    const fixture = makePrepareStore();
    const handlers = registerExecutorPrepareHandlers(fixture.store);
    const progress = (attempt: {
      id: string;
      startedAt: string;
      stepName: string;
      stepKind: string;
      stepIndex: number;
      sequence: number;
    }) =>
      handlers[ACTION_PROGRESS]?.({
        id: `${attempt.id}-${attempt.stepIndex}-${attempt.sequence}`,
        type: "notification",
        action: ACTION_PROGRESS,
        payload: {
          task_id: TASK_ID,
          session_id: SESSION_ID,
          execution_id: EXECUTION_ID,
          step_name: attempt.stepName,
          step_kind: attempt.stepKind,
          step_index: attempt.stepIndex,
          total_steps: 2,
          status: "running",
          preparation_id: attempt.id,
          preparation_started_at: attempt.startedAt,
          sequence: attempt.sequence,
          timestamp: attempt.startedAt,
        },
      } as never);

    progress({
      id: OLD_ATTEMPT_ID,
      startedAt: BASE_ATTEMPT_STARTED_AT,
      stepName: "Old step",
      stepKind: "executor_environment",
      stepIndex: 0,
      sequence: 10,
    });
    progress({
      id: NEW_ATTEMPT_ID,
      startedAt: "2026-09-28T18:00:01Z",
      stepName: "Retry step one",
      stepKind: "executor_environment",
      stepIndex: 1,
      sequence: 1,
    });
    progress({
      id: NEW_ATTEMPT_ID,
      startedAt: "2026-09-28T18:00:01Z",
      stepName: "Retry fetch",
      stepKind: "repository_fetch",
      stepIndex: 0,
      sequence: 2,
    });

    expect(fixture.getState().prepareProgress.bySessionId[SESSION_ID]?.steps[0]).toMatchObject({
      name: "Retry fetch",
      kind: "repository_fetch",
      sequence: 2,
      status: "running",
    });
  });
});

describe("executor.prepare in-flight readiness and late progress", () => {
  it("does not report preparation complete from agent readiness while MCP verification runs", () => {
    const fixture = makePrepareStore();
    const handlers = registerExecutorPrepareHandlers(fixture.store);
    handlers[ACTION_PROGRESS]?.({
      id: "progress-running",
      type: "notification",
      action: ACTION_PROGRESS,
      payload: {
        task_id: TASK_ID,
        session_id: SESSION_ID,
        execution_id: EXECUTION_ID,
        step_name: "Verify server",
        step_kind: "agent_mcp_verification",
        mcp_server_id: "server-a",
        mcp_provider: "cursor",
        step_index: 0,
        total_steps: 1,
        status: "running",
        preparation_id: "attempt-current",
        preparation_started_at: BASE_ATTEMPT_STARTED_AT,
        timestamp: BASE_ATTEMPT_STARTED_AT,
      },
    } as never);

    const status = fixture.getState().prepareProgress.bySessionId[SESSION_ID]?.status;
    expect(status).toBe("preparing");
  });

  it("ignores delayed progress after the final snapshot for the same attempt", () => {
    const fixture = makePrepareStore();
    const handlers = registerExecutorPrepareHandlers(fixture.store);
    const attempt = {
      preparation_id: "attempt-current",
      preparation_started_at: BASE_ATTEMPT_STARTED_AT,
    };
    handlers[ACTION_COMPLETED]?.({
      id: "completed-current",
      type: "notification",
      action: ACTION_COMPLETED,
      payload: {
        task_id: TASK_ID,
        session_id: SESSION_ID,
        execution_id: EXECUTION_ID,
        ...attempt,
        success: true,
        duration_ms: 20,
        steps: [{ name: "Verified", kind: "agent_mcp_verification", status: "completed" }],
        timestamp: attempt.preparation_started_at,
      },
    } as never);
    handlers[ACTION_PROGRESS]?.({
      id: "delayed-progress",
      type: "notification",
      action: ACTION_PROGRESS,
      payload: {
        task_id: TASK_ID,
        session_id: SESSION_ID,
        execution_id: EXECUTION_ID,
        ...attempt,
        step_name: "Still verifying",
        step_kind: "agent_mcp_verification",
        step_index: 0,
        total_steps: 1,
        status: "running",
        timestamp: attempt.preparation_started_at,
      },
    } as never);

    expect(fixture.getState().prepareProgress.bySessionId[SESSION_ID]).toMatchObject({
      status: "completed",
      steps: [{ name: "", kind: "agent_mcp_verification", status: "completed" }],
    });
  });
});
