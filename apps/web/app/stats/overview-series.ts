import type { CompletedTaskActivityDTO, DailyActivityDTO } from "@/lib/types/http";

export type CompletionBucket = "day" | "week" | "month";
export type CompletionPoint = { key: string; count: number };

function parseUTCDate(value: string): Date | null {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return null;
  const [year, month, day] = value.split("-").map(Number);
  const date = new Date(Date.UTC(year, month - 1, day));
  return date.toISOString().slice(0, 10) === value ? date : null;
}

function dateKey(date: Date): string {
  return date.toISOString().slice(0, 10);
}

function monthKey(date: Date): string {
  return dateKey(date).slice(0, 7);
}

function weekStart(date: Date): Date {
  const result = new Date(date);
  result.setUTCDate(result.getUTCDate() - ((result.getUTCDay() + 6) % 7));
  return result;
}

export function buildCompletionSeries(
  activity: CompletedTaskActivityDTO[],
  bucket: CompletionBucket,
): CompletionPoint[] {
  const valid = activity.flatMap((item) => {
    const date = parseUTCDate(item.date);
    return date ? [{ date, count: item.completed_tasks }] : [];
  });
  if (valid.length === 0) return [];

  const totals = new Map<string, number>();
  for (const item of valid) {
    let key: string;
    if (bucket === "day") key = dateKey(item.date);
    else if (bucket === "week") key = dateKey(weekStart(item.date));
    else key = monthKey(item.date);
    totals.set(key, (totals.get(key) ?? 0) + item.count);
  }

  const first = valid.reduce(
    (result, item) => (item.date < result ? item.date : result),
    valid[0]!.date,
  );
  const last = valid.reduce(
    (result, item) => (item.date > result ? item.date : result),
    valid[0]!.date,
  );
  const start = bucketBoundary(first, bucket);
  const end = bucketBoundary(last, bucket);
  const result: CompletionPoint[] = [];
  for (const cursor = new Date(start); cursor <= end; ) {
    const key = bucket === "month" ? monthKey(cursor) : dateKey(cursor);
    result.push({ key, count: totals.get(key) ?? 0 });
    if (bucket === "day") cursor.setUTCDate(cursor.getUTCDate() + 1);
    else if (bucket === "week") cursor.setUTCDate(cursor.getUTCDate() + 7);
    else cursor.setUTCMonth(cursor.getUTCMonth() + 1);
  }
  return result;
}

function bucketBoundary(date: Date, bucket: CompletionBucket): Date {
  if (bucket === "day") return date;
  if (bucket === "week") return weekStart(date);
  return new Date(Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), 1));
}

export function buildActivityGrid(activity: DailyActivityDTO[]): (DailyActivityDTO | null)[][] {
  const valid = activity
    .filter((item) => parseUTCDate(item.date) !== null)
    .sort((left, right) => left.date.localeCompare(right.date));
  if (valid.length === 0) return [];

  const firstDate = parseUTCDate(valid[0]!.date)!;
  const leading = (firstDate.getUTCDay() + 6) % 7;
  const cells: (DailyActivityDTO | null)[] = [
    ...Array.from({ length: leading }, () => null),
    ...valid,
  ];
  while (cells.length % 7 !== 0) cells.push(null);
  return Array.from({ length: cells.length / 7 }, (_, index) =>
    cells.slice(index * 7, index * 7 + 7),
  );
}

export function mostProductiveWeekday(activity: CompletedTaskActivityDTO[]): number | null {
  const totals = Array.from({ length: 7 }, () => 0);
  for (const item of activity) {
    const date = parseUTCDate(item.date);
    if (date) totals[date.getUTCDay()] += item.completed_tasks;
  }
  const order = [1, 2, 3, 4, 5, 6, 0];
  let bestDay: number | null = null;
  let bestCount = 0;
  for (const day of order) {
    if (totals[day]! > bestCount) {
      bestDay = day;
      bestCount = totals[day]!;
    }
  }
  return bestDay;
}
