"use client";

import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import type { AgentSubscription } from "@/lib/api/domains/agent-subscriptions-api";
import type { AppState } from "@/lib/state/store";
import { subscriptionWatcherTitle } from "./subscription-display";
import { SubscriptionCompactRow } from "./subscription-compact-row";

function sessionLabel(
  sessionId: string,
  sessions: AppState["taskSessions"]["items"],
  profiles: AppState["agentProfiles"]["items"],
  t: ReturnType<typeof useTranslation>["t"],
) {
  const session = sessions[sessionId];
  if (session?.name) return session.name;
  const profile = profiles.find((item) => item.id === session?.agent_profile_id);
  return (
    profile?.label || t("task:subscriptions.sessionFallback", { sessionId: sessionId.slice(0, 8) })
  );
}

export function WatchingSubscriptions({
  rows,
  onRemove,
  touch,
  onNavigate,
}: {
  rows: AgentSubscription[];
  onRemove: (subscription: AgentSubscription) => void;
  touch: boolean;
  onNavigate?: () => void;
}) {
  const { t } = useTranslation();
  const sessions = useAppStore((state) => state.taskSessions.items);
  const profiles = useAppStore((state) => state.agentProfiles.items);
  const groups = new Map<string, AgentSubscription[]>();
  for (const row of rows) {
    const group = groups.get(row.subscriber_session_id) ?? [];
    group.push(row);
    groups.set(row.subscriber_session_id, group);
  }
  const showSessionHeadings = groups.size > 1;

  return (
    <div className="space-y-4" data-testid="subscriptions-watching-list">
      {[...groups.entries()].map(([sessionId, subscriptions]) => (
        <section key={sessionId} data-testid="subscription-session-group">
          {showSessionHeadings && (
            <h3
              className="truncate px-3 pb-1 text-xs font-medium text-muted-foreground"
              data-testid="subscription-session-heading"
            >
              {subscriptions[0].subscriber_session_name ||
                sessionLabel(sessionId, sessions, profiles, t)}
            </h3>
          )}
          {subscriptions.map((subscription) => (
            <SubscriptionCompactRow
              key={subscription.id}
              subscription={subscription}
              touch={touch}
              expandable
              onRemove={onRemove}
              onNavigate={onNavigate}
            />
          ))}
        </section>
      ))}
    </div>
  );
}

export function WatchedBySubscriptions({
  rows,
  onRemove,
  touch,
  onNavigate,
}: {
  rows: AgentSubscription[];
  onRemove: (subscription: AgentSubscription) => void;
  touch: boolean;
  onNavigate?: () => void;
}) {
  const { t } = useTranslation();
  const sessions = useAppStore((state) => state.taskSessions.items);
  const profiles = useAppStore((state) => state.agentProfiles.items);
  const taskOverview = useAppStore((state) => state.taskOverview.byId);
  return (
    <div data-testid="subscriptions-watched-by-list">
      {rows.map((subscription) => {
        const subscriberTask =
          subscription.subscriber_task_title ||
          taskOverview[subscription.subscriber_task_id]?.title ||
          subscription.subscriber_task_id.slice(0, 8);
        const subscriberSession = sessionLabel(
          subscription.subscriber_session_id,
          sessions,
          profiles,
          t,
        );
        return (
          <SubscriptionCompactRow
            key={subscription.id}
            subscription={subscription}
            displayTitle={subscriptionWatcherTitle(subscription, subscriberTask, subscriberSession)}
            touch={touch}
            expandable
            linkDirection="subscriber"
            onRemove={onRemove}
            onNavigate={onNavigate}
          />
        );
      })}
    </div>
  );
}

export function SubscriptionHistory({
  rows,
  touch,
  onNavigate,
}: {
  rows: AgentSubscription[];
  touch: boolean;
  onNavigate?: () => void;
}) {
  return (
    <div data-testid="subscriptions-history-list">
      {rows.map((subscription) => (
        <SubscriptionCompactRow
          key={subscription.id}
          subscription={subscription}
          touch={touch}
          onNavigate={onNavigate}
        />
      ))}
    </div>
  );
}
