import { useId, useState } from "react";
import { IconChevronRight } from "@tabler/icons-react";
import { Trans, useTranslation } from "react-i18next";
import { getArchiveCleanupSummary, hasWorktreeExecutor } from "./task-cleanup-summary";
import { TaskCleanupConsequences } from "./task-cleanup-consequences";

export function ArchiveHeading({ taskTitle }: { taskTitle?: string }) {
  const { t } = useTranslation();
  return (
    <span
      data-testid="task-confirmation-outcome"
      title={taskTitle}
      className="line-clamp-2 [overflow-wrap:anywhere]"
    >
      {taskTitle?.trim() ? t("task:archiveTaskConfirm", { taskTitle }) : t("task:archiveTaskTitle")}
    </span>
  );
}

export function ArchiveCleanup({ executorType }: { executorType?: string | null }) {
  const { t } = useTranslation();
  const id = useId();
  const [expanded, setExpanded] = useState(false);
  const summary = getArchiveCleanupSummary(executorType);
  if (!hasWorktreeExecutor(executorType))
    return <TaskCleanupConsequences summary={summary} compact />;
  return (
    <span
      className="block space-y-1.5 [overflow-wrap:anywhere]"
      data-testid="task-cleanup-consequences"
    >
      <span className="block" data-testid="task-cleanup-effects">
        <Trans i18nKey="task:archiveWorktreeWarning">
          Archiving <strong className="font-semibold text-foreground">deletes</strong> Git worktrees
          and <strong className="font-semibold text-foreground">local changes</strong> and stops
          running agent sessions.
        </Trans>
      </span>
      <button
        type="button"
        aria-expanded={expanded}
        aria-controls={id}
        className="flex min-h-11 cursor-pointer items-center gap-1 rounded-sm text-left font-medium text-foreground hover:underline focus-visible:ring-2 focus-visible:ring-ring md:pointer-fine:min-h-7"
        onKeyDown={(event) => {
          if (event.key === "Enter" || event.key === " ") event.stopPropagation();
        }}
        onClick={(event) => {
          event.stopPropagation();
          setExpanded((value) => !value);
        }}
      >
        <IconChevronRight
          aria-hidden="true"
          className={expanded ? "size-4 shrink-0 rotate-90" : "size-4 shrink-0"}
        />
        {t("task:archiveBranchDetails")}
      </button>
      <span
        id={id}
        hidden={!expanded}
        data-testid="task-cleanup-notes"
        className="text-muted-foreground"
      >
        {summary.notes[0]}
      </span>
    </span>
  );
}
