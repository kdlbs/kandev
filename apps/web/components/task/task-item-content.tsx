"use client";

import type { ReactNode } from "react";
import {
  IconCircleCheck,
  IconCircleDashed,
  IconMessageQuestion,
  IconShieldCheck,
} from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import { TaskItemStatsRow } from "./task-item-stats-row";
import type {
  ForegroundActivity,
  TaskPriority,
  TaskState,
  TaskSessionState,
} from "@/lib/types/http";
import { waitReasonLabelKey, type TaskWaitReason } from "@/lib/ui/waiting-reason";
import { RemoteCloudTooltip } from "./remote-cloud-tooltip";
import { TaskRowMetadata } from "./task-row-plugin-slots";
import { ScrollOnOverflow } from "@kandev/ui/scroll-on-overflow";
import { useTranslation } from "react-i18next";
import { TaskItemComparisonUnavailable } from "./task-item-comparison-unavailable";
import type { WipQueueStatus } from "@/lib/kanban/wip-queue";
import type { TaskStatusSummaryLaunchQueue } from "@/lib/types/task-status-summary";
import { TaskItemLeadingBadges } from "./task-item-leading-badges";
import type { ResolvedTaskRowPresentation } from "./task-row-presentation";
import { useIsTitleTruncated } from "@/hooks/use-is-title-truncated";

function TaskItemTitle({ title }: { title: string }) {
  const { ref, isTruncated } = useIsTitleTruncated<HTMLSpanElement>(title);
  return (
    <ScrollOnOverflow
      ref={ref}
      className="sidebar-task-title min-w-0"
      data-testid="task-item-title"
      data-truncated={isTruncated}
    >
      {title}
    </ScrollOnOverflow>
  );
}

type TaskItemContentProps = {
  title: string;
  flag?: ReactNode;
  autopilot?: boolean;
  priority?: TaskPriority;
  taskId?: string;
  workflowStepId?: string | null;
  workflowStepTitle?: string;
  isRemoteExecutor?: boolean;
  remoteExecutorId?: string;
  remoteExecutorType?: string;
  remoteExecutorName?: string;
  primarySessionId?: string | null;
  isArchived?: boolean;
  isPinned?: boolean;
  repositoryPath?: string;
  repositories?: string[];
  prInfo?: { number: number; state: string; aggregateState?: string };
  queuedCount?: number;
  wipQueue?: WipQueueStatus;
  launchQueue?: TaskStatusSummaryLaunchQueue | null;
  issueInfo?: { url: string; number: number };
  agentErrorMessage?: string | null;
  hasUnreadMessages?: boolean;
  comparisonUnavailable?: boolean;
  resolvedTaskRow: ResolvedTaskRowPresentation;
  relativeTime?: string;
  isMobile: boolean;
  state?: TaskState;
  sessionState?: TaskSessionState;
  foregroundActivity?: ForegroundActivity | null;
  parkedOnBackgroundWork?: boolean;
  waitReason?: TaskWaitReason | null;
  hasPendingClarification?: boolean;
  hasPendingPermission?: boolean;
  isOnLastWorkflowStep: boolean;
};

type MobileTaskStatus = { label: string; icon: ReactNode; tone?: "running" | "request" };
const MOBILE_STATUS_ICON_CLASS = "size-3 shrink-0";

function resolveMobileTaskStatus(
  props: Pick<
    TaskItemContentProps,
    | "state"
    | "sessionState"
    | "foregroundActivity"
    | "parkedOnBackgroundWork"
    | "waitReason"
    | "hasPendingClarification"
    | "hasPendingPermission"
    | "isOnLastWorkflowStep"
  >,
  t: ReturnType<typeof useTranslation>["t"],
): MobileTaskStatus | null {
  return (
    resolveMobileRequestStatus(props, t) ??
    resolveMobileActivityStatus(props, t) ??
    resolveMobileTerminalStatus(props, t) ??
    resolveMobilePassiveStatus(props, t)
  );
}

type MobileTaskStatusProps = Parameters<typeof resolveMobileTaskStatus>[0];

function resolveMobileRequestStatus(
  props: MobileTaskStatusProps,
  t: ReturnType<typeof useTranslation>["t"],
): MobileTaskStatus | null {
  if (props.hasPendingPermission) {
    return {
      label: t("task:approval"),
      icon: <IconShieldCheck aria-hidden="true" className={MOBILE_STATUS_ICON_CLASS} />,
      tone: "request",
    };
  }
  if (props.hasPendingClarification) {
    return {
      label: t("task:question"),
      icon: <IconMessageQuestion aria-hidden="true" className={MOBILE_STATUS_ICON_CLASS} />,
      tone: "request",
    };
  }
  return null;
}

function resolveMobileActivityStatus(
  props: MobileTaskStatusProps,
  t: ReturnType<typeof useTranslation>["t"],
): MobileTaskStatus | null {
  if (props.foregroundActivity === "generating") {
    return {
      label: t("common:taskStateInProgress"),
      icon: (
        <IconCircleDashed
          aria-hidden="true"
          className={cn(MOBILE_STATUS_ICON_CLASS, "animate-spin")}
        />
      ),
      tone: "running",
    };
  }
  if (props.foregroundActivity === "background" || props.parkedOnBackgroundWork) {
    return {
      label: t("task:workingInBackground"),
      icon: <IconCircleDashed aria-hidden="true" className={MOBILE_STATUS_ICON_CLASS} />,
    };
  }
  if (
    props.sessionState === "RUNNING" ||
    (!props.sessionState && props.state === "IN_PROGRESS" && !props.waitReason)
  ) {
    return {
      label: t("common:taskStateInProgress"),
      icon: (
        <IconCircleDashed
          aria-hidden="true"
          className={cn(MOBILE_STATUS_ICON_CLASS, "animate-spin")}
        />
      ),
      tone: "running",
    };
  }
  return null;
}

function resolveMobileTerminalStatus(
  props: MobileTaskStatusProps,
  t: ReturnType<typeof useTranslation>["t"],
): MobileTaskStatus | null {
  if (props.state === "COMPLETED") {
    return {
      label: t("common:taskStateCompleted"),
      icon: <IconCircleCheck aria-hidden="true" className={MOBILE_STATUS_ICON_CLASS} />,
    };
  }
  if (props.state === "FAILED") {
    return {
      label: t("common:taskStateFailed"),
      icon: <IconCircleDashed aria-hidden="true" className={MOBILE_STATUS_ICON_CLASS} />,
    };
  }
  if (props.state === "CANCELLED") {
    return {
      label: t("common:taskStateCancelled"),
      icon: <IconCircleDashed aria-hidden="true" className={MOBILE_STATUS_ICON_CLASS} />,
    };
  }
  if (props.state !== "REVIEW" && props.sessionState !== "COMPLETED") return null;
  return {
    label: props.isOnLastWorkflowStep
      ? t("common:taskStateCompleted")
      : t("threads:statusReadyForReview"),
    icon: <IconCircleCheck aria-hidden="true" className={MOBILE_STATUS_ICON_CLASS} />,
  };
}

function resolveMobilePassiveStatus(
  props: MobileTaskStatusProps,
  t: ReturnType<typeof useTranslation>["t"],
): MobileTaskStatus | null {
  if (props.waitReason) {
    return {
      label: t(waitReasonLabelKey(props.waitReason)),
      icon: <IconCircleDashed aria-hidden="true" className={MOBILE_STATUS_ICON_CLASS} />,
    };
  }
  if (props.state === "SCHEDULING" || props.sessionState === "STARTING") {
    return {
      label: t("common:taskStateScheduling"),
      icon: <IconCircleDashed aria-hidden="true" className={MOBILE_STATUS_ICON_CLASS} />,
    };
  }
  if (props.sessionState === "IDLE") {
    return {
      label: t("common:sessionStateIdle"),
      icon: <IconCircleDashed aria-hidden="true" className={MOBILE_STATUS_ICON_CLASS} />,
    };
  }
  if (props.state === "TODO") {
    return {
      label: t("common:taskStateTodo"),
      icon: <IconCircleDashed aria-hidden="true" className={MOBILE_STATUS_ICON_CLASS} />,
    };
  }
  return null;
}

type TaskItemTitleLineProps = Pick<
  TaskItemContentProps,
  | "title"
  | "flag"
  | "autopilot"
  | "priority"
  | "taskId"
  | "isPinned"
  | "prInfo"
  | "issueInfo"
  | "agentErrorMessage"
  | "hasUnreadMessages"
  | "comparisonUnavailable"
  | "resolvedTaskRow"
  | "isRemoteExecutor"
  | "remoteExecutorId"
  | "remoteExecutorType"
  | "remoteExecutorName"
  | "primarySessionId"
  | "isArchived"
>;

function TaskItemTitleLine(props: TaskItemTitleLineProps) {
  const { t } = useTranslation();
  return (
    <span className="flex items-center gap-1 min-w-0 text-[13px] font-medium text-foreground leading-tight">
      <TaskItemTitle title={props.title} />
      {props.flag}
      <TaskItemLeadingBadges
        autopilot={props.autopilot}
        priority={props.priority}
        isPinned={props.isPinned}
        taskId={props.taskId}
        prInfo={props.prInfo}
        showChangeRequestStatus={
          props.resolvedTaskRow.trailing !== "change_request_status" &&
          props.resolvedTaskRow.trailing !== "none"
        }
        issueInfo={props.issueInfo}
        agentErrorMessage={props.agentErrorMessage}
        hasUnreadMessages={props.hasUnreadMessages}
      />
      <TaskItemComparisonUnavailable unavailable={props.comparisonUnavailable} />
      {props.isRemoteExecutor && (
        <RemoteCloudTooltip
          taskId={props.taskId ?? ""}
          sessionId={props.primarySessionId ?? null}
          executorId={props.remoteExecutorId}
          executorType={props.remoteExecutorType}
          fallbackName={props.remoteExecutorName ?? props.remoteExecutorType}
          iconClassName="h-3 w-3"
        />
      )}
      {props.isArchived && (
        <span className="rounded px-1 py-px text-[10px] bg-amber-500/15 text-amber-500">
          {t("task:filterDimensionArchived")}
        </span>
      )}
    </span>
  );
}

type TaskItemMobileContextProps = Pick<TaskItemContentProps, "taskId" | "workflowStepTitle"> & {
  mobileStatus: MobileTaskStatus | null;
};

function TaskItemMobileContext({
  taskId,
  workflowStepTitle,
  mobileStatus,
}: TaskItemMobileContextProps) {
  const visibleStatus = mobileStatus?.tone === "running" ? null : mobileStatus;
  if (!workflowStepTitle && !visibleStatus) return null;
  return (
    <div
      className="flex min-w-0 items-center gap-1 text-[11px] leading-4 text-muted-foreground"
      data-testid={taskId ? `mobile-task-context-${taskId}` : "mobile-task-context"}
    >
      {workflowStepTitle && (
        <span className="min-w-0 truncate" data-testid="mobile-task-workflow-step">
          {workflowStepTitle}
        </span>
      )}
      {workflowStepTitle && visibleStatus && <span aria-hidden="true">·</span>}
      {visibleStatus && (
        <span
          className={cn(
            "flex min-w-0 shrink-0 items-center gap-1",
            visibleStatus.tone === "running" && "text-green-600 dark:text-green-500",
            visibleStatus.tone === "request" && "text-foreground",
          )}
          data-testid="mobile-task-activity"
        >
          {visibleStatus.icon}
          <span>{visibleStatus.label}</span>
        </span>
      )}
    </div>
  );
}

type TaskItemDesktopDetailsProps = Pick<
  TaskItemContentProps,
  | "taskId"
  | "workflowStepId"
  | "resolvedTaskRow"
  | "relativeTime"
  | "repositoryPath"
  | "repositories"
  | "prInfo"
  | "primarySessionId"
  | "queuedCount"
  | "wipQueue"
  | "launchQueue"
  | "isMobile"
>;

function TaskItemDetails(props: TaskItemDesktopDetailsProps) {
  if (!props.resolvedTaskRow.detailsEnabled) return null;
  return (
    <>
      {props.taskId && (
        <TaskRowMetadata
          taskId={props.taskId}
          workflowStepId={props.workflowStepId ?? null}
          surface="sidebar"
        />
      )}
      <TaskItemStatsRow
        updatedAt={props.relativeTime}
        repositoryLabel={props.resolvedTaskRow.showRepository ? props.repositoryPath : undefined}
        repositories={props.repositories}
        prInfo={props.resolvedTaskRow.showPullRequestNumber ? props.prInfo : undefined}
        primarySessionId={props.primarySessionId}
        queuedCount={props.queuedCount}
        wipQueue={props.wipQueue}
        launchQueue={props.launchQueue}
        detailOrder={props.resolvedTaskRow.detailOrder}
        showRelativeTime={props.resolvedTaskRow.showRelativeTime}
        showRepository={props.resolvedTaskRow.showRepository}
        showPullRequestNumber={props.resolvedTaskRow.showPullRequestNumber}
        className={props.isMobile ? "flex-wrap" : undefined}
      />
    </>
  );
}

export function TaskItemContent(props: TaskItemContentProps) {
  const { t } = useTranslation();
  const mobileStatus = props.isMobile
    ? resolveMobileTaskStatus(
        {
          state: props.state,
          sessionState: props.sessionState,
          foregroundActivity: props.foregroundActivity,
          parkedOnBackgroundWork: props.parkedOnBackgroundWork,
          waitReason: props.waitReason,
          hasPendingClarification: props.hasPendingClarification,
          hasPendingPermission: props.hasPendingPermission,
          isOnLastWorkflowStep: props.isOnLastWorkflowStep,
        },
        t,
      )
    : null;
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-0.5">
      <TaskItemTitleLine {...props} />
      {props.isMobile && (
        <TaskItemMobileContext
          taskId={props.taskId}
          workflowStepTitle={props.workflowStepTitle}
          mobileStatus={mobileStatus}
        />
      )}
      <TaskItemDetails {...props} />
    </div>
  );
}
