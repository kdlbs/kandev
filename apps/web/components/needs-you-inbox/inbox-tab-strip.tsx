"use client";

import { formatAttentionCountLabel } from "@/lib/needs-you-inbox/attention-count";

import { useTranslation } from "react-i18next";
import { Tabs, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import type { ReactNode } from "react";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import type { InboxTab } from "@/lib/failed-inbox/inbox-tab";

function InboxTabButton({
  value,
  label,
  badge,
  badgeTestId,
  testId,
}: {
  value: InboxTab;
  label: string;
  badge: string | null;
  badgeTestId: string;
  testId?: string;
}) {
  return (
    <TabsTrigger
      value={value}
      data-testid={testId}
      className={controlSizingClassName(
        "standard",
        "flex-none cursor-pointer px-2.5 text-[13px] after:hidden hover:bg-muted/50 data-active:bg-muted dark:data-active:border-transparent dark:data-active:bg-muted max-md:px-2",
      )}
    >
      {label}
      {badge && (
        <span className="font-normal tabular-nums text-muted-foreground" data-testid={badgeTestId}>
          {badge}
        </span>
      )}
    </TabsTrigger>
  );
}

export function InboxTabStrip({
  selectedTab,
  onSelectTab,
  needsYouCount,
  needsYouHasMore,
  updatesCount,
  updatesHasMore = false,
  updatesStatus = "idle",
  snoozedCount,
  snoozedTruncated,
  historyCount,
  updatesActions,
  children,
}: {
  selectedTab: InboxTab;
  onSelectTab: (tab: InboxTab) => void;
  needsYouCount: number;
  needsYouHasMore: boolean;
  updatesCount?: number;
  updatesHasMore?: boolean;
  updatesStatus?: "idle" | "loading" | "ready" | "error";
  snoozedCount: number | undefined;
  snoozedTruncated: boolean;
  historyCount: number;
  updatesActions?: ReactNode;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const needsYouBadge = formatAttentionCountLabel(needsYouCount, needsYouHasMore);
  const updatesBadge =
    updatesStatus === "ready" ? formatAttentionCountLabel(updatesCount, updatesHasMore) : null;
  const snoozedBadge = formatAttentionCountLabel(snoozedCount, snoozedTruncated);
  const historyBadge = formatAttentionCountLabel(historyCount);

  return (
    <Tabs
      className="gap-3"
      value={selectedTab}
      onValueChange={(value) => onSelectTab(value as InboxTab)}
    >
      <div className="flex flex-wrap items-center gap-x-2">
        <TabsList className="h-auto! max-w-full min-w-0 flex-1 justify-start gap-1 overflow-x-auto bg-transparent p-0 max-md:gap-0">
          <InboxTabButton
            value="needs-you"
            label={t("needsYouInbox:tabLabel")}
            badge={needsYouBadge}
            badgeTestId="inbox-tab-needs-you-badge"
          />
          <InboxTabButton
            value="updates"
            label={t("needsYouInbox:updatesTab")}
            badge={updatesBadge}
            badgeTestId="inbox-tab-updates-badge"
            testId="inbox-tab-updates"
          />
          <InboxTabButton
            value="snoozed"
            label={t("needsYouInbox:snoozedTab")}
            badge={snoozedBadge}
            badgeTestId="inbox-tab-snoozed-badge"
            testId="inbox-tab-snoozed"
          />
          <InboxTabButton
            value="history"
            label={t("inboxHistory:tabLabel")}
            badge={historyBadge}
            badgeTestId="inbox-tab-history-badge"
            testId="inbox-tab-history"
          />
        </TabsList>
        {selectedTab === "updates" && updatesActions}
      </div>
      {children}
    </Tabs>
  );
}
