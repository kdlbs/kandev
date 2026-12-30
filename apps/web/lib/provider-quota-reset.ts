import { formatNumber } from "@/lib/i18n/formats";

export type ProviderQuotaReset =
  | { state: "unknown" }
  | { state: "passed" }
  | { state: "upcoming"; at: Date; today: boolean; remaining: string };

const MINUTE_MS = 60_000;
const MINUTES_PER_HOUR = 60;
const MINUTES_PER_DAY = 24 * MINUTES_PER_HOUR;

function unit(value: number, name: "day" | "hour" | "minute") {
  if (value === 0) return "";
  return formatNumber(value, { style: "unit", unit: name, unitDisplay: "short" });
}

function formatRemaining(minutes: number) {
  const days = Math.floor(minutes / MINUTES_PER_DAY);
  const hours = Math.floor((minutes % MINUTES_PER_DAY) / MINUTES_PER_HOUR);
  const parts =
    days > 0
      ? [unit(days, "day"), unit(hours, "hour")]
      : [unit(hours, "hour"), unit(minutes % MINUTES_PER_HOUR, "minute")];
  return parts.filter(Boolean).join(" ");
}

/** Describe when a provider's usage limit resets, relative to `now`. */
export function providerQuotaReset(resetAt: string | undefined, now: number): ProviderQuotaReset {
  const at = new Date(resetAt ?? "");
  if (Number.isNaN(at.getTime())) return { state: "unknown" };
  const remainingMs = at.getTime() - now;
  if (remainingMs <= 0) return { state: "passed" };
  return {
    state: "upcoming",
    at,
    today: at.toDateString() === new Date(now).toDateString(),
    remaining: formatRemaining(Math.ceil(remainingMs / MINUTE_MS)),
  };
}
