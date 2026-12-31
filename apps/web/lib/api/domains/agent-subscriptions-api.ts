import { fetchJson, type ApiRequestOptions } from "../client";

export type AgentSubscriptionTargetKind = "session" | "task" | "change_request" | "plugin";

export type AgentSubscription = {
  id: string;
  subscriber_task_id: string;
  subscriber_session_id: string;
  subscriber_task_title?: string;
  subscriber_session_name?: string;
  target_kind: AgentSubscriptionTargetKind;
  target_key: string;
  target_task_id: string;
  target_session_id?: string;
  target_url?: string;
  target_label?: string;
  target_task_title?: string;
  target_session_name?: string;
  target_ref?: Record<string, unknown>;
  mode?: "observe" | "wait";
  events: string[];
  status: "active" | "ended";
  end_reason?: string;
  revision: number;
  occurrences?: Record<
    string,
    {
      last_key?: string;
      pending?: {
        occurrence_id: string;
        state: "pending" | "queued";
        recipient_session_id?: string;
        detail?: string;
        terminal?: boolean;
        retry_attempt?: number;
        next_retry_at?: string;
        first_retry_at?: string;
        last_retry_code?: "enqueue" | "dispatch";
      };
    }
  >;
  last_event?: string;
  last_wake_at?: string;
  last_recipient_session_id?: string;
  wake_count: number;
  last_observed_at?: string;
  created_at: string;
  updated_at: string;
  ended_at?: string;
};

export type TaskPRAutomationSummary = {
  provider: string;
  number: number;
  url: string;
  title?: string;
  switches: string[];
};

export type TaskAgentSubscriptions = {
  watching: AgentSubscription[];
  watched_by: AgentSubscription[];
  history: AgentSubscription[];
  pr_automation: TaskPRAutomationSummary[];
};

export function getTaskAgentSubscriptions(taskId: string, options?: ApiRequestOptions) {
  return fetchJson<TaskAgentSubscriptions>(
    `/api/v1/tasks/${encodeURIComponent(taskId)}/subscriptions`,
    options,
  );
}

export function removeAgentSubscription(subscriptionId: string, options?: ApiRequestOptions) {
  return fetchJson<{ ended: boolean }>(
    `/api/v1/agent-subscriptions/${encodeURIComponent(subscriptionId)}`,
    {
      ...options,
      init: { method: "DELETE", ...(options?.init ?? {}) },
    },
  );
}
