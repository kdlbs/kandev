import { describe, expect, it } from "vitest";
import type { SessionPrepareState } from "@/lib/state/slices/session-runtime/types";
import type { TaskSession } from "@/lib/types/http";
import { sessionId as toSessionId, taskId } from "@/lib/types/ids";
import { syncPrepareProgress } from "./session-environment-sync";

const sessionId = toSessionId("session-1");
const attemptId = "attempt-1";
const startedAt = "2026-12-23T12:00:00Z";

function sessionWithStage(stage: string, stepIndex: number, sequence: number): TaskSession {
  return {
    id: sessionId,
    task_id: taskId("task-1"),
    state: "RUNNING",
    started_at: startedAt,
    updated_at: startedAt,
    metadata: {
      prepare_attempt: {
        preparation_id: attemptId,
        preparation_started_at: startedAt,
        stage,
        step_index: stepIndex,
        sequence,
      },
      prepare_result: {
        preparation_id: "older-attempt",
        preparation_started_at: "2026-12-23T11:00:00Z",
        status: "completed",
      },
    },
  };
}

function draftWithPrepareState(prepareState: SessionPrepareState) {
  return { prepareProgress: { bySessionId: { [sessionId]: prepareState } } };
}

// @covers AC-TASKS-SESSION-PREPARATION-PROGRESS-001.2
describe("syncPrepareProgress", () => {
  it("accepts a newer stage snapshot within the current attempt", () => {
    const current: SessionPrepareState = {
      sessionId,
      status: "preparing",
      preparationId: attemptId,
      preparationStartedAt: startedAt,
      steps: [
        {
          name: "Clone repository",
          kind: "repository_clone",
          status: "running",
          sequence: 1,
          transfer: { percent: 42, bytes: 18 * 1024 * 1024 },
        },
      ],
    };
    const draft = draftWithPrepareState(current);

    syncPrepareProgress(draft, sessionWithStage("repository_fetch", 1, 2));

    expect(draft.prepareProgress.bySessionId[sessionId]?.steps).toMatchObject([
      {
        name: "Clone repository",
        kind: "repository_clone",
        status: "running",
        sequence: 1,
        transfer: { percent: 42, bytes: 18 * 1024 * 1024 },
      },
      {
        name: "",
        kind: "repository_fetch",
        status: "running",
        sequence: 2,
      },
    ]);
  });

  it("preserves newer live progress when the same-attempt snapshot is older", () => {
    const current: SessionPrepareState = {
      sessionId,
      status: "preparing",
      preparationId: attemptId,
      preparationStartedAt: startedAt,
      steps: [
        {
          name: "Clone repository",
          kind: "repository_clone",
          status: "running",
          sequence: 3,
          transfer: { percent: 55, bytes: 24 * 1024 * 1024 },
        },
      ],
    };
    const draft = draftWithPrepareState(current);

    syncPrepareProgress(draft, sessionWithStage("repository_fetch", 1, 2));

    expect(draft.prepareProgress.bySessionId[sessionId]).toEqual(current);
  });
});
