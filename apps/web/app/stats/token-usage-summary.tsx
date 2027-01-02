"use client";

import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { TokenUsageMetrics } from "@/lib/types/http";
import { usageAmount } from "@/lib/api/domains/token-usage-amounts";
import { formatDateTime, formatTime } from "@/lib/i18n/formats";
import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";
import { StatValue } from "./stat-value";
import {
  formatMoneySubcents,
  formatStatPeriod,
  formatUsageCount,
  formatUsageShare,
} from "./stats-format";
import { StatsTotal, StatsTotals } from "./stats-section";
import {
  mainTokenUsageLimitation,
  TOKEN_USAGE_LIMITATION_TEXT,
  type TokenUsageLimitationKey,
} from "./token-usage-limitations";
import type { UsageTranslate } from "./token-usage-metadata";
import { cacheReadShare, type BusiestUsageDay } from "./token-usage-series";

export function TokenUsageSummary({
  metrics,
  busiestDay,
}: {
  metrics: TokenUsageMetrics;
  busiestDay: BusiestUsageDay | null;
}) {
  const { t } = useTranslation();
  const cacheRead = usageAmount(metrics, "cache_read_tokens");
  return (
    <StatsTotals
      className="md:grid-cols-4"
      label={t("stats:tokenUsage")}
      testId="token-usage-summary"
    >
      <StatsTotal label={t("stats:cost")} detail={costDetail(metrics, t)}>
        <StatValue
          value={formatMoneySubcents(usageAmount(metrics, "cost_subcents") ?? "", metrics.currency)}
        />
      </StatsTotal>
      <StatsTotal label={t("stats:totalTokens")} detail={inputOutputDetail(metrics, t)}>
        <StatValue value={formatUsageCount(usageAmount(metrics, "total_tokens"))} />
      </StatsTotal>
      <StatsTotal
        label={t("stats:readFromCache")}
        detail={
          cacheRead !== null &&
          t("stats:tokensAmount", { amount: formatUsageCount(cacheRead).short })
        }
      >
        {formatUsageShare(cacheReadShare(metrics))}
      </StatsTotal>
      <BusiestDay day={busiestDay} />
    </StatsTotals>
  );
}

function BusiestDay({ day }: { day: BusiestUsageDay | null }) {
  const { t } = useTranslation();
  const detail = day && [
    formatStatPeriod(day.period),
    ...(day.incomplete ? [t("stats:incomplete")] : []),
  ];
  const value =
    day?.metric === "cost"
      ? formatMoneySubcents(day.amount ?? "", day.currency ?? "")
      : formatUsageCount(day?.amount ?? null);
  return (
    <StatsTotal label={t("stats:busiestDay")} detail={detail?.join(" · ")}>
      <StatValue value={value} />
      {day?.metric === "tokens" && (
        <span className="text-xs font-normal text-muted-foreground"> {t("stats:tokensUnit")}</span>
      )}
    </StatsTotal>
  );
}

function costDetail(metrics: TokenUsageMetrics, t: UsageTranslate): string {
  const basis: Record<string, string> = {
    reported: t("stats:costDetailReported"),
    estimated: t("stats:costDetailEstimated"),
    mixed: t("stats:costDetailMixed"),
  };
  return [basis[metrics.cost_basis], metrics.cost_coverage !== "complete" && t("stats:incomplete")]
    .filter(Boolean)
    .join(" · ");
}

function inputOutputDetail(metrics: TokenUsageMetrics, t: UsageTranslate): string {
  const input = usageAmount(metrics, "input_tokens");
  const output = usageAmount(metrics, "output_tokens");
  return [
    input === null
      ? t("stats:inputIncomplete")
      : t("stats:inputAmount", { amount: formatUsageCount(input).short }),
    output === null
      ? t("stats:outputIncomplete")
      : t("stats:outputAmount", { amount: formatUsageCount(output).short }),
  ].join(" · ");
}

export function TokenUsagePartialData({
  limitations,
  lastUpdated,
  onOpenDetails,
}: {
  limitations: TokenUsageLimitationKey[];
  lastUpdated?: string | null;
  onOpenDetails?: (trigger: HTMLButtonElement) => void;
}) {
  const { t } = useTranslation();
  const main = mainTokenUsageLimitation(limitations);
  const updated = updatedAt(lastUpdated);
  if (!main && !updated) return null;
  return (
    <div className="flex min-w-0 items-center gap-3 text-xs text-muted-foreground">
      {main && (
        <>
          <button
            type="button"
            className="phone-hit-area relative inline-flex h-7 shrink-0 cursor-pointer items-center gap-1.5 rounded-md bg-amber-500/15 px-2.5 font-medium text-amber-700 outline-none hover:bg-amber-500/25 focus-visible:ring-2 focus-visible:ring-ring dark:text-amber-400 max-md:h-8 pointer-coarse:after:absolute pointer-coarse:after:-inset-y-2 pointer-coarse:after:inset-x-0 pointer-coarse:after:content-['']"
            data-testid="token-usage-partial-data"
            onClick={(event) => onOpenDetails?.(event.currentTarget)}
          >
            <IconAlertTriangle className="size-3.5 shrink-0" aria-hidden="true" />
            {t("stats:partialData")}
          </button>
          <span className="min-w-0 truncate max-md:hidden">
            {t(TOKEN_USAGE_LIMITATION_TEXT[main].title)}.{" "}
            {t(TOKEN_USAGE_LIMITATION_TEXT[main].body)}
          </span>
        </>
      )}
      {updated && (
        <span className="ml-auto shrink-0">{t("stats:updatedAt", { time: updated })}</span>
      )}
    </div>
  );
}

function updatedAt(value: string | null | undefined): string | null {
  if (!value || parseTurnTimestamp(value) === null) return null;
  const sameDay = new Date(value).toDateString() === new Date().toDateString();
  return sameDay ? formatTime(value) : formatDateTime(value);
}
