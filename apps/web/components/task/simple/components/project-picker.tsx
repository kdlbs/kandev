"use client";

import { useMemo } from "react";
import { Combobox, type ComboboxOption } from "@/components/combobox";
import { useAppStore } from "@/components/state-provider";
import { selectOfficeProjects } from "@/lib/state/slices/office/selectors";
import { updateTask } from "@/lib/api/domains/office-extended-api";
import { useOptimisticTaskMutation } from "@/hooks/use-optimistic-task-mutation";
import type { Task } from "@/app/office/tasks/[id]/types";
import { useTranslation } from "react-i18next";

type ProjectPickerProps = {
  task: Task;
  touchSized?: boolean;
  rowTreatment?: boolean;
};

const NO_PROJECT = "__none__";

function projectTriggerClassName(touchSized: boolean, rowTreatment: boolean): string {
  if (rowTreatment && touchSized) {
    return "h-11 w-full min-w-0 justify-between overflow-hidden px-1.5 text-xs";
  }
  if (rowTreatment) return "h-7 w-full min-w-0 justify-between overflow-hidden px-1.5 text-xs";
  if (touchSized) return "h-11 w-full justify-end px-2";
  return "h-7 w-full justify-end px-2";
}

export function ProjectPicker({
  task,
  touchSized = false,
  rowTreatment = false,
}: ProjectPickerProps) {
  const { t } = useTranslation();
  const projects = useAppStore(selectOfficeProjects);
  const mutate = useOptimisticTaskMutation();

  const options = useMemo<ComboboxOption[]>(() => {
    const noOpt: ComboboxOption = {
      value: NO_PROJECT,
      label: t("task:noProject"),
      keywords: ["none"],
      renderLabel: () => <span className="text-muted-foreground">{t("task:noProject")}</span>,
    };
    const projectOpts = projects.map<ComboboxOption>((p) => ({
      value: p.id,
      label: p.name,
      keywords: [p.name],
      renderTriggerLabel: rowTreatment
        ? () => (
            <span className="truncate" title={p.name}>
              {p.name}
            </span>
          )
        : undefined,
      renderLabel: () => (
        <span className="flex items-center gap-2">
          {p.color && (
            <span
              className="h-2.5 w-2.5 rounded-sm shrink-0"
              style={{ backgroundColor: p.color }}
            />
          )}
          <span>{p.name}</span>
        </span>
      ),
    }));
    return [noOpt, ...projectOpts];
  }, [projects, rowTreatment, t]);

  const currentValue = task.projectId || NO_PROJECT;

  const handleSelect = async (next: string) => {
    const sendValue = next === NO_PROJECT || next === "" ? "" : next;
    if (sendValue === (task.projectId ?? "")) return;
    const matched = projects.find((p) => p.id === sendValue);
    try {
      await mutate(
        task.id,
        {
          projectId: sendValue || undefined,
          projectName: matched?.name,
          projectColor: matched?.color,
        },
        () => updateTask(task.id, { project_id: sendValue }),
      );
    } catch {
      /* toast already raised */
    }
  };

  return (
    <Combobox
      options={options}
      value={currentValue}
      onValueChange={handleSelect}
      ariaLabel={t("office:project")}
      placeholder={t("task:noProject")}
      searchPlaceholder={t("task:searchProjects")}
      emptyMessage={t("task:noProjectsFound")}
      triggerClassName={projectTriggerClassName(touchSized, rowTreatment)}
      popoverAlign="end"
      testId="project-picker-trigger"
      touchTarget={touchSized}
    />
  );
}
