"use client";

import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Separator } from "@kandev/ui/separator";
import { useAppStore } from "@/components/state-provider";
import {
  selectOfficeAgentProfiles,
  selectOfficeProjects,
} from "@/lib/state/slices/office/selectors";
import type {
  OfficeTaskPriority,
  OfficeTaskStatus,
  TaskFilterState,
} from "@/lib/state/slices/office/types";
import { useTranslation } from "react-i18next";
import type { ReactNode } from "react";
import { PRIORITY_LABEL_KEYS, STATUS_LABEL_KEYS } from "../lib/label-keys";
import { StatusIcon } from "./status-icon";

const FALLBACK_STATUSES: { value: OfficeTaskStatus; labelKey: string }[] = [
  { value: "backlog", labelKey: STATUS_LABEL_KEYS.backlog },
  { value: "todo", labelKey: STATUS_LABEL_KEYS.todo },
  { value: "in_progress", labelKey: STATUS_LABEL_KEYS.in_progress },
  { value: "in_review", labelKey: STATUS_LABEL_KEYS.in_review },
  { value: "blocked", labelKey: STATUS_LABEL_KEYS.blocked },
  { value: "done", labelKey: STATUS_LABEL_KEYS.done },
  { value: "cancelled", labelKey: STATUS_LABEL_KEYS.cancelled },
];

const FALLBACK_PRIORITIES: { value: OfficeTaskPriority; labelKey: string }[] = (
  ["critical", "high", "medium", "low", "none"] as const
).map((value) => ({ value, labelKey: PRIORITY_LABEL_KEYS[value] }));

type TaskFiltersProps = {
  filters: TaskFilterState;
  onFilterChange: (filters: Partial<TaskFilterState>) => void;
};

type FilterChoice = { value: string; label: string; checked: boolean; icon?: ReactNode };

function toggleInArray<T>(values: T[], value: T): T[] {
  return values.includes(value) ? values.filter((item) => item !== value) : [...values, value];
}

function ProjectFilter({ filters, onFilterChange }: TaskFiltersProps) {
  const { t } = useTranslation();
  const projects = useAppStore(selectOfficeProjects);
  const projectId = filters.projectIds[0] ?? "";

  return (
    <label htmlFor="office-task-project-select" className="flex flex-col gap-1.5 text-sm">
      <span className="font-medium">{t("office:project")}</span>
      <select
        id="office-task-project-select"
        data-testid="office-task-project-select"
        className={controlSizingClassName(
          "standard",
          "w-full rounded border border-input bg-background px-2 text-sm",
        )}
        value={projectId}
        onChange={(event) =>
          onFilterChange({ projectIds: event.target.value ? [event.target.value] : [] })
        }
      >
        <option value="">{t("office:all")}</option>
        {projectId && !projects.some((project) => project.id === projectId) && (
          <option value={projectId} disabled>
            {t("common:unavailable")}
          </option>
        )}
        {projects.map((project) => (
          <option key={project.id} value={project.id}>
            {project.name}
          </option>
        ))}
      </select>
    </label>
  );
}

function FilterOption({
  checked,
  label,
  onChange,
  icon,
}: {
  checked: boolean;
  label: string;
  onChange: () => void;
  icon?: ReactNode;
}) {
  return (
    <label
      className={controlSizingClassName(
        "standard",
        "flex cursor-pointer items-center gap-2 rounded-md px-2 text-sm hover:bg-muted/70",
      )}
    >
      <Checkbox checked={checked} onCheckedChange={onChange} />
      {icon && <span aria-hidden="true">{icon}</span>}
      <span className="min-w-0 flex-1 truncate">{label}</span>
    </label>
  );
}

function FilterSection({
  title,
  choices,
  onChange,
}: {
  title: string;
  choices: FilterChoice[];
  onChange: (value: string) => void;
}) {
  return (
    <fieldset className="space-y-1">
      <legend className="px-2 text-xs font-medium text-muted-foreground">{title}</legend>
      {choices.map((choice) => (
        <FilterOption
          key={choice.value}
          checked={choice.checked}
          label={choice.label}
          icon={choice.icon}
          onChange={() => onChange(choice.value)}
        />
      ))}
    </fieldset>
  );
}

export function TaskFilters({ filters, onFilterChange }: TaskFiltersProps) {
  const { t } = useTranslation();
  const meta = useAppStore((state) => state.office.meta);
  const agents = useAppStore(selectOfficeAgentProfiles);
  const statuses = meta
    ? meta.statuses.map((status) => ({ value: status.id as OfficeTaskStatus, label: status.label }))
    : FALLBACK_STATUSES.map((status) => ({
        value: status.value,
        label: t(status.labelKey),
      }));
  const priorities = meta
    ? meta.priorities.map((priority) => ({
        value: priority.id as OfficeTaskPriority,
        label: priority.label,
      }))
    : FALLBACK_PRIORITIES.map((priority) => ({
        value: priority.value,
        label: t(priority.labelKey),
      }));
  const statusChoices: FilterChoice[] = statuses.map((status) => ({
    value: status.value,
    label: status.label,
    checked: filters.statuses.includes(status.value),
    icon: <StatusIcon status={status.value} className="size-3.5 shrink-0" />,
  }));
  const priorityChoices: FilterChoice[] = priorities.map((priority) => ({
    value: priority.value,
    label: priority.label,
    checked: filters.priorities.includes(priority.value),
  }));
  const assigneeChoices: FilterChoice[] = [
    {
      value: "__unassigned__",
      label: t("office:unassigned"),
      checked: filters.assigneeIds.includes("__unassigned__"),
    },
    ...agents.map((agent) => ({
      value: agent.id,
      label: agent.name,
      checked: filters.assigneeIds.includes(agent.id),
    })),
  ];
  const activeCount =
    filters.statuses.length +
    filters.priorities.length +
    filters.assigneeIds.length +
    filters.projectIds.length;

  return (
    <div className="space-y-3" data-testid="office-task-filter-controls">
      <ProjectFilter filters={filters} onFilterChange={onFilterChange} />
      <Separator />
      <FilterSection
        title={t("common:status")}
        choices={statusChoices}
        onChange={(value) =>
          onFilterChange({ statuses: toggleInArray(filters.statuses, value as OfficeTaskStatus) })
        }
      />
      <Separator />
      <FilterSection
        title={t("office:priority")}
        choices={priorityChoices}
        onChange={(value) =>
          onFilterChange({
            priorities: toggleInArray(filters.priorities, value as OfficeTaskPriority),
          })
        }
      />
      {(agents.length > 0 || filters.assigneeIds.length > 0) && (
        <>
          <Separator />
          <FilterSection
            title={t("office:assignee")}
            choices={assigneeChoices}
            onChange={(value) =>
              onFilterChange({ assigneeIds: toggleInArray(filters.assigneeIds, value) })
            }
          />
        </>
      )}
      {activeCount > 0 && (
        <Button
          variant="ghost"
          className={controlSizingClassName("standard", "w-full cursor-pointer")}
          onClick={() =>
            onFilterChange({ statuses: [], priorities: [], assigneeIds: [], projectIds: [] })
          }
        >
          {t("office:clearFilters")}
        </Button>
      )}
    </div>
  );
}
