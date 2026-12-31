import { describe, expect, it } from "vitest";
import { sessionId, taskId as makeTaskId } from "@/lib/types/ids";
import { resolveEntrySessionId, type EntrySessionCandidate } from "./entry-session";

const taskId = makeTaskId("task-a");
const ids = {
  primary: sessionId("primary"),
  recent: sessionId("recent"),
  running: sessionId("running"),
};
const sessions: EntrySessionCandidate[] = [
  {
    id: ids.primary,
    task_id: taskId,
    state: "WAITING_FOR_INPUT",
    is_primary: true,
    last_activity_at: "2026-01-01T10:00:00Z",
  },
  {
    id: ids.recent,
    task_id: taskId,
    state: "WAITING_FOR_INPUT",
    is_primary: false,
    last_activity_at: "2026-01-01T12:00:00Z",
  },
  {
    id: ids.running,
    task_id: taskId,
    state: "RUNNING",
    is_primary: false,
    last_activity_at: "2026-01-01T09:00:00Z",
  },
];

describe("resolveEntrySessionId", () => {
  it("keeps explicit and remembered selections ahead of activity", () => {
    expect(
      resolveEntrySessionId(sessions, {
        taskId,
        explicitSessionId: ids.primary,
        rememberedSessionId: ids.recent,
      }),
    ).toBe(ids.primary);
    expect(resolveEntrySessionId(sessions, { taskId, rememberedSessionId: ids.primary })).toBe(
      ids.primary,
    );
  });

  it("prefers a working session, then the latest session activity", () => {
    expect(resolveEntrySessionId(sessions, { taskId })).toBe(ids.running);
    expect(
      resolveEntrySessionId(
        sessions.filter((session) => session.id !== ids.running),
        { taskId },
      ),
    ).toBe(ids.recent);
  });

  it("uses the primary and then the first listed session when activity is absent", () => {
    const inactive = sessions.map((session) => ({
      ...session,
      state: "WAITING_FOR_INPUT" as const,
      last_activity_at: null,
    }));
    expect(resolveEntrySessionId(inactive, { taskId })).toBe(ids.primary);
    expect(
      resolveEntrySessionId(
        inactive.filter((session) => !session.is_primary),
        { taskId },
      ),
    ).toBe(ids.recent);
  });

  it("follows a listed replacement for an explicit or remembered session", () => {
    const replacement = [
      { ...sessions[0], state: "COMPLETED" as const, default_session_id: ids.recent },
      sessions[1],
    ];
    expect(resolveEntrySessionId(replacement, { taskId, rememberedSessionId: ids.primary })).toBe(
      ids.recent,
    );
  });
});
