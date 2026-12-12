import { describe, expect, it } from "vitest";
import type { TaskSession } from "@/lib/types/http";
import { resolveLoadedSessionId, resolvePreferredSessionId } from "./task-select-helpers";

const TASK_ID = "task-A";
const OLD = "sess-old";
const NEW = "sess-new";

const deadPrimary = {
  id: OLD,
  default_session_id: NEW,
  task_id: TASK_ID,
  state: "WAITING_FOR_INPUT",
  error_message: "the session is still being reconciled after a backend restart; try again shortly",
  started_at: "2026-12-01T10:00:00Z",
  is_primary: true,
} as TaskSession;
const newerLive = {
  id: NEW,
  task_id: TASK_ID,
  state: "WAITING_FOR_INPUT",
  started_at: "2026-12-01T11:00:00Z",
} as TaskSession;

describe("default session selection over a dead primary", () => {
  it("re-opens the newer live session instead of a dead remembered or primary session", () => {
    const base = {
      taskId: TASK_ID,
      primarySessionId: OLD,
      environmentIdBySessionId: { [OLD]: "env", [NEW]: "env" },
      taskSessionsById: { [OLD]: deadPrimary, [NEW]: newerLive },
    };
    expect(resolvePreferredSessionId({ ...base, lastSessionByTaskId: {} })).toBe(NEW);
    expect(resolvePreferredSessionId({ ...base, lastSessionByTaskId: { [TASK_ID]: OLD } })).toBe(
      NEW,
    );
  });

  it("resolves loaded sessions to the newer live session", () => {
    expect(resolveLoadedSessionId([deadPrimary, newerLive], OLD)).toBe(NEW);
    expect(
      resolveLoadedSessionId(
        [{ ...deadPrimary, error_message: "", default_session_id: OLD }, newerLive],
        OLD,
      ),
    ).toBe(OLD);
  });
});
