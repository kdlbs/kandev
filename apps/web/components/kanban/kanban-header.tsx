"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "@/lib/routing/client-router";
import { Button } from "@kandev/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import {
  IconColumns,
  IconList,
  IconLayoutKanban,
  IconMenu2,
  IconMessageCircle,
  IconTerminal2,
  IconHierarchy3,
  IconTimeline,
} from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { PageTopbar } from "@/components/page-topbar";
import { KanbanDisplayDropdown } from "../kanban-display-dropdown";
import { usePluginTaskFilters } from "@/hooks/use-plugin-task-filters";
import { ReleaseNotesDialog } from "../release-notes/release-notes-dialog";
import { HealthIndicatorButton, HealthIssuesDialog } from "../system-health/health-indicator";
import { TaskSearchInput } from "./task-search-input";
import { KanbanHeaderMobile } from "./kanban-header-mobile";
import { MainTopBarPluginActions } from "./main-top-bar-plugin-actions";
import { MobileMenuSheet } from "./mobile-menu-sheet";
import type { TasksListDisplayOptions } from "./mobile-menu-task-list-options";
import {
  resolveTaskListingNavigation,
  type TaskListingPage,
} from "@/lib/task-listing/view-navigation";
import type { MobileListFacetSettings } from "@/lib/tasks/mobile-list-query";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useAppStore } from "@/components/state-provider";
import { QuickChatActivityIndicator } from "@/components/quick-chat/quick-chat-activity-indicator";
import { useQuickChatActivity } from "@/components/quick-chat/use-quick-chat-activity";
import { useKanbanDisplaySettings } from "@/hooks/use-kanban-display-settings";
import { useReleaseNotes } from "@/hooks/use-release-notes";
import { useSystemHealthIndicator } from "@/hooks/use-system-health-indicator";
import { useQuickChatLauncher } from "@/hooks/use-quick-chat-launcher";
import { useQuickTerminalLauncher } from "@/hooks/use-quick-terminal-launcher";
import { TopbarMetrics } from "@/components/system-metrics/topbar-metrics";
import { SurfaceAction } from "@/components/actions/surface-action";
import type { ComponentProps, ReactNode, RefObject } from "react";

type KanbanHeaderProps = {
  workspaceId?: string;
  currentPage?: TaskListingPage;
  searchQuery?: string;
  onSearchChange?: (query: string) => void;
  onSearchClose?: () => void;
  isSearchLoading?: boolean;
  tasksListOptions?: TasksListDisplayOptions;
  taskListingControls?: ReactNode;
  mobileListingStatus?: ReactNode;
  mobileListFacets?: MobileListFacetSettings;
};

type ViewToggleItem = {
  value: string;
  icon: typeof IconLayoutKanban;
  /** Resolved at render — a `t()` here would freeze at the boot locale. */
  labelKey: string;
};

const VIEW_TOGGLE_ITEMS: ViewToggleItem[] = [
  { value: "kanban", icon: IconLayoutKanban, labelKey: "kanban:kanban" },
  { value: "pipeline", icon: IconTimeline, labelKey: "kanban:pipeline" },
  { value: "graph", icon: IconHierarchy3, labelKey: "kanban:graph" },
  { value: "threads", icon: IconColumns, labelKey: "kanban:threads" },
  { value: "list", icon: IconList, labelKey: "kanban:list" },
];

const DESKTOP_HEADER_NARROW_PX = 800;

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

function ViewToggleGroup({
  toggleValue,
  onValueChange,
  size,
  className,
  itemClassName,
}: {
  toggleValue: string;
  onValueChange: (value: string) => void;
  size?: ComponentProps<typeof ToggleGroup>["size"];
  className?: string;
  itemClassName?: string;
}) {
  const { t } = useTranslation();
  return (
    <ToggleGroup
      type="single"
      value={toggleValue}
      onValueChange={onValueChange}
      variant="outline"
      size={size}
      className={className}
    >
      {VIEW_TOGGLE_ITEMS.map(({ value, icon: Icon, labelKey }) => (
        <ToggleGroupItem
          key={value}
          value={value}
          data-testid={`view-toggle-${value}`}
          className={`cursor-pointer data-[state=on]:bg-muted data-[state=on]:text-foreground ${itemClassName ?? ""}`}
        >
          <Tooltip>
            <TooltipTrigger asChild>
              <span className="flex items-center justify-center">
                <Icon className="h-4 w-4" />
              </span>
            </TooltipTrigger>
            <TooltipContent>{t(labelKey)}</TooltipContent>
          </Tooltip>
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  );
}

function useIsHeaderNarrow(ref: RefObject<HTMLElement | null>): boolean {
  const [isNarrow, setIsNarrow] = useState(false);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const update = () => setIsNarrow(el.clientWidth < DESKTOP_HEADER_NARROW_PX);
    update();
    const observer = new ResizeObserver(update);
    observer.observe(el);
    return () => observer.disconnect();
  }, [ref]);

  return isNarrow;
}

function TabletQuickActions({ workspaceId }: { workspaceId?: string }) {
  const { t } = useTranslation();
  const handleOpenQuickChat = useQuickChatLauncher(workspaceId);
  const { activity: quickChatActivity, label: quickChatLabel } = useQuickChatActivity(workspaceId);
  const handleOpenQuickTerminal = useQuickTerminalLauncher(workspaceId);
  if (!workspaceId) return null;

  return (
    <>
      <SurfaceAction
        surface="topbar"
        presentation="mobile"
        label={t("sidebar:quickTerminal")}
        icon={<IconTerminal2 className="h-4 w-4" />}
        onClick={handleOpenQuickTerminal}
        data-testid="tablet-quick-terminal-button"
      />
      <SurfaceAction
        surface="topbar"
        presentation="mobile"
        label={quickChatLabel}
        icon={
          <span className="relative flex">
            <IconMessageCircle className="h-4 w-4" />
            <QuickChatActivityIndicator activity={quickChatActivity} />
          </span>
        }
        onClick={handleOpenQuickChat}
        data-testid="tablet-quick-chat-button"
      />
    </>
  );
}

function TabletHeader({
  title,
  workspaceLabel,
  workspaceId,
  currentPage,
  searchQuery,
  onSearchChange,
  isSearchLoading,
  toggleValue,
  handleViewChange,
  setMenuOpen,
  showHealthIndicator,
  onOpenHealthDialog,
  taskListingControls,
}: {
  title: string;
  workspaceLabel: string;
  workspaceId?: string;
  currentPage: TaskListingPage;
  searchQuery: string;
  onSearchChange?: (query: string) => void;
  isSearchLoading: boolean;
  toggleValue: string;
  handleViewChange: (value: string) => void;
  setMenuOpen: (open: boolean) => void;
  showHealthIndicator: boolean;
  onOpenHealthDialog: () => void;
  taskListingControls?: ReactNode;
}) {
  const { t } = useTranslation();
  const pluginTaskFilters = usePluginTaskFilters();

  return (
    <PageTopbar
      title={title}
      // 44px floor: this bar keeps its icon-lg touch controls above the
      // token's 40px. The md: variant is required — tablets render at md+
      // where the token's md:min-h-10 would beat an unprefixed floor.
      className="md:min-h-11"
      actionsClassName="gap-2"
      actions={
        <>
          {onSearchChange && (
            <TaskSearchInput
              value={searchQuery}
              onChange={onSearchChange}
              placeholder={t("kanban:searchPlaceholder")}
              isLoading={isSearchLoading}
              className="hidden md:flex w-48 lg:w-56 [&_input]:h-8"
            />
          )}
          <MainTopBarPluginActions
            workspaceId={workspaceId}
            workspaceLabel={workspaceLabel}
            currentPage={currentPage}
          />
          <TopbarMetrics size="lg" />
          <TabletQuickActions workspaceId={workspaceId} />
          {taskListingControls}
          <TooltipProvider>
            <ViewToggleGroup toggleValue={toggleValue} onValueChange={handleViewChange} size="lg" />
          </TooltipProvider>
          {currentPage !== "threads" && (
            <KanbanDisplayDropdown
              triggerSize="icon-lg"
              currentPage={currentPage}
              pluginFilters={pluginTaskFilters.filters}
              pluginFilterSelections={pluginTaskFilters.selections}
              onPluginFilterChange={pluginTaskFilters.setFilterSelection}
            />
          )}
          <HealthIndicatorButton
            hasIssues={showHealthIndicator}
            onClick={onOpenHealthDialog}
            size="icon-lg"
          />
          <Button
            variant="outline"
            size="icon-lg"
            onClick={() => setMenuOpen(true)}
            className="cursor-pointer"
          >
            <IconMenu2 className="h-4 w-4" />
            <span className="sr-only">{t("kanban:openMenu")}</span>
          </Button>
        </>
      }
    />
  );
}

function DesktopHeader({
  title,
  workspaceLabel,
  workspaceId,
  currentPage,
  searchQuery,
  onSearchChange,
  isSearchLoading,
  toggleValue,
  handleViewChange,
  showHealthIndicator,
  onOpenHealthDialog,
  taskListingControls,
}: {
  title: string;
  workspaceLabel: string;
  workspaceId?: string;
  currentPage: TaskListingPage;
  searchQuery: string;
  onSearchChange?: (query: string) => void;
  isSearchLoading: boolean;
  toggleValue: string;
  handleViewChange: (value: string) => void;
  showHealthIndicator: boolean;
  onOpenHealthDialog: () => void;
  taskListingControls?: ReactNode;
}) {
  const { t } = useTranslation();
  const headerRef = useRef<HTMLElement>(null);
  const isNarrow = useIsHeaderNarrow(headerRef);
  const pluginTaskFilters = usePluginTaskFilters();
  const searchInput = onSearchChange ? (
    <TaskSearchInput
      value={searchQuery}
      onChange={onSearchChange}
      placeholder={t("kanban:searchTasksPlaceholder")}
      isLoading={isSearchLoading}
      className={`${isNarrow ? "w-44" : "w-72 xl:w-80"} [&_input]:h-8`}
    />
  ) : null;
  const centerSearch =
    searchInput && !isNarrow ? <div data-testid="kanban-header-search">{searchInput}</div> : null;
  const actionsSearch = isNarrow ? searchInput : null;

  return (
    <PageTopbar
      ref={headerRef}
      title={title}
      center={centerSearch}
      actions={
        <>
          {actionsSearch}
          <MainTopBarPluginActions
            workspaceId={workspaceId}
            workspaceLabel={workspaceLabel}
            currentPage={currentPage}
          />
          <TopbarMetrics size="lg" />
          {taskListingControls}
          <TooltipProvider>
            <ViewToggleGroup toggleValue={toggleValue} onValueChange={handleViewChange} size="lg" />
          </TooltipProvider>
          <KanbanDisplayDropdown
            triggerSize="icon-lg"
            currentPage={currentPage}
            pluginFilters={pluginTaskFilters.filters}
            pluginFilterSelections={pluginTaskFilters.selections}
            onPluginFilterChange={pluginTaskFilters.setFilterSelection}
          />
          <HealthIndicatorButton
            hasIssues={showHealthIndicator}
            onClick={onOpenHealthDialog}
            size="icon-lg"
          />
        </>
      }
    />
  );
}

function useHeaderView(
  currentPage: TaskListingPage,
  workspaceId: string | undefined,
  workflowId: string | null,
  onViewModeChange: (mode: string) => void,
) {
  const router = useRouter();
  return (value: string) => {
    const next = resolveTaskListingNavigation({
      view: value,
      currentPage,
      workspaceId,
      workflowId,
    });
    if (!next) return;
    onViewModeChange(next.view);
    if (next.href) router.push(next.href);
  };
}

export function KanbanHeader({
  workspaceId,
  currentPage = "kanban",
  searchQuery = "",
  onSearchChange,
  isSearchLoading = false,
  onSearchClose,
  tasksListOptions,
  taskListingControls,
  mobileListingStatus,
  mobileListFacets,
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
  const handleViewChange = useHeaderView(currentPage, workspaceId, workflowId, onViewModeChange);
  const title = getHeaderTitle(currentPage, t);
  const workspaceLabel = getWorkspaceLabel(workspaces, activeWorkspaceId, t);

  const healthProps = toHeaderHealthProps(healthIndicator);
  const sharedSearch = { searchQuery, onSearchChange, isSearchLoading };

  return (
    <>
      <HeaderForBreakpoint
        isMobile={isMobile}
        isTablet={isTablet}
        workspaceId={workspaceId}
        currentPage={currentPage}
        title={title}
        workspaceLabel={workspaceLabel}
        search={sharedSearch}
        onSearchClose={onSearchClose}
        tasksListOptions={tasksListOptions}
        taskListingControls={taskListingControls}
        mobileListingStatus={mobileListingStatus}
        mobileListFacets={mobileListFacets}
        toggleValue={toggleValue}
        handleViewChange={handleViewChange}
        isMenuOpen={isMenuOpen}
        setMenuOpen={setMenuOpen}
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

type HeaderForBreakpointProps = {
  isMobile: boolean;
  isTablet: boolean;
  workspaceId?: string;
  currentPage: TaskListingPage;
  title: string;
  workspaceLabel: string;
  search: {
    searchQuery: string;
    onSearchChange?: (query: string) => void;
    isSearchLoading: boolean;
  };
  onSearchClose?: () => void;
  tasksListOptions?: TasksListDisplayOptions;
  taskListingControls?: ReactNode;
  mobileListingStatus?: ReactNode;
  mobileListFacets?: MobileListFacetSettings;
  toggleValue: string;
  handleViewChange: (value: string) => void;
  isMenuOpen: boolean;
  setMenuOpen: (open: boolean) => void;
  healthProps: ReturnType<typeof toHeaderHealthProps>;
};

function HeaderForBreakpoint({
  isMobile,
  isTablet,
  workspaceId,
  currentPage,
  title,
  workspaceLabel,
  search,
  onSearchClose,
  tasksListOptions,
  taskListingControls,
  mobileListingStatus,
  mobileListFacets,
  toggleValue,
  handleViewChange,
  isMenuOpen,
  setMenuOpen,
  healthProps,
}: HeaderForBreakpointProps) {
  if (isMobile) {
    return (
      <KanbanHeaderMobile
        workspaceId={workspaceId}
        currentPage={currentPage}
        title={title}
        workspaceLabel={workspaceLabel}
        mobileListingStatus={mobileListingStatus}
        mobileListFacets={mobileListFacets}
        taskListingControls={taskListingControls}
        {...search}
        onSearchClose={onSearchClose}
        tasksListOptions={tasksListOptions}
      />
    );
  }
  if (isTablet) {
    return (
      <>
        <TabletHeader
          title={title}
          workspaceLabel={workspaceLabel}
          workspaceId={workspaceId}
          currentPage={currentPage}
          {...search}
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
          {...search}
          tasksListOptions={tasksListOptions}
        />
      </>
    );
  }
  return (
    <DesktopHeader
      title={title}
      workspaceLabel={workspaceLabel}
      workspaceId={workspaceId}
      currentPage={currentPage}
      {...search}
      taskListingControls={taskListingControls}
      toggleValue={toggleValue}
      handleViewChange={handleViewChange}
      {...healthProps}
    />
  );
}
