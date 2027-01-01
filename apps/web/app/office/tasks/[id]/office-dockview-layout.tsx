"use client";

import { useMemo } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { selectOfficeAgentProfiles } from "@/lib/state/slices/office/selectors";
import {
  resolveTaskPullRequestProps,
  selectWorkspaceRepositories,
} from "@/components/task/task-page-content-helpers";
import { VcsDialogsProvider } from "@/components/vcs/vcs-dialogs";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { Task as OfficeTask, TaskComment } from "./types";
import { useOfficeAdvancedSend } from "./use-office-advanced-send";
import {
  useOfficeDockviewLayout,
  useOfficePortalCleanup,
  useOfficeSessionBinding,
  useOfficeTaskExecution,
} from "./use-office-dockview-layout";
import { OfficeDockviewSurface } from "./office-dockview-surface";
import {
  OfficeMobilePanelHeader,
  OfficeMobilePanelSheet,
  OfficeTaskChrome,
} from "./office-dockview-chrome";

// ---------------------------------------------------------------------------
// OFFICE LAYOUT — no sidebar, no persistence, no multi-session
// ---------------------------------------------------------------------------

function commentDelivery(comment: TaskComment, t: (key: string) => string): string | null {
  switch (comment.runStatus) {
    case "queued":
      return t("task:queued");
    case "claimed":
      return t("task:commentRunAwaitingActivity");
    case "failed":
      return t("office:agentRunFailed");
    case "cancelled":
      return t("office:failed");
    default:
      return null;
  }
}

type OfficeDockviewLayoutProps = {
  taskId: string;
  sessionId: string | null;
  task?: OfficeTask;
  comments?: TaskComment[];
};

export function OfficeDockviewLayout({
  taskId,
  sessionId,
  task,
  comments = [],
}: OfficeDockviewLayoutProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const appStore = useAppStoreApi();
  useOfficeSessionBinding(taskId, sessionId);
  useOfficeTaskExecution(taskId);
  useOfficePortalCleanup();
  const storedOfficeTask = useAppStore((s) =>
    s.office.tasks.items.find((item) => item.id === taskId),
  );
  const officeTask = task ?? storedOfficeTask;
  const officeAgents = useAppStore(selectOfficeAgentProfiles);
  const assigneeName = officeAgents.find(
    (agent) => agent.id === officeTask?.assigneeAgentProfileId,
  )?.name;
  const latestUserComment = useMemo(
    () => [...comments].reverse().find((comment) => comment.authorType === "user" && comment.runId),
    [comments],
  );
  const delivery = latestUserComment ? commentDelivery(latestUserComment, t) : null;
  const workspaceRepositories = useAppStore((s) =>
    selectWorkspaceRepositories(s.repositories.itemsByWorkspaceId, officeTask?.workspaceId),
  );
  const pullRequestProps = resolveTaskPullRequestProps(officeTask ?? null, workspaceRepositories);
  const submitAdvanced = useOfficeAdvancedSend({
    taskId,
    sessionId,
    assigneeAgentProfileId: officeTask?.assigneeAgentProfileId,
    appStore,
    t,
  });
  const {
    activeMobilePanel,
    mobilePickerOpen,
    setMobilePickerOpen,
    mobilePickerTriggerRef,
    onReady,
    selectMobilePanel,
  } = useOfficeDockviewLayout({ appStore, isMobile });

  return (
    <VcsDialogsProvider
      sessionId={sessionId}
      taskId={taskId}
      baseBranch={pullRequestProps.baseBranch}
      pullRequestBaseBranch={pullRequestProps.pullRequestTarget}
      pullRequestTargetsByRepository={pullRequestProps.pullRequestTargetsByRepository}
      taskTitle={pullRequestProps.taskTitle}
      displayBranch={officeTask?.repositories?.[0]?.checkout_branch}
    >
      <div className="flex-1 min-h-0 flex flex-col">
        <OfficeTaskChrome
          assigneeName={assigneeName}
          delivery={delivery}
          latestUserComment={latestUserComment}
          t={t}
        />
        {isMobile && (
          <OfficeMobilePanelHeader
            activeMobilePanel={activeMobilePanel}
            onOpen={() => setMobilePickerOpen(true)}
            triggerRef={mobilePickerTriggerRef}
            t={t}
          />
        )}
        <OfficeDockviewSurface
          isMobile={isMobile}
          onReady={onReady}
          submitAdvanced={submitAdvanced}
        />
      </div>
      <OfficeMobilePanelSheet
        activeMobilePanel={activeMobilePanel}
        onOpenChange={setMobilePickerOpen}
        onSelect={selectMobilePanel}
        open={mobilePickerOpen}
        triggerRef={mobilePickerTriggerRef}
        t={t}
      />
    </VcsDialogsProvider>
  );
}
