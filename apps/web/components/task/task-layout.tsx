"use client";

import { TaskGraphPanelRequest } from "@/components/task-graph/task-graph-panel-request";
import { WorkflowUsagePanelRequest } from "@/components/task/usage/workflow-usage-panel-request";
import { memo, useCallback, useMemo, useState, type ReactNode } from "react";
import { ClarificationDraftProvider } from "./chat/clarification-draft-context";
import dynamic from "@/lib/routing/client-dynamic";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useRouter, useTaskViewActivation } from "@/lib/routing/client-router";
import { canvasHref, type Canvas } from "@/lib/api/domains/canvas-api";
import { TaskSheetSelectionProvider } from "./mobile/task-sheet-selection-context";
import { ResponsiveTaskPicker } from "./mobile/responsive-task-picker";
import { TaskPanelLayoutProvider } from "./task-panel-context";
import { hasTaskCloudDisclosure, TaskCloudAvailabilityProvider } from "./task-cloud-availability";
import { SessionMobileLayout, SessionTabletLayout } from "./mobile";
import type { Repository, RepositoryScript } from "@/lib/types/http";
import type { Terminal } from "@/hooks/domains/session/use-terminals";
import type { Layout } from "react-resizable-panels";
import { useTaskCanvasLifecycleActivation } from "./dockview-canvas-activation";
import type { TaskCanvasesLoadStatus } from "@/hooks/domains/task/use-task-canvases";
import type { TaskTopbarRepository } from "./task-page-content-helpers";
import { statusSummaryTaskError } from "@/lib/task-status-summary";
import { SessionlessChatContentContext } from "./sessionless-chat-content";
import { useTaskLaunchErrorContext } from "./task-launch-error-context";
import type { PendingInputFallback } from "@/hooks/use-task-pending-input";

// Re-export for backwards compatibility
export type { SelectedDiff } from "@/hooks/use-session-layout-state";

// Dynamic import for dockview (no SSR)
const DockviewDesktopLayout = dynamic(
  () => import("./dockview-desktop-layout").then((mod) => mod.DockviewDesktopLayout),
  { ssr: false },
);

type TaskLayoutProps = {
  taskId?: string | null;
  workspaceId: string | null;
  workflowId: string | null;
  sessionId?: string | null;
  repository?: Repository | null;
  initialScripts?: RepositoryScript[];
  initialTerminals?: Terminal[];
  defaultLayouts?: Record<string, Layout>;
  taskTitle?: string;
  workflowStepTitle?: string;
  primarySessionId?: string | null;
  pendingInputFallback?: PendingInputFallback;
  /** `owner/repo` (or the repository name) of the task's primary repository. */
  repositoryLabel?: string | null;
  topbarRepository?: TaskTopbarRepository | null;
  baseBranch?: string;
  worktreeBranch?: string | null;
  isRemoteExecutor?: boolean;
  remoteExecutorType?: string | null;
  remoteExecutorName?: string | null;
  remoteState?: string | null;
  remoteCreatedAt?: string | null;
  remoteCheckedAt?: string | null;
  remoteStatusError?: string | null;
  initialLayout?: string | null;
  isArchived?: boolean;
  onTaskUnarchived?: (taskId: string) => void;
  taskCanvases?: Canvas[];
  taskCanvasesStatus?: TaskCanvasesLoadStatus;
  hasPageLevelFeedback?: boolean;
  sessionlessChatContent?: ReactNode;
};

export const TaskLayout = memo(function TaskLayout(props: TaskLayoutProps) {
  const { usesDesktopWorkbench } = useResponsiveBreakpoint();
  const [pickerWorkspaceId, setPickerWorkspaceId] = useState(props.workspaceId);
  if (props.workspaceId && props.workspaceId !== pickerWorkspaceId) {
    setPickerWorkspaceId(props.workspaceId);
  }
  const chatContent = useMemo(
    () =>
      props.taskId && props.sessionlessChatContent
        ? { taskId: props.taskId, content: props.sessionlessChatContent }
        : null,
    [props.taskId, props.sessionlessChatContent],
  );
  return (
    <TaskCloudAvailabilityProvider
      available={!props.isArchived && hasTaskCloudDisclosure(props.remoteExecutorType)}
      sessionId={props.sessionId}
    >
      <TaskPanelLayoutProvider taskId={props.taskId ?? null} workspaceId={props.workspaceId}>
        <TaskSheetSelectionProvider workspaceId={props.workspaceId}>
          <ClarificationDraftProvider taskId={props.taskId ?? null}>
            <SessionlessChatContentContext.Provider value={chatContent}>
              <ResponsiveTaskLayout {...props} />
            </SessionlessChatContentContext.Provider>
          </ClarificationDraftProvider>
          {props.taskId && (
            <>
              <TaskGraphPanelRequest taskId={props.taskId} usesDockview={usesDesktopWorkbench} />
              <WorkflowUsagePanelRequest
                taskId={props.taskId}
                usesDockview={usesDesktopWorkbench}
              />
            </>
          )}
          <ResponsiveTaskPicker
            key={pickerWorkspaceId}
            workspaceId={props.workspaceId}
            workflowId={props.workflowId}
          />
        </TaskSheetSelectionProvider>
      </TaskPanelLayoutProvider>
    </TaskCloudAvailabilityProvider>
  );
});

const ResponsiveTaskLayout = memo(function ResponsiveTaskLayout(props: TaskLayoutProps) {
  const {
    taskId = null,
    workspaceId,
    workflowId,
    sessionId = null,
    repository = null,
    initialScripts = [],
    initialTerminals,
    defaultLayouts = {},
    initialLayout,
    taskCanvases,
    taskCanvasesStatus,
  } = props;
  const { isMobile, usesDesktopWorkbench, isFullDesktop } = useResponsiveBreakpoint();
  const launchErrorContext = useTaskLaunchErrorContext();
  const hasSharedTaskError = Boolean(statusSummaryTaskError(launchErrorContext?.statusSummary));
  const viewActivation = useTaskViewActivation(taskId, workspaceId);
  useTaskCanvasLifecycleActivation({
    taskId,
    workspaceId,
    sessionId,
    isMobile,
    skipAutomaticPresentation: isMobile && viewActivation !== null,
    taskCanvases,
    taskCanvasesStatus,
  });
  const router = useRouter();
  const onOpenCanvas = useCallback(
    (canvasId: string) => router.push(canvasHref(canvasId)),
    [router],
  );
  // Mobile layout
  if (isMobile) {
    return (
      <MobileResponsiveTaskLayout
        props={props}
        viewActivation={viewActivation}
        onOpenCanvas={onOpenCanvas}
        hasSharedTaskError={hasSharedTaskError}
      />
    );
  }

  // Tablet fallback for coarse-pointer half-screen devices.
  if (!usesDesktopWorkbench) {
    return (
      <SessionTabletLayout
        workspaceId={workspaceId}
        workflowId={workflowId}
        sessionId={sessionId}
        repository={repository}
        defaultLayouts={defaultLayouts}
      />
    );
  }

  // Desktop layout - dockview
  return (
    <DockviewDesktopLayout
      taskId={taskId}
      workspaceId={workspaceId}
      workflowId={workflowId}
      sessionId={sessionId}
      repository={repository}
      initialScripts={initialScripts}
      initialTerminals={initialTerminals}
      initialLayout={initialLayout}
      compact={!isFullDesktop}
    />
  );
});

function MobileResponsiveTaskLayout({
  props,
  viewActivation,
  onOpenCanvas,
  hasSharedTaskError,
}: {
  props: TaskLayoutProps;
  viewActivation: ReturnType<typeof useTaskViewActivation>;
  onOpenCanvas: (canvasId: string) => void;
  hasSharedTaskError: boolean;
}) {
  return (
    <SessionMobileLayout
      viewActivation={viewActivation}
      workspaceId={props.workspaceId}
      workflowId={props.workflowId}
      sessionId={props.sessionId ?? null}
      baseBranch={props.baseBranch}
      worktreeBranch={props.worktreeBranch}
      taskTitle={props.taskTitle}
      workflowStepTitle={props.workflowStepTitle}
      primarySessionId={props.primarySessionId}
      pendingInputFallback={props.pendingInputFallback}
      repositoryLabel={props.repositoryLabel}
      topbarRepository={props.topbarRepository}
      isRemoteExecutor={props.isRemoteExecutor}
      remoteExecutorType={props.remoteExecutorType}
      remoteExecutorName={props.remoteExecutorName}
      remoteState={props.remoteState}
      remoteCreatedAt={props.remoteCreatedAt}
      remoteCheckedAt={props.remoteCheckedAt}
      remoteStatusError={props.remoteStatusError}
      isArchived={props.isArchived}
      onTaskUnarchived={props.onTaskUnarchived}
      taskCanvases={props.taskCanvases ?? []}
      onOpenCanvas={onOpenCanvas}
      hasSharedTaskError={hasSharedTaskError}
      hasPageLevelFeedback={props.hasPageLevelFeedback}
    />
  );
}
