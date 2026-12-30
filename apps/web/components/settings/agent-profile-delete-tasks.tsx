import { useId } from "react";
import { IconAlertTriangle, IconExternalLink, IconLoader2 } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Checkbox } from "@kandev/ui/checkbox";
import { CompositorSpin } from "@kandev/ui/compositor-spin";
import Link from "@/components/routing/app-link";
import type { AgentProfileDeleteArchiveProgress } from "@/hooks/domains/settings/use-agent-profile-delete";
import type { ActiveSessionInfo } from "@/lib/types/agent-profile-errors";
import { formatDate } from "@/lib/i18n/formats";
import { linkToTask } from "@/lib/links";
import { groupSessionsByWorkspace } from "@/lib/settings/agent-profile-delete-conflict";
import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";
import { getSessionStateIcon } from "@/lib/ui/state-icons";
import { formatTaskSessionStateLabel } from "@/lib/ui/state-labels";
import type { TaskSessionState } from "@/lib/types/http";
import { cn } from "@/lib/utils";

export function AgentProfileDeleteTasks({
  title,
  titleHidden = false,
  sessions,
  fallback,
  workspaceLabels,
  failedTaskIds = [],
  disabled = false,
}: {
  title: string;
  titleHidden?: boolean;
  sessions: ActiveSessionInfo[];
  fallback: string;
  workspaceLabels: Map<string, string>;
  failedTaskIds?: string[];
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  if (sessions.length === 0) return null;
  return (
    <div className="space-y-2">
      <p className={titleHidden ? "sr-only" : "text-sm font-medium text-foreground"}>{title}</p>
      {groupSessionsByWorkspace(sessions, (id) => workspaceLabels.get(id)).map((group) => (
        <div
          key={group.workspaceId}
          className="space-y-1"
          data-testid="profile-conflict-workspace-group"
        >
          <h3
            className="text-xs font-medium break-words"
            data-testid="profile-conflict-workspace-name"
          >
            {group.workspaceName ||
              workspaceLabels.get(group.workspaceId) ||
              t("agents:conflictUnknownWorkspace")}
          </h3>
          <ul className="divide-y divide-border overflow-hidden rounded-md border border-border">
            {group.sessions.map((session) => (
              <li key={session.task_id}>
                <TaskConflictLink
                  session={session}
                  fallback={fallback}
                  failed={failedTaskIds.includes(session.task_id)}
                  disabled={disabled}
                />
              </li>
            ))}
          </ul>
        </div>
      ))}
    </div>
  );
}

export function AgentProfileDeleteArchiveOptions({
  checked,
  disabled,
  runningTaskCount,
  onCheckedChange,
}: {
  checked: boolean;
  disabled: boolean;
  runningTaskCount: number;
  onCheckedChange: (checked: boolean) => void;
}) {
  const { t } = useTranslation();
  const label = t("agents:profileArchiveTasksLabel");
  const descriptionId = useId();

  return (
    <div className="space-y-1.5 pt-1" data-testid="profile-conflict-archive-options">
      <label
        className={cn(
          "flex items-start gap-2.5",
          disabled ? "cursor-not-allowed opacity-60" : "cursor-pointer",
        )}
        data-testid="profile-conflict-archive-toggle"
      >
        <Checkbox
          checked={checked}
          disabled={disabled}
          aria-label={label}
          aria-describedby={descriptionId}
          onCheckedChange={(value) => onCheckedChange(value === true)}
          className="mt-0.5"
        />
        <span className="min-w-0 space-y-0.5">
          <span className="block text-sm font-medium text-foreground">{label}</span>
          <span id={descriptionId} className="block text-xs text-muted-foreground">
            {t("agents:profileArchiveTasksDescription")}
          </span>
        </span>
      </label>
      {checked && runningTaskCount > 0 ? (
        <p
          className="flex items-start gap-1.5 pl-6.5 text-xs text-amber-600 dark:text-amber-500"
          role="status"
        >
          <IconAlertTriangle className="mt-px size-3.5 shrink-0" aria-hidden="true" />
          <span>{t("agents:profileArchiveRunningWarning", { count: runningTaskCount })}</span>
        </p>
      ) : null}
    </div>
  );
}

/** Rendered outside the scrolling body so a long task list cannot hide it. */
export function AgentProfileDeleteStatus({
  isBusy,
  archiveProgress,
  failedTaskCount,
}: {
  isBusy: boolean;
  archiveProgress: AgentProfileDeleteArchiveProgress | null;
  failedTaskCount: number;
}) {
  const { t } = useTranslation();
  if (isBusy) {
    return (
      <p
        className="flex items-center gap-2 text-sm text-muted-foreground"
        role="status"
        aria-live="polite"
      >
        <CompositorSpin className="size-4 shrink-0">
          <IconLoader2 className="size-4" aria-hidden="true" />
        </CompositorSpin>
        <span>
          {archiveProgress
            ? t("agents:profileArchiveProgress", archiveProgress)
            : t("agents:profileDeleteProgress")}
        </span>
      </p>
    );
  }
  if (failedTaskCount === 0) return null;
  return (
    <p className="flex items-start gap-2 text-sm text-destructive" role="alert">
      <IconAlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      <span>{t("agents:profileArchiveFailure", { count: failedTaskCount })}</span>
    </p>
  );
}

function TaskConflictLink({
  session,
  fallback,
  failed,
  disabled,
}: {
  session: ActiveSessionInfo;
  fallback: string;
  failed: boolean;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const sessionState = session.session_state as TaskSessionState | undefined;
  const lastActiveAt =
    session.last_active_at &&
    session.session_state !== "RUNNING" &&
    session.session_state !== "STARTING"
      ? formatLastActive(session.last_active_at, t)
      : "";

  return (
    <Link
      href={linkToTask(session.task_id)}
      target="_blank"
      rel="noopener noreferrer"
      aria-disabled={disabled}
      tabIndex={disabled ? -1 : undefined}
      onClick={(event) => {
        if (disabled) event.preventDefault();
      }}
      className={cn(
        "flex items-center gap-3 px-3 py-2 outline-none max-md:min-h-11 [@media(pointer:coarse)]:min-h-11",
        disabled
          ? "cursor-default opacity-60"
          : "cursor-pointer hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
      )}
    >
      <span className="min-w-0 flex-1 space-y-0.5">
        <span className="block text-sm font-medium break-words text-foreground">
          {session.task_title || fallback}
        </span>
        {sessionState || lastActiveAt ? (
          <span className="flex flex-wrap items-center gap-x-1.5 text-xs text-muted-foreground">
            {sessionState ? (
              <span className="inline-flex items-center gap-1.5">
                {getSessionStateIcon(sessionState, "size-3.5 shrink-0")}
                <span>{formatTaskSessionStateLabel(sessionState)}</span>
              </span>
            ) : null}
            {sessionState && lastActiveAt ? <span aria-hidden="true">·</span> : null}
            {lastActiveAt ? <span>{lastActiveAt}</span> : null}
          </span>
        ) : null}
        {failed ? (
          <span
            className="block text-xs text-destructive"
            data-testid="profile-conflict-archive-failure"
          >
            {t("agents:profileArchiveTaskFailure")}
          </span>
        ) : null}
      </span>
      <IconExternalLink className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
    </Link>
  );
}

function formatLastActive(value: string, t: ReturnType<typeof useTranslation>["t"]): string {
  const nanoseconds = parseTurnTimestamp(value);
  if (nanoseconds === null) return "";
  const timestamp = Number(nanoseconds / BigInt(1_000_000));
  const date = new Date(timestamp);
  const options: Intl.DateTimeFormatOptions = { month: "short", day: "numeric" };
  if (date.getFullYear() !== new Date().getFullYear()) options.year = "numeric";
  return t("agents:conflictLastActive", {
    date: formatDate(timestamp, options),
  });
}
