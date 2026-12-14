"use client";

import { useRef } from "react";
import { linkToTasks } from "@/lib/links";
import { useRouter } from "@/lib/routing/client-router";
import { useKanbanDisplaySettings } from "@/hooks/use-kanban-display-settings";
import { usePluginTaskFilters } from "@/hooks/use-plugin-task-filters";
import { useAppStore } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type {
  MobileColumnsSection,
  MobileDisplayOptionsProps,
} from "@/components/kanban/mobile-display-options";
import type { MobileMenuSheetProps } from "@/components/kanban/mobile-menu-sheet";
import type { TasksListDisplayOptions } from "@/components/kanban/mobile-menu-task-list-options";
import {
  resolveTaskListingNavigation,
  type TaskListingPage,
} from "@/lib/task-listing/view-navigation";

type MobileMenuViewChangeInput = {
  currentPage: TaskListingPage;
  workspaceId?: string;
  activeWorkflowId: string | null;
  workflowScope?: string | null;
  repositoryScope?: string | null;
  repositoryIds: readonly string[];
  searchQuery?: string;
  validWorkflowIds: readonly string[];
  validRepositoryIds: readonly string[];
  isMobile: boolean;
  onViewModeChange: (mode: string) => void;
  onRepositoryChange: (value: string | "all") => void;
  onOpenChange: (open: boolean) => void;
  router: ReturnType<typeof useRouter>;
};

function buildMobileMenuViewChange({
  currentPage,
  workspaceId,
  activeWorkflowId,
  workflowScope,
  repositoryScope,
  repositoryIds,
  searchQuery,
  validWorkflowIds,
  validRepositoryIds,
  isMobile,
  onViewModeChange,
  onRepositoryChange,
  onOpenChange,
  router,
}: MobileMenuViewChangeInput) {
  return (value: string) => {
    const next = resolveTaskListingNavigation({
      view: value,
      currentPage,
      workspaceId,
      workflowId: currentPage === "tasks" ? (workflowScope ?? activeWorkflowId) : activeWorkflowId,
      repositoryIds,
      repositoryId: currentPage === "tasks" ? (repositoryScope ?? null) : null,
      searchQuery,
      validWorkflowIds,
      validRepositoryIds,
      allowPipeline: !isMobile,
    });
    if (!next) return;
    onViewModeChange(next.view);
    if (next.boardRepositoryId) onRepositoryChange(next.boardRepositoryId);
    // Phone List opens the saved sidebar view. Explicit scope parameters are temporary link filters.
    if (next.href)
      router.push(isMobile && next.view === "list" ? linkToTasks(workspaceId) : next.href);
    onOpenChange(false);
  };
}

/** The page a phone is on pins the segment, exactly as it does on desktop. */
function resolveMobileMenuViewValue(currentPage: TaskListingPage, effectiveView: string): string {
  if (currentPage === "tasks") return "list";
  return currentPage === "threads" ? "threads" : effectiveView;
}

type BuildMobileDisplayOptionsInput = Omit<
  MobileDisplayOptionsProps,
  | "showTaskDetails"
  | "showWorkflow"
  | "showRepository"
  | "showPreviewPanel"
  | "tasksListOptions"
  | "columnsSection"
  | "showBoardControls"
> & {
  currentPage: TaskListingPage;
  isMobile: boolean;
  tasksListOptions?: TasksListDisplayOptions;
};

function buildMobileDisplayOptions({
  currentPage,
  isMobile,
  tasksListOptions,
  columnsSection,
  ...rest
}: BuildMobileDisplayOptionsInput & {
  columnsSection: MobileColumnsSection | null;
}): MobileDisplayOptionsProps {
  return {
    ...rest,
    showTaskDetails: currentPage === "tasks",
    showWorkflow: currentPage !== "tasks" && (!isMobile || currentPage !== "kanban"),
    showRepository: currentPage !== "threads" && currentPage !== "tasks",
    showPreviewPanel: currentPage !== "threads",
    tasksListOptions: isMobile && currentPage === "tasks" ? tasksListOptions : undefined,
    columnsSection,
    showBoardControls: currentPage === "kanban",
  };
}

type BuildMenuDisplayOptionsInput = {
  displaySettings: ReturnType<typeof useKanbanDisplaySettings>;
  currentPage: TaskListingPage;
  isMobile: boolean;
  columnsSection: MobileColumnsSection | null;
  tasksListOptions?: TasksListDisplayOptions;
  pluginFilters: MobileDisplayOptionsProps["pluginFilters"];
  pluginFilterSelections: MobileDisplayOptionsProps["pluginFilterSelections"];
  onPluginFilterChange: MobileDisplayOptionsProps["onPluginFilterChange"];
};

function buildMenuDisplayOptions({
  displaySettings,
  currentPage,
  isMobile,
  columnsSection,
  tasksListOptions,
  pluginFilters,
  pluginFilterSelections,
  onPluginFilterChange,
}: BuildMenuDisplayOptionsInput): MobileDisplayOptionsProps {
  return buildMobileDisplayOptions({
    activeWorkflowId: displaySettings.activeWorkflowId,
    workflows: displaySettings.workflows,
    onWorkflowChange: displaySettings.onWorkflowChange,
    repositoryValue: displaySettings.allRepositoriesSelected
      ? "all"
      : (displaySettings.selectedRepositoryId ?? "all"),
    repositories: displaySettings.repositories,
    repositoriesLoading: displaySettings.repositoriesLoading,
    onRepositoryChange: displaySettings.onRepositoryChange,
    enablePreviewOnClick: displaySettings.enablePreviewOnClick,
    onTogglePreviewOnClick: displaySettings.onTogglePreviewOnClick,
    tasksListShowDetails: displaySettings.tasksListShowDetails,
    onToggleTasksListShowDetails: displaySettings.onToggleTasksListShowDetails,
    kanbanShowCardDetails: displaySettings.kanbanShowCardDetails,
    onToggleKanbanShowCardDetails: displaySettings.onToggleKanbanShowCardDetails,
    currentPage,
    isMobile,
    columnsSection,
    tasksListOptions,
    boardSort: displaySettings.boardSort,
    priorityFilterTokens: displaySettings.priorityFilterTokens,
    onBoardSortChange: displaySettings.onBoardSortChange,
    onPriorityFilterChange: displaySettings.onPriorityFilterChange,
    pluginFilters: currentPage === "threads" ? [] : pluginFilters,
    pluginFilterSelections,
    onPluginFilterChange,
  });
}

/**
 * The phone's Columns block, scoped to the workflow the board reported as
 * focused. Off the phone kanban it is null — there the swimlane header owns
 * the control, and rendering both would duplicate its testids.
 */
function buildColumnsSection({
  isMobile,
  currentPage,
  focusedWorkflowId,
  eligibleWorkflows,
  snapshots,
  hiddenWorkflowStepIds,
  onToggleStepVisibility,
  workflowIdsWithAutoHideEmptySteps,
  onToggleAutoHideEmpty,
}: {
  isMobile: boolean;
  currentPage: TaskListingPage;
  focusedWorkflowId: string | null;
  eligibleWorkflows: Array<{ id: string; name: string }>;
  snapshots: Record<string, { steps?: Array<{ id: string; title: string; position: number }> }>;
  hiddenWorkflowStepIds: Record<string, string[]>;
  onToggleStepVisibility: (workflowId: string, stepId: string) => void;
  workflowIdsWithAutoHideEmptySteps: string[];
  onToggleAutoHideEmpty: (workflowId: string) => void;
}): MobileColumnsSection | null {
  if (!isMobile || currentPage !== "kanban" || !focusedWorkflowId) return null;
  const workflow = eligibleWorkflows.find((item) => item.id === focusedWorkflowId);
  if (!workflow) return null;
  return {
    workflowId: workflow.id,
    workflowName: workflow.name,
    steps: snapshots[workflow.id]?.steps ?? [],
    hiddenStepIds: hiddenWorkflowStepIds[workflow.id] ?? [],
    onToggle: onToggleStepVisibility,
    autoHideEmpty: workflowIdsWithAutoHideEmptySteps.includes(workflow.id),
    onToggleAutoHide: onToggleAutoHideEmpty,
  };
}

/** All of `MobileMenuSheet`'s data wiring — settings, view-change routing — kept out of the component so its own body stays render-only. */
export function useMobileMenuSheetState({
  onOpenChange,
  workspaceId,
  currentPage,
  searchQuery,
  workflowScope,
  repositoryScope,
  tasksListOptions,
}: Pick<
  MobileMenuSheetProps,
  | "open"
  | "onOpenChange"
  | "workspaceId"
  | "currentPage"
  | "searchQuery"
  | "workflowScope"
  | "repositoryScope"
  | "tasksListOptions"
>) {
  const contentRef = useRef<HTMLDivElement | null>(null);
  const router = useRouter();
  const { isMobile } = useResponsiveBreakpoint();
  const displaySettings = useKanbanDisplaySettings();
  const {
    workflows,
    activeWorkflowId,
    repositories,
    selectedRepositoryIds,
    effectiveTaskListingView,
    eligibleWorkflows,
    snapshots,
    hiddenWorkflowStepIds,
    onToggleStepVisibility,
    workflowIdsWithAutoHideEmptySteps,
    onToggleAutoHideEmpty,
    onRepositoryChange,
  } = displaySettings;
  const { onViewModeChange } = displaySettings;
  const {
    filters: pluginFilters,
    selections: pluginFilterSelections,
    setFilterSelection: onPluginFilterChange,
  } = usePluginTaskFilters();
  const focusedWorkflowId = useAppStore((state) => state.mobileKanban.focusedWorkflowId);
  const columnsSection = buildColumnsSection({
    isMobile,
    currentPage: currentPage ?? "kanban",
    focusedWorkflowId,
    eligibleWorkflows,
    snapshots,
    hiddenWorkflowStepIds,
    onToggleStepVisibility,
    workflowIdsWithAutoHideEmptySteps,
    onToggleAutoHideEmpty,
  });
  const viewValue = resolveMobileMenuViewValue(currentPage ?? "kanban", effectiveTaskListingView);
  const handleViewChange = buildMobileMenuViewChange({
    currentPage: currentPage ?? "kanban",
    workspaceId,
    activeWorkflowId,
    workflowScope,
    repositoryScope,
    repositoryIds: selectedRepositoryIds,
    searchQuery,
    validWorkflowIds: workflows
      .filter((workflow) => !workspaceId || workflow.workspaceId === workspaceId)
      .map((workflow) => workflow.id),
    validRepositoryIds: repositories.map((repository) => repository.id),
    isMobile,
    onViewModeChange,
    onRepositoryChange,
    onOpenChange,
    router,
  });
  const displayOptions = buildMenuDisplayOptions({
    displaySettings,
    currentPage: currentPage ?? "kanban",
    isMobile,
    columnsSection,
    tasksListOptions,
    pluginFilters,
    pluginFilterSelections,
    onPluginFilterChange,
  });
  const focusMenu = (event: Event) => {
    event.preventDefault();
    contentRef.current?.focus({ preventScroll: true });
  };

  return { contentRef, isMobile, viewValue, handleViewChange, displayOptions, focusMenu };
}
