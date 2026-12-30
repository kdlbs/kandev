"use client";

import { IconBell, IconBellOff, IconExternalLink } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import type { AgentSubscription } from "@/lib/api/domains/agent-subscriptions-api";
import { intlLocale } from "@/lib/i18n/formats";
import { formatRelativeTime } from "@/lib/utils";

type PendingWake = NonNullable<NonNullable<AgentSubscription["occurrences"]>[string]["pending"]> & {
  event: string;
};
type EventLabel = (event: string) => string;

export function SubscriptionRow({
  subscription,
  contextLabel,
  onRemove,
}: {
  subscription: AgentSubscription;
  contextLabel?: string;
  onRemove?: (subscription: AgentSubscription) => void;
}) {
  const { t } = useTranslation();
  const eventLabel = (event: string) =>
    t(`task:subscriptions.events.${event}`, { defaultValue: event.replaceAll("_", " ") });
  const pendingWakes = Object.entries(subscription.occurrences ?? {}).flatMap(
    ([event, { pending }]) =>
      pending && (pending.state === "pending" || pending.retry_attempt)
        ? [{ ...pending, event }]
        : [],
  );
  const targetLabel =
    subscription.target_label || subscription.target_url || subscription.target_key;

  return (
    <article
      className="min-w-0 rounded-lg border bg-card p-3"
      data-testid={`subscription-row-${subscription.id}`}
    >
      <div className="flex items-start gap-3">
        <IconBell size={16} className="mt-0.5 shrink-0 text-muted-foreground" aria-hidden="true" />
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="min-w-0 break-words font-medium">{targetLabel}</h3>
            <Badge variant="outline">
              {t(
                subscription.mode === "observe"
                  ? "task:subscriptions.modeObserve"
                  : "task:subscriptions.modeWait",
              )}
            </Badge>
            <Badge variant="secondary">
              {t(`task:subscriptions.targetKinds.${subscription.target_kind}`, {
                defaultValue: subscription.target_kind,
              })}
            </Badge>
          </div>
          {contextLabel && (
            <p className="mt-1 break-words text-xs text-muted-foreground">{contextLabel}</p>
          )}
          {subscription.events.length > 0 && (
            <div className="mt-2 flex flex-wrap gap-1" data-testid="subscription-events">
              {subscription.events.map((event) => (
                <Badge key={event} variant="outline">
                  {eventLabel(event)}
                </Badge>
              ))}
            </div>
          )}
        </div>
        <SubscriptionRowActions
          subscription={subscription}
          targetLabel={targetLabel}
          onRemove={onRemove}
        />
      </div>
      <SubscriptionRowMetadata subscription={subscription} eventLabel={eventLabel} />
      <PendingWakeList subscriptionId={subscription.id} pendingWakes={pendingWakes} />
    </article>
  );
}

function SubscriptionRowActions({
  subscription,
  targetLabel,
  onRemove,
}: {
  subscription: AgentSubscription;
  targetLabel: string;
  onRemove?: (subscription: AgentSubscription) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      {subscription.target_url && (
        <a
          href={subscription.target_url}
          target="_blank"
          rel="noreferrer"
          className="inline-flex h-7 min-w-7 shrink-0 items-center justify-center gap-1 rounded px-2 text-xs text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring [@media(max-width:47.999rem)]:min-h-11 [@media(max-width:47.999rem)]:min-w-11 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11"
          aria-label={t("task:subscriptions.openTarget", { target: targetLabel })}
          data-testid={`subscription-target-link-${subscription.id}`}
        >
          <IconExternalLink size={14} aria-hidden="true" />
        </a>
      )}
      {onRemove && subscription.status === "active" && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-7 min-h-7 shrink-0 cursor-pointer px-2 [@media(max-width:47.999rem)]:h-11 [@media(max-width:47.999rem)]:min-h-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11"
          aria-label={t("task:subscriptions.remove", { target: targetLabel })}
          onClick={() => onRemove(subscription)}
          data-testid={`subscription-remove-${subscription.id}`}
        >
          <IconBellOff size={16} aria-hidden="true" />
          <span className="ml-1 hidden [@media(max-width:47.999rem)]:inline">
            {t("task:subscriptions.removeAction")}
          </span>
        </Button>
      )}
    </>
  );
}

function SubscriptionRowMetadata({
  subscription,
  eventLabel,
}: {
  subscription: AgentSubscription;
  eventLabel: EventLabel;
}) {
  const { t } = useTranslation();
  const lastWake = subscription.last_wake_at ? formatRelativeTime(subscription.last_wake_at) : null;
  const lastObserved = subscription.last_observed_at
    ? formatRelativeTime(subscription.last_observed_at)
    : null;
  const createdAt = formatRelativeTime(subscription.created_at);
  const endedAt = subscription.ended_at ? formatRelativeTime(subscription.ended_at) : null;

  return (
    <div className="mt-3 flex flex-wrap gap-x-3 gap-y-1 border-t pt-3 text-xs text-muted-foreground">
      {lastWake ? (
        <span data-testid={`subscription-last-wake-${subscription.id}`}>
          {t("task:subscriptions.lastWake", {
            event: subscription.last_event ? eventLabel(subscription.last_event) : "",
            time: lastWake,
          })}
        </span>
      ) : (
        <span>{t("task:subscriptions.noWake")}</span>
      )}
      {subscription.target_kind === "change_request" && lastObserved && (
        <span data-testid={`subscription-last-observed-${subscription.id}`}>
          {t("task:subscriptions.lastObserved", { time: lastObserved })}
        </span>
      )}
      {subscription.status === "active" && createdAt && (
        <span>{t("task:subscriptions.started", { time: createdAt })}</span>
      )}
      {subscription.status === "ended" && subscription.end_reason && (
        <span data-testid={`subscription-end-reason-${subscription.id}`}>
          {t("task:subscriptions.endedAt", {
            reason: t(`task:subscriptions.endReasons.${subscription.end_reason}`, {
              defaultValue: subscription.end_reason.replaceAll("_", " "),
            }),
            time: endedAt ?? "",
          })}
        </span>
      )}
    </div>
  );
}

function PendingWakeList({
  subscriptionId,
  pendingWakes,
}: {
  subscriptionId: string;
  pendingWakes: PendingWake[];
}) {
  const { t } = useTranslation();
  if (pendingWakes.length === 0) return null;

  const eventLabel = (event: string) =>
    t(`task:subscriptions.events.${event}`, { defaultValue: event.replaceAll("_", " ") });
  return (
    <div
      className="mt-2 space-y-1"
      role="status"
      data-testid={`subscription-pending-${subscriptionId}`}
    >
      {pendingWakes.map((wake) => (
        <p
          key={wake.event}
          className="break-words text-xs font-medium text-amber-700 dark:text-amber-400"
        >
          {wake.retry_attempt ? (
            <RetryWakeLabel wake={wake} />
          ) : (
            <>
              {t("task:subscriptions.pendingWake", { event: eventLabel(wake.event) })}
              {wake.detail
                ? ` ${t("task:subscriptions.pendingDetail", { detail: wake.detail })}`
                : ""}
            </>
          )}
        </p>
      ))}
    </div>
  );
}

function RetryWakeLabel({ wake }: { wake: PendingWake }) {
  const { t } = useTranslation();
  const next = wake.next_retry_at ? new Date(wake.next_retry_at) : null;
  const delayed =
    (wake.retry_attempt ?? 0) >= 5 ||
    (wake.first_retry_at && Date.now() - Date.parse(wake.first_retry_at) >= 300_000);
  return (
    <span className="inline-flex flex-wrap gap-x-2 gap-y-0.5">
      <span>
        {delayed
          ? t("task:subscriptions.deliveryDelayed")
          : t("task:subscriptions.retryingDelivery")}
      </span>
      {next && !Number.isNaN(next.valueOf()) && (
        <span className="font-normal text-muted-foreground">
          {t("task:subscriptions.nextRetry", {
            time: next.toLocaleTimeString(intlLocale(), {
              hour: "numeric",
              minute: "2-digit",
              second: "2-digit",
            }),
          })}
        </span>
      )}
    </span>
  );
}
