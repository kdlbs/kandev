import { expect, it } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { registerAgentSubscriptionHandlers } from "./agent-subscriptions";

it("invalidates both task reads when a subscription changes", () => {
  const store = createAppStore();
  const handler = registerAgentSubscriptionHandlers(store)["agent_subscription.changed"];

  handler?.({
    type: "notification",
    action: "agent_subscription.changed",
    payload: {
      workspace_id: "workspace-1",
      subscription_id: "subscription-1",
      subscriber_task_id: "task-a",
      subscriber_session_id: "session-a",
      target_task_id: "task-b",
      status: "ended",
      revision: 3,
    },
  });

  expect(store.getState().agentSubscriptions.changeVersionByTaskId).toEqual({
    "task-a": 1,
    "task-b": 1,
  });
  expect(store.getState().agentSubscriptions.revisionByTaskId["task-a"]).toEqual({
    "subscription-1": 3,
  });
});
