import { expect, it } from "vitest";
import { createAppStore } from "@/lib/state/store";
import type {
  AgentSubscription,
  TaskAgentSubscriptions,
} from "@/lib/api/domains/agent-subscriptions-api";
import { selectAgentSubscriptionWatching } from "./agent-subscriptions-slice";

type ReadToken = { requestId: number; changeVersion: number };
type SubscriptionActions = {
  beginAgentSubscriptionsRead: (taskId: string) => ReadToken;
  applyAgentSubscriptionsSnapshot: (
    taskId: string,
    token: ReadToken,
    snapshot: TaskAgentSubscriptions,
  ) => boolean;
  markAgentSubscriptionChanged: (event: {
    workspace_id: string;
    subscription_id: string;
    subscriber_task_id: string;
    subscriber_session_id: string;
    target_task_id: string;
    status: "active" | "ended";
    revision: number;
  }) => void;
};

function row(overrides: Partial<AgentSubscription> = {}): AgentSubscription {
  return {
    id: "sub-1",
    subscriber_task_id: "task-a",
    subscriber_session_id: "session-a",
    target_kind: "session",
    target_key: "session:worker",
    target_task_id: "task-a",
    target_session_id: "worker",
    events: ["settled"],
    status: "active",
    revision: 1,
    wake_count: 0,
    created_at: "2026-12-24T00:00:00Z",
    updated_at: "2026-12-24T00:00:00Z",
    ...overrides,
  };
}

function snapshot(
  watching: AgentSubscription[],
  history: AgentSubscription[] = [],
): TaskAgentSubscriptions {
  return { watching, watched_by: [], history, pr_automation: [] };
}

it("rejects a stale read after a newer subscription event and read", () => {
  const store = createAppStore();
  const actions = store.getState() as unknown as SubscriptionActions;
  const initialToken = actions.beginAgentSubscriptionsRead("task-a");
  expect(actions.applyAgentSubscriptionsSnapshot("task-a", initialToken, snapshot([row()]))).toBe(
    true,
  );

  const staleToken = actions.beginAgentSubscriptionsRead("task-a");
  actions.markAgentSubscriptionChanged({
    workspace_id: "workspace-a",
    subscription_id: "sub-1",
    subscriber_task_id: "task-a",
    subscriber_session_id: "session-a",
    target_task_id: "task-a",
    status: "ended",
    revision: 2,
  });
  const freshToken = actions.beginAgentSubscriptionsRead("task-a");
  const ended = row({ status: "ended", end_reason: "removed_by_user", revision: 2 });
  expect(actions.applyAgentSubscriptionsSnapshot("task-a", freshToken, snapshot([], [ended]))).toBe(
    true,
  );
  expect(actions.applyAgentSubscriptionsSnapshot("task-a", staleToken, snapshot([row()]))).toBe(
    false,
  );

  const current = store.getState().agentSubscriptions.byTaskId["task-a"];
  expect(current?.watching).toEqual([]);
  expect(current?.history).toEqual([ended]);
});

it("keeps the accepted snapshot when a read contains an older row revision", () => {
  const store = createAppStore();
  const actions = store.getState() as unknown as SubscriptionActions;
  const current = row({ revision: 4, mode: "wait" });
  const initialToken = actions.beginAgentSubscriptionsRead("task-a");
  expect(actions.applyAgentSubscriptionsSnapshot("task-a", initialToken, snapshot([current]))).toBe(
    true,
  );

  const staleToken = actions.beginAgentSubscriptionsRead("task-a");
  expect(
    actions.applyAgentSubscriptionsSnapshot(
      "task-a",
      staleToken,
      snapshot([row({ revision: 3, mode: "observe" })]),
    ),
  ).toBe(false);
  expect(store.getState().agentSubscriptions.byTaskId["task-a"]?.watching).toEqual([current]);
  expect(store.getState().agentSubscriptions.statusByTaskId["task-a"]).toBe("ready");
  expect(store.getState().agentSubscriptions.errorByTaskId["task-a"]).toBeUndefined();
});

it("counts active watches per session from only the selected task snapshot", () => {
  const taskA = snapshot([
    row({ id: "s1-a", subscriber_session_id: "session-1", mode: "observe" }),
    row({ id: "s1-b", subscriber_session_id: "session-1", mode: "wait" }),
    row({ id: "s1-ended", subscriber_session_id: "session-1", status: "ended" }),
    row({ id: "s2-a", subscriber_session_id: "session-2" }),
  ]);
  const taskB = snapshot([row({ id: "other-task", subscriber_session_id: "session-1" })]);

  expect(selectAgentSubscriptionWatching(taskA, "session-1").map((row) => row.id)).toEqual([
    "s1-a",
    "s1-b",
  ]);
  expect(selectAgentSubscriptionWatching(taskA, "session-2").map((row) => row.id)).toEqual([
    "s2-a",
  ]);
  expect(selectAgentSubscriptionWatching(taskB, "session-2")).toEqual([]);
});
