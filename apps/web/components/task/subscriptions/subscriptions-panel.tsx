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
  SubscriptionHistory,
  WatchedBySubscriptions,
  WatchingSubscriptions,
} from "./subscription-lists";
import { PRAutomationList } from "./subscription-pr-automation-list";

function SubscriptionPanelContent({
  taskId,
  touch = false,
  onTargetNavigate,
}: {
  taskId: string | null;
  touch?: boolean;
  onTargetNavigate?: () => void;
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
      <SubscriptionPanelTabs
        data={data}
        taskId={taskId}
        touch={touch}
        onRemove={requestRemove}
        onTargetNavigate={onTargetNavigate}
      />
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
  touch,
  onRemove,
  onTargetNavigate,
}: {
  data: TaskAgentSubscriptions;
  taskId: string | null;
  touch: boolean;
  onRemove: (subscription: AgentSubscription) => void;
  onTargetNavigate?: () => void;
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
      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain py-2">
        <TabsContent value="watching" className="m-0 space-y-4">
          {data.watching.length === 0 && (
            <SubscriptionEmpty message={t("task:subscriptions.emptyWatching")} />
          )}
          {data.watching.length > 0 && (
            <WatchingSubscriptions
              rows={data.watching}
              touch={touch}
              onRemove={onRemove}
              onNavigate={onTargetNavigate}
            />
          )}
          {taskId && <PRAutomationList rows={data.pr_automation} taskId={taskId} />}
        </TabsContent>
        <TabsContent value="watched-by" className="m-0">
          {data.watched_by.length === 0 ? (
            <SubscriptionEmpty message={t("task:subscriptions.emptyWatchedBy")} />
          ) : (
            <WatchedBySubscriptions
              rows={data.watched_by}
              touch={touch}
              onRemove={onRemove}
              onNavigate={onTargetNavigate}
            />
          )}
        </TabsContent>
        <TabsContent value="history" className="m-0">
          {data.history.length === 0 ? (
            <SubscriptionEmpty message={t("task:subscriptions.emptyHistory")} />
          ) : (
            <SubscriptionHistory rows={data.history} touch={touch} onNavigate={onTargetNavigate} />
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

export function SubscriptionsMobileContent({
  taskId,
  onTargetNavigate,
}: {
  taskId: string | null;
  onTargetNavigate: () => void;
}) {
  return <SubscriptionPanelContent taskId={taskId} touch onTargetNavigate={onTargetNavigate} />;
}
