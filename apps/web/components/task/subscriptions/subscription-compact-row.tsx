"use client";

import { useState } from "react";
import {
  IconBellOff,
  IconChevronDown,
  IconGitPullRequest,
  IconMessage,
  IconPlug,
  IconSquareCheck,
} from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { AgentSubscription } from "@/lib/api/domains/agent-subscriptions-api";
import { cn } from "@/lib/utils";
import Link from "@/components/routing/app-link";
import { subscriptionDisplayLink, subscriptionTargetTitle } from "./subscription-display";
import { SubscriptionRowDetails } from "./subscription-row-details";
import {
  SubscriptionCompactConditions,
  SubscriptionCompactState,
} from "./subscription-row-summary";

const TARGET_ICONS = {
  session: IconMessage,
  task: IconSquareCheck,
  change_request: IconGitPullRequest,
  plugin: IconPlug,
};

const FOCUS_RING =
  "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset";

export function SubscriptionCompactRow({
  subscription,
  touch,
  onRemove,
  expandable = false,
  displayTitle,
  linkDirection = "target",
  onNavigate,
}: {
  subscription: AgentSubscription;
  touch: boolean;
  onRemove?: (subscription: AgentSubscription) => void;
  expandable?: boolean;
  displayTitle?: string;
  linkDirection?: "target" | "subscriber";
  onNavigate?: () => void;
}) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const TargetIcon = TARGET_ICONS[subscription.target_kind] ?? IconPlug;
  const title = displayTitle || subscriptionTargetTitle(subscription);
  const targetLink = subscriptionDisplayLink(subscription, linkDirection);

  return (
    <article className="min-w-0" data-testid={`subscription-row-${subscription.id}`}>
      <div className={cn("flex min-w-0 items-center", touch ? "min-h-14 pr-1" : "pr-1.5")}>
        <div
          className={cn(
            "relative flex min-w-0 flex-1 items-center gap-2.5 rounded py-1.5 pl-3",
            touch ? "min-h-14 pr-1" : "pr-1.5",
            expandable && "hover:bg-muted/40",
          )}
        >
          <TargetIcon
            size={14}
            className="shrink-0 text-muted-foreground"
            aria-label={t(`task:subscriptions.targetKinds.${subscription.target_kind}`, {
              defaultValue: subscription.target_kind,
            })}
          />
          <div className="min-w-0 flex-1">
            <div className="flex min-w-0 items-baseline gap-2">
              <span className="min-w-0 flex-1 truncate text-[13px] font-medium text-foreground">
                <SubscriptionTitle
                  title={title}
                  link={targetLink}
                  subscriptionId={subscription.id}
                  linked={!expandable || !touch}
                  coversRow={!expandable}
                  onNavigate={onNavigate}
                />
              </span>
              <SubscriptionCompactState subscription={subscription} panel={expandable} />
            </div>
            <SubscriptionCompactConditions subscription={subscription} />
          </div>
          {expandable && (
            <>
              <IconChevronDown
                size={12}
                aria-hidden="true"
                className={cn(
                  "shrink-0 text-muted-foreground/70 transition-transform",
                  expanded && "rotate-180",
                )}
              />
              <button
                type="button"
                className={cn("absolute inset-0 cursor-pointer rounded", FOCUS_RING)}
                title={title}
                aria-label={t("task:subscriptions.details", { target: title })}
                aria-expanded={expanded}
                aria-controls={`subscription-details-${subscription.id}`}
                onClick={() => setExpanded((value) => !value)}
                data-testid={`subscription-details-toggle-${subscription.id}`}
              />
            </>
          )}
        </div>
        {onRemove && subscription.status === "active" && (
          <SubscriptionRemoveButton
            subscription={subscription}
            title={title}
            touch={touch}
            onRemove={onRemove}
          />
        )}
      </div>
      {expandable && (
        <SubscriptionRowDetails
          subscription={subscription}
          title={title}
          touch={touch}
          hidden={!expanded}
          linkDirection={linkDirection}
          onNavigate={onNavigate}
        />
      )}
    </article>
  );
}

function SubscriptionRemoveButton({
  subscription,
  title,
  touch,
  onRemove,
}: {
  subscription: AgentSubscription;
  title: string;
  touch: boolean;
  onRemove: (subscription: AgentSubscription) => void;
}) {
  const { t } = useTranslation();
  return (
    <button
      type="button"
      className={cn(
        "inline-flex shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground",
        FOCUS_RING,
        touch ? "size-11" : "size-7",
      )}
      aria-label={t("task:subscriptions.remove", { target: title })}
      onClick={() => onRemove(subscription)}
      data-testid={`subscription-remove-${subscription.id}`}
    >
      <IconBellOff size={14} aria-hidden="true" />
    </button>
  );
}

function SubscriptionTitle({
  title,
  link,
  subscriptionId,
  linked,
  coversRow,
  onNavigate,
}: {
  title: string;
  link: ReturnType<typeof subscriptionDisplayLink>;
  subscriptionId: string;
  linked: boolean;
  coversRow: boolean;
  onNavigate?: () => void;
}) {
  if (!linked || !link) return <span title={title}>{title}</span>;
  const className = cn(
    "rounded",
    FOCUS_RING,
    coversRow
      ? "after:absolute after:inset-0"
      : "relative z-10 underline decoration-muted-foreground/50 underline-offset-2 hover:decoration-foreground",
  );
  const testId = `subscription-target-link-${subscriptionId}`;
  if (link.external) {
    return (
      <a
        href={link.href}
        target="_blank"
        rel="noreferrer"
        className={className}
        title={title}
        data-testid={testId}
      >
        {title}
      </a>
    );
  }
  return (
    <Link
      href={link.href}
      onNavigated={onNavigate}
      className={className}
      title={title}
      data-testid={testId}
    >
      {title}
    </Link>
  );
}
