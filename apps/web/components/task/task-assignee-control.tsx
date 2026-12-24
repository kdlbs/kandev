"use client";

import { useMemo, useRef, useState } from "react";
import { toast } from "@/lib/toast/sonner";
import { useTranslation } from "react-i18next";
import { Combobox } from "@/components/combobox";
import { useAppStore } from "@/components/state-provider";
import { useTaskAssignees } from "@/hooks/domains/users/use-task-assignees";
import { useRestoreFocusWhenPickerHides } from "@/hooks/use-restore-focus-when-picker-hides";
import { updateTask } from "@/lib/api/domains/kanban-api";
import { canShowHumanAssignee } from "@/lib/auth/human-assignee";
import {
  buildHumanAssigneeOptions,
  HUMAN_ASSIGNEE_UNASSIGNED,
  resolveHumanAssigneeName,
  shouldShowHumanAssignee,
} from "./human-assignee-options";

type Props = {
  taskId?: string | null;
  workspaceId?: string | null;
  isArchived?: boolean;
};

/**
 * The human assignee for a kanban task, in the task top bar.
 *
 * No optimistic patch: the backend publishes `task.updated` with the new
 * `assignee_user_id` and the single kanban mapper puts it back into the store,
 * which is the same path every other top-bar mutation relies on.
 */
export function TaskAssigneeControl({ taskId, workspaceId, isArchived }: Props) {
  const { t } = useTranslation();
  const showHumanAssignee = useAppStore((s) => canShowHumanAssignee(s.auth));
  const currentUser = useAppStore((s) => s.auth.user);
  // Read from the store rather than through props: `task.updated` lands the
  // new assignee there, so another person taking the task over shows up here
  // without a refetch, and there is no prop chain to drop a hop in.
  const assigneeUserId = useAppStore(
    (s) => s.kanban.tasks.find((entry: { id: string }) => entry.id === taskId)?.assigneeUserId,
  );
  const enabled = showHumanAssignee && Boolean(taskId) && !isArchived;
  const { people, ready, nameFor, refresh } = useTaskAssignees(workspaceId, {
    enabled,
    taskId,
  });
  const [pending, setPending] = useState(false);
  const triggerRef = useRef<HTMLButtonElement | null>(null);

  const assignee = assigneeUserId ?? "";
  const viewer = useMemo(
    () =>
      currentUser ? { id: currentUser.id, name: currentUser.display_name || currentUser.id } : null,
    [currentUser],
  );
  const show =
    enabled &&
    Boolean(currentUser) &&
    Boolean(taskId) &&
    shouldShowHumanAssignee({ assignee, ready, people, viewerId: currentUser?.id });
  useRestoreFocusWhenPickerHides(show, triggerRef);

  const options = useMemo(
    () =>
      buildHumanAssigneeOptions({
        variant: "topbar",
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

  // With authentication disabled every visitor is the same anonymous user, so
  // there is nobody to assign to and the control would be a choice that cannot
  // mean anything.
  if (!show || !currentUser || !taskId) return null;

  const apply = async (choice: string) => {
    const next = choice === HUMAN_ASSIGNEE_UNASSIGNED ? "" : choice;
    if (next === assignee) return;
    setPending(true);
    try {
      await updateTask(taskId, { assignee_user_id: next });
    } catch (err) {
      // The server refuses an assignee who cannot reach the workspace, with a
      // message written to be shown as-is.
      toast.error(err instanceof Error ? err.message : t("task:updateFailed"));
      refresh();
    } finally {
      setPending(false);
    }
  };

  return (
    <Combobox
      options={options}
      value={assignee || HUMAN_ASSIGNEE_UNASSIGNED}
      onValueChange={(next) => void apply(next)}
      loading={pending}
      ariaLabel={stateLabel}
      triggerTooltip={stateLabel}
      showChevron={false}
      placeholder={t("task:unassigned")}
      searchPlaceholder={t("task:searchPeople")}
      emptyMessage={t("task:noPeopleFound")}
      triggerClassName="h-7 w-7 justify-center gap-0 p-0 [@media(pointer:coarse)]:min-w-11"
      popoverAlign="end"
      testId="task-assignee-control"
      triggerRef={triggerRef}
    />
  );
}
