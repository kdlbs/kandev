"use client";

import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import type { TaskGroupBy } from "@/lib/state/slices/office/types";
import { useTranslation } from "react-i18next";

const GROUP_OPTIONS: { value: TaskGroupBy; labelKey: string }[] = [
  { value: "none", labelKey: "office:noGrouping" },
  { value: "status", labelKey: "common:status" },
  { value: "priority", labelKey: "office:priority" },
  { value: "assignee", labelKey: "office:assignee" },
  { value: "project", labelKey: "office:project" },
  { value: "parent", labelKey: "office:parent" },
];

export function TaskGroup({
  groupBy,
  onGroupByChange,
}: {
  groupBy: TaskGroupBy;
  onGroupByChange: (groupBy: TaskGroupBy) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-1.5">
      <label htmlFor="office-task-group-select" className="text-sm font-medium">
        {t("office:groupBy")}
      </label>
      <Select value={groupBy} onValueChange={(value) => onGroupByChange(value as TaskGroupBy)}>
        <SelectTrigger
          id="office-task-group-select"
          className="w-full"
          data-testid="office-task-group-select"
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {GROUP_OPTIONS.map((option) => (
            <SelectItem
              key={option.value}
              value={option.value}
              data-testid={"office-task-group-option-" + option.value}
              className={controlSizingClassName("standard")}
            >
              {t(option.labelKey)}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}
