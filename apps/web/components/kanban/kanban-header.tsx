"use client";
import type { MobileListFacetSettings } from "@/lib/tasks/mobile-list-query";

import { useRouter } from "@/lib/routing/client-router";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { ReleaseNotesDialog } from "../release-notes/release-notes-dialog";
import { HealthIssuesDialog } from "../system-health/health-indicator";
import { KanbanHeaderMobile } from "./kanban-header-mobile";
import { MobileMenuSheet } from "./mobile-menu-sheet";
import type { TasksListDisplayOptions } from "./mobile-menu-task-list-options";
import {
  resolveTaskListingNavigation,
  type TaskListingPage,
} from "@/lib/task-listing/view-navigation";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useAppStore } from "@/components/state-provider";
import { DesktopHeader, TabletHeader } from "./kanban-header-topbars";
import { useKanbanDisplaySettings } from "@/hooks/use-kanban-display-settings";
import { useReleaseNotes } from "@/hooks/use-release-notes";
import { useSystemHealthIndicator } from "@/hooks/use-system-health-indicator";
import type { ReactNode } from "react";

type KanbanHeaderProps = {
  workspaceId?: string;
  currentPage?: TaskListingPage;
  searchQuery?: string;
  onSearchChange?: (query: string) => void;
  workflowScope?: string | null;
  repositoryScope?: string | null;
  isSearchLoading?: boolean;
  tasksListOptions?: TasksListDisplayOptions;
  taskListingControls?: ReactNode;
  taskListFilterContent?: ReactNode;
  mobileListingStatus?: ReactNode;
  mobileListFacets?: MobileListFacetSettings;
  onSearchClose?: () => void;
  mobileActions?: ReactNode;
};

function getWorkspaceLabel(
  workspaces: Array<{ id: string; name: string }>,
  activeWorkspaceId: string | null,
  t: TFunction,
): string {
  if (!activeWorkspaceId) return t("kanban:allWorkspaces");
  return (
    workspaces.find((workspace) => workspace.id === activeWorkspaceId)?.name ??
    t("common:workspace")
  );
}

/**
 * The header title is display copy, so it must not double as the "is this the
 * home page?" flag — `title === "Home"` was true only in English and silently
 * picked the wrong branch in every other locale. `currentPage` is the
 * discriminant; the title is derived from it.
 */
const HEADER_TITLE_KEYS: Record<TaskListingPage, string> = {
  kanban: "sidebar:home",
  tasks: "sidebar:tasks",
  threads: "threads:title",
};

function getHeaderTitle(currentPage: TaskListingPage, t: TFunction): string {
  return t(HEADER_TITLE_KEYS[currentPage]);
}

/**
 * Which toggle segment reads as pressed. The Tasks and Threads pages each
 * render exactly one view, so the stored preference cannot contradict them.
 */
function resolveToggleValue(currentPage: TaskListingPage, effectiveView: string): string {
  if (currentPage === "tasks") return "list";
  return currentPage === "threads" ? "threads" : effectiveView;
}

function toHeaderHealthProps(health: ReturnType<typeof useSystemHealthIndicator>) {
  return {
    showHealthIndicator: health.hasIssues,
    onOpenHealthDialog: health.openDialog,
  };
}

// Integrations / Stats / Office / Improve Kandev / Settings / Release notes
// have all moved to the unified AppSidebar (Fix 6). The kanban top bar now
// focuses on task-creation, view-toggle, kanban display, and search.

type HeaderViewInput = {
  currentPage: TaskListingPage;
  workspaceId?: string;
  workflowId: string | null;
  workflowScope?: string | null;
  repositoryScope?: string | null;
  repositoryIds: readonly string[];
  workflows: Array<{ id: string; workspaceId: string }>;
  repositories: Array<{ id: string }>;
  searchQuery: string;
  onViewModeChange: (mode: string) => void;
};

function useHeaderView({
  currentPage,
  workspaceId,
  workflowId,
  workflowScope,
  repositoryScope,
  repositoryIds,
  workflows,
  repositories,
  searchQuery,
  onViewModeChange,
}: HeaderViewInput) {
  const router = useRouter();
  return (value: string) => {
    const activeWorkflowId = currentPage === "tasks" ? (workflowScope ?? workflowId) : workflowId;
    const next = resolveTaskListingNavigation({
      view: value,
      currentPage,
      workspaceId,
      workflowId: activeWorkflowId,
      repositoryIds,
      repositoryId: currentPage === "tasks" ? (repositoryScope ?? null) : null,
      searchQuery,
      validWorkflowIds: workflows
        .filter((workflow) => !workspaceId || workflow.workspaceId === workspaceId)
        .map((workflow) => workflow.id),
      validRepositoryIds: repositories.map((repository) => repository.id),
    });
    if (!next) return;
    onViewModeChange(next.view);
    if (next.href) router.push(next.href);
  };
}

type ResponsiveKanbanHeaderProps = Pick<
  KanbanHeaderProps,
  | "workspaceId"
  | "onSearchChange"
  | "workflowScope"
  | "repositoryScope"
  | "tasksListOptions"
  | "taskListingControls"
  | "taskListFilterContent"
  | "mobileListingStatus"
  | "mobileListFacets"
  | "onSearchClose"
  | "mobileActions"
> & {
  isMobile: boolean;
  isTablet: boolean;
  isMenuOpen: boolean;
  setMenuOpen: (open: boolean) => void;
  currentPage: TaskListingPage;
  searchQuery: string;
  isSearchLoading: boolean;
  toggleValue: string;
  handleViewChange: (value: string) => void;
  title: string;
  workspaceLabel: string;
  healthProps: ReturnType<typeof toHeaderHealthProps>;
};

function renderMobileHeader({
  workspaceId,
  currentPage,
  title,
  workspaceLabel,
  mobileListingStatus,
  mobileListFacets,
  onSearchClose,
  mobileActions,
  taskListingControls,
  searchQuery,
  onSearchChange,
  isSearchLoading,
  tasksListOptions,
}: ResponsiveKanbanHeaderProps) {
  return (
    <KanbanHeaderMobile
      workspaceId={workspaceId}
      currentPage={currentPage}
      title={title}
      workspaceLabel={workspaceLabel}
      mobileListingStatus={mobileListingStatus}
      mobileListFacets={mobileListFacets}
      onSearchClose={onSearchClose}
      mobileActions={mobileActions}
      taskListingControls={taskListingControls}
      searchQuery={searchQuery}
      onSearchChange={onSearchChange}
      isSearchLoading={isSearchLoading}
      tasksListOptions={tasksListOptions}
    />
  );
}

function renderTabletHeader(props: ResponsiveKanbanHeaderProps) {
  const {
    isMenuOpen,
    workspaceId,
    currentPage,
    workflowScope,
    repositoryScope,
    searchQuery,
    onSearchChange,
    isSearchLoading,
    toggleValue,
    handleViewChange,
    setMenuOpen,
    taskListingControls,
    taskListFilterContent,
    tasksListOptions,
    title,
    workspaceLabel,
    healthProps,
  } = props;
  return (
    <>
      <TabletHeader
        title={title}
        workspaceLabel={workspaceLabel}
        workspaceId={workspaceId}
        currentPage={currentPage}
        searchQuery={searchQuery}
        onSearchChange={onSearchChange}
        isSearchLoading={isSearchLoading}
        toggleValue={toggleValue}
        handleViewChange={handleViewChange}
        setMenuOpen={setMenuOpen}
        taskListingControls={taskListingControls}
        {...healthProps}
      />
      <MobileMenuSheet
        open={isMenuOpen}
        onOpenChange={setMenuOpen}
        workspaceId={workspaceId}
        currentPage={currentPage}
        workflowScope={workflowScope}
        repositoryScope={repositoryScope}
        searchQuery={searchQuery}
        onSearchChange={onSearchChange}
        isSearchLoading={isSearchLoading}
        tasksListOptions={tasksListOptions}
        taskListFilterContent={taskListFilterContent}
      />
    </>
  );
}

function renderDesktopHeader({
  title,
  workspaceLabel,
  workspaceId,
  currentPage,
  searchQuery,
  onSearchChange,
  isSearchLoading,
  taskListingControls,
  toggleValue,
  handleViewChange,
  healthProps,
}: ResponsiveKanbanHeaderProps) {
  return (
    <DesktopHeader
      title={title}
      workspaceLabel={workspaceLabel}
      workspaceId={workspaceId}
      currentPage={currentPage}
      searchQuery={searchQuery}
      onSearchChange={onSearchChange}
      isSearchLoading={isSearchLoading}
      taskListingControls={taskListingControls}
      toggleValue={toggleValue}
      handleViewChange={handleViewChange}
      {...healthProps}
    />
  );
}

function ResponsiveKanbanHeader(props: ResponsiveKanbanHeaderProps) {
  if (props.isMobile) return renderMobileHeader(props);
  if (props.isTablet) return renderTabletHeader(props);
  return renderDesktopHeader(props);
}

export function KanbanHeader({
  workspaceId,
  currentPage = "kanban",
  searchQuery = "",
  onSearchChange,
  isSearchLoading = false,
  tasksListOptions,
  workflowScope,
  repositoryScope,
  taskListingControls,
  taskListFilterContent,
  mobileListingStatus,
  mobileListFacets,
  onSearchClose,
  mobileActions,
}: KanbanHeaderProps) {
  const { t } = useTranslation();
  const { isMobile, isTablet } = useResponsiveBreakpoint();
  const isMenuOpen = useAppStore((state) => state.mobileKanban.isMenuOpen);
  const setMenuOpen = useAppStore((state) => state.setMobileKanbanMenuOpen);
  const workflowId = useAppStore((state) => state.workflows.activeId);
  const display = useKanbanDisplaySettings();
  const { effectiveTaskListingView, onViewModeChange, workspaces, activeWorkspaceId } = display;
  const releaseNotes = useReleaseNotes();
  const healthIndicator = useSystemHealthIndicator();
  const toggleValue = resolveToggleValue(currentPage, effectiveTaskListingView);
  const handleViewChange = useHeaderView({
    currentPage,
    workspaceId,
    workflowId,
    workflowScope,
    repositoryScope,
    repositoryIds: display.selectedRepositoryIds,
    workflows: display.workflows,
    repositories: display.repositories,
    searchQuery,
    onViewModeChange,
  });
  const title = getHeaderTitle(currentPage, t);
  const workspaceLabel = getWorkspaceLabel(workspaces, activeWorkspaceId, t);

  const healthProps = toHeaderHealthProps(healthIndicator);
  return (
    <>
      <ResponsiveKanbanHeader
        isMobile={isMobile}
        isTablet={isTablet}
        isMenuOpen={isMenuOpen}
        setMenuOpen={setMenuOpen}
        workspaceId={workspaceId}
        currentPage={currentPage}
        workflowScope={workflowScope}
        repositoryScope={repositoryScope}
        searchQuery={searchQuery}
        onSearchChange={onSearchChange}
        isSearchLoading={isSearchLoading}
        tasksListOptions={tasksListOptions}
        taskListingControls={taskListingControls}
        taskListFilterContent={taskListFilterContent}
        mobileListingStatus={mobileListingStatus}
        mobileListFacets={mobileListFacets}
        onSearchClose={onSearchClose}
        mobileActions={mobileActions}
        toggleValue={toggleValue}
        handleViewChange={handleViewChange}
        title={title}
        workspaceLabel={workspaceLabel}
        healthProps={healthProps}
      />
      {releaseNotes.dialogOpen && (
        <ReleaseNotesDialog
          open={releaseNotes.dialogOpen}
          onOpenChange={releaseNotes.closeDialog}
          entries={releaseNotes.unseenEntries}
          latestVersion={releaseNotes.latestVersion}
        />
      )}
      <HealthIssuesDialog
        open={healthIndicator.dialogOpen}
        onOpenChange={healthIndicator.closeDialog}
        issues={healthIndicator.issues}
      />
    </>
  );
}
