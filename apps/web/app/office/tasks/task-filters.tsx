"use client";

import { IconFilter } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { Separator } from "@kandev/ui/separator";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useAppStore } from "@/components/state-provider";
import type {
  TaskFilterState,
  OfficeTaskStatus,
  OfficeTaskPriority,
} from "@/lib/state/slices/office/types";
import { selectOfficeProjects } from "@/lib/state/slices/office/selectors";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { StatusIcon } from "./status-icon";
import { PRIORITY_LABEL_KEYS, STATUS_LABEL_KEYS } from "../lib/label-keys";
import { useTranslation } from "react-i18next";

// `labelKey`, not `label` — module scope, so a `t()` here would freeze at the
// boot locale; the component resolves at render. The `value`s are the wire
// status/priority ids and stay untranslated.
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

type IssueFiltersProps = {
  filters: TaskFilterState;
  onFilterChange: (filters: Partial<TaskFilterState>) => void;
};

function toggleInArray<T>(arr: T[], value: T): T[] {
  return arr.includes(value) ? arr.filter((v) => v !== value) : [...arr, value];
}

function ProjectFilter({ filters, onFilterChange }: IssueFiltersProps) {
  const { t } = useTranslation();
  const projects = useAppStore(selectOfficeProjects);
  const projectId = filters.projectIds[0] ?? "";
  return (
    <label className="flex flex-col gap-1 text-xs font-medium">
      {t("office:project")}
      <select
        className={controlSizingClassName(
          "standard",
          "w-full rounded border bg-background px-2 text-sm",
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

export function TaskFilters({ filters, onFilterChange }: IssueFiltersProps) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const activeCount =
    filters.statuses.length +
    filters.priorities.length +
    filters.assigneeIds.length +
    filters.projectIds.length;
  const label = t("office:filter");
  const trigger = (
    <Button
      aria-label={label}
      variant={activeCount > 0 ? "secondary" : "ghost"}
      size="icon"
      className={controlSizingClassName("icon", "phone-action relative cursor-pointer")}
    >
      <IconFilter className="size-4" aria-hidden="true" />
      {activeCount > 0 && (
        <span className="absolute -top-1 -right-1 flex size-4 items-center justify-center rounded-full bg-primary text-[10px] text-primary-foreground">
          {activeCount}
        </span>
      )}
    </Button>
  );
  const fields = (
    <FilterFields filters={filters} onFilterChange={onFilterChange} activeCount={activeCount} />
  );
  if (isMobile || !isFinePointer) {
    return (
      <Drawer>
        <DrawerTrigger asChild>{trigger}</DrawerTrigger>
        <DrawerContent
          aria-describedby={undefined}
          className="data-[vaul-drawer-direction=bottom]:max-h-[85dvh]"
        >
          <DrawerHeader className="shrink-0">
            <DrawerTitle>{label}</DrawerTitle>
          </DrawerHeader>
          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-2">
            {fields}
          </div>
          <DrawerFooter className="shrink-0 pb-[max(1rem,env(safe-area-inset-bottom))]">
            <DrawerClose asChild>
              <Button className={controlSizingClassName("standard", "cursor-pointer")}>
                {t("task:done")}
              </Button>
            </DrawerClose>
          </DrawerFooter>
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Popover>
      <Tooltip>
        <TooltipTrigger asChild>
          <PopoverTrigger asChild>{trigger}</PopoverTrigger>
        </TooltipTrigger>
        <TooltipContent>{label}</TooltipContent>
      </Tooltip>
      <PopoverContent
        className="w-56 max-h-[var(--radix-popover-content-available-height)] overflow-y-auto p-3"
        align="end"
      >
        {fields}
      </PopoverContent>
    </Popover>
  );
}

function FilterFields({
  filters,
  onFilterChange,
  activeCount,
}: IssueFiltersProps & { activeCount: number }) {
  const { t } = useTranslation();
  const meta = useAppStore((s) => s.office.meta);
  const STATUSES = meta
    ? meta.statuses.map((s) => ({ value: s.id as OfficeTaskStatus, label: s.label }))
    : FALLBACK_STATUSES.map((s) => ({ value: s.value, label: t(s.labelKey) }));
  const PRIORITIES = meta
    ? meta.priorities.map((p) => ({ value: p.id as OfficeTaskPriority, label: p.label }))
    : FALLBACK_PRIORITIES.map((p) => ({ value: p.value, label: t(p.labelKey) }));

  return (
    <>
      <ProjectFilter filters={filters} onFilterChange={onFilterChange} />
      <Separator className="my-2" />
      <p className="text-xs font-medium mb-2">{t("common:status")}</p>
      <div className="flex flex-col gap-1.5">
        {STATUSES.map((s) => (
          <label
            key={s.value}
            className="flex items-center gap-2 text-sm cursor-pointer max-md:min-h-[44px] [@media(any-pointer:coarse)]:min-h-[44px]"
          >
            <Checkbox
              checked={filters.statuses.includes(s.value)}
              onCheckedChange={() =>
                onFilterChange({ statuses: toggleInArray(filters.statuses, s.value) })
              }
              className="cursor-pointer"
            />
            <StatusIcon status={s.value} className="h-3.5 w-3.5" />
            {s.label}
          </label>
        ))}
      </div>
      <Separator className="my-2" />
      <p className="text-xs font-medium mb-2">{t("office:priority")}</p>
      <div className="flex flex-col gap-1.5">
        {PRIORITIES.map((p) => (
          <label
            key={p.value}
            className="flex items-center gap-2 text-sm cursor-pointer max-md:min-h-[44px] [@media(any-pointer:coarse)]:min-h-[44px]"
          >
            <Checkbox
              checked={filters.priorities.includes(p.value)}
              onCheckedChange={() =>
                onFilterChange({ priorities: toggleInArray(filters.priorities, p.value) })
              }
              className="cursor-pointer"
            />
            {p.label}
          </label>
        ))}
      </div>
      {activeCount > 0 && (
        <>
          <Separator className="my-2" />
          <Button
            variant="ghost"
            size="sm"
            className={controlSizingClassName("standard", "w-full cursor-pointer")}
            onClick={() =>
              onFilterChange({ statuses: [], priorities: [], assigneeIds: [], projectIds: [] })
            }
          >
            {t("office:clearFilters")}
          </Button>
        </>
      )}
    </>
  );
}
