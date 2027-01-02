"use client";

import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";
import { ChartContainer, ChartTooltip, ChartTooltipContent } from "@kandev/ui/chart";
import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import type { CompletedTaskActivityDTO } from "@/lib/types/http";
import { formatStatCount, formatStatPeriod } from "./stats-format";
import {
  buildCompletionSeries,
  type CompletionBucket,
  type CompletionPoint,
} from "./overview-series";
import { SegmentedControl, StatsSection } from "./stats-section";
import type { RangeKey } from "./stats-utils";

const BUCKETS: CompletionBucket[] = ["day", "week", "month"];

function defaultBucket(activity: CompletedTaskActivityDTO[]): CompletionBucket {
  if (activity.length < 2) return "day";
  const dates = activity.map((item) => Date.parse(item.date));
  const days = Math.floor((Math.max(...dates) - Math.min(...dates)) / 86_400_000) + 1;
  if (days > 730) return "month";
  return days > 92 ? "week" : "day";
}

export function CompletedTasksChart({
  completedActivity,
  range,
}: {
  completedActivity: CompletedTaskActivityDTO[];
  range: RangeKey;
}) {
  const { t } = useTranslation();
  const [bucket, setBucket] = useState<CompletionBucket>(() => defaultBucket(completedActivity));
  useEffect(() => setBucket(defaultBucket(completedActivity)), [completedActivity, range]);
  const series = useMemo(
    () => buildCompletionSeries(completedActivity, bucket),
    [bucket, completedActivity],
  );
  const hasCompletions = series.some((point) => point.count > 0);
  const bucketLabels: Record<CompletionBucket, string> = {
    day: t("stats:bucketDay"),
    week: t("stats:bucketWeek"),
    month: t("stats:bucketMonth"),
  };

  const withYear = spansMoreThanAYear(series);

  return (
    <StatsSection
      title={t("stats:completedTasksOfTotal")}
      testId="stats-completed-chart"
      className="h-full"
      actions={
        <SegmentedControl
          label={t("stats:chartUnit")}
          value={bucket}
          onChange={setBucket}
          choices={BUCKETS.map((value) => ({ value, label: bucketLabels[value] }))}
        />
      }
    >
      {!hasCompletions && (
        <p className="mb-2 text-xs text-muted-foreground" role="status">
          {t("stats:noCompletedTasksInPeriod")}
        </p>
      )}
      <ChartContainer
        config={{ completed: { label: t("stats:completedTasks"), color: "var(--primary)" } }}
        className="aspect-auto h-48 w-full min-w-0"
        aria-label={t("stats:completedChartDescription", { unit: bucketLabels[bucket] })}
      >
        <BarChart
          data={series}
          accessibilityLayer
          margin={{ top: 8, right: 4, bottom: 0, left: 0 }}
          barCategoryGap="25%"
        >
          <CartesianGrid vertical={false} />
          <XAxis
            dataKey="key"
            tickFormatter={(value: string) => formatStatPeriod(value, withYear)}
            tickLine={false}
            axisLine={false}
            interval="equidistantPreserveStart"
            minTickGap={18}
            tickMargin={8}
          />
          <YAxis
            allowDecimals={false}
            tickFormatter={(value: number) => formatStatCount(value).short}
            tickLine={false}
            axisLine={false}
            width={32}
          />
          <ChartTooltip
            content={
              <ChartTooltipContent
                labelFormatter={(value) => formatStatPeriod(String(value), true)}
                formatter={(value) => (
                  <span>{t("stats:completedCount", { count: Number(value) })}</span>
                )}
              />
            }
          />
          <Bar
            dataKey="count"
            fill="var(--color-completed)"
            radius={[3, 3, 0, 0]}
            maxBarSize={36}
            isAnimationActive={false}
          />
        </BarChart>
      </ChartContainer>
    </StatsSection>
  );
}

function spansMoreThanAYear(series: CompletionPoint[]): boolean {
  if (series.length < 2) return false;
  const [first, last] = [series[0]!, series.at(-1)!].map((point) => Date.parse(point.key));
  return (last! - first!) / 86_400_000 >= 335;
}
