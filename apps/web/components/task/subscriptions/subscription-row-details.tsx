"use client";

import { IconExternalLink } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { AgentSubscription } from "@/lib/api/domains/agent-subscriptions-api";
import { formatRelativeTime } from "@/lib/utils";
import Link from "@/components/routing/app-link";
import { deliveryProblem, pendingWakes, subscriptionDisplayLink } from "./subscription-display";
import { lastWakeLabel } from "./subscription-row-summary";

export function SubscriptionRowDetails({
  subscription,
  title,
  touch,
  hidden,
  linkDirection = "target",
  onNavigate,
}: {
  subscription: AgentSubscription;
  title: string;
  touch: boolean;
  hidden: boolean;
  linkDirection?: "target" | "subscriber";
  onNavigate?: () => void;
}) {
  const { t } = useTranslation();
  const wakes = pendingWakes(subscription);
  const targetLink = subscriptionDisplayLink(subscription, linkDirection);
  const eventLabel = (event: string) =>
    t(`task:subscriptions.events.${event}`, { defaultValue: event.replaceAll("_", " ") });
  const facts = [
    t(
      subscription.mode === "wait"
        ? "task:subscriptions.agentWaiting"
        : "task:subscriptions.observingDetails",
    ),
    t("task:subscriptions.started", { time: formatRelativeTime(subscription.created_at) }),
    subscription.wake_count > 0
      ? t("task:subscriptions.notifiedCount", { count: subscription.wake_count })
      : t("task:subscriptions.noWake"),
    // The row already shows the last wake unless a delivery problem replaces it.
    deliveryProblem(subscription) && lastWakeLabel(subscription, t),
    subscription.target_kind === "change_request" &&
      subscription.last_observed_at &&
      t("task:subscriptions.lastObserved", {
        time: formatRelativeTime(subscription.last_observed_at),
      }),
  ].filter(Boolean);

  return (
    <div
      id={`subscription-details-${subscription.id}`}
      className="space-y-1 pr-3 pb-2 pl-9 text-[11.5px] text-muted-foreground"
      data-testid={`subscription-details-${subscription.id}`}
      hidden={hidden}
    >
      <p>{facts.join(" · ")}</p>
      {wakes.map((wake) => (
        <p
          key={wake.occurrence_id}
          className="break-words font-medium text-amber-700 dark:text-amber-400"
          role="status"
          data-testid={`subscription-pending-${subscription.id}`}
        >
          {wake.retry_attempt
            ? t("task:subscriptions.retryingDelivery")
            : t("task:subscriptions.pendingWake", { event: eventLabel(wake.event) })}
          {wake.next_retry_at
            ? ` ${t("task:subscriptions.nextRetry", {
                time: formatRelativeTime(wake.next_retry_at),
              })}`
            : ""}
          {wake.detail ? ` ${t("task:subscriptions.pendingDetail", { detail: wake.detail })}` : ""}
        </p>
      ))}
      {touch && targetLink && (
        <SubscriptionTargetLink
          href={targetLink.href}
          external={targetLink.external}
          label={t("task:subscriptions.openTarget", { target: title })}
          subscriptionId={subscription.id}
          onNavigate={onNavigate}
        />
      )}
    </div>
  );
}

function SubscriptionTargetLink({
  href,
  external,
  label,
  subscriptionId,
  onNavigate,
}: {
  href: string;
  external: boolean;
  label: string;
  subscriptionId: string;
  onNavigate?: () => void;
}) {
  const className =
    "flex min-h-11 min-w-0 items-center gap-1.5 rounded text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";
  const content = (
    <>
      <span className="truncate">{label}</span>
      {external && <IconExternalLink size={14} className="shrink-0" aria-hidden="true" />}
    </>
  );
  if (external) {
    return (
      <a
        href={href}
        target="_blank"
        rel="noreferrer"
        className={className}
        data-testid={`subscription-target-link-${subscriptionId}`}
      >
        {content}
      </a>
    );
  }
  return (
    <Link
      href={href}
      onNavigated={onNavigate}
      className={className}
      data-testid={`subscription-target-link-${subscriptionId}`}
    >
      {content}
    </Link>
  );
}
