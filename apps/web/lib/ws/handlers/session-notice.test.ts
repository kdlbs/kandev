import { expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import { mergeSessionNotices, readSessionNotices } from "@/lib/session-notices";
import type { AppState } from "@/lib/state/store";
import type { SessionNotice, TaskSession } from "@/lib/types/http";
import { registerSessionNoticeHandlers } from "./session-notice";

const warning: SessionNotice = {
  key: "condition:copilot-acp:skill_budget",
  first_at: "2026-12-10T10:00:00Z",
  revision: 1,
  agent_type: "copilot-acp",
  severity: "warning",
  condition: "skill_budget",
  description: "Latest details",
};

it("updates only the owning session and ignores an older notice revision", () => {
  const session = {
    id: "session-1",
    task_id: "task-1",
    session_notices: [warning],
  } as TaskSession;
  const setTaskSession = vi.fn();
  const store = {
    getState: () => ({ taskSessions: { items: { [session.id]: session } }, setTaskSession }),
  } as unknown as StoreApi<AppState>;
  const handler = registerSessionNoticeHandlers(store)["session.notice_changed"]!;
  const dispatch = (taskId: string, notice: SessionNotice) =>
    handler({
      type: "notification",
      action: "session.notice_changed",
      payload: { session_id: session.id, task_id: taskId, notice },
    } as never);

  dispatch("task-1", { ...warning, revision: 0 });
  dispatch("task-2", { ...warning, revision: 2 });
  expect(setTaskSession).not.toHaveBeenCalled();
  const updated = { ...warning, revision: 2, description: "Updated details" };
  dispatch("task-1", updated);
  expect(setTaskSession).toHaveBeenCalledExactlyOnceWith({
    ...session,
    session_notices: [updated],
  });
});

it("keeps hydrated, live, and legacy notices on the same row keys", () => {
  const session = {
    session_notices: [warning],
    copilot_skill_budget_warning_at: warning.first_at,
    copilot_skill_budget_warning_text: "Old backup",
  } as TaskSession;
  expect(readSessionNotices(session)).toEqual([warning]);
  expect(mergeSessionNotices(session.session_notices, undefined)).toBe(session.session_notices);
  expect(
    mergeSessionNotices(session.session_notices, [{ ...warning, key: "receipt:stream-1:1" }]),
  ).toHaveLength(2);
});
