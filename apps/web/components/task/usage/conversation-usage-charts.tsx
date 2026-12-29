"use client";

import { useTranslation } from "react-i18next";
import { formatNumber } from "@/lib/i18n/formats";
import type { SessionUsageTotals, UsageTurn } from "@/lib/types/conversation-usage";
import {
  cacheReadShare,
  formatUsageAmount,
  formatUsageCost,
  sessionUsageCost,
} from "@/lib/utils/conversation-usage";
import { formatShare } from "@/lib/utils/workflow-usage";
import { UsageFactTiles } from "./usage-metric-tiles";
import { usageColor } from "./usage-colors";
import { UsageColumns, UsageSplitBar, type UsageMark } from "./workflow-usage-bar";
import { UsageSectionHeading } from "./workflow-usage-split";
import { UsageColorDot } from "./workflow-usage-steps";

export function ConversationUsageTiles({
  totals,
  estimated,
}: {
  totals: SessionUsageTotals;
  estimated: boolean;
}) {
  const { t } = useTranslation();
  const missing = t("task:conversationUsage.notAvailable");
  const tokensKnown = totals.display?.tokens_known !== false;
  const cached = tokensKnown ? cacheReadShare(totals) : null;
  return (
    <UsageFactTiles
      tiles={[
        [
          t(
            estimated
              ? "task:conversationUsage.estimatedCost"
              : "task:conversationUsage.recordedCost",
          ),
          sessionUsageCost(totals) ?? missing,
        ],
        [
          t("task:workflowUsage.tokens"),
          tokensKnown ? formatUsageAmount(totals.tokens_total) : missing,
        ],
        [
          t("task:conversationUsage.fromCache"),
          cached === null
            ? missing
            : formatNumber(cached, { style: "percent", maximumFractionDigits: 0 }),
        ],
      ]}
    />
  );
}

/** Token categories that add up to the session total. */
export function ConversationTokenMix({ totals }: { totals: SessionUsageTotals }) {
  const { t } = useTranslation();
  const categories: [string, number | undefined][] = [
    [t("task:conversationUsage.cachedRead"), totals.tokens_cached_read],
    [t("task:conversationUsage.input"), totals.tokens_in],
    [t("task:conversationUsage.cachedWrite"), totals.tokens_cached_write],
    [t("task:conversationUsage.output"), totals.tokens_out],
    [t("task:conversationUsage.reasoningTokens"), totals.tokens_thought],
  ];
  const marks = categories
    .map(([name, tokens], index): UsageMark => {
      const value = tokens ?? 0;
      const share = totals.tokens_total > 0 ? value / totals.tokens_total : 0;
      return {
        key: name,
        name,
        text: `${formatUsageAmount(value)}, ${formatShare(share)}`,
        value,
        className: usageColor(index),
      };
    })
    .filter((mark) => mark.value > 0);
  if (marks.length === 0) return null;
  const title = t("task:conversationUsage.tokenMix");
  return (
    <section className="space-y-1.5" data-testid="usage-token-mix">
      <UsageSectionHeading title={title} note={t("task:conversationUsage.direct")} />
      <UsageSplitBar label={title} marks={marks} />
      <dl className="grid grid-cols-2 gap-x-5 text-xs">
        {marks.map((mark) => (
          <div key={mark.key} className="flex min-h-6 items-center gap-2">
            <UsageColorDot className={mark.className} />
            <dt className="min-w-0 flex-1 truncate">{mark.name}</dt>
            <dd className="font-semibold tabular-nums">{formatUsageAmount(mark.value)}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

/** Tokens of the recent turns, oldest first, with the last one marked. */
export function ConversationTurnChart({ turns }: { turns: UsageTurn[] }) {
  const { t } = useTranslation();
  if (turns.length < 2) return null;
  const title = t("task:conversationUsage.tokensPerTurn");
  const marks = turns
    .map((turn, age): UsageMark => {
      const recorded = turn.total.event_count !== 0;
      const cost = formatUsageCost(turn.total.cost_subcents);
      return {
        key: turn.turn_id,
        name:
          age === 0
            ? t("task:conversationUsage.lastTurn")
            : t("task:conversationUsage.turnsEarlier", { count: age }),
        text: recorded
          ? t("task:conversationUsage.tokenAmount", {
              tokens: formatUsageAmount(turn.total.total_tokens),
            })
          : t("task:conversationUsage.notAvailable"),
        note: cost ?? undefined,
        value: recorded ? turn.total.total_tokens : 0,
        className: age === 0 ? "bg-primary" : "bg-primary/50",
      };
    })
    .reverse();
  return (
    <section className="space-y-1.5" data-testid="usage-turn-chart">
      <UsageSectionHeading
        title={title}
        note={t("task:conversationUsage.recentTurns", { count: turns.length })}
      />
      <UsageColumns label={title} marks={marks} />
    </section>
  );
}
