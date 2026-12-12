"use client";

import { useState } from "react";
import {
  IconAlertTriangle,
  IconArrowDown,
  IconArrowUp,
  IconChevronDown,
  IconMinus,
} from "@tabler/icons-react";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { cn } from "@/lib/utils";
import { useOptimisticTaskMutation } from "@/hooks/use-optimistic-task-mutation";
import { updateTask } from "@/lib/api/domains/office-extended-api";
import type { Task, TaskPriority } from "@/app/office/tasks/[id]/types";
import type { OfficeTaskPriority } from "@/lib/state/slices/office/types";
import { useTranslation } from "react-i18next";

type PriorityValue = TaskPriority | "none";

type PriorityMeta = {
  value: PriorityValue;
  // A catalog key, not copy: this table is module scope, so a resolved `t()`
  // here would freeze at the boot locale.
  labelKey: string;
  icon: React.ComponentType<{ className?: string }>;
  iconClass: string;
};

export const PRIORITY_OPTIONS: PriorityMeta[] = [
  {
    value: "critical",
    labelKey: "task:priorityCritical",
    icon: IconAlertTriangle,
    iconClass: "text-red-600",
  },
  { value: "high", labelKey: "task:priorityHigh", icon: IconArrowUp, iconClass: "text-orange-600" },
  {
    value: "medium",
    labelKey: "task:priorityMedium",
    icon: IconMinus,
    iconClass: "text-orange-500",
  },
  { value: "low", labelKey: "task:priorityLow", icon: IconArrowDown, iconClass: "text-blue-500" },
];

const BY_VALUE = Object.fromEntries(
  PRIORITY_OPTIONS.map((option) => [option.value, option]),
) as Record<TaskPriority, PriorityMeta>;

const NONE_OPTION: PriorityMeta = {
  value: "none",
  labelKey: "office:none",
  icon: IconMinus,
  iconClass: "text-muted-foreground",
};

type PriorityPickerProps = {
  task: Task;
  allowNone?: boolean;
  touchSized?: boolean;
  triggerClassName?: string;
};

export function PriorityPicker({
  task,
  allowNone = false,
  touchSized = false,
  triggerClassName,
}: PriorityPickerProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const mutate = useOptimisticTaskMutation();

  const taskPriority = task.priority as PriorityValue;
  const options = allowNone ? [...PRIORITY_OPTIONS, NONE_OPTION] : PRIORITY_OPTIONS;
  const current =
    taskPriority === "none" && allowNone
      ? NONE_OPTION
      : (BY_VALUE[taskPriority as TaskPriority] ?? BY_VALUE.medium);

  const handleSelect = async (value: PriorityValue) => {
    setOpen(false);
    if (value === taskPriority) return;
    try {
      await mutate(task.id, { priority: value as TaskPriority }, () =>
        updateTask(task.id, { priority: value as OfficeTaskPriority }),
      );
    } catch {
      /* toast already raised by hook */
    }
  };

  const CurrentIcon = current.icon;

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button
          type="button"
          aria-haspopup="listbox"
          aria-expanded={open}
          aria-label={`${t("office:priority")}: ${t(current.labelKey)}`}
          data-testid="priority-picker-trigger"
          className={cn(
            "ml-auto inline-flex cursor-pointer items-center gap-1.5 rounded px-2 py-1 hover:bg-muted",
            touchSized && "min-h-11",
            triggerClassName,
          )}
        >
          <CurrentIcon className={cn("h-3.5 w-3.5 shrink-0", current.iconClass)} />
          <span className="truncate">{t(current.labelKey)}</span>
          <IconChevronDown className="h-3 w-3 shrink-0 opacity-50" />
        </button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-44 p-1" portal={false} role="listbox">
        {options.map((opt) => {
          const Icon = opt.icon;
          return (
            <button
              key={opt.value}
              type="button"
              role="option"
              aria-selected={task.priority === opt.value}
              data-testid={`priority-picker-option-${opt.value}`}
              className={cn(
                "flex w-full items-center gap-2 rounded border border-transparent px-2 py-1.5 text-sm cursor-pointer hover:bg-muted",
                touchSized && "min-h-11",
                task.priority === opt.value && "border-primary/50 bg-card",
              )}
              onClick={() => handleSelect(opt.value)}
            >
              <Icon className={cn("h-3.5 w-3.5", opt.iconClass)} />
              <span>{t(opt.labelKey)}</span>
            </button>
          );
        })}
      </PopoverContent>
    </Popover>
  );
}
