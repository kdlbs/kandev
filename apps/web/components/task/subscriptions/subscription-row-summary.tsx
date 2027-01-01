"use client";

import { useTranslation } from "react-i18next";
import type { AgentSubscription } from "@/lib/api/domains/agent-subscriptions-api";
import { intlLocale } from "@/lib/i18n/formats";
import { formatRelativeTime } from "@/lib/utils";
import { deliveryProblem } from "./subscription-display";

const DELIVERY_PROBLEM_LABELS = {
  delayed: "task:subscriptions.deliveryDelayed",
  retrying: "task:subscriptions.retryingDelivery",
  pending: "task:subscriptions.deliveryPending",
} as const;

export function SubscriptionCompactState({
  subscription,
  panel,
}: {
  subscription: AgentSubscription;
  panel: boolean;
}) {
  const { t } = useTranslation();
  const problem = deliveryProblem(subscription);
  if (problem) {
    return (
      <span
        role="status"
        className="shrink-0 text-[11px] font-medium text-amber-700 dark:text-amber-400"
        data-testid={`subscription-pending-${subscription.id}`}
      >
        {t(DELIVERY_PROBLEM_LABELS[problem])}
      </span>
    );
  }
  const state = compactStateLabel(subscription, t, panel);
  return state ? <span className="shrink-0 text-[11px] text-muted-foreground">{state}</span> : null;
}

/** The latest wake in words, such as "CI finished 2m ago", or null before the first. */
export function lastWakeLabel(
  subscription: AgentSubscription,
  t: ReturnType<typeof useTranslation>["t"],
): string | null {
  if (!subscription.last_wake_at || !subscription.last_event) return null;
  const time = formatRelativeTime(subscription.last_wake_at);
  return t(`task:subscriptions.happened.${subscription.last_event}`, {
    time,
    defaultValue: t("task:subscriptions.lastWake", {
      event: subscription.last_event.replaceAll("_", " "),
      time,
    }),
  });
}

function compactStateLabel(
  subscription: AgentSubscription,
  t: ReturnType<typeof useTranslation>["t"],
  panel: boolean,
): string | null {
  if (subscription.status === "ended" && subscription.end_reason) {
    return t("task:subscriptions.endedState", {
      reason: t(`task:subscriptions.endReasons.${subscription.end_reason}`, {
        defaultValue: subscription.end_reason.replaceAll("_", " "),
      }),
      time: subscription.ended_at ? formatRelativeTime(subscription.ended_at) : "",
    });
  }
  const lastWake = lastWakeLabel(subscription, t);
  if (lastWake) return lastWake;
  if (subscription.target_kind === "change_request" && subscription.last_observed_at) {
    return t("task:subscriptions.checked", {
      time: formatRelativeTime(subscription.last_observed_at),
    });
  }
  if (subscription.mode === "wait") {
    return t("task:subscriptions.agentWaiting");
  }
  return panel ? t("task:subscriptions.modeObserve") : null;
}

export function SubscriptionCompactConditions({
  subscription,
}: {
  subscription: AgentSubscription;
}) {
  const { t } = useTranslation();
  const locale = intlLocale();
  if (subscription.status === "ended") return <HistorySummary subscription={subscription} />;
  const sourceEvents = subscription.events;
  const events = sourceEvents.filter((event) => event !== "checks_stalled");
  if (sourceEvents.length > 0 && events.length === 0) return null;
  const listed = new Intl.ListFormat(locale, { type: "unit", style: "short" }).format(
    (events.length > 0 ? events : ["ended"]).map((event) =>
      t(`task:subscriptions.conditions.${event}`, { defaultValue: event.replaceAll("_", " ") }),
    ),
  );
  const conditions = listed.charAt(0).toLocaleUpperCase(locale) + listed.slice(1);
  return (
    <div data-testid="subscription-events">
      <p
        className="truncate text-left text-[11.5px] text-muted-foreground/80"
        title={conditions}
        data-testid="subscription-conditions"
      >
        {t("task:subscriptions.notifyWhen")}{" "}
        <span className="text-muted-foreground">{conditions}</span>
      </p>
    </div>
  );
}

function HistorySummary({ subscription }: { subscription: AgentSubscription }) {
  const { t } = useTranslation();
  const summary = [
    t("task:subscriptions.notifiedCount", { count: subscription.wake_count }),
    lastWakeLabel(subscription, t),
  ]
    .filter(Boolean)
    .join(" · ");
  return (
    <div data-testid="subscription-events">
      <p
        className="truncate text-[11.5px] text-muted-foreground"
        title={summary}
        data-testid="subscription-conditions"
      >
        {summary}
      </p>
    </div>
  );
}
