import { useRef, useState, type Ref } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import {
  useWorkspaceRunningOverviewTasks,
  type RunningTaskRead,
} from "@/hooks/domains/coordinator/use-workspace-running-tasks";
import type { RunningTaskSummary, OverviewBoard } from "@/lib/workspace-overview-summary";
import { linkToTask, linkToTasks } from "@/lib/links";
import { cn } from "@/lib/utils";

const linkClass =
  "inline-flex cursor-pointer items-center underline decoration-muted-foreground/60 underline-offset-4 hover:decoration-current max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";

export function WorkspaceOverviewRunning({ summary }: { summary: RunningTaskSummary }) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const [retry, setRetry] = useState(0);
  const disclosureRef = useRef<HTMLButtonElement>(null);
  const boardIds = summary.boardsWithRunning.map((board) => board.id);
  const reads = useWorkspaceRunningOverviewTasks(expanded, boardIds, retry);
  return (
    <section
      aria-labelledby="workspace-overview-running-heading"
      data-testid="workspace-overview-running"
      className="space-y-2"
    >
      <h2 id="workspace-overview-running-heading" className="text-sm font-semibold">
        {t("sidebar:workspaceOverview.running.title")}
      </h2>
      <RunningSummary
        summary={summary}
        expanded={expanded}
        disclosureRef={disclosureRef}
        onToggle={() => setExpanded((value) => !value)}
      />
      {expanded && summary.boardsWithRunning.length > 0 && (
        <RunningDetails
          boards={summary.boardsWithRunning}
          reads={reads}
          onRetry={() => {
            disclosureRef.current?.focus();
            setRetry((value) => value + 1);
          }}
        />
      )}
    </section>
  );
}

function RunningSummary({
  summary,
  expanded,
  disclosureRef,
  onToggle,
}: {
  summary: RunningTaskSummary;
  expanded: boolean;
  disclosureRef: Ref<HTMLButtonElement>;
  onToggle: () => void;
}) {
  const { t } = useTranslation();
  if (summary.status === "loading") {
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {t("common:loading")}
      </p>
    );
  }
  if (summary.status === "unavailable") {
    return (
      <p
        role="status"
        data-testid="workspace-overview-running-unavailable"
        className="text-sm text-muted-foreground"
      >
        {t("sidebar:workspaceOverview.running.unavailable")}
      </p>
    );
  }
  const hasRunning = summary.boardsWithRunning.length > 0;
  const partial = summary.status === "partial";
  return (
    <div className="space-y-1">
      {hasRunning && (
        <button
          ref={disclosureRef}
          type="button"
          aria-expanded={expanded}
          data-testid="workspace-overview-running-toggle"
          onClick={onToggle}
          className="flex min-h-8 w-full cursor-pointer items-center gap-2 rounded-md border px-3 py-2 text-left text-sm hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/50 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        >
          <span className="min-w-0 flex-1">
            <span className="font-medium">
              {t("sidebar:workspaceOverview.running.count", { count: summary.total })}
            </span>{" "}
            <span className="text-muted-foreground">
              {t("sidebar:workspaceOverview.running.across", {
                count: summary.boardsWithRunning.length,
              })}
            </span>
          </span>
          <IconChevronDown
            aria-hidden
            className={cn("size-4 shrink-0 transition-transform", expanded && "rotate-180")}
          />
        </button>
      )}
      {!hasRunning && !partial && (
        <p className="text-sm text-muted-foreground">
          {t("sidebar:workspaceOverview.running.empty")}
        </p>
      )}
      {partial && (
        <p className="text-xs text-muted-foreground">
          {t("sidebar:workspaceOverview.running.someUnavailable")}
        </p>
      )}
    </div>
  );
}

function RunningDetails({
  boards,
  reads,
  onRetry,
}: {
  boards: OverviewBoard[];
  reads: Record<string, RunningTaskRead>;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  const anyUnavailable = boards.some((board) => reads[board.id]?.status === "unavailable");
  return (
    <div
      data-testid="workspace-overview-running-details"
      className="space-y-3 rounded-md border p-3"
    >
      {boards.map((board) => (
        <RunningBoardDetails key={board.id} board={board} read={reads[board.id]} />
      ))}
      {anyUnavailable && (
        <Button
          variant="ghost"
          size="sm"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          onClick={onRetry}
        >
          {t("sidebar:retry")}
        </Button>
      )}
    </div>
  );
}

function RunningBoardDetails({
  board,
  read,
}: {
  board: OverviewBoard;
  read: RunningTaskRead | undefined;
}) {
  return (
    <div data-testid={`workspace-overview-running-board-${board.id}`} className="space-y-1">
      <h3 className="wrap-anywhere text-xs font-medium text-muted-foreground">{board.name}</h3>
      <RunningBoardBody board={board} read={read} />
    </div>
  );
}

function RunningBoardBody({
  board,
  read,
}: {
  board: OverviewBoard;
  read: RunningTaskRead | undefined;
}) {
  const { t } = useTranslation();
  if (!read || read.status === "loading") {
    return (
      <p role="status" className="text-xs text-muted-foreground">
        {t("common:loading")}
      </p>
    );
  }
  if (read.status === "unavailable") {
    return (
      <p className="text-xs text-muted-foreground">
        {t("sidebar:workspaceOverview.running.tasksUnavailable")}
      </p>
    );
  }
  if (read.data.tasks.length === 0) {
    return (
      <p className="text-xs text-muted-foreground">
        {t("sidebar:workspaceOverview.running.noMatches")}
      </p>
    );
  }
  return (
    <ul className="space-y-1">
      {read.data.tasks.map((task) => (
        <li key={task.task_id} data-testid={`workspace-overview-running-task-${task.task_id}`}>
          <Link
            className={`${linkClass} min-w-0 break-words text-sm`}
            href={linkToTask(task.task_id)}
          >
            {task.title || t("common:unknown")}
          </Link>
        </li>
      ))}
      {read.data.total > read.data.tasks.length && (
        <li className="text-xs">
          <Link className={linkClass} href={linkToTasks(board.id)}>
            {t("sidebar:workspaceOverview.more", {
              count: read.data.total - read.data.tasks.length,
            })}
          </Link>
        </li>
      )}
    </ul>
  );
}
