import { intlLocale } from "@/lib/i18n/formats";
import { formatStatCount } from "./stats-format";
import type { TokenUsageChartMetric } from "./token-usage-series";

const ZERO = BigInt(0);
const TEN = BigInt(10);
const STEP_MULTIPLIERS = [BigInt(1), BigInt(2), BigInt(5)];
const MAX_STEPS = BigInt(3);
const SUBCENTS_PER_UNIT = 10_000;

/** Round tick amounts from zero to the first one that covers `max`. */
export function usageAxisTicks(max: bigint): bigint[] {
  if (max <= ZERO) return [ZERO];
  for (let power = BigInt(1); ; power *= TEN) {
    for (const multiplier of STEP_MULTIPLIERS) {
      const step = power * multiplier;
      if (step * MAX_STEPS < max) continue;
      const ticks = [ZERO];
      while (ticks.at(-1)! < max) ticks.push(ticks.at(-1)! + step);
      return ticks;
    }
  }
}

export function formatUsageAxisTick(
  amount: bigint,
  metric: TokenUsageChartMetric,
  currency: string,
): string {
  if (metric === "tokens") return formatStatCount(amount).short;
  if (!currency) return "";
  const value = Number(amount) / SUBCENTS_PER_UNIT;
  return new Intl.NumberFormat(intlLocale(), {
    style: "currency",
    currency,
    minimumFractionDigits: Number.isInteger(value) ? 0 : 2,
    maximumFractionDigits: 4,
    ...(value >= SUBCENTS_PER_UNIT && { notation: "compact", maximumFractionDigits: 1 }),
  }).format(value);
}
