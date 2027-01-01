"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { IconPlus, IconSearch, IconList, IconColumns3, IconListTree } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Input } from "@kandev/ui/input";
import { Separator } from "@kandev/ui/separator";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { Checkbox } from "@kandev/ui/checkbox";
import { Label } from "@kandev/ui/label";
import type {
  TaskFilterState,
  TaskViewMode,
  TaskSortField,
  TaskSortDir,
  TaskGroupBy,
} from "@/lib/state/slices/office/types";
import { TaskFilters } from "./task-filters";
import { TaskSort } from "./task-sort";
import { TaskGroup } from "./task-group";
import { useTranslation } from "react-i18next";

const VIEW_BUTTON_CLASS = controlSizingClassName("icon", "phone-action cursor-pointer");

type IssuesToolbarProps = {
  viewMode: TaskViewMode;
  nestingEnabled: boolean;
  filters: TaskFilterState;
  sortField: TaskSortField;
  sortDir: TaskSortDir;
  groupBy: TaskGroupBy;
  showSystem: boolean;
  onViewModeChange: (mode: TaskViewMode) => void;
  onToggleNesting: () => void;
  onFilterChange: (filters: Partial<TaskFilterState>) => void;
  onSortFieldChange: (field: TaskSortField) => void;
  onSortDirChange: (dir: TaskSortDir) => void;
  onGroupByChange: (groupBy: TaskGroupBy) => void;
  onSearchChange: (search: string) => void;
  onShowSystemChange: (next: boolean) => void;
  onNewIssue?: () => void;
};

function ViewModeToggles({
  viewMode,
  nestingEnabled,
  onViewModeChange,
  onToggleNesting,
}: {
  viewMode: TaskViewMode;
  nestingEnabled: boolean;
  onViewModeChange: (mode: TaskViewMode) => void;
  onToggleNesting: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            aria-label={t("office:listView")}
            aria-pressed={viewMode === "list"}
            variant={viewMode === "list" ? "secondary" : "ghost"}
            size="icon-sm"
            className={VIEW_BUTTON_CLASS}
            onClick={() => onViewModeChange("list")}
          >
            <IconList className="h-4 w-4" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>{t("office:listView")}</TooltipContent>
      </Tooltip>
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            data-testid="task-view-board"
            aria-label={t("office:boardView")}
            aria-pressed={viewMode === "board"}
            variant={viewMode === "board" ? "secondary" : "ghost"}
            size="icon-sm"
            className={VIEW_BUTTON_CLASS}
            onClick={() => onViewModeChange("board")}
          >
            <IconColumns3 className="h-4 w-4" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>{t("office:boardView")}</TooltipContent>
      </Tooltip>
      <Separator orientation="vertical" className="hidden md:block h-6 mx-1" />
      {viewMode === "list" && (
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              aria-label={t("office:toggleNesting")}
              aria-pressed={nestingEnabled}
              variant={nestingEnabled ? "secondary" : "ghost"}
              size="icon-sm"
              className={VIEW_BUTTON_CLASS}
              onClick={onToggleNesting}
            >
              <IconListTree className="h-4 w-4" />
            </Button>
          </TooltipTrigger>
          <TooltipContent>{t("office:toggleNesting")}</TooltipContent>
        </Tooltip>
      )}
    </>
  );
}

export function TasksToolbar({
  viewMode,
  nestingEnabled,
  filters,
  sortField,
  sortDir,
  groupBy,
  showSystem,
  onViewModeChange,
  onToggleNesting,
  onFilterChange,
  onSortFieldChange,
  onSortDirChange,
  onGroupByChange,
  onSearchChange,
  onShowSystemChange,
  onNewIssue,
}: IssuesToolbarProps) {
  const { t } = useTranslation();
  const [searchValue, setSearchValue] = useState(filters.search);
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const handleSearchInput = useCallback(
    (e: React.ChangeEvent<HTMLInputElement>) => {
      const val = e.target.value;
      setSearchValue(val);
      if (debounceRef.current) clearTimeout(debounceRef.current);
      debounceRef.current = setTimeout(() => onSearchChange(val), 250);
    },
    [onSearchChange],
  );

  useEffect(() => {
    return () => {
      if (debounceRef.current) clearTimeout(debounceRef.current);
    };
  }, []);

  return (
    <div className="flex flex-wrap items-center gap-2 md:flex-nowrap">
      <Button
        className={controlSizingClassName("standard", "phone-action cursor-pointer")}
        onClick={onNewIssue}
      >
        <IconPlus className="h-4 w-4 mr-1" />
        {t("office:newTask")}
      </Button>
      <div className="relative order-2 w-full min-w-0 md:order-none md:w-auto md:max-w-[300px] md:flex-1">
        <IconSearch className="absolute left-2.5 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
        <Input
          placeholder={t("office:searchTasks")}
          className={controlSizingClassName("standard", "pl-8")}
          value={searchValue}
          onChange={handleSearchInput}
        />
      </div>
      <Label className="flex items-center gap-2 text-xs text-muted-foreground cursor-pointer select-none max-md:min-h-[44px] [@media(any-pointer:coarse)]:min-h-[44px]">
        <Checkbox
          checked={showSystem}
          onCheckedChange={(v) => onShowSystemChange(v === true)}
          className="cursor-pointer"
        />
        {t("office:showSystemTasks")}
      </Label>
      <div className="order-3 flex w-full flex-wrap items-center md:gap-1 md:order-none md:ml-auto md:w-auto md:flex-nowrap">
        <ViewModeToggles
          viewMode={viewMode}
          nestingEnabled={nestingEnabled}
          onViewModeChange={onViewModeChange}
          onToggleNesting={onToggleNesting}
        />
        <TaskFilters filters={filters} onFilterChange={onFilterChange} />
        <TaskSort
          field={sortField}
          dir={sortDir}
          onFieldChange={onSortFieldChange}
          onDirChange={onSortDirChange}
        />
        {viewMode === "list" && <TaskGroup groupBy={groupBy} onGroupByChange={onGroupByChange} />}
      </div>
    </div>
  );
}
