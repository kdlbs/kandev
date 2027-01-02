"use client";

import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import type { TaskStatsDTO } from "@/lib/types/http";
import { formatStatDuration } from "./stats-format";
import { SegmentedControl, StatsSection } from "./stats-section";

type TaskTimeOrder = "longest" | "quickest";

const LISTED_TASKS = 5;

export function TasksByTime({ tasks }: { tasks: TaskStatsDTO[] }) {
  const { t } = useTranslation();
  const [order, setOrder] = useState<TaskTimeOrder>("longest");
  const sorted = useMemo(() => {
    const sign = order === "longest" ? -1 : 1;
    return tasks
      .filter((task) => task.active_duration_ms > 0)
      .sort((left, right) => sign * (left.active_duration_ms - right.active_duration_ms))
      .slice(0, LISTED_TASKS);
  }, [order, tasks]);

  return (
    <StatsSection
      title={t("stats:tasksByTime")}
      testId="stats-tasks-by-time"
      className="h-full"
      actions={
        <SegmentedControl
          label={t("stats:taskTimeOrder")}
          value={order}
          onChange={setOrder}
          choices={[
            { value: "longest", label: t("stats:longest") },
            { value: "quickest", label: t("stats:quickest") },
          ]}
        />
      }
    >
      {sorted.length === 0 ? (
        <p className="py-2 text-sm text-muted-foreground">{t("stats:noTaskTimeDataYet")}</p>
      ) : (
        <ol className="divide-y text-xs max-md:border-t max-md:text-sm">
          {sorted.map((task) => (
            <li
              key={task.task_id}
              className="flex min-h-9 min-w-0 items-center justify-between gap-3 max-md:min-h-11"
            >
              <span className="min-w-0 truncate" title={task.task_title}>
                {task.task_title}
              </span>
              <span className="shrink-0 tabular-nums">
                {formatStatDuration(task.active_duration_ms).exact}
              </span>
            </li>
          ))}
        </ol>
      )}
    </StatsSection>
  );
}
