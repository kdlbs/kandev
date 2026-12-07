"use client";

import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { Separator } from "@kandev/ui/separator";
import { useAppStore } from "@/components/state-provider";
import {
  selectOfficeAgentProfiles,
  selectOfficeProjects,
} from "@/lib/state/slices/office/selectors";
import type {
  TaskFilterState,
  OfficeTaskStatus,
  OfficeTaskPriority,
} from "@/lib/state/slices/office/types";
import { StatusIcon } from "./status-icon";
import { PRIORITY_LABEL_KEYS, STATUS_LABEL_KEYS } from "../lib/label-keys";
import { useTranslation } from "react-i18next";
import type { ReactNode } from "react";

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

function toggleInArray<T>(values: T[], value: T): T[] {
  return values.includes(value) ? values.filter((item) => item !== value) : [...values, value];
}

function FilterOption({
  checked,
  label,
  onChange,
  testId,
  icon,
}: {
  checked: boolean;
  label: string;
  onChange: () => void;
  testId?: string;
  icon?: ReactNode;
}) {
  return (
    <label className="flex min-h-11 cursor-pointer items-center gap-2 rounded-md px-2 text-sm hover:bg-muted/70">
      <Checkbox checked={checked} onCheckedChange={onChange} data-testid={testId} />
      {icon && <span aria-hidden="true">{icon}</span>}
      <span className="min-w-0 flex-1 truncate">{label}</span>
    </label>
  );
}

type FilterChoice = { value: string; label: string; checked: boolean; icon?: ReactNode };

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

type FilterChoicesOptions = {
  filters: TaskFilterState;
  statuses: Array<{ value: OfficeTaskStatus; label: string }>;
  priorities: Array<{ value: OfficeTaskPriority; label: string }>;
  agents: ReturnType<typeof selectOfficeAgentProfiles>;
  projects: ReturnType<typeof selectOfficeProjects>;
  t: ReturnType<typeof useTranslation>["t"];
};

function makeFilterChoices({
  filters,
  statuses,
  priorities,
  agents,
  projects,
  t,
}: FilterChoicesOptions) {
  return {
    statuses: statuses.map((status) => ({
      value: status.value,
      label: status.label,
      checked: filters.statuses.includes(status.value),
      icon: <StatusIcon status={status.value} className="h-3.5 w-3.5 shrink-0" />,
    })),
    priorities: priorities.map((priority) => ({
      value: priority.value,
      label: priority.label,
      checked: filters.priorities.includes(priority.value),
    })),
    assignees: [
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
    ],
    projects: [
      {
        value: "__unassigned__",
        label: t("office:noProject"),
        checked: filters.projectIds.includes("__unassigned__"),
      },
      ...projects.map((project) => ({
        value: project.id,
        label: project.name,
        checked: filters.projectIds.includes(project.id),
      })),
    ],
  };
}

export function TaskFilters({ filters, onFilterChange }: TaskFiltersProps) {
  const { t } = useTranslation();
  const meta = useAppStore((s) => s.office.meta);
  const agents = useAppStore(selectOfficeAgentProfiles);
  const projects = useAppStore(selectOfficeProjects);
  const statuses = meta
    ? meta.statuses.map((status) => ({ value: status.id as OfficeTaskStatus, label: status.label }))
    : FALLBACK_STATUSES.map((status) => ({ value: status.value, label: t(status.labelKey) }));
  const priorities = meta
    ? meta.priorities.map((priority) => ({
        value: priority.id as OfficeTaskPriority,
        label: priority.label,
      }))
    : FALLBACK_PRIORITIES.map((priority) => ({
        value: priority.value,
        label: t(priority.labelKey),
      }));
  const choices = makeFilterChoices({ filters, statuses, priorities, agents, projects, t });
  const activeCount =
    filters.statuses.length +
    filters.priorities.length +
    filters.assigneeIds.length +
    filters.projectIds.length;

  return (
    <div className="space-y-3" data-testid="office-task-filter-controls">
      <FilterSection
        title={t("common:status")}
        choices={choices.statuses}
        onChange={(value) =>
          onFilterChange({ statuses: toggleInArray(filters.statuses, value as OfficeTaskStatus) })
        }
      />
      <Separator />
      <FilterSection
        title={t("office:priority")}
        choices={choices.priorities}
        onChange={(value) =>
          onFilterChange({
            priorities: toggleInArray(filters.priorities, value as OfficeTaskPriority),
          })
        }
      />
      {agents.length > 0 && (
        <>
          <Separator />
          <FilterSection
            title={t("office:assignee")}
            choices={choices.assignees}
            onChange={(value) =>
              onFilterChange({ assigneeIds: toggleInArray(filters.assigneeIds, value) })
            }
          />
        </>
      )}
      {projects.length > 0 && (
        <>
          <Separator />
          <FilterSection
            title={t("office:project")}
            choices={choices.projects}
            onChange={(value) =>
              onFilterChange({ projectIds: toggleInArray(filters.projectIds, value) })
            }
          />
        </>
      )}
      {activeCount > 0 && (
        <Button
          variant="ghost"
          className="min-h-11 w-full cursor-pointer"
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
