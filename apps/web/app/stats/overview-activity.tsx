"use client";

import { useMemo, useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import type { CompletedTaskActivityDTO, DailyActivityDTO } from "@/lib/types/http";
import { buildActivityGrid, mostProductiveWeekday } from "./overview-series";
import { formatStatCount, formatStatDate, formatStatWeekday } from "./stats-format";
import { StatsSection } from "./stats-section";

/** Activity strength from none to most. */
const ACTIVITY_COLORS = [
  "bg-muted",
  "bg-primary/30",
  "bg-primary/50",
  "bg-primary/75",
  "bg-primary",
];

function parsePeriodDate(key: string): Date {
  return new Date(`${key}T00:00:00Z`);
}

function activityLabel(
  day: DailyActivityDTO,
  t: (key: string, options?: Record<string, unknown>) => string,
): string {
  return t("stats:activityDayLabel", {
    date: formatStatDate(parsePeriodDate(day.date), {
      weekday: "long",
      year: "numeric",
      month: "long",
      day: "numeric",
      timeZone: "UTC",
    }),
    turns: formatStatCount(day.turn_count).exact,
    messages: formatStatCount(day.message_count).exact,
    taskLabel: t("stats:repoTasksCount", { count: day.task_count }),
  });
}

export function ActivityHeatmap({
  dailyActivity,
  completedActivity,
}: {
  dailyActivity: DailyActivityDTO[];
  completedActivity: CompletedTaskActivityDTO[];
}) {
  const { t } = useTranslation();
  const weeks = useMemo(() => buildActivityGrid(dailyActivity), [dailyActivity]);
  const maxActivity = Math.max(
    1,
    ...dailyActivity.map((day) => day.turn_count + day.message_count),
  );
  const firstIndex = firstActivityIndex(weeks);
  const [activeIndex, setActiveIndex] = useState<number | null>(null);
  const [selectedDate, setSelectedDate] = useState<string | null>(null);
  const buttons = useRef(new Map<number, HTMLButtonElement>());
  const activeCellIndex = isActivityIndex(weeks, activeIndex) ? activeIndex : firstIndex;
  const weekday = mostProductiveWeekday(completedActivity);
  const weekdayCounts = weekdayCompletionCounts(completedActivity);
  const moveFocus = (currentIndex: number, delta: number, horizontal: boolean) => {
    const weeksCount = weeks.length;
    if (weeksCount === 0) return;
    const row = Math.floor(currentIndex / weeksCount);
    if (!horizontal) {
      const weekIndex = currentIndex % weeksCount;
      const rowDirection = Math.sign(delta);
      for (let nextRow = row + rowDirection; nextRow >= 0 && nextRow < 7; nextRow += rowDirection) {
        if (weeks[weekIndex]?.[nextRow]) {
          const next = nextRow * weeksCount + weekIndex;
          setActiveIndex(next);
          buttons.current.get(next)?.focus();
          return;
        }
      }
      return;
    }
    let next = currentIndex + delta;
    while (next >= 0 && next < weeksCount * 7) {
      if (horizontal && Math.floor(next / weeksCount) !== row) return;
      const nextRow = Math.floor(next / weeksCount);
      const nextWeek = next % weeksCount;
      if (weeks[nextWeek]?.[nextRow]) {
        setActiveIndex(next);
        buttons.current.get(next)?.focus();
        return;
      }
      next += delta;
    }
  };

  return (
    <StatsSection
      title={t("stats:activity")}
      note={t("stats:last16Weeks")}
      testId="stats-activity-grid"
      className="h-full"
    >
      <ActivityGrid
        weeks={weeks}
        maxActivity={maxActivity}
        activeCellIndex={activeCellIndex}
        selectedDate={selectedDate}
        buttons={buttons}
        onActiveIndexChange={setActiveIndex}
        onSelectDate={setSelectedDate}
        onMoveFocus={moveFocus}
      />
      <ActivitySummary weekday={weekday} counts={weekdayCounts} />
      {selectedDate && dailyActivity.find((day) => day.date === selectedDate) && (
        <p className="mt-1 text-xs text-muted-foreground" aria-live="polite">
          {activityLabel(dailyActivity.find((day) => day.date === selectedDate)!, t)}
        </p>
      )}
    </StatsSection>
  );
}

function firstActivityIndex(weeks: (DailyActivityDTO | null)[][]): number | null {
  for (let weekIndex = 0; weekIndex < weeks.length; weekIndex += 1) {
    const dayIndex = weeks[weekIndex]!.findIndex((day) => day !== null);
    if (dayIndex >= 0) return dayIndex * weeks.length + weekIndex;
  }
  return null;
}

function isActivityIndex(
  weeks: (DailyActivityDTO | null)[][],
  index: number | null,
): index is number {
  if (index === null || weeks.length === 0) return false;
  const weekIndex = index % weeks.length;
  const dayIndex = Math.floor(index / weeks.length);
  return weeks[weekIndex]?.[dayIndex] !== null && weeks[weekIndex]?.[dayIndex] !== undefined;
}

function weekdayCompletionCounts(activity: CompletedTaskActivityDTO[]): number[] {
  const totals = Array.from({ length: 7 }, () => 0);
  for (const item of activity) {
    totals[parsePeriodDate(item.date).getUTCDay()] += item.completed_tasks;
  }
  return totals;
}

function ActivityGrid({
  weeks,
  maxActivity,
  activeCellIndex,
  selectedDate,
  buttons,
  onActiveIndexChange,
  onSelectDate,
  onMoveFocus,
}: {
  weeks: (DailyActivityDTO | null)[][];
  maxActivity: number;
  activeCellIndex: number | null;
  selectedDate: string | null;
  buttons: RefObject<Map<number, HTMLButtonElement>>;
  onActiveIndexChange: (index: number) => void;
  onSelectDate: (date: string) => void;
  onMoveFocus: (currentIndex: number, delta: number, horizontal: boolean) => void;
}) {
  const { t } = useTranslation();
  const dayLabels = [
    formatStatWeekday(1),
    "",
    formatStatWeekday(3),
    "",
    formatStatWeekday(5),
    "",
    "",
  ];
  const latestDate = weeks
    .flat()
    .filter((day): day is DailyActivityDTO => day !== null)
    .at(-1)?.date;
  return (
    <div className="min-w-0" role="region" aria-label={t("stats:activityLast16Weeks")}>
      <div className="w-full min-w-0">
        <div
          role="grid"
          aria-label={t("stats:activityLast16Weeks")}
          className="space-y-1"
          onPointerUp={(event) => {
            if (event.pointerType !== "touch") return;
            event.preventDefault();
            const nearest = [...buttons.current.values()].reduce<HTMLButtonElement | null>(
              (current, button) => {
                const rect = button.getBoundingClientRect();
                const distance = Math.hypot(
                  rect.left + rect.width / 2 - event.clientX,
                  rect.top + rect.height / 2 - event.clientY,
                );
                if (!current) return button;
                const currentRect = current.getBoundingClientRect();
                const currentDistance = Math.hypot(
                  currentRect.left + currentRect.width / 2 - event.clientX,
                  currentRect.top + currentRect.height / 2 - event.clientY,
                );
                return distance < currentDistance ? button : current;
              },
              null,
            );
            const date = nearest?.dataset.activityDate;
            if (date) onSelectDate(date);
          }}
        >
          {dayLabels.map((label, dayIndex) => (
            <div
              key={dayIndex}
              role="row"
              className="grid items-center gap-x-1"
              style={{ gridTemplateColumns: `1.75rem repeat(${weeks.length}, minmax(0, 1fr))` }}
            >
              <span className="min-w-0 text-[10px] text-muted-foreground" aria-hidden="true">
                {label}
              </span>
              {weeks.map((week, weekIndex) => (
                <ActivityCell
                  key={weekIndex}
                  day={week[dayIndex] ?? null}
                  focusIndex={dayIndex * weeks.length + weekIndex}
                  maxActivity={maxActivity}
                  weekCount={weeks.length}
                  active={activeCellIndex === dayIndex * weeks.length + weekIndex}
                  selected={selectedDate === week[dayIndex]?.date}
                  latest={week[dayIndex]?.date === latestDate}
                  buttons={buttons}
                  onFocus={onActiveIndexChange}
                  onSelect={onSelectDate}
                  onMoveFocus={onMoveFocus}
                />
              ))}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function ActivityCell({
  day,
  focusIndex,
  maxActivity,
  weekCount,
  active,
  selected,
  latest,
  buttons,
  onFocus,
  onSelect,
  onMoveFocus,
}: {
  day: DailyActivityDTO | null;
  focusIndex: number;
  maxActivity: number;
  weekCount: number;
  active: boolean;
  selected: boolean;
  latest: boolean;
  buttons: RefObject<Map<number, HTMLButtonElement>>;
  onFocus: (index: number) => void;
  onSelect: (date: string) => void;
  onMoveFocus: (currentIndex: number, delta: number, horizontal: boolean) => void;
}) {
  const { t } = useTranslation();
  if (!day)
    return (
      <span
        role="gridcell"
        aria-hidden="true"
        className="flex aspect-square min-w-0 items-center justify-center"
      />
    );
  const activity = day.turn_count + day.message_count;
  const label = activityLabel(day, t);
  return (
    <span role="gridcell" className="flex aspect-square min-w-0 items-center justify-center">
      <button
        ref={(element) => {
          if (element) buttons.current.set(focusIndex, element);
          else buttons.current.delete(focusIndex);
        }}
        type="button"
        data-activity-date={day.date}
        data-testid={latest ? "stats-activity-latest-cell" : undefined}
        className={`size-full rounded-[3px] ${activityColorClass(activity, maxActivity)} focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring`}
        aria-label={label}
        aria-pressed={selected}
        tabIndex={active ? 0 : -1}
        title={label}
        onFocus={() => onFocus(focusIndex)}
        onClick={() => onSelect(day.date)}
        onKeyDown={(event) => {
          const delta = activityMoveDelta(event.key, weekCount);
          if (!delta) return;
          event.preventDefault();
          onMoveFocus(focusIndex, delta, Math.abs(delta) === 1);
        }}
      />
    </span>
  );
}

function activityColorClass(activity: number, maxActivity: number): string {
  if (activity === 0) return ACTIVITY_COLORS[0]!;
  const intensity = activity / maxActivity;
  if (intensity < 0.25) return ACTIVITY_COLORS[1]!;
  if (intensity < 0.5) return ACTIVITY_COLORS[2]!;
  if (intensity < 0.75) return ACTIVITY_COLORS[3]!;
  return ACTIVITY_COLORS[4]!;
}

function activityMoveDelta(key: string, weeksCount: number): number {
  if (key === "ArrowLeft") return -1;
  if (key === "ArrowRight") return 1;
  if (key === "ArrowUp") return -weeksCount;
  if (key === "ArrowDown") return weeksCount;
  return 0;
}

function ActivitySummary({ weekday, counts }: { weekday: number | null; counts: number[] }) {
  const { t } = useTranslation();
  return (
    <div className="mt-3 flex flex-wrap items-center justify-between gap-x-4 gap-y-1 text-xs text-muted-foreground">
      <div className="flex items-center gap-1" aria-hidden="true">
        <span>{t("stats:less")}</span>
        {ACTIVITY_COLORS.map((color) => (
          <span key={color} className={`h-3 w-3 rounded-[2px] ${color}`} />
        ))}
        <span>{t("stats:more")}</span>
      </div>
      {weekday === null ? (
        <span>{t("stats:noCompletedTasksInPeriod")}</span>
      ) : (
        <span>
          {t("stats:bestWeekdayInRange", {
            weekday: formatStatWeekday(weekday, "long"),
            count: counts[weekday] ?? 0,
            countText: formatStatCount(counts[weekday] ?? 0).exact,
          })}
        </span>
      )}
    </div>
  );
}
