import { formatNumber } from "@/lib/i18n/formats";
import type { SessionUsageTotals, UsageTurn } from "@/lib/types/conversation-usage";

const integerFormatter = new Intl.NumberFormat();

export function formatUsageTokens(value: number): string {
  return integerFormatter.format(value);
}

/** Exact while short, then compact, so that an amount always fits its tile. */
export function formatUsageAmount(value: number): string {
  if (Math.abs(value) < 10_000) return formatUsageTokens(value);
  return formatNumber(value, { notation: "compact", maximumFractionDigits: 1 });
}

/** Format ledger subcents (1/100 of a cent) without converting int64 to float. */
export function formatUsageCost(subcents?: string): string | null {
  if (subcents === undefined || !/^-?\d+$/.test(subcents)) return null;
  let amount: bigint;
  try {
    amount = BigInt(subcents);
  } catch {
    return null;
  }
  const zero = BigInt(0);
  const negative = amount < zero;
  const absolute = negative ? -amount : amount;
  const cents = (absolute + BigInt(50)) / BigInt(100);
  const dollars = cents / BigInt(100);
  const remainder = (cents % BigInt(100)).toString().padStart(2, "0");
  return `${negative ? "-$" : "$"}${dollars.toLocaleString()}.${remainder}`;
}

/** The session's cost, marked when it leaves out unpriced work, or null when unknown. */
export function sessionUsageCost(totals: SessionUsageTotals): string | null {
  if (totals.display?.cost_known === false) return null;
  const cost = formatUsageCost(totals.cost_subcents_decimal);
  if (cost && totals.display?.cost_partial) return `${cost}+`;
  if (!cost || !totals.unpriced_event_count) return cost;
  return Number(totals.cost_subcents_decimal) > 0 ? `${cost}+` : null;
}

/** The part of all input that was read from cache, or null without input. */
export function cacheReadShare(totals: SessionUsageTotals): number | null {
  const cached = totals.tokens_cached_read ?? 0;
  const input = cached + (totals.tokens_in ?? 0) + (totals.tokens_cached_write ?? 0);
  return input > 0 ? cached / input : null;
}

export function latestUsageTurn(turns: UsageTurn[]): UsageTurn | undefined {
  return turns[0];
}

export function usageDetailForTurn<T extends { turnId: string; turn: UsageTurn | null }>(
  latestTurn: UsageTurn | null,
  detail: T | null,
): T | null {
  if (!latestTurn || !detail || detail.turnId !== latestTurn.turn_id) return null;
  if (detail.turn && detail.turn.turn_id !== latestTurn.turn_id) return null;
  return detail;
}
