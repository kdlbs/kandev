"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { useAppStore } from "@/components/state-provider";
import type {
  AgentSubscription,
  TaskAgentSubscriptions,
} from "@/lib/api/domains/agent-subscriptions-api";
import { useTaskSubscriptions } from "@/hooks/domains/task/use-task-subscriptions";
import { PanelRoot } from "@/components/task/panel-primitives";
import {
  RemoveSubscriptionDialog,
  SubscriptionEmpty,
  SubscriptionsError,
  SubscriptionsLoading,
} from "./subscriptions-panel-primitives";
import {
  PRAutomationList,
  SubscriptionHistory,
  WatchedBySubscriptions,
  WatchingSubscriptions,
} from "./subscription-lists";

function SubscriptionPanelContent({
  taskId,
  showTitle = true,
}: {
  taskId: string | null;
  showTitle?: boolean;
}) {
  const { t } = useTranslation();
  const { data, status, retry, remove, removeError } = useTaskSubscriptions(taskId);
  const hasSnapshot = useAppStore((state) =>
    taskId ? Boolean(state.agentSubscriptions.byTaskId[taskId]) : false,
  );
  const [selectedSubscription, setSelectedSubscription] = useState<AgentSubscription | null>(null);
  const isInitialLoading = status === "loading" && !hasSnapshot;
  const isInitialError = status === "error" && !hasSnapshot;

  const requestRemove = (subscription: AgentSubscription) => {
    setSelectedSubscription(subscription);
  };
  const confirmRemove = () => {
    if (!selectedSubscription) return;
    void remove(selectedSubscription.id);
    setSelectedSubscription(null);
  };

  if (isInitialLoading) return <SubscriptionsLoading />;
  if (isInitialError) return <SubscriptionsError onRetry={() => void retry()} />;

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col" data-testid="subscriptions-panel-content">
      {showTitle && (
        <h2 className="shrink-0 px-3 pb-2 pt-3 text-sm font-semibold">
          {t("task:subscriptions.title")}
        </h2>
      )}
      {status === "loading" && hasSnapshot && (
        <p role="status" className="sr-only" data-testid="subscriptions-refreshing">
          {t("task:subscriptions.refreshing")}
        </p>
      )}
      {status === "error" && hasSnapshot && <SubscriptionsError onRetry={() => void retry()} />}
      {removeError && (
        <p
          role="alert"
          className="px-3 py-2 text-sm text-destructive"
          data-testid="subscriptions-remove-error"
        >
          {t("task:subscriptions.removeError")}
        </p>
      )}
      <SubscriptionPanelTabs data={data} taskId={taskId} onRemove={requestRemove} />
      <RemoveSubscriptionDialog
        subscription={selectedSubscription}
        onOpenChange={(open) => {
          if (!open) setSelectedSubscription(null);
        }}
        onConfirm={confirmRemove}
      />
    </div>
  );
}

function SubscriptionPanelTabs({
  data,
  taskId,
  onRemove,
}: {
  data: TaskAgentSubscriptions;
  taskId: string | null;
  onRemove: (subscription: AgentSubscription) => void;
}) {
  const { t } = useTranslation();
  return (
    <Tabs defaultValue="watching" className="flex min-h-0 flex-1 flex-col">
      <TabsList className="grid h-auto group-data-horizontal/tabs:h-auto w-full shrink-0 grid-cols-3 gap-1 rounded-none border-b bg-transparent p-1">
        <TabsTrigger
          value="watching"
          className="min-w-0 truncate px-2 text-xs [@media(max-width:47.999rem)]:min-h-11 [@media(pointer:coarse)]:min-h-11"
          data-testid="subscriptions-tab-watching"
        >
          {t("task:subscriptions.watchingCount", { count: data.watching.length })}
        </TabsTrigger>
        <TabsTrigger
          value="watched-by"
          className="min-w-0 truncate px-2 text-xs [@media(max-width:47.999rem)]:min-h-11 [@media(pointer:coarse)]:min-h-11"
          data-testid="subscriptions-tab-watched-by"
        >
          {t("task:subscriptions.watchedByCount", { count: data.watched_by.length })}
        </TabsTrigger>
        <TabsTrigger
          value="history"
          className="min-w-0 truncate px-2 text-xs [@media(max-width:47.999rem)]:min-h-11 [@media(pointer:coarse)]:min-h-11"
          data-testid="subscriptions-tab-history"
        >
          {t("task:subscriptions.history")}
        </TabsTrigger>
      </TabsList>
      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-3">
        <TabsContent value="watching" className="m-0 space-y-4">
          {data.watching.length === 0 && (
            <SubscriptionEmpty message={t("task:subscriptions.emptyWatching")} />
          )}
          {data.watching.length > 0 && (
            <WatchingSubscriptions rows={data.watching} onRemove={onRemove} />
          )}
          {taskId && <PRAutomationList rows={data.pr_automation} taskId={taskId} />}
        </TabsContent>
        <TabsContent value="watched-by" className="m-0">
          {data.watched_by.length === 0 ? (
            <SubscriptionEmpty message={t("task:subscriptions.emptyWatchedBy")} />
          ) : (
            <WatchedBySubscriptions rows={data.watched_by} onRemove={onRemove} />
          )}
        </TabsContent>
        <TabsContent value="history" className="m-0">
          {data.history.length === 0 ? (
            <SubscriptionEmpty message={t("task:subscriptions.emptyHistory")} />
          ) : (
            <SubscriptionHistory rows={data.history} />
          )}
        </TabsContent>
      </div>
    </Tabs>
  );
}

export function SubscriptionsPanel({ taskId }: { taskId: string | null }) {
  return (
    <PanelRoot data-testid="subscriptions-panel">
      <SubscriptionPanelContent taskId={taskId} />
    </PanelRoot>
  );
}

export function SubscriptionsMobileContent({ taskId }: { taskId: string | null }) {
  return <SubscriptionPanelContent taskId={taskId} showTitle={false} />;
}
