"use client";

import { IconSortAscending, IconSortDescending } from "@tabler/icons-react";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import type { TaskSortDir, TaskSortField } from "@/lib/state/slices/office/types";
import { useTranslation } from "react-i18next";

const SORT_FIELDS: { value: TaskSortField; labelKey: string }[] = [
  { value: "updated", labelKey: "office:sortUpdated" },
  { value: "created", labelKey: "office:sortCreated" },
  { value: "status", labelKey: "common:status" },
  { value: "priority", labelKey: "office:priority" },
  { value: "title", labelKey: "office:title" },
];

export function TaskSort({
  field,
  dir,
  onFieldChange,
  onDirChange,
}: {
  field: TaskSortField;
  dir: TaskSortDir;
  onFieldChange: (field: TaskSortField) => void;
  onDirChange: (dir: TaskSortDir) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-3">
      <div className="space-y-1.5">
        <label htmlFor="office-task-sort-select" className="text-sm font-medium">
          {t("office:sortBy")}
        </label>
        <Select value={field} onValueChange={(value) => onFieldChange(value as TaskSortField)}>
          <SelectTrigger
            id="office-task-sort-select"
            className="w-full"
            data-testid="office-task-sort-select"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {SORT_FIELDS.map((option) => (
              <SelectItem
                key={option.value}
                value={option.value}
                className={controlSizingClassName("standard")}
              >
                {t(option.labelKey)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <ToggleGroup
        type="single"
        value={dir}
        onValueChange={(value) => {
          if (value === "asc" || value === "desc") onDirChange(value);
        }}
        variant="outline"
        className="w-full"
        aria-label={t("office:sort")}
      >
        <ToggleGroupItem
          value="asc"
          className={controlSizingClassName("standard", "flex-1 cursor-pointer gap-1.5")}
          data-testid="office-task-sort-asc"
        >
          <IconSortAscending className="size-4" aria-hidden="true" />
          {t("office:asc")}
        </ToggleGroupItem>
        <ToggleGroupItem
          value="desc"
          className={controlSizingClassName("standard", "flex-1 cursor-pointer gap-1.5")}
          data-testid="office-task-sort-desc"
        >
          <IconSortDescending className="size-4" aria-hidden="true" />
          {t("office:desc")}
        </ToggleGroupItem>
      </ToggleGroup>
    </div>
  );
}
