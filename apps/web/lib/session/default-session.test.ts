import { describe, expect, it } from "vitest";
import type { TaskSession, TaskSessionState } from "@/lib/types/http";
import { resolveDefaultSessionId } from "./default-session";

const OLD_STARTED = "2026-12-01T10:00:00Z";
const NEW_STARTED = "2026-12-01T11:00:00Z";
const NEWEST_STARTED = "2026-12-01T12:00:00Z";

function session(
  id: string,
  state: TaskSessionState,
  startedAt: string,
  extra: Partial<TaskSession> = {},
): TaskSession {
  return { id, task_id: "task", state, started_at: startedAt, ...extra } as TaskSession;
}

describe("resolveDefaultSessionId", () => {
  it.each<TaskSessionState>(["COMPLETED", "FAILED", "CANCELLED"])(
    "opens the newer live session when the primary is %s",
    (state) => {
      const sessions = [
        session("old", state, OLD_STARTED),
        session("new", "WAITING_FOR_INPUT", NEW_STARTED),
      ];
      expect(resolveDefaultSessionId(sessions, "old")).toBe("new");
    },
  );

  it("opens the newer live session when the primary is guarded pending recovery", () => {
    const sessions = [
      session("old", "WAITING_FOR_INPUT", OLD_STARTED, {
        error_message:
          "the session is still being reconciled after a backend restart; try again shortly",
      }),
      session("new", "WAITING_FOR_INPUT", NEW_STARTED),
    ];
    expect(resolveDefaultSessionId(sessions, "old")).toBe("new");
  });

  it("treats an action-required route or open recovery block as dead", () => {
    const blocked = [
      session("old", "WAITING_FOR_INPUT", OLD_STARTED, { route_state: "action_required" }),
      session("new", "RUNNING", NEW_STARTED),
    ];
    expect(resolveDefaultSessionId(blocked, "old")).toBe("new");
    const recovering = [
      session("old", "RUNNING", OLD_STARTED, {
        session_recovery_blocks: [
          {
            id: "b",
            incarnation_id: "i",
            expected_generation: 1,
            reason: "r",
            updated_at: OLD_STARTED,
          },
        ],
      }),
      session("new", "RUNNING", NEW_STARTED),
    ];
    expect(resolveDefaultSessionId(recovering, "old")).toBe("new");
  });

  it("picks the newest of several healthy live sessions", () => {
    const sessions = [
      session("old", "FAILED", OLD_STARTED),
      session("new", "RUNNING", NEW_STARTED),
      session("newest", "WAITING_FOR_INPUT", NEWEST_STARTED),
    ];
    expect(resolveDefaultSessionId(sessions, "old")).toBe("newest");
  });

  it("keeps a healthy primary even when a newer live session exists", () => {
    const sessions = [
      session("old", "WAITING_FOR_INPUT", OLD_STARTED),
      session("new", "RUNNING", NEW_STARTED),
    ];
    expect(resolveDefaultSessionId(sessions, "old")).toBe("old");
  });

  it("keeps a dead primary when no newer session is healthy and live", () => {
    const sessions = [
      session("old", "FAILED", NEW_STARTED),
      session("older-live", "RUNNING", OLD_STARTED),
      session("starting", "STARTING", NEWEST_STARTED),
      session("errored", "WAITING_FOR_INPUT", NEWEST_STARTED, { error_message: "boom" }),
      session("done", "COMPLETED", NEWEST_STARTED),
    ];
    expect(resolveDefaultSessionId(sessions, "old")).toBe("old");
  });

  it("returns the input unchanged when it is empty or unknown", () => {
    const sessions = [session("new", "RUNNING", NEW_STARTED)];
    expect(resolveDefaultSessionId(sessions, null)).toBeNull();
    expect(resolveDefaultSessionId(sessions, undefined)).toBeUndefined();
    expect(resolveDefaultSessionId(sessions, "missing")).toBe("missing");
  });
});
