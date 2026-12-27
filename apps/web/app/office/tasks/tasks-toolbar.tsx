"use client";

import { useCallback, useEffect, useRef, useState, type ChangeEvent, type ReactNode } from "react";
import { IconAdjustmentsHorizontal, IconPlus, IconSearch } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Drawer, DrawerContent, DrawerHeader, DrawerTitle } from "@kandev/ui/drawer";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { TaskListingToolbarControls } from "@/components/task-listing-toolbar-controls";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type {
  TaskFilterState,
  TaskGroupBy,
  TaskSortDir,
  TaskSortField,
  TaskViewMode,
} from "@/lib/state/slices/office/types";
import { useTranslation } from "react-i18next";
import { TaskFilters } from "./task-filters";
import { TaskGroup } from "./task-group";
import { TaskSort } from "./task-sort";

type TasksToolbarProps = {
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

function TaskDisplayControls({
  viewMode,
  nestingEnabled,
  sortField,
  sortDir,
  groupBy,
  showSystem,
  onToggleNesting,
  onSortFieldChange,
  onSortDirChange,
  onGroupByChange,
  onShowSystemChange,
}: Pick<
  TasksToolbarProps,
  | "viewMode"
  | "nestingEnabled"
  | "sortField"
  | "sortDir"
  | "groupBy"
  | "showSystem"
  | "onToggleNesting"
  | "onSortFieldChange"
  | "onSortDirChange"
  | "onGroupByChange"
  | "onShowSystemChange"
>) {
  const { t } = useTranslation();
  const toggleLabelClassName = controlSizingClassName(
    "standard",
    "flex cursor-pointer items-center gap-2 rounded-md border border-border px-3 text-sm",
  );

  return (
    <div className="space-y-4" data-testid="office-task-display-controls">
      {viewMode === "list" && <TaskGroup groupBy={groupBy} onGroupByChange={onGroupByChange} />}
      <TaskSort
        field={sortField}
        dir={sortDir}
        onFieldChange={onSortFieldChange}
        onDirChange={onSortDirChange}
      />
      {viewMode === "list" && (
        <Label className={toggleLabelClassName}>
          <Checkbox checked={nestingEnabled} onCheckedChange={onToggleNesting} />
          {t("office:toggleNesting")}
        </Label>
      )}
      <Label className={toggleLabelClassName}>
        <Checkbox
          checked={showSystem}
          onCheckedChange={(checked) => onShowSystemChange(checked === true)}
        />
        {t("office:showSystemTasks")}
      </Label>
    </div>
  );
}

function MobileTaskToolbarActions({
  viewMode,
  onViewModeChange,
  filterContent,
  displayContent,
  onNewIssue,
}: {
  viewMode: TaskViewMode;
  onViewModeChange: TasksToolbarProps["onViewModeChange"];
  filterContent: ReactNode;
  displayContent: ReactNode;
  onNewIssue?: () => void;
}) {
  const { t } = useTranslation();
  const [settingsOpen, setSettingsOpen] = useState(false);

  return (
    <>
      <Button
        variant="outline"
        size="icon"
        aria-label={t("office:newTask")}
        data-testid="office-new-task-button"
        className="phone-action shrink-0 cursor-pointer"
        onClick={onNewIssue}
      >
        <IconPlus className="size-4" aria-hidden="true" />
      </Button>
      <Drawer open={settingsOpen} onOpenChange={setSettingsOpen}>
        <Button
          variant="outline"
          size="icon"
          aria-label={t("kanban:viewSettings")}
          aria-expanded={settingsOpen}
          data-testid="office-task-mobile-view-settings-trigger"
          className="phone-action shrink-0 cursor-pointer"
          onClick={() => setSettingsOpen(true)}
        >
          <IconAdjustmentsHorizontal className="size-4" aria-hidden="true" />
        </Button>
        <DrawerContent
          className="max-h-[85dvh] overflow-hidden"
          data-testid="office-task-mobile-view-settings"
        >
          <DrawerHeader className="shrink-0 text-left">
            <DrawerTitle>{t("kanban:viewSettings")}</DrawerTitle>
          </DrawerHeader>
          <div className="min-h-0 flex-1 overflow-y-auto px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
            <TaskListingToolbarControls
              view={viewMode}
              onViewChange={onViewModeChange}
              presentation="menu"
              filterContent={filterContent}
              displayContent={displayContent}
            />
          </div>
        </DrawerContent>
      </Drawer>
    </>
  );
}

function TaskSearchField({
  value,
  onChange,
}: {
  value: string;
  onChange: (event: ChangeEvent<HTMLInputElement>) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="relative min-w-0 flex-1 md:max-w-[300px]">
      <IconSearch className="absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
      <Input
        data-testid="office-task-search"
        aria-label={t("office:searchTasks")}
        placeholder={t("office:searchTasks")}
        className="pl-8"
        value={value}
        onChange={onChange}
      />
    </div>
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
}: TasksToolbarProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const [searchValue, setSearchValue] = useState(filters.search);
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => setSearchValue(filters.search), [filters.search]);
  useEffect(
    () => () => {
      if (debounceRef.current) clearTimeout(debounceRef.current);
    },
    [],
  );

  const handleSearchInput = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const value = event.target.value;
      setSearchValue(value);
      if (debounceRef.current) clearTimeout(debounceRef.current);
      debounceRef.current = setTimeout(() => onSearchChange(value), 250);
    },
    [onSearchChange],
  );
  const filterContent = <TaskFilters filters={filters} onFilterChange={onFilterChange} />;
  const displayContent = (
    <TaskDisplayControls
      viewMode={viewMode}
      nestingEnabled={nestingEnabled}
      sortField={sortField}
      sortDir={sortDir}
      groupBy={groupBy}
      showSystem={showSystem}
      onToggleNesting={onToggleNesting}
      onSortFieldChange={onSortFieldChange}
      onSortDirChange={onSortDirChange}
      onGroupByChange={onGroupByChange}
      onShowSystemChange={onShowSystemChange}
    />
  );
  const activeFilterCount =
    filters.statuses.length +
    filters.priorities.length +
    filters.assigneeIds.length +
    filters.projectIds.length;

  return (
    <div className="@container mb-4 min-w-0" data-testid="office-task-toolbar">
      <div className="flex flex-col gap-2 @min-[36rem]:flex-row @min-[36rem]:items-center">
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <TaskSearchField value={searchValue} onChange={handleSearchInput} />
          {isMobile ? (
            <MobileTaskToolbarActions
              viewMode={viewMode}
              onViewModeChange={onViewModeChange}
              filterContent={filterContent}
              displayContent={displayContent}
              onNewIssue={onNewIssue}
            />
          ) : (
            <Button className="shrink-0 cursor-pointer" onClick={onNewIssue}>
              <IconPlus className="mr-1 size-4" aria-hidden="true" />
              {t("office:newTask")}
            </Button>
          )}
        </div>
        {!isMobile && (
          <TaskListingToolbarControls
            view={viewMode}
            onViewChange={onViewModeChange}
            filterContent={filterContent}
            displayContent={displayContent}
            filterSummary={activeFilterCount > 0 ? String(activeFilterCount) : undefined}
          />
        )}
      </div>
    </div>
  );
}
