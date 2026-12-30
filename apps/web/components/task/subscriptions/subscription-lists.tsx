"use client";

import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { PRTaskIcon } from "@/components/github/pr-task-icon";
import { MRStatusChip } from "@/components/gitlab/mr-status-chip";
import { useAppStore } from "@/components/state-provider";
import type {
  AgentSubscription,
  TaskPRAutomationSummary,
} from "@/lib/api/domains/agent-subscriptions-api";
import type { AppState } from "@/lib/state/store";
import { SubscriptionRow } from "./subscription-row";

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
}: {
  rows: AgentSubscription[];
  onRemove: (subscription: AgentSubscription) => void;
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

  return (
    <div className="space-y-4" data-testid="subscriptions-watching-list">
      {[...groups.entries()].map(([sessionId, subscriptions]) => (
        <section key={sessionId} className="space-y-2" data-testid="subscription-session-group">
          <div className="flex min-w-0 items-center justify-between gap-2">
            <h3 className="truncate text-sm font-medium">
              {sessionLabel(sessionId, sessions, profiles, t)}
            </h3>
            <Badge variant="secondary">{subscriptions.length}</Badge>
          </div>
          {subscriptions.map((subscription) => (
            <SubscriptionRow
              key={subscription.id}
              subscription={subscription}
              onRemove={onRemove}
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
}: {
  rows: AgentSubscription[];
  onRemove: (subscription: AgentSubscription) => void;
}) {
  const { t } = useTranslation();
  const sessions = useAppStore((state) => state.taskSessions.items);
  const profiles = useAppStore((state) => state.agentProfiles.items);
  const taskOverview = useAppStore((state) => state.taskOverview.byId);
  return (
    <div className="space-y-2" data-testid="subscriptions-watched-by-list">
      {rows.map((subscription) => {
        const subscriberTask =
          taskOverview[subscription.subscriber_task_id]?.title ||
          subscription.subscriber_task_id.slice(0, 8);
        const subscriberSession = sessionLabel(
          subscription.subscriber_session_id,
          sessions,
          profiles,
          t,
        );
        return (
          <SubscriptionRow
            key={subscription.id}
            subscription={subscription}
            contextLabel={t("task:subscriptions.watchedByContext", {
              task: subscriberTask,
              session: subscriberSession,
            })}
            onRemove={onRemove}
          />
        );
      })}
    </div>
  );
}

export function SubscriptionHistory({ rows }: { rows: AgentSubscription[] }) {
  return (
    <div className="space-y-2" data-testid="subscriptions-history-list">
      {rows.map((subscription) => (
        <SubscriptionRow key={subscription.id} subscription={subscription} />
      ))}
    </div>
  );
}

const SWITCH_TRANSLATIONS: Record<string, Record<string, string>> = {
  github: {
    auto_fix: "github:autoFix",
    auto_merge: "github:autoMerge",
    prompt_on_review_requested: "github:yourReviewIsRequested",
    prompt_on_merged: "github:prMerged",
    prompt_on_closed: "github:prClosedWithoutMerging",
  },
  gitlab: {
    auto_fix: "gitlab:mrAutoFixCiAndAddressComments",
    auto_merge: "gitlab:mrAutoMergeWhenReady",
    prompt_on_review_requested: "gitlab:mrAutomationReviewRequestedLabel",
    prompt_on_merged: "gitlab:mrAutomationMergedLabel",
    prompt_on_closed: "gitlab:mrAutomationClosedLabel",
  },
};

export function PRAutomationList({
  rows,
  taskId,
}: {
  rows: TaskPRAutomationSummary[];
  taskId: string;
}) {
  const { t } = useTranslation();
  if (rows.length === 0) return null;
  const hasGitHub = rows.some((row) => row.provider === "github");
  const hasGitLab = rows.some((row) => row.provider === "gitlab");
  return (
    <section
      className="space-y-2 border-t pt-3"
      data-testid="subscriptions-pr-automation"
      aria-labelledby="subscriptions-pr-automation-title"
    >
      <div className="flex items-center justify-between gap-2">
        <h3 id="subscriptions-pr-automation-title" className="text-sm font-medium">
          {t("task:subscriptions.prAutomation")}
        </h3>
        <div className="flex items-center gap-2">
          <span className="hidden text-xs text-muted-foreground [@media(min-width:48rem)]:inline">
            {t("task:subscriptions.openAutomationSwitches")}
          </span>
          {hasGitHub && <PRTaskIcon taskId={taskId} />}
          {hasGitLab && <MRStatusChip taskId={taskId} />}
        </div>
      </div>
      <div className="space-y-2">
        {rows.map((row) => (
          <article
            key={`${row.provider}:${row.number}`}
            className="flex min-w-0 flex-wrap items-start justify-between gap-2 rounded-md border p-2"
            data-testid={`subscription-pr-automation-${row.provider}-${row.number}`}
          >
            <a
              href={row.url}
              target="_blank"
              rel="noreferrer"
              className="min-w-0 break-words text-sm font-medium text-primary underline-offset-2 hover:underline"
            >
              {row.title || `${row.provider} #${row.number}`}
            </a>
            <div className="flex min-w-0 flex-wrap gap-1">
              {row.switches.map((item) => (
                <Badge key={item} variant="outline">
                  {t(SWITCH_TRANSLATIONS[row.provider]?.[item] ?? item.replaceAll("_", " "))}
                </Badge>
              ))}
            </div>
          </article>
        ))}
      </div>
    </section>
  );
}
