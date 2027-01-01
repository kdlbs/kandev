"use client";

import { IconCircleDot } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { SetupTaskLinks } from "@/components/task/environment-setup/setup-task-links";
import { TaskSessionSidebar } from "@/components/task/task-session-sidebar";
import { WorkspaceRunningTaskCountBadge } from "@/components/workspaces/workspace-running-task-count-badge";
import { useWorkspaceRunningTaskCountDescription } from "@/hooks/domains/workspace/use-workspace-running-task-counts";
import { APP_SIDEBAR_SECTION_IDS } from "../app-sidebar-constants";
import { AppSidebarSection } from "../app-sidebar-section";
import { TasksViewPicker } from "./tasks-view-picker";

type TasksSectionProps = {
  collapsed: boolean;
};

export function TasksSection({ collapsed }: TasksSectionProps) {
  const { t } = useTranslation();
  const workspace = useAppStore((s) =>
    s.workspaces.items.find((item) => item.id === s.workspaces.activeId),
  );
  const workspaceId = workspace?.id ?? null;
  const workflowId = useAppStore((s) => s.kanban.workflowId);
  const countDescription = useWorkspaceRunningTaskCountDescription(
    workspaceId,
    workspace?.name ?? "",
  );

  return (
    <AppSidebarSection
      id={APP_SIDEBAR_SECTION_IDS.tasks}
      label={t("sidebar:tasks")}
      collapsed={collapsed}
      icon={IconCircleDot}
      headerBadge={
        <WorkspaceRunningTaskCountBadge
          workspaceId={workspaceId}
          variant="heading"
          testId="tasks-running-task-count"
        />
      }
      headerTooltip={workspaceId ? countDescription : undefined}
      headerAction={<TasksViewPicker />}
      grow
    >
      <div className="-mx-2 flex flex-1 min-h-0 flex-col [&_[data-testid=task-sidebar]]:bg-transparent [&_[data-testid=task-sidebar-scroll]]:bg-transparent [&_[data-slot=task-switcher-empty-state]]:px-4">
        <SetupTaskLinks className="px-2 pb-2" />
        <TaskSessionSidebar workspaceId={workspaceId} workflowId={workflowId} hideFilterBar />
      </div>
    </AppSidebarSection>
  );
}
