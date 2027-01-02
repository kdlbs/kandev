import type { TokenUsageMetrics, TokenUsageRow } from "@/lib/types/http";
import { usageAmount } from "@/lib/api/domains/token-usage-amounts";

export type TokenUsageChartUnit = "day" | "week" | "month";
export type TokenUsageChartMetric = "tokens" | "cost";

export type TokenUsageSeriesEntry = {
  key: string;
  model: string;
  provider: string;
  agent?: string;
  label: string;
  other?: boolean;
};

export type TokenUsageSeriesValue = {
  amount: bigint | null;
  incomplete: boolean;
};

export type TokenUsageSeriesPoint = {
  period: string;
  values: Record<string, TokenUsageSeriesValue>;
  total: bigint | null;
  incomplete: boolean;
  empty: boolean;
};

export type TokenUsageSeries = {
  currency: string | null;
  currencies: string[];
  entries: TokenUsageSeriesEntry[];
  points: TokenUsageSeriesPoint[];
};

export type BusiestUsageDay = {
  period: string;
  metric: TokenUsageChartMetric;
  currency: string | null;
  amount: bigint | null;
  incomplete: boolean;
};

export type TokenUsageSeriesOptions = {
  unit: TokenUsageChartUnit;
  metric: TokenUsageChartMetric;
  currency?: string | null;
  start?: string | null;
  end?: string | null;
  timezone?: string;
  entryLimit?: number;
  /** Entries that own a color. All others are combined as Other. */
  visibleEntries?: ReadonlySet<string>;
  split?: "model" | "agent";
};

const ZERO = BigInt(0);
const MILLION = BigInt(1_000_000);

type AmountAccumulator = {
  amount: bigint;
  hasKnown: boolean;
  incomplete: boolean;
};

const MAX_USAGE_ENTRIES = 8;
const OTHER_KEY = "__other_usage_entries__";

export function tokenUsageEntryKey(row: {
  model?: string | null;
  provider?: string | null;
}): string {
  return JSON.stringify([row.model ?? "", row.provider ?? ""]);
}

export function tokenUsageAgentEntryKey(agent: string | null | undefined): string {
  return JSON.stringify(["agent", agent ?? ""]);
}

export function rankTokenUsageEntries(
  rows: TokenUsageRow[],
  split: "model" | "agent" = "model",
): string[] {
  const entries = new Map<string, Map<string, bigint>>();
  for (const row of rows) {
    if (!row.period) continue;
    const key = entryKey(row, split);
    const costs = entries.get(key) ?? new Map<string, bigint>();
    const amount = usageAmount(row, "cost_subcents");
    if (amount !== null && isCurrency(row.currency)) {
      costs.set(row.currency, (costs.get(row.currency) ?? ZERO) + amount);
    }
    entries.set(key, costs);
  }
  return [...entries.entries()]
    .sort(([leftKey, left], [rightKey, right]) => {
      const leftCost = maxCurrencyAmount(left);
      const rightCost = maxCurrencyAmount(right);
      if (leftCost !== rightCost) return leftCost > rightCost ? -1 : 1;
      return leftKey.localeCompare(rightKey);
    })
    .map(([key]) => key);
}

export function buildTokenUsageSeries(
  rows: TokenUsageRow[],
  options: TokenUsageSeriesOptions,
): TokenUsageSeries {
  const currencies = [...new Set(rows.map((row) => row.currency).filter(isCurrency))].sort();
  const currency = selectCurrency(currencies, options.currency);
  const selectedRows = selectRows(rows, options.metric, currency);
  const range = resolveRange(
    selectedRows,
    options.start,
    options.end,
    options.unit,
    options.timezone ?? "UTC",
  );
  if (!range) return { currency, currencies, entries: [], points: [] };
  const selectedEntries = selectEntries(selectedRows, options);
  const accumulators = accumulateSeries(selectedRows, options, range, selectedEntries);
  const points = range.periods.map((period) =>
    makePoint(period, selectedEntries.entries, accumulators.get(period)),
  );
  return { currency, currencies, entries: selectedEntries.entries, points };
}

type SelectedEntries = {
  entries: TokenUsageSeriesEntry[];
  visibleKeys: Set<string>;
  hasOther: boolean;
};

function selectCurrency(currencies: string[], selected?: string | null): string | null {
  return selected && currencies.includes(selected) ? selected : (currencies[0] ?? null);
}

function selectRows(
  rows: TokenUsageRow[],
  metric: TokenUsageChartMetric,
  currency: string | null,
): TokenUsageRow[] {
  return rows.filter((row) => {
    if (!parseDate(row.period)) return false;
    if (metric === "tokens" && row.token_metric_present === false) return false;
    if (metric !== "cost") return true;
    return currency ? row.currency === currency : !isCurrency(row.currency);
  });
}

function selectEntries(rows: TokenUsageRow[], options: TokenUsageSeriesOptions): SelectedEntries {
  const split = options.split ?? "model";
  const owners = options.visibleEntries;
  const rankedKeys = rankForMetric(rows, options.metric, split);
  const limit = Math.max(1, options.entryLimit ?? MAX_USAGE_ENTRIES);
  const visibleKeys = rankedKeys.filter((key) => !owners || owners.has(key)).slice(0, limit);
  const hasOther = rankedKeys.length > visibleKeys.length;
  const firstRows = new Map(rows.map((row) => [entryKey(row, split), row]));
  const entries = visibleKeys.map((key) => entryForKey(key, firstRows.get(key)!, split));
  if (hasOther) entries.push({ key: OTHER_KEY, model: "", provider: "", label: "", other: true });
  return { entries, visibleKeys: new Set(visibleKeys), hasOther };
}

function entryForKey(
  key: string,
  row: TokenUsageRow,
  split: "model" | "agent",
): TokenUsageSeriesEntry {
  return {
    key,
    model: split === "model" ? (row.model ?? "") : "",
    provider: split === "model" ? (row.provider ?? "") : "",
    ...(split === "agent" && { agent: row.agent ?? "" }),
    label: split === "agent" ? row.agent || "__unknown_agent__" : row.model || "__unknown_model__",
  };
}

function accumulateSeries(
  rows: TokenUsageRow[],
  options: TokenUsageSeriesOptions,
  range: { start: string; end: string },
  selected: SelectedEntries,
): Map<string, Map<string, AmountAccumulator>> {
  const accumulators = new Map<string, Map<string, AmountAccumulator>>();
  for (const row of rows) {
    const date = parseDate(row.period);
    if (!date) continue;
    const period = periodFor(date, options.unit);
    if (period < range.start || period > range.end) continue;
    const sourceKey = entryKey(row, options.split ?? "model");
    const key = selected.hasOther && !selected.visibleKeys.has(sourceKey) ? OTHER_KEY : sourceKey;
    const periodValues = accumulators.get(period) ?? new Map<string, AmountAccumulator>();
    addAmount(periodValues, key, row, options.metric);
    accumulators.set(period, periodValues);
  }
  return accumulators;
}

function addAmount(
  values: Map<string, AmountAccumulator>,
  key: string,
  row: TokenUsageRow,
  metric: TokenUsageChartMetric,
): void {
  const current = values.get(key) ?? { amount: ZERO, hasKnown: false, incomplete: false };
  const amount = usageAmount(row, metric === "cost" ? "cost_subcents" : "total_tokens");
  if (amount === null) current.incomplete = true;
  else {
    current.amount += amount;
    current.hasKnown = true;
  }
  values.set(key, current);
}

export function cacheReadShare(metrics: TokenUsageMetrics): number | null {
  const input = usageAmount(metrics, "input_tokens");
  const cacheRead = usageAmount(metrics, "cache_read_tokens");
  const cacheWrite = usageAmount(metrics, "cache_write_tokens");
  if (input === null || cacheRead === null || cacheWrite === null) return null;
  const total = input + cacheRead + cacheWrite;
  return total === ZERO ? 0 : Number((cacheRead * MILLION) / total) / 1_000_000;
}

export function usageShare(numerator: bigint | null, denominator: bigint | null): number | null {
  if (numerator === null || denominator === null || denominator <= ZERO) return null;
  return Number((numerator * MILLION) / denominator) / 1_000_000;
}

/** Unavailable when the two amounts do not share one currency. */
export function usageCostShare(row: TokenUsageMetrics, totals: TokenUsageMetrics): number | null {
  if (!isCurrency(row.currency) || row.currency !== totals.currency) return null;
  return usageShare(usageAmount(row, "cost_subcents"), usageAmount(totals, "cost_subcents"));
}

/** Ranked by cost when one currency covers the days, and by tokens otherwise. */
export function busiestUsageDay(rows: TokenUsageRow[]): BusiestUsageDay | null {
  const costs = buildTokenUsageSeries(rows, { unit: "day", metric: "cost" });
  const metric = costs.currencies.length === 1 ? "cost" : "tokens";
  const series =
    metric === "cost" ? costs : buildTokenUsageSeries(rows, { unit: "day", metric: "tokens" });
  let best: TokenUsageSeriesPoint | null = null;
  for (const point of series.points) {
    if (point.total === null) continue;
    if (!best || point.total > best.total!) best = point;
  }
  return (
    best && {
      period: best.period,
      metric,
      currency: metric === "cost" ? series.currency : null,
      amount: best.total,
      incomplete: best.incomplete,
    }
  );
}

function makePoint(
  period: string,
  entries: TokenUsageSeriesEntry[],
  source: Map<string, AmountAccumulator> | undefined,
): TokenUsageSeriesPoint {
  let total = ZERO;
  let hasKnown = false;
  let incomplete = false;
  const values: Record<string, TokenUsageSeriesValue> = {};
  for (const entry of entries) {
    const amount = source?.get(entry.key);
    values[entry.key] = {
      amount: amount?.hasKnown ? amount.amount : null,
      incomplete: amount?.incomplete ?? false,
    };
    if (!amount) continue;
    if (amount.hasKnown) {
      total += amount.amount;
      hasKnown = true;
    }
    incomplete ||= amount.incomplete;
  }
  return {
    period,
    values,
    total: hasKnown ? total : null,
    incomplete,
    empty: source === undefined,
  };
}

function rankForMetric(
  rows: TokenUsageRow[],
  metric: TokenUsageChartMetric,
  split: "model" | "agent",
): string[] {
  const amounts = new Map<string, bigint>();
  for (const row of rows) {
    const key = entryKey(row, split);
    const amount = usageAmount(row, metric === "cost" ? "cost_subcents" : "total_tokens");
    if (amount !== null) amounts.set(key, (amounts.get(key) ?? ZERO) + amount);
    else if (!amounts.has(key)) amounts.set(key, ZERO);
  }
  const ranked = metric === "cost" ? rankTokenUsageEntries(rows, split) : [...amounts.keys()];
  return ranked.sort((left, right) => {
    const leftAmount = amounts.get(left) ?? ZERO;
    const rightAmount = amounts.get(right) ?? ZERO;
    if (leftAmount !== rightAmount) return leftAmount > rightAmount ? -1 : 1;
    return left.localeCompare(right);
  });
}

function entryKey(row: TokenUsageRow, split: "model" | "agent"): string {
  return split === "agent" ? tokenUsageAgentEntryKey(row.agent) : tokenUsageEntryKey(row);
}

function maxCurrencyAmount(amounts: Map<string, bigint>): bigint {
  return [...amounts.values()].reduce((max, amount) => (amount > max ? amount : max), ZERO);
}

function isCurrency(value: string): boolean {
  return /^[A-Z]{3}$/.test(value);
}

function resolveRange(
  rows: TokenUsageRow[],
  startValue: string | null | undefined,
  endValue: string | null | undefined,
  unit: TokenUsageChartUnit,
  timezone: string,
): { start: string; end: string; periods: string[] } | null {
  const dates = rows
    .map((row) => parseDate(row.period))
    .filter((date): date is Date => date !== null);
  const start = parseRangeBound(startValue ?? "", timezone) ?? minDate(dates);
  const end = parseRangeBound(endValue ?? "", timezone) ?? maxDate(dates);
  if (!start || !end || start > end) return null;
  const first = periodFor(start, unit);
  const last = periodFor(end, unit);
  const periods: string[] = [];
  let cursor = first;
  while (cursor <= last && periods.length < 10_000) {
    periods.push(cursor);
    cursor = nextPeriod(cursor, unit);
  }
  return { start: first, end: last, periods };
}

function parseRangeBound(value: string, timezone: string): Date | null {
  if (/^\d{4}-\d{2}-\d{2}$/.test(value)) return parseDate(value);
  const instant = new Date(value);
  if (!Number.isFinite(instant.getTime())) return null;
  try {
    const parts = Object.fromEntries(
      new Intl.DateTimeFormat("en-US", {
        timeZone: timezone,
        year: "numeric",
        month: "2-digit",
        day: "2-digit",
      })
        .formatToParts(instant)
        .map(({ type, value: part }) => [type, part]),
    );
    return parseDate(`${parts.year}-${parts.month}-${parts.day}`);
  } catch {
    return parseDate(value);
  }
}

function parseDate(value: string): Date | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})(?:$|T)/.exec(value);
  if (!match) return null;
  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  const date = new Date(Date.UTC(year, month - 1, day));
  return date.getUTCFullYear() === year &&
    date.getUTCMonth() === month - 1 &&
    date.getUTCDate() === day
    ? date
    : null;
}

function periodFor(date: Date, unit: TokenUsageChartUnit): string {
  if (unit === "month") return date.toISOString().slice(0, 7);
  if (unit === "day") return date.toISOString().slice(0, 10);
  const week = new Date(date);
  const weekday = week.getUTCDay();
  week.setUTCDate(week.getUTCDate() - (weekday === 0 ? 6 : weekday - 1));
  return week.toISOString().slice(0, 10);
}

function nextPeriod(period: string, unit: TokenUsageChartUnit): string {
  if (unit === "month") {
    const [year, month] = period.split("-").map(Number);
    return new Date(Date.UTC(year!, month!, 1)).toISOString().slice(0, 7);
  }
  const date = parseDate(period)!;
  date.setUTCDate(date.getUTCDate() + (unit === "week" ? 7 : 1));
  return date.toISOString().slice(0, 10);
}

function minDate(dates: Date[]): Date | null {
  return dates.length ? new Date(Math.min(...dates.map((date) => date.getTime()))) : null;
}

function maxDate(dates: Date[]): Date | null {
  return dates.length ? new Date(Math.max(...dates.map((date) => date.getTime()))) : null;
}
