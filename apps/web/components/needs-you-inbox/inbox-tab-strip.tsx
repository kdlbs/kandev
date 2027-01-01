"use client";

import { formatAttentionCountLabel } from "@/lib/needs-you-inbox/attention-count";

import { useTranslation } from "react-i18next";
import { Tabs, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import type { ReactNode } from "react";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import type { InboxTab } from "@/lib/failed-inbox/inbox-tab";

// Absent for a not-yet-known or zero count; a truncated count carries a "+"
// suffix (AC-UI-INBOX-FAILED-001.16, .17) -- the same capped presentation the
// sidebar badge already uses.
function badgeText(count: number | undefined, truncated: boolean): string | null {
  if (typeof count !== "number" || count <= 0) return null;
  return truncated ? `${count}+` : `${count}`;
}

function snoozedBadgeText(
  count: number | undefined,
  truncated: boolean,
  incomplete: boolean,
): string | null {
  if (!incomplete) return badgeText(count, truncated);
  if (typeof count === "number" && count > 0) return `${count} !`;
  return "!";
}

function InboxTabButton({
  value,
  label,
  badge,
  badgeTestId,
  badgeAriaLabel,
  testId,
}: {
  value: InboxTab;
  label: string;
  badge: string | null;
  badgeTestId: string;
  badgeAriaLabel?: string;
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
        <span
          className="font-normal tabular-nums text-muted-foreground"
          data-testid={badgeTestId}
          aria-label={badgeAriaLabel}
        >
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
  needsYouIncomplete = false,
  updatesCount,
  updatesHasMore = false,
  updatesStatus = "idle",
  snoozedCount,
  snoozedTruncated,
  snoozedIncomplete = false,
  historyCount,
  updatesActions,
  children,
}: {
  selectedTab: InboxTab;
  onSelectTab: (tab: InboxTab) => void;
  needsYouCount: number;
  needsYouHasMore: boolean;
  needsYouIncomplete?: boolean;
  updatesCount?: number;
  updatesHasMore?: boolean;
  updatesStatus?: "idle" | "loading" | "ready" | "error";
  snoozedCount: number | undefined;
  snoozedTruncated: boolean;
  snoozedIncomplete?: boolean;
  historyCount: number;
  updatesActions?: ReactNode;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const needsYouBadge = formatAttentionCountLabel(
    needsYouCount,
    needsYouIncomplete,
    needsYouHasMore,
  );
  let updatesBadge: string | null = null;
  if (updatesStatus === "ready" && typeof updatesCount === "number" && updatesCount > 0) {
    updatesBadge = updatesHasMore ? `${updatesCount}+` : `${updatesCount}`;
  }
  const snoozedBadge = snoozedBadgeText(snoozedCount, snoozedTruncated, snoozedIncomplete);
  const historyBadge = badgeText(historyCount, false);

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
            badgeAriaLabel={
              needsYouIncomplete
                ? `${needsYouCount} ${t("needsYouInbox:pr.statusUnavailable")}`
                : undefined
            }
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
            badgeAriaLabel={snoozedIncomplete ? t("needsYouInbox:statusIncomplete") : undefined}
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
