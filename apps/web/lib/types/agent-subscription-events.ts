export type AgentSubscriptionChangedPayload = {
  workspace_id: string;
  subscription_id: string;
  subscriber_task_id: string;
  subscriber_session_id: string;
  target_task_id: string;
  status: "active" | "ended";
  revision: number;
};
