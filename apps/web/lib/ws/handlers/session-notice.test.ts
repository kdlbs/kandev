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
  const managedPlugins: SessionNotice = {
    ...warning,
    key: "condition:copilot-acp:managed_plugins",
    condition: "managed_plugins",
    description: undefined,
  };
  const session = {
    session_notices: [managedPlugins],
    copilot_managed_plugins_warning_at: managedPlugins.first_at,
  } as TaskSession;
  expect(readSessionNotices(session)).toEqual([managedPlugins]);
  expect(mergeSessionNotices(session.session_notices, undefined)).toBe(session.session_notices);
  expect(
    mergeSessionNotices(session.session_notices, [{ ...warning, key: "receipt:stream-1:1" }]),
  ).toHaveLength(2);
});

it("keeps the same order when hydration joins an equal-time live receipt", () => {
  const first = { ...warning, key: "receipt:stream-1:1" };
  const second = { ...warning, key: "receipt:stream-1:2" };

  expect(mergeSessionNotices([second], [first, second])).toEqual([first, second]);
  expect(mergeSessionNotices([first], [second])).toEqual([first, second]);
});
