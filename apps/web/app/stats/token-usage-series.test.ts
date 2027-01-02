import { describe, expect, it } from "vitest";
import { retainedRow } from "./token-usage.test-helpers";
import {
  buildTokenUsageSeries,
  busiestUsageDay,
  cacheReadShare,
  usageShare,
} from "./token-usage-series";

const DECEMBER_31 = "2026-12-31";
const RANGE_START = "2026-12-30";
const MODEL_A = "model-a";
const DAY_UNIT = "day" as const;

it("merges calendar rows by date and preserves exact sums with unknown amounts marked", () => {
  const rows = [
    retainedRow({
      key: "model-a-first-calendar",
      period: DECEMBER_31,
      calendar: "UTC",
      model: MODEL_A,
      cost_subcents: null,
      amounts_decimal: { cost_subcents: "9007199254740993" },
    }),
    retainedRow({
      key: "model-a-second-calendar",
      period: DECEMBER_31,
      calendar: "Asia/Tokyo",
      model: MODEL_A,
      cost_subcents: 7,
    }),
    retainedRow({
      key: "model-b-unknown",
      period: DECEMBER_31,
      calendar: "America/Los_Angeles",
      model: "model-b",
      provider: "provider-b",
      cost_subcents: null,
    }),
  ];
  const series = buildTokenUsageSeries(rows, {
    unit: DAY_UNIT,
    metric: "cost",
    currency: "USD",
    start: DECEMBER_31,
    end: DECEMBER_31,
  });
  const populated = series.points[0]!;
  const modelA = series.entries.find((entry) => entry.label === MODEL_A)!;
  const modelB = series.entries.find((entry) => entry.label === "model-b")!;

  expect(populated.values[modelA.key]).toEqual({
    amount: BigInt("9007199254741000"),
    incomplete: false,
  });
  expect(populated.values[modelB.key]).toEqual({ amount: null, incomplete: true });
  expect(populated.total).toBe(BigInt("9007199254741000"));
  expect(populated.incomplete).toBe(true);
});

it("keeps currencies separate and distinguishes measured zero from an empty period", () => {
  const rows = [
    retainedRow({ period: DECEMBER_31, model: MODEL_A, currency: "USD", cost_subcents: 0 }),
    retainedRow({ period: DECEMBER_31, model: "model-eur", currency: "EUR", cost_subcents: 500 }),
    retainedRow({
      period: "2027-01-01",
      model: MODEL_A,
      currency: "USD",
      cost_subcents: 0,
      input_tokens: 0,
      output_tokens: 0,
      cache_read_tokens: 0,
      cache_write_tokens: 0,
      reasoning_tokens: 0,
      total_tokens: 0,
    }),
  ];
  const usd = buildTokenUsageSeries(rows, {
    unit: DAY_UNIT,
    metric: "cost",
    currency: "USD",
    start: RANGE_START,
    end: "2027-01-03",
  });
  const euros = buildTokenUsageSeries(rows, {
    unit: DAY_UNIT,
    metric: "cost",
    currency: "EUR",
    start: DECEMBER_31,
    end: DECEMBER_31,
  });

  expect(usd.currencies).toEqual(["EUR", "USD"]);
  expect(usd.points.map((point) => point.period)).toEqual([
    RANGE_START,
    DECEMBER_31,
    "2027-01-01",
    "2027-01-02",
    "2027-01-03",
  ]);
  expect(usd.points[1]).toMatchObject({ total: BigInt(0), empty: false });
  expect(usd.points[2]).toMatchObject({ total: BigInt(0), empty: false });
  expect(usd.points[3]).toMatchObject({ total: null, empty: true, incomplete: false });
  expect(euros.points[0]?.total).toBe(BigInt(500));
  expect(euros.points[0]?.total).not.toBe(usd.points[1]?.total);
});

it("fills week and month periods across year boundaries", () => {
  const rows = [retainedRow({ period: DECEMBER_31, total_tokens: 12 })];
  const weeks = buildTokenUsageSeries(rows, {
    unit: "week",
    metric: "tokens",
    start: RANGE_START,
    end: "2027-02-02",
  });
  const months = buildTokenUsageSeries(rows, {
    unit: "month",
    metric: "tokens",
    start: RANGE_START,
    end: "2027-02-02",
  });

  expect(weeks.points.map((point) => point.period)).toEqual([
    "2026-12-28",
    "2027-01-04",
    "2027-01-11",
    "2027-01-18",
    "2027-01-25",
    "2027-02-01",
  ]);
  expect(months.points.map((point) => point.period)).toEqual(["2026-12", "2027-01", "2027-02"]);
});

it("uses the report timezone when date range bounds are instants", () => {
  const series = buildTokenUsageSeries(
    [
      retainedRow({ key: "dec-30", period: "2026-12-30", total_tokens: 10 }),
      retainedRow({ key: "dec-31", period: "2026-12-31", total_tokens: 20 }),
    ],
    {
      unit: DAY_UNIT,
      metric: "tokens",
      start: "2026-12-31T02:00:00Z",
      end: "2027-01-01T03:00:00Z",
      timezone: "America/Los_Angeles",
    },
  );

  expect(series.points.map((point) => point.period)).toEqual(["2026-12-30", "2026-12-31"]);
  expect(series.points.map((point) => point.total)).toEqual([BigInt(10), BigInt(20)]);
});

it("does not chart cost-only rows as token series entries", () => {
  const series = buildTokenUsageSeries(
    [
      retainedRow({
        key: "cost-only",
        model: "cost-only-model",
        total_tokens: 0,
        token_metric_present: false,
      }),
      retainedRow({
        key: "token-bearing",
        model: "token-model",
        total_tokens: 10,
        token_metric_present: true,
      }),
    ],
    { unit: DAY_UNIT, metric: "tokens", start: "2026-10-12", end: "2026-10-12" },
  );

  expect(series.entries.map((entry) => entry.label)).toEqual(["token-model"]);
  expect(series.points[0]?.total).toBe(BigInt(10));
});

it("combines models beyond the eight color slots as Other", () => {
  const rows = Array.from({ length: 10 }, (_, index) =>
    retainedRow({
      key: `model-${index}`,
      model: `model-${index}`,
      period: DECEMBER_31,
      total_tokens: index + 1,
      cost_subcents: (index + 1) * 100,
    }),
  );
  const series = buildTokenUsageSeries(rows, {
    unit: DAY_UNIT,
    metric: "tokens",
    start: DECEMBER_31,
    end: DECEMBER_31,
  });
  const other = series.entries.at(-1)!;

  expect(series.entries).toHaveLength(9);
  expect(other).toMatchObject({ other: true });
  expect(series.points[0]?.total).toBe(BigInt(55));
  expect(series.points[0]?.values[other.key]?.amount).toBe(BigInt(3));
});

it("splits the chart by canonical agent without merging model attribution", () => {
  const rows = [
    retainedRow({
      key: "claude-day",
      period: DECEMBER_31,
      agent: "claude-code",
      model: "sonnet",
      total_tokens: 300,
    }),
    retainedRow({
      key: "codex-day",
      period: DECEMBER_31,
      agent: "codex",
      model: "gpt-5",
      total_tokens: 700,
    }),
  ];
  const series = buildTokenUsageSeries(rows, {
    unit: DAY_UNIT,
    metric: "tokens",
    split: "agent",
    start: DECEMBER_31,
    end: DECEMBER_31,
  });

  expect(series.entries.map((entry) => entry.agent)).toEqual(["codex", "claude-code"]);
  expect(series.points[0]?.values[series.entries[0]!.key]?.amount).toBe(BigInt(700));
  expect(series.points[0]?.values[series.entries[1]!.key]?.amount).toBe(BigInt(300));
});

describe("busiest usage day", () => {
  const day = (period: string, cost: number, tokens: number, currency = "USD") =>
    retainedRow({
      key: `${period}-${currency}`,
      period,
      cost_subcents: cost,
      total_tokens: tokens,
      currency,
    });

  it("ranks days by cost in one currency and by tokens across several", () => {
    const rows = [day("2026-12-01", 900, 10), day("2026-12-02", 100, 50)];
    expect(busiestUsageDay(rows)).toMatchObject({ period: "2026-12-01", metric: "cost" });
    expect(busiestUsageDay([...rows, day("2026-12-03", 999, 1, "EUR")])).toMatchObject({
      period: "2026-12-02",
      metric: "tokens",
      currency: null,
    });
  });
});

describe("token usage shares", () => {
  it("keeps cache share unavailable when a category is unknown and handles zero", () => {
    expect(
      cacheReadShare(
        retainedRow({ input_tokens: 100, cache_read_tokens: 25, cache_write_tokens: 5 }),
      ),
    ).toBe(0.192307);
    expect(cacheReadShare(retainedRow({ cache_write_tokens: null }))).toBeNull();
    expect(
      cacheReadShare(retainedRow({ input_tokens: 0, cache_read_tokens: 0, cache_write_tokens: 0 })),
    ).toBe(0);
  });

  it("computes a share from exact integer amounts", () => {
    expect(usageShare(BigInt(1), BigInt(3))).toBeCloseTo(1 / 3, 5);
    expect(usageShare(BigInt(0), BigInt(0))).toBeNull();
  });
});
