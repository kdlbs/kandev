import type { TokenUsageResponse, TokenUsageRow } from "@/lib/types/http";
import { usageAmount } from "@/lib/api/domains/token-usage-amounts";

export type TokenUsageLimitationKey =
  | "historyGap"
  | "mixedCoverage"
  | "undatedCoverage"
  | "multipleCurrencies"
  | "estimatedCost"
  | "partialCost"
  | "partialTokenAmounts";

export const TOKEN_USAGE_LIMITATION_TEXT: Record<
  TokenUsageLimitationKey,
  { title: string; body: string }
> = {
  historyGap: { title: "stats:historyGapTitle", body: "stats:historyGapBody" },
  mixedCoverage: {
    title: "stats:mixedCoverageTitle",
    body: "stats:undatedUsageBody",
  },
  undatedCoverage: {
    title: "stats:undatedCoverageTitle",
    body: "stats:undatedUsageBody",
  },
  multipleCurrencies: {
    title: "stats:multipleCurrenciesTitle",
    body: "stats:multipleCurrenciesBody",
  },
  estimatedCost: {
    title: "stats:estimatedCostTitle",
    body: "stats:estimatedCostBody",
  },
  partialCost: { title: "stats:partialCostTitle", body: "stats:partialAmountBody" },
  partialTokenAmounts: {
    title: "stats:partialTokensTitle",
    body: "stats:partialAmountBody",
  },
};

/** Undated usage comes first, since it makes the chart differ from the totals. */
export function mainTokenUsageLimitation(
  limitations: TokenUsageLimitationKey[],
): TokenUsageLimitationKey | undefined {
  return (
    limitations.find((key) => key === "mixedCoverage" || key === "undatedCoverage") ??
    limitations[0]
  );
}

export function tokenUsageLimitations(
  response: TokenUsageResponse,
  trendRows: TokenUsageRow[] = [],
): TokenUsageLimitationKey[] {
  const keys = [
    ...historyAndCurrencyLimitations(response),
    ...(hasEstimatedCost(response) ? ["estimatedCost" as const] : []),
    ...(hasLimitedCost(response) ? ["partialCost" as const] : []),
    ...(hasLimitedTokens(response, trendRows) ? ["partialTokenAmounts" as const] : []),
  ];
  return [...new Set(keys)];
}

function historyAndCurrencyLimitations(response: TokenUsageResponse): TokenUsageLimitationKey[] {
  const keys: TokenUsageLimitationKey[] = [];
  if (response.history_gap) keys.push("historyGap");
  if (response.dated_coverage && response.undated_coverage) {
    keys.push("mixedCoverage");
  } else if (response.undated_coverage) {
    keys.push("undatedCoverage");
  }
  if (response.totals.currency === "mixed") keys.push("multipleCurrencies");
  return keys;
}

function hasEstimatedCost(response: TokenUsageResponse): boolean {
  return [response.totals, ...response.rows].some(
    (row) => row.cost_basis === "estimated" || row.cost_basis === "mixed",
  );
}

function hasLimitedCost(response: TokenUsageResponse): boolean {
  const total = response.totals;
  if (total.currency !== "mixed" && usageAmount(total, "cost_subcents") === null) return true;
  return [total, ...response.rows].some(
    (row) => row.cost_coverage !== "complete" || row.cost_basis === "unknown",
  );
}

function hasLimitedTokens(response: TokenUsageResponse, trendRows: TokenUsageRow[]): boolean {
  const total = response.totals;
  if (
    usageAmount(total, "total_tokens") === null ||
    usageAmount(total, "input_tokens") === null ||
    usageAmount(total, "output_tokens") === null ||
    usageAmount(total, "cache_read_tokens") === null ||
    usageAmount(total, "cache_write_tokens") === null ||
    usageAmount(total, "reasoning_tokens") === null
  ) {
    return true;
  }
  return [...response.rows, ...trendRows].some(
    (row) =>
      usageAmount(row, "total_tokens") === null ||
      usageAmount(row, "output_tokens") === null ||
      usageAmount(row, "reasoning_tokens") === null ||
      row.coverage !== "complete",
  );
}
