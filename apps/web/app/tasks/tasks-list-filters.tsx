import type { ReactNode } from "react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { IconSearch, IconX } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { TasksListArchiveMode } from "@/lib/tasks/tasks-list-query";
import { MultiSelectFilterSection } from "@/components/multi-select-filter-section";
import { toggleId } from "@/lib/kanban/workflow-selection";
import { TasksListArchiveModes } from "./tasks-list-archive-modes";
import { TasksListFiltersDrawer } from "./tasks-list-filters-drawer";

export type TasksListFilterProps = {
  searchQuery: string;
  onSearchChange: (value: string) => void;
  workflowIds: string[];
  onWorkflowChange: (ids: string[]) => void;
  repositoryIds: string[];
  onRepositoryChange: (ids: string[]) => void;
  workflows: ReadonlyArray<{ id: string; name: string }>;
  repositories: ReadonlyArray<{ id: string; name: string }>;
  onClearFilters: () => void;
};

export function TasksListFilters(
  props: TasksListFilterProps & {
    archiveMode: TasksListArchiveMode;
    onArchiveModeChange: (mode: TasksListArchiveMode) => void;
    displayOptions: ReactNode;
    total: number;
    isLoading: boolean;
    toolbarInHeader?: boolean;
  },
) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const count = props.workflowIds.length + props.repositoryIds.length;
  const fields = <TasksListScopeFields {...props} />;
  return (
    <div className="space-y-3" data-testid="tasks-list-filters">
      <div className="flex flex-col gap-3 md:flex-row md:items-center">
        {(!props.toolbarInHeader || isMobile) && (
          <TasksListArchiveModes value={props.archiveMode} onChange={props.onArchiveModeChange} />
        )}
        <div className="flex min-w-0 flex-1 items-center gap-2">
          {(!props.toolbarInHeader || isMobile) && (
            <TaskListSearch value={props.searchQuery} onChange={props.onSearchChange} />
          )}
          {isMobile ? (
            <TasksListFiltersDrawer count={count}>{fields}</TasksListFiltersDrawer>
          ) : (
            <span className="shrink-0 text-xs tabular-nums text-muted-foreground">
              {!props.isLoading && t("tasks:filteredCount", { count: props.total })}
            </span>
          )}
        </div>
      </div>
      {!isMobile && !props.toolbarInHeader && (
        <div className="flex flex-wrap items-center justify-between gap-3">
          {fields}
          {props.displayOptions}
        </div>
      )}
      <TaskListAppliedScope {...props} />
    </div>
  );
}

function TaskListSearch({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const { t } = useTranslation();
  return (
    <div className="relative min-w-0 flex-1">
      <IconSearch
        className="pointer-events-none absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
        aria-hidden="true"
      />
      <Input
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={t("kanban:searchTasksPlaceholder")}
        aria-label={t("kanban:searchTasksPlaceholder")}
        data-testid="tasks-list-search"
        className={controlSizingClassName("standard", "pl-8 pr-11")}
      />
      {value && (
        <Button
          variant="ghost"
          size="icon"
          onClick={() => onChange("")}
          aria-label={t("tasks:clearSearch")}
          className="absolute right-0 top-0 size-11 cursor-pointer md:size-7 [@media(pointer:coarse)]:size-11"
        >
          <IconX className="size-4" aria-hidden="true" />
        </Button>
      )}
    </div>
  );
}

export function TasksListScopeFields(props: TasksListFilterProps) {
  const { t } = useTranslation();
  const hasFilters = Boolean(
    props.searchQuery || props.workflowIds.length > 0 || props.repositoryIds.length > 0,
  );
  return (
    <div className="flex flex-col gap-3 md:flex-row md:flex-wrap md:items-end">
      <TaskListScopeSelect
        label={t("kanban:workflow")}
        value={props.workflowIds}
        onChange={props.onWorkflowChange}
        options={props.workflows}
        allLabel={t("kanban:allWorkflowsTitleCase")}
        unavailableLabel={t("tasks:workflowUnavailable")}
        testId="tasks-list-workflow-filter"
      />
      <TaskListScopeSelect
        label={t("kanban:repository")}
        value={props.repositoryIds}
        onChange={props.onRepositoryChange}
        options={props.repositories}
        allLabel={t("kanban:allRepositories")}
        unavailableLabel={t("tasks:repositoryUnavailable")}
        testId="tasks-list-repository-filter"
      />
      {hasFilters && (
        <Button
          variant="ghost"
          onClick={props.onClearFilters}
          className={controlSizingClassName(
            "standard",
            "cursor-pointer justify-start md:justify-center",
          )}
          data-testid="tasks-list-clear-filters"
        >
          {t("tasks:clearFilters")}
        </Button>
      )}
    </div>
  );
}

function TaskListScopeSelect({
  label,
  value,
  onChange,
  options,
  allLabel,
  unavailableLabel,
  testId,
}: {
  label: string;
  value: string[];
  onChange: (ids: string[]) => void;
  options: ReadonlyArray<{ id: string; name: string }>;
  allLabel: string;
  unavailableLabel: string;
  testId: string;
}) {
  const names = new Map(options.map((item) => [item.id, item.name]));
  const summary =
    value.length === 0 ? allLabel : value.map((id) => names.get(id) ?? unavailableLabel).join(", ");
  return (
    <div className="min-w-0 space-y-1 md:w-52">
      <label className="text-xs text-muted-foreground" id={`${testId}-label`}>
        {label}
      </label>
      <Popover>
        <PopoverTrigger asChild>
          <Button
            variant="outline"
            aria-labelledby={`${testId}-label`}
            data-testid={testId}
            className={controlSizingClassName(
              "standard",
              "w-full cursor-pointer justify-start overflow-hidden",
            )}
          >
            <span className="truncate">{summary}</span>
          </Button>
        </PopoverTrigger>
        <PopoverContent align="start" className="max-h-80 w-64 overflow-y-auto p-3">
          <MultiSelectFilterSection
            label={label}
            allLabel={allLabel}
            testIdPrefix={`${testId}-menu`}
            options={[...options]}
            selectedIds={value}
            rowClassName="flex min-h-11 items-center gap-3 cursor-pointer pointer-fine:min-h-0 md:gap-2"
            onToggle={(id) => onChange(toggleId(value, id))}
            onClear={() => onChange([])}
          />
        </PopoverContent>
      </Popover>
    </div>
  );
}

function AppliedChip({
  label,
  removeLabel,
  onRemove,
}: {
  label: string;
  removeLabel: string;
  onRemove: () => void;
}) {
  return (
    <Button
      variant="outline"
      onClick={onRemove}
      aria-label={removeLabel}
      className={controlSizingClassName("standard", "max-w-full cursor-pointer gap-2 text-xs")}
    >
      <span className="truncate">{label}</span>
      <IconX className="size-3 shrink-0" aria-hidden="true" />
    </Button>
  );
}

function TaskListAppliedScope(props: TasksListFilterProps) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap gap-2 empty:hidden" data-testid="tasks-list-applied-filters">
      {props.workflowIds.map((id) => (
        <AppliedChip
          key={`workflow-${id}`}
          label={t("tasks:appliedWorkflow", {
            name: props.workflows.find((w) => w.id === id)?.name ?? t("tasks:workflowUnavailable"),
          })}
          removeLabel={t("tasks:removeWorkflowFilter")}
          onRemove={() => props.onWorkflowChange(props.workflowIds.filter((x) => x !== id))}
        />
      ))}
      {props.repositoryIds.map((id) => (
        <AppliedChip
          key={`repository-${id}`}
          label={t("tasks:appliedRepository", {
            name:
              props.repositories.find((r) => r.id === id)?.name ?? t("tasks:repositoryUnavailable"),
          })}
          removeLabel={t("tasks:removeRepositoryFilter")}
          onRemove={() => props.onRepositoryChange(props.repositoryIds.filter((x) => x !== id))}
        />
      ))}
    </div>
  );
}
