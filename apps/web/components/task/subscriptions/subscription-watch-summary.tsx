"use client";

import { IconArrowUpRight, IconX } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { AgentSubscription } from "@/lib/api/domains/agent-subscriptions-api";
import type { useTaskSubscriptions } from "@/hooks/domains/task/use-task-subscriptions";
import { cn } from "@/lib/utils";
import { SubscriptionCompactRow } from "./subscription-compact-row";
import { SubscriptionsError, SubscriptionsLoading } from "./subscriptions-panel-primitives";

export function SubscriptionWatchSummary({
  rows,
  work,
  touch,
  onViewAll,
  onClose,
  onRemove,
}: {
  rows: AgentSubscription[];
  work: ReturnType<typeof useTaskSubscriptions>;
  touch: boolean;
  onViewAll: () => void;
  onClose: () => void;
  onRemove: (subscription: AgentSubscription) => void;
}) {
  const { t } = useTranslation();
  const actionClass = cn(
    "inline-flex shrink-0 cursor-pointer items-center justify-center gap-1 rounded px-1.5 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
    touch ? "min-h-11 min-w-11 px-2" : "h-6",
  );
  return (
    <section className="flex min-h-0 min-w-0 flex-1 flex-col text-xs text-muted-foreground">
      <div
        className={cn(
          "flex shrink-0 items-center gap-1 border-b border-border/60",
          touch ? "px-3 py-1" : "py-1.5 pr-1.5 pl-3",
        )}
      >
        <span className="min-w-0 flex-1 truncate font-medium text-foreground/80">
          {t("task:subscriptions.watchingCount", { count: rows.length })}
        </span>
        <button
          type="button"
          className={actionClass}
          onClick={onViewAll}
          data-testid="subscription-watch-view-all"
        >
          {t("task:subscriptions.viewAll")} <IconArrowUpRight aria-hidden size={14} />
        </button>
        {touch && (
          <button
            type="button"
            className={actionClass}
            onClick={onClose}
            aria-label={t("common:close")}
          >
            <IconX aria-hidden size={15} />
          </button>
        )}
      </div>
      <div
        className={cn(
          "min-h-0 overflow-y-auto overscroll-contain",
          touch ? "max-h-[min(16rem,45dvh)]" : "max-h-56",
        )}
      >
        {work.error && <SubscriptionsError onRetry={() => void work.retry()} />}
        {work.status === "loading" && !work.hasSnapshot && <SubscriptionsLoading />}
        {work.status === "loading" && work.hasSnapshot && (
          <p role="status" className="sr-only" data-testid="subscriptions-refreshing">
            {t("task:subscriptions.refreshing")}
          </p>
        )}
        {work.removeError && (
          <p role="alert" className="p-3 text-destructive" data-testid="subscriptions-remove-error">
            {t("task:subscriptions.removeError")}
          </p>
        )}
        {rows.map((row) => (
          <SubscriptionCompactRow
            key={row.id}
            subscription={row}
            touch={touch}
            onRemove={work.removingSubscriptionIds.has(row.id) ? undefined : onRemove}
            onNavigate={onClose}
          />
        ))}
        {rows.length === 0 && work.status === "ready" && (
          <p role="status" className="p-3">
            {t("task:subscriptions.emptySession")}
          </p>
        )}
      </div>
    </section>
  );
}
