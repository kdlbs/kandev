"use client";

import { useEffect, useMemo, useState } from "react";
import { IconChevronDown } from "@tabler/icons-react";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kandev/ui/collapsible";
import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import { formatRelativeTime } from "@/lib/utils";
import type { TaskRunStatus } from "@/app/office/tasks/[id]/types";
import { summarizeCommentRunActivity } from "./comment-run-activity";
import { useCommentRun } from "./use-comment-run";
import { UserCommentRunBadge } from "./user-comment-run-badge";

function latestActivityTime(runTime?: string, turnTime?: string) {
  const run = parseStrictRfc3339Timestamp(runTime);
  const turn = parseStrictRfc3339Timestamp(turnTime);
  if (turn !== null && (run === null || turn > run)) return turnTime;
  return run === null ? undefined : runTime;
}

function ActivityTime({ at }: { at: string }) {
  const { t } = useTranslation();
  const [, refresh] = useState(0);
  useEffect(() => {
    const interval = window.setInterval(() => refresh((value) => value + 1), 5000);
    return () => window.clearInterval(interval);
  }, []);
  return (
    <time dateTime={at}>{t("task:commentRunLastActivity", { age: formatRelativeTime(at) })}</time>
  );
}

export function CommentRunActivityRow({
  agentId,
  runId,
  status,
  turnActivity,
}: {
  agentId: string;
  runId: string;
  status: TaskRunStatus;
  turnActivity?: { at: string; label: string };
}) {
  const { t, i18n } = useTranslation();
  const { detail, detailFailed, events, retryDetails, disconnected } = useCommentRun(
    agentId,
    runId,
    status,
  );
  const { milestones, lastActivityAt: runActivityAt } = useMemo(
    () => summarizeCommentRunActivity(events),
    [events],
  );
  const lastActivityAt = latestActivityTime(runActivityAt, turnActivity?.at);
  if (status !== "claimed") {
    return <UserCommentRunBadge status={status} errorMessage={detail?.error_message} />;
  }
  let label = t("task:commentRunAwaitingActivity");
  if (disconnected) label = t("task:commentRunDisconnected");
  else if (lastActivityAt) label = t("task:workflowStepProgressRunning");
  else if (detailFailed) label = t("task:commentRunClaimed");

  return (
    <Collapsible>
      <span className="sr-only" role="status">
        {label}
      </span>
      <CollapsibleTrigger
        data-testid="user-comment-run-badge"
        data-status={status}
        className="group flex min-h-7 max-w-full cursor-pointer flex-wrap items-center gap-x-2 gap-y-0 rounded px-1 text-left text-xs text-muted-foreground hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring max-md:min-h-11 pointer-coarse:min-h-11"
      >
        <span className="flex items-center gap-1.5 font-medium text-foreground">
          <span className="size-1.5 shrink-0 rounded-full bg-current" aria-hidden />
          {label}
        </span>
        {lastActivityAt && <ActivityTime at={lastActivityAt} />}
        <IconChevronDown
          className="size-3.5 shrink-0 group-data-[state=open]:rotate-180"
          aria-hidden
        />
      </CollapsibleTrigger>
      <CollapsibleContent className="mt-1 ml-1 border-l border-border pl-3 text-xs text-muted-foreground">
        {milestones.length === 0 && !turnActivity && !detailFailed && (
          <p>{t("task:commentRunNoEvents")}</p>
        )}
        {turnActivity && <p>{turnActivity.label}</p>}
        {milestones.length > 0 && (
          <ul className="space-y-1">
            {milestones.map(({ seq, at, label: eventLabel }) => (
              <li key={seq} className="flex flex-wrap gap-x-2">
                <time dateTime={at} className="tabular-nums">
                  {new Date(at).toLocaleTimeString(i18n.resolvedLanguage, { timeStyle: "medium" })}
                </time>
                <span className="text-foreground">{t(eventLabel)}</span>
              </li>
            ))}
          </ul>
        )}
        {detailFailed && (
          <div className="mt-1 flex flex-wrap items-center gap-x-2">
            <p>{t("task:commentRunDetailsUnavailable")}</p>
            <button
              type="button"
              onClick={retryDetails}
              disabled={disconnected}
              className="min-h-7 cursor-pointer text-foreground underline-offset-2 hover:underline disabled:opacity-50 max-md:min-h-11 pointer-coarse:min-h-11"
            >
              {t("task:retry")}
            </button>
          </div>
        )}
        {detail && (
          <Link
            href={`/office/agents/${agentId}/runs/${runId}`}
            className="inline-flex min-h-7 cursor-pointer items-center text-foreground underline-offset-2 hover:underline max-md:min-h-11 pointer-coarse:min-h-11"
          >
            {t("task:commentRunView")}
          </Link>
        )}
      </CollapsibleContent>
    </Collapsible>
  );
}
