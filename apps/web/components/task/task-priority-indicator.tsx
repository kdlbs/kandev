"use client";

import { IconArrowDown, IconArrowUp, IconChevronsUp, IconEqual } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { isTaskPriority, TASK_PRIORITY_LABEL_KEYS } from "@/lib/tasks/task-priority";
import type { TaskPriority } from "@/lib/types/http";
import { cn } from "@/lib/utils";

const PRIORITY_ICONS: Record<TaskPriority, typeof IconChevronsUp> = {
  critical: IconChevronsUp,
  high: IconArrowUp,
  medium: IconEqual,
  low: IconArrowDown,
};

const PRIORITY_COLORS: Record<TaskPriority, string> = {
  critical: "text-red-600 dark:text-red-400",
  high: "text-amber-600 dark:text-amber-500",
  medium: "text-muted-foreground",
  low: "text-sky-600 dark:text-sky-400",
};

/**
 * Show only non-default priorities so ordinary task rows stay visually quiet.
 * Medium, the default, has an icon only for people who turned it on.
 */
export function TaskPriorityIndicator({
  priority,
  testId = "task-priority-indicator",
}: {
  priority?: TaskPriority | string | null;
  testId?: string;
}) {
  if (!isTaskPriority(priority)) return null;
  if (priority === "medium") return <MediumPriorityIndicator testId={testId} />;
  return <PriorityIcon priority={priority} testId={testId} />;
}

function MediumPriorityIndicator({ testId }: { testId: string }) {
  const show = useAppStore((state) => state.userSettings.showMediumPriorityIcon);
  return show ? <PriorityIcon priority="medium" testId={testId} /> : null;
}

function PriorityIcon({ priority, testId }: { priority: TaskPriority; testId: string }) {
  const { t } = useTranslation();
  const Icon = PRIORITY_ICONS[priority];
  const label = t(TASK_PRIORITY_LABEL_KEYS[priority]);

  return (
    <span
      data-testid={testId}
      role="img"
      aria-label={t("kanban:priorityIndicatorLabel", { priority: label })}
      title={label}
      className={cn("inline-flex shrink-0 items-center", PRIORITY_COLORS[priority])}
    >
      <Icon className="h-3.5 w-3.5" aria-hidden="true" />
    </span>
  );
}
