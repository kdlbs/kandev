import type { TokenUsageResponse, TokenUsageRow } from "@/lib/types/http";
import { usageAmount } from "@/lib/api/domains/token-usage-amounts";

export type TokenUsageLimitationKey =
  | "stats:historyGapNotice"
  | "stats:mixedCoverageNotice"
  | "stats:undatedCoverageNotice"
  | "stats:multipleCurrenciesNotice"
  | "stats:partialCostNotice"
  | "stats:partialTokenAmountsNotice";

export function tokenUsageLimitations(
  response: TokenUsageResponse,
  trendRows: TokenUsageRow[] = [],
): TokenUsageLimitationKey[] {
  const keys = [
    ...historyAndCurrencyLimitations(response),
    ...(hasLimitedCost(response) ? ["stats:partialCostNotice" as const] : []),
    ...(hasLimitedTokens(response, trendRows) ? ["stats:partialTokenAmountsNotice" as const] : []),
  ];
  return [...new Set(keys)];
}

function historyAndCurrencyLimitations(response: TokenUsageResponse): TokenUsageLimitationKey[] {
  const keys: TokenUsageLimitationKey[] = [];
  if (response.history_gap) keys.push("stats:historyGapNotice");
  if (response.dated_coverage && response.undated_coverage) {
    keys.push("stats:mixedCoverageNotice");
  } else if (response.undated_coverage) {
    keys.push("stats:undatedCoverageNotice");
  }
  if (response.totals.currency === "mixed") keys.push("stats:multipleCurrenciesNotice");
  return keys;
}

function hasLimitedCost(response: TokenUsageResponse): boolean {
  const total = response.totals;
  if (
    total.cost_basis === "unknown" ||
    total.cost_basis === "mixed" ||
    total.cost_basis === "estimated" ||
    total.cost_coverage !== "complete"
  ) {
    return true;
  }
  if (total.currency !== "mixed" && usageAmount(total, "cost_subcents") === null) return true;
  return response.rows.some(
    (row) => row.cost_coverage !== "complete" || row.cost_basis !== "reported",
  );
}

function hasLimitedTokens(response: TokenUsageResponse, trendRows: TokenUsageRow[]): boolean {
  const total = response.totals;
  if (
    usageAmount(total, "total_tokens") === null ||
    usageAmount(total, "input_tokens") === null ||
    usageAmount(total, "cache_read_tokens") === null ||
    usageAmount(total, "cache_write_tokens") === null
  ) {
    return true;
  }
  return [...response.rows, ...trendRows].some(
    (row) => usageAmount(row, "total_tokens") === null || row.coverage !== "complete",
  );
}
