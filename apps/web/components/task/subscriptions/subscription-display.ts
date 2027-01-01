import type { AgentSubscription } from "@/lib/api/domains/agent-subscriptions-api";
import { linkToTask } from "@/lib/links";

export type SubscriptionDisplayLink = { href: string; external: boolean };

export type PendingWake = NonNullable<
  NonNullable<AgentSubscription["occurrences"]>[string]["pending"]
> & { event: string };

const DELAYED_RETRY_ATTEMPTS = 5;
const DELAYED_RETRY_MS = 300_000;

/** Wakes the user should know about: undelivered, or already being retried. */
export function pendingWakes(subscription: AgentSubscription): PendingWake[] {
  return Object.entries(subscription.occurrences ?? {}).flatMap(([event, { pending }]) =>
    pending && (pending.state === "pending" || pending.retry_attempt)
      ? [{ ...pending, event }]
      : [],
  );
}

export function isDeliveryDelayed(wake: PendingWake, now = Date.now()): boolean {
  if ((wake.retry_attempt ?? 0) >= DELAYED_RETRY_ATTEMPTS) return true;
  return Boolean(wake.first_retry_at && now - Date.parse(wake.first_retry_at) >= DELAYED_RETRY_MS);
}

/** The most serious delivery problem of a subscription, or null when healthy. */
export function deliveryProblem(
  subscription: AgentSubscription,
  now = Date.now(),
): "delayed" | "retrying" | "pending" | null {
  const wakes = pendingWakes(subscription);
  if (wakes.length === 0) return null;
  const retrying = wakes.filter((wake) => wake.retry_attempt);
  if (retrying.some((wake) => isDeliveryDelayed(wake, now))) return "delayed";
  return retrying.length > 0 ? "retrying" : "pending";
}

/** Current task and session names when known, otherwise the stored label. */
export function subscriptionTargetTitle(subscription: AgentSubscription): string {
  if (subscription.target_kind === "session" && subscription.target_task_title) {
    return subscription.target_session_name
      ? `${subscription.target_task_title} · ${subscription.target_session_name}`
      : subscription.target_task_title;
  }
  if (subscription.target_kind === "task" && subscription.target_task_title) {
    return subscription.target_task_title;
  }
  return subscription.target_label || subscription.target_url || subscription.target_key;
}

/** Names the session that owns a watch, with the same-workspace API values first. */
export function subscriptionWatcherTitle(
  subscription: AgentSubscription,
  fallbackTaskTitle?: string,
  fallbackSessionName?: string,
): string {
  const taskTitle =
    subscription.subscriber_task_title || fallbackTaskTitle || subscription.subscriber_task_id;
  const sessionName = subscription.subscriber_session_name || fallbackSessionName;
  return sessionName ? `${taskTitle} · ${sessionName}` : taskTitle;
}

/** Resolves a row's internal task/session link or provider URL when its name is known. */
export function subscriptionDisplayLink(
  subscription: AgentSubscription,
  direction: "target" | "subscriber" = "target",
): SubscriptionDisplayLink | null {
  if (direction === "subscriber") {
    if (!subscription.subscriber_task_title) return null;
    return {
      href: linkToTask(subscription.subscriber_task_id, {
        sessionId: subscription.subscriber_session_id,
      }),
      external: false,
    };
  }

  if (subscription.target_kind === "session" && subscription.target_task_title) {
    return {
      href: linkToTask(subscription.target_task_id, {
        sessionId: subscription.target_session_id,
      }),
      external: false,
    };
  }
  if (subscription.target_kind === "task" && subscription.target_task_title) {
    return { href: linkToTask(subscription.target_task_id), external: false };
  }
  if (
    (subscription.target_kind === "change_request" || subscription.target_kind === "plugin") &&
    subscription.target_url
  ) {
    return { href: subscription.target_url, external: true };
  }
  return null;
}
