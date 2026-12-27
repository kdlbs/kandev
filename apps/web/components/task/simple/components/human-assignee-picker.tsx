"use client";

import { useMemo, type Ref } from "react";
import { Combobox } from "@/components/combobox";
import { useAppStore } from "@/components/state-provider";
import { updateTask } from "@/lib/api/domains/office-extended-api";
import { useOptimisticTaskMutation } from "@/hooks/use-optimistic-task-mutation";
import type { Task } from "@/app/office/tasks/[id]/types";
import type { Person } from "@/hooks/domains/users/use-assignable-people";
import { useTranslation } from "react-i18next";
import {
  buildHumanAssigneeOptions,
  HUMAN_ASSIGNEE_UNASSIGNED,
  resolveHumanAssigneeName,
} from "@/components/task/human-assignee-options";

type HumanAssigneePickerProps = {
  task: Task;
  people: Person[];
  ready: boolean;
  nameFor: (userId: string) => string;
  refresh: () => void;
  triggerRef?: Ref<HTMLButtonElement>;
};

/**
 * The human assignee: who on the team owns this task.
 *
 * Deliberately separate from AssigneePicker, which sets the agent that runs
 * the task. The two are independent — a task can be assigned to a person and
 * a runner at once — so this control never touches the agent assignee.
 */
export function HumanAssigneePicker({
  task,
  people,
  ready,
  nameFor,
  refresh,
  triggerRef,
}: HumanAssigneePickerProps) {
  const { t } = useTranslation();
  const currentUser = useAppStore((s) => s.auth.user);
  const mutate = useOptimisticTaskMutation();

  const assignee = task.assigneeUserId ?? "";
  const viewer = useMemo(
    () =>
      currentUser ? { id: currentUser.id, name: currentUser.display_name || currentUser.id } : null,
    [currentUser],
  );
  const options = useMemo(
    () =>
      buildHumanAssigneeOptions({
        variant: "office",
        people,
        ready,
        assignee,
        viewer,
        nameFor,
        labels: { unassigned: t("task:unassigned"), assignToMe: t("task:assignToMe") },
      }),
    [people, ready, assignee, viewer, nameFor, t],
  );
  const ownerName = resolveHumanAssigneeName({ assignee, viewer, nameFor });
  const stateLabel = assignee
    ? t("task:assignedToName", { name: ownerName })
    : t("task:unassigned");

  const apply = async (choice: string) => {
    const next = choice === HUMAN_ASSIGNEE_UNASSIGNED ? "" : choice;
    if (next === assignee) return;
    try {
      await mutate(task.id, { assigneeUserId: next || undefined }, () =>
        updateTask(task.id, { assignee_user_id: next }),
      );
    } catch {
      /* toast already raised; refresh candidates for recovery */
      refresh();
    }
  };

  return (
    <Combobox
      options={options}
      value={assignee || HUMAN_ASSIGNEE_UNASSIGNED}
      onValueChange={(next) => void apply(next)}
      ariaLabel={stateLabel}
      placeholder={t("task:unassigned")}
      searchPlaceholder={t("task:searchPeople")}
      emptyMessage={t("task:noPeopleFound")}
      triggerClassName="h-7 w-auto max-w-full min-w-0 justify-end px-2"
      touchTarget
      popoverAlign="end"
      testId="human-assignee-picker-trigger"
      triggerRef={triggerRef}
    />
  );
}
