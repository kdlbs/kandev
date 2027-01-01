"use client";

import { useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconChartBar, IconChevronDown, IconChevronUp } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useConversationUsage } from "@/hooks/domains/session/use-conversation-usage";
import { useWorkflowUsage } from "@/hooks/domains/session/use-workflow-usage";
import { UsageTabs } from "@/components/task/usage/usage-tabs";
import {
  ConversationTokenMix,
  ConversationTurnChart,
  ConversationUsageTiles,
} from "@/components/task/usage/conversation-usage-charts";
import {
  UsageTurnDetails,
  UsageUnavailable,
  type ConversationUsage,
} from "@/components/task/usage/conversation-usage-details";
import { UsageColorDot } from "@/components/task/usage/workflow-usage-steps";
import { USAGE_LINK_CLASS } from "@/components/task/usage/workflow-usage-summary";
import type { UsageTurn } from "@/lib/types/conversation-usage";
import {
  formatUsageAmount,
  formatUsageCost,
  sessionUsageCost,
  usageDetailForTurn,
} from "@/lib/utils/conversation-usage";

type ConversationUsageDisplayProps = {
  taskId?: string | null;
  sessionId: string | null;
  detailActive?: boolean;
  /** Show subscription cost guidance for the Antigravity personal path. */
  subscriptionBilling?: boolean;
};

function UsageLoadStatus({ usage }: { usage: ConversationUsage }) {
  const { t } = useTranslation();
  const detailFailed = usage.detail?.error ?? false;
  const retry = () => {
    if (usage.error) void usage.refresh();
    if (detailFailed && usage.latestTurn) void usage.loadTurnDetail(usage.latestTurn.turn_id);
  };
  return (
    <>
      {usage.loading && !usage.totals && (
        <p role="status" className="text-sm text-muted-foreground">
          {t("task:conversationUsage.pending")}
        </p>
      )}
      {(usage.error || detailFailed) && (
        <div role="alert" className="flex items-center justify-between gap-3">
          <p className="text-sm text-destructive">{t("task:conversationUsage.loadFailed")}</p>
          <Button type="button" variant="outline" size="sm" className="min-h-11" onClick={retry}>
            {t("task:conversationUsage.retry")}
          </Button>
        </div>
      )}
    </>
  );
}

/** The last turn on one line. Nothing recorded reads as unavailable, never as zero. */
function UsageTurnSummary({ turn }: { turn: UsageTurn | null }) {
  const { t } = useTranslation();
  const recorded = turn !== null && turn.total.event_count !== 0;
  const cost = formatUsageCost(turn?.total.cost_subcents);
  return (
    <section data-testid="usage-turn-summary">
      <div className="flex items-center gap-2 text-xs">
        <UsageColorDot className="bg-primary" />
        <h3 className="min-w-0 flex-1 truncate">{t("task:conversationUsage.lastTurn")}</h3>
        {recorded ? (
          <>
            <span className="font-semibold tabular-nums">
              {t("task:conversationUsage.tokenAmount", {
                tokens: formatUsageAmount(turn.total.total_tokens),
              })}
            </span>
            <span className={cost ? "font-semibold tabular-nums" : "text-muted-foreground"}>
              {cost ?? t("task:conversationUsage.costUnavailable")}
            </span>
          </>
        ) : (
          <UsageUnavailable />
        )}
      </div>
      {turn && turn.completeness !== "exact" && (
        <p className="pl-4.5 text-xs text-muted-foreground">
          {t(
            turn.completeness === "estimated"
              ? "task:conversationUsage.estimated"
              : "task:conversationUsage.partial",
          )}
        </p>
      )}
    </section>
  );
}

function UsageSessionTotals({ usage }: { usage: ConversationUsage }) {
  const { t } = useTranslation();
  const { totals } = usage;
  const incomplete = totals?.coverage_complete === false;
  const recorded = totals && !(totals.event_count === 0 && (incomplete || totals.display));
  return (
    <>
      {recorded ? (
        <>
          <ConversationUsageTiles
            totals={totals}
            estimated={
              totals.display?.source === "selected"
                ? totals.estimated_event_count > 0
                : hasListPrice(usage)
            }
          />
          <ConversationTokenMix totals={totals} />
        </>
      ) : (
        <UsageUnavailable />
      )}
      {incomplete && (
        <p className="text-xs text-muted-foreground">
          {t("task:conversationUsage.coverageIncomplete")}
        </p>
      )}
    </>
  );
}

function hasListPrice(usage: ConversationUsage) {
  const turns = usage.turns ?? [];
  const known = turns.length > 0 || !usage.latestTurn ? turns : [usage.latestTurn];
  return known.some((turn) => turn.cost_sources.includes("models_dev_list"));
}

function SubscriptionCostDisclosure() {
  const { t } = useTranslation();
  return (
    <section className="space-y-1 border-t pt-3" data-testid="usage-subscription-cost-disclosure">
      <p className="text-xs text-muted-foreground">
        {t("task:conversationUsage.subscriptionEstimateNotice")}
      </p>
      <p className="text-xs text-muted-foreground">
        {t("task:conversationUsage.subscriptionNativeUsageNotice", { command: "/usage" })}
      </p>
    </section>
  );
}

/** Keeps the full record of the last turn one step away. */
function LastTurnDisclosure({ usage, turn }: { usage: ConversationUsage; turn: UsageTurn }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const Chevron = open ? IconChevronUp : IconChevronDown;
  return (
    <>
      <div className="flex items-center justify-between gap-3 border-t pt-2 text-xs">
        <span className="text-muted-foreground">
          {hasListPrice(usage) && t("task:workflowUsage.listPriceNote")}
        </span>
        <button
          type="button"
          className={USAGE_LINK_CLASS}
          aria-expanded={open}
          onClick={() => setOpen((current) => !current)}
        >
          {t("task:conversationUsage.lastTurnDetails")}
          <Chevron className="size-3.5" aria-hidden="true" />
        </button>
      </div>
      {open && <UsageTurnDetails usage={usage} turn={turn} />}
    </>
  );
}

function ConversationDisclosure({
  usage,
  subscriptionBilling,
}: {
  usage: ConversationUsage;
  subscriptionBilling: boolean;
}) {
  const detail = usageDetailForTurn(usage.latestTurn, usage.detail);
  const currentUsage = detail ? usage : { ...usage, detail: null };
  const turn = detail?.turn ?? usage.latestTurn;
  return (
    <div className="space-y-3" data-testid="conversation-usage-content">
      <UsageLoadStatus usage={currentUsage} />
      {(turn || usage.totals || (!usage.loading && !usage.error)) && (
        <>
          <UsageSessionTotals usage={currentUsage} />
          <ConversationTurnChart turns={usage.turns ?? []} />
          <UsageTurnSummary turn={turn ?? null} />
        </>
      )}
      {turn && <LastTurnDisclosure usage={currentUsage} turn={turn} />}
      {subscriptionBilling && <SubscriptionCostDisclosure />}
    </div>
  );
}

function UsageDesktopPopover({
  open,
  onOpenChange,
  trigger,
  taskId,
  usage,
  subscriptionBilling,
}: {
  taskId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  trigger: ReactNode;
  usage: ConversationUsage;
  subscriptionBilling: boolean;
}) {
  const { t } = useTranslation();
  return (
    <Tooltip open={open ? false : undefined}>
      <Popover open={open} onOpenChange={onOpenChange}>
        <TooltipTrigger asChild>
          <PopoverTrigger asChild>{trigger}</PopoverTrigger>
        </TooltipTrigger>
        <TooltipContent side="top">
          <p>{t("task:conversationUsage.title")}</p>
          {usage.totals && (
            <p className="text-muted-foreground">
              {t("task:conversationUsage.tokenAmount", {
                tokens: formatUsageAmount(usage.totals.tokens_total),
              })}
              {usage.turns?.length
                ? `, ${t("task:conversationUsage.recentTurns", { count: usage.turns.length })}`
                : ""}
            </p>
          )}
        </TooltipContent>
        <PopoverContent
          align="end"
          side="top"
          className="max-h-[min(75dvh,34rem)] w-[min(24rem,calc(100vw-2rem))] overflow-y-auto px-3 pt-0 pb-3"
          aria-label={t("task:conversationUsage.title")}
          data-testid="conversation-usage-popover"
        >
          <UsageTabs taskId={taskId} close={() => onOpenChange(false)}>
            <ConversationDisclosure usage={usage} subscriptionBilling={subscriptionBilling} />
          </UsageTabs>
        </PopoverContent>
      </Popover>
    </Tooltip>
  );
}

export function hasConversationUsage(usage: ConversationUsage) {
  return (
    (usage.totals?.event_count ?? 0) > 0 ||
    usage.totals?.coverage_complete === false ||
    usage.loading ||
    usage.error
  );
}

export function ConversationUsageDrawer({
  taskId,
  open,
  setOpen,
  usage,
  subscriptionBilling,
  closeFocus,
}: {
  taskId: string;
  open: boolean;
  setOpen: (open: boolean) => void;
  usage: ConversationUsage;
  subscriptionBilling: boolean;
  closeFocus: (event: Event) => void;
}) {
  const { t } = useTranslation();
  return (
    <MobilePickerSheet
      open={open}
      onOpenChange={setOpen}
      title={t("task:conversationUsage.title")}
      contentTestId="conversation-usage-drawer"
      onCloseAutoFocus={closeFocus}
      titleHidden
    >
      <UsageTabs taskId={taskId} close={() => setOpen(false)} touch>
        <ConversationDisclosure usage={usage} subscriptionBilling={subscriptionBilling} />
      </UsageTabs>
    </MobilePickerSheet>
  );
}

/** Session usage, or else any recorded step visit of the task. */
function useHasUsageToShow(
  taskId: string | null | undefined,
  usage: ConversationUsage,
  detailActive: boolean,
) {
  const hasSessionUsage = hasConversationUsage(usage);
  const needsVisits = detailActive && !hasSessionUsage;
  const workflow = useWorkflowUsage(needsVisits ? (taskId ?? null) : null, false);
  return hasSessionUsage || (workflow.data?.visit_count ?? 0) > 0;
}

export function ConversationUsageDisplay({
  taskId,
  sessionId,
  detailActive = true,
  subscriptionBilling = false,
}: ConversationUsageDisplayProps) {
  const { t } = useTranslation();
  const label = t("task:conversationUsage.open");
  const [open, setOpen] = useState(false);
  const { isMobile } = useResponsiveBreakpoint();
  const touchDrawer = useTouchDrawer();
  const touch = isMobile || touchDrawer;
  const triggerRef = useRef<HTMLButtonElement>(null);
  const usage = useConversationUsage(taskId ?? null, sessionId, detailActive, open);
  const showUsage = useHasUsageToShow(taskId, usage, detailActive);
  if (!taskId || !sessionId || !showUsage) return null;

  const openDisclosure = () => {
    setOpen(true);
    void usage.refresh();
    if (usage.latestTurn) void usage.loadTurnDetail(usage.latestTurn.turn_id);
  };
  const closeFocus = (event: Event) => {
    event.preventDefault();
    queueMicrotask(() => triggerRef.current?.focus());
  };
  const trigger = (
    <Button
      ref={triggerRef}
      type="button"
      variant="ghost"
      className={
        touch
          ? "h-11 w-11 p-0 cursor-pointer text-muted-foreground hover:bg-muted/70 hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring"
          : "h-6 gap-1 px-1.5 cursor-pointer text-xs text-muted-foreground hover:bg-muted/70 hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring"
      }
      aria-label={label}
      data-testid="conversation-usage-trigger"
      onClick={openDisclosure}
    >
      <IconChartBar className="h-4 w-4" aria-hidden="true" />
      {!touch && usage.totals && (
        <span className="tabular-nums">{sessionUsageCost(usage.totals)}</span>
      )}
    </Button>
  );

  if (touch) {
    return (
      <>
        {trigger}
        <ConversationUsageDrawer
          taskId={taskId}
          open={open}
          setOpen={setOpen}
          usage={usage}
          subscriptionBilling={subscriptionBilling}
          closeFocus={closeFocus}
        />
      </>
    );
  }

  return (
    <UsageDesktopPopover
      taskId={taskId}
      open={open}
      onOpenChange={setOpen}
      trigger={trigger}
      usage={usage}
      subscriptionBilling={subscriptionBilling}
    />
  );
}
