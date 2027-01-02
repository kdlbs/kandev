import { t } from "@/lib/i18n";
import { intlLocale } from "@/lib/i18n/formats";
import { formatRate } from "./token-usage-utils";

export type FormattedStatValue = { short: string; exact: string };
export type StatInteger = number | bigint | string;

function parseInteger(value: StatInteger): bigint | null {
  if (typeof value === "bigint") return value;
  if (typeof value === "number") return Number.isSafeInteger(value) ? BigInt(value) : null;
  const text = value.trim();
  if (!/^-?\d+$/.test(text)) return null;
  try {
    return BigInt(text);
  } catch {
    return null;
  }
}

function unavailableText(): string {
  return t("common:unavailable");
}

const COMPACT_FROM = BigInt(10_000);

export function formatStatCount(value: StatInteger): FormattedStatValue {
  const integer = parseInteger(value);
  if (integer === null) return { short: String(value), exact: String(value) };
  const locale = intlLocale();
  const exact = new Intl.NumberFormat(locale).format(integer);
  const absolute = integer < BigInt(0) ? -integer : integer;
  if (absolute < COMPACT_FROM) return { short: exact, exact };
  return {
    short: new Intl.NumberFormat(locale, {
      notation: "compact",
      maximumSignificantDigits: 3,
    }).format(integer),
    exact,
  };
}

export function formatUsageCount(value: bigint | null): FormattedStatValue {
  if (value !== null) return formatStatCount(value);
  const unavailable = unavailableText();
  return { short: unavailable, exact: unavailable };
}

export function formatUsageShare(value: number | null): string {
  if (value === null) return unavailableText();
  return value > 0 && value < 0.005
    ? t("stats:rateBelowPrecision", { amount: formatStatPercent(0.01) })
    : formatStatPercent(value);
}

export function formatStatPercent(value: number): string {
  return new Intl.NumberFormat(intlLocale(), {
    style: "percent",
    maximumFractionDigits: 0,
  }).format(value);
}

function formatCurrencySubcents(
  whole: bigint,
  fraction: string,
  currency: string,
  negative: boolean,
  fractionDigits: number,
): string {
  const locale = intlLocale();
  const formatter = new Intl.NumberFormat(locale, {
    style: "currency",
    currency,
    minimumFractionDigits: fractionDigits,
    maximumFractionDigits: fractionDigits,
  });
  let value: number | bigint = whole;
  if (negative) value = whole === BigInt(0) ? -0 : -whole;
  const localizedFraction = new Intl.NumberFormat(locale, {
    useGrouping: false,
    minimumIntegerDigits: fraction.length,
    maximumFractionDigits: 0,
  }).format(BigInt(fraction));
  return formatter
    .formatToParts(value)
    .map((part) => (part.type === "fraction" ? localizedFraction : part.value))
    .join("");
}

/** Values are retained usage subcents: 10,000 units make one currency unit. */
export function formatMoneySubcents(value: StatInteger, currency: string): FormattedStatValue {
  const amount = parseInteger(value);
  if (amount === null || !/^[A-Z]{3}$/.test(currency)) {
    const unavailable = unavailableText();
    return { short: unavailable, exact: unavailable };
  }

  const negative = amount < BigInt(0);
  const absolute = negative ? -amount : amount;
  const whole = absolute / BigInt(10_000);
  const remainder = absolute % BigInt(10_000);
  const exactFraction = remainder.toString().padStart(4, "0").replace(/0+$/, "").padEnd(2, "0");
  const roundedCents = (remainder + BigInt(50)) / BigInt(100);
  const shortWhole = whole + roundedCents / BigInt(100);
  const shortFraction = (roundedCents % BigInt(100)).toString().padStart(2, "0");
  const exact = formatCurrencySubcents(
    whole,
    exactFraction,
    currency,
    negative,
    exactFraction.length,
  );

  if (amount !== BigInt(0) && whole === BigInt(0) && roundedCents === BigInt(0)) {
    const lowerBound = formatCurrencySubcents(BigInt(0), "01", currency, false, 2);
    const short = negative
      ? t("stats:rateAboveNegativePrecision", { amount: lowerBound })
      : t("stats:rateBelowPrecision", { amount: lowerBound });
    return { short, exact };
  }

  return {
    short: formatCurrencySubcents(shortWhole, shortFraction, currency, negative, 2),
    exact,
  };
}

function formatDurationUnit(value: number, unit: Intl.NumberFormatOptions["unit"]): string {
  return new Intl.NumberFormat(intlLocale(), {
    style: "unit",
    unit,
    unitDisplay: "narrow",
  }).format(value);
}

export function formatStatDuration(milliseconds: number): FormattedStatValue {
  if (!Number.isFinite(milliseconds)) return { short: "-", exact: "-" };
  if (milliseconds === 0) return { short: "-", exact: "-" };

  const totalSeconds = Math.floor(Math.abs(milliseconds) / 1_000);
  const hours = Math.floor(totalSeconds / 3_600);
  const minutes = Math.floor((totalSeconds % 3_600) / 60);
  const seconds = totalSeconds % 60;
  let parts: string[];
  if (hours) {
    parts = [formatDurationUnit(hours, "hour")];
    if (minutes) parts.push(formatDurationUnit(minutes, "minute"));
  } else if (minutes) {
    parts = [formatDurationUnit(minutes, "minute")];
    if (seconds) parts.push(formatDurationUnit(seconds, "second"));
  } else {
    parts = [formatDurationUnit(seconds, "second")];
  }
  const formatted = parts.join(" ");
  return { short: formatted, exact: formatted };
}

export function formatStatDate(date: Date, options: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat(intlLocale(), options).format(date);
}

export function formatStatWeekday(day: number, weekday: "short" | "long" = "short"): string {
  const date = new Date(Date.UTC(2024, 0, 7 + day));
  return formatStatDate(date, { weekday, timeZone: "UTC" });
}

/** Formats a `YYYY-MM-DD` or `YYYY-MM` key without shifting it across time zones. */
export function formatStatPeriod(key: string, withYear = false): string {
  const match = /^(\d{4})-(\d{2})(?:-(\d{2}))?$/.exec(key);
  if (!match) return key;
  const [, year, month, day] = match;
  const date = new Date(Date.UTC(Number(year), Number(month) - 1, Number(day ?? 1)));
  return formatStatDate(date, {
    month: "short",
    ...(day && { day: "numeric" }),
    ...(withYear && { year: "numeric" }),
    timeZone: "UTC",
  });
}

export function formatStatPeriodRange(
  key: string,
  unit: "day" | "week" | "month",
  withYear = false,
): string {
  if (unit !== "week") return formatStatPeriod(key, withYear);
  const start = /^\d{4}-\d{2}-\d{2}$/.test(key) ? new Date(`${key}T00:00:00Z`) : null;
  if (!start || !Number.isFinite(start.getTime())) return key;
  const end = new Date(start);
  end.setUTCDate(end.getUTCDate() + 6);
  return new Intl.DateTimeFormat(intlLocale(), {
    month: "short",
    day: "numeric",
    ...(withYear && { year: "numeric" }),
    timeZone: "UTC",
  }).formatRange(start, end);
}

/** A rate per million tokens, in currency units. */
export function formatStatRate(
  value: number | null | undefined,
  currency: string,
): FormattedStatValue {
  if (value === null || value === undefined || !Number.isFinite(value)) {
    return formatMoneySubcents("", "");
  }
  const short = formatMoneySubcents(BigInt(Math.round(value * 10_000)), currency);
  const exact = formatRate(value, currency, t("common:unavailable"), (key, options) =>
    t(key, options),
  );
  return value !== 0 && Math.abs(value) < 0.005 ? { short: exact, exact } : { ...short, exact };
}
