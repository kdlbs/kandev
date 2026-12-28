"use client";

import {
  useEffect,
  useRef,
  useState,
  type ComponentProps,
  type ReactNode,
  type RefObject,
} from "react";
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
import { PageTopbar } from "@/components/page-topbar";
import { KanbanDisplayDropdown } from "../kanban-display-dropdown";
import {
  TaskListingToolbarControls,
  type TaskListingToolbarView,
} from "../task-listing-toolbar-controls";
import { usePluginTaskFilters } from "@/hooks/use-plugin-task-filters";
import { HealthIndicatorButton } from "../system-health/health-indicator";
import { TaskSearchInput } from "./task-search-input";
import { MainTopBarPluginActions } from "./main-top-bar-plugin-actions";
import type { TaskListingPage } from "@/lib/task-listing/view-navigation";
import { QuickChatActivityIndicator } from "@/components/quick-chat/quick-chat-activity-indicator";
import { useQuickChatActivity } from "@/components/quick-chat/use-quick-chat-activity";
import { useQuickChatLauncher } from "@/hooks/use-quick-chat-launcher";
import { useQuickTerminalLauncher } from "@/hooks/use-quick-terminal-launcher";
import { TopbarMetrics } from "@/components/system-metrics/topbar-metrics";
import { SurfaceAction } from "@/components/actions/surface-action";

type ViewToggleItem = {
  value: string;
  icon: typeof IconLayoutKanban;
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

function ViewToggleGroup({
  toggleValue,
  onValueChange,
  size,
  className,
  itemClassName,
  values,
}: {
  toggleValue: string;
  onValueChange: (value: string) => void;
  size?: ComponentProps<typeof ToggleGroup>["size"];
  className?: string;
  itemClassName?: string;
  values?: string[];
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
      {VIEW_TOGGLE_ITEMS.filter((item) => !values || values.includes(item.value)).map(
        ({ value, icon: Icon, labelKey }) => (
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
        ),
      )}
    </ToggleGroup>
  );
}

function SharedTaskListingToolbar({
  handleViewChange,
  pluginFilters,
  pluginFilterSelections,
  onPluginFilterChange,
  view,
}: {
  handleViewChange: (value: string) => void;
  pluginFilters: ReturnType<typeof usePluginTaskFilters>["filters"];
  pluginFilterSelections: ReturnType<typeof usePluginTaskFilters>["selections"];
  onPluginFilterChange: ReturnType<typeof usePluginTaskFilters>["setFilterSelection"];
  view: TaskListingToolbarView | undefined;
}) {
  return (
    <TaskListingToolbarControls
      view={view}
      onViewChange={(next) => handleViewChange(next === "board" ? "kanban" : "list")}
      filterContent={
        <KanbanDisplayDropdown
          currentPage="kanban"
          section="filters"
          pluginFilters={pluginFilters}
          pluginFilterSelections={pluginFilterSelections}
          onPluginFilterChange={onPluginFilterChange}
        />
      }
      displayContent={
        <KanbanDisplayDropdown
          currentPage="kanban"
          section="display"
          pluginFilters={pluginFilters}
          pluginFilterSelections={pluginFilterSelections}
          onPluginFilterChange={onPluginFilterChange}
        />
      }
    />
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

function TabletListingActions({
  currentPage,
  toggleValue,
  handleViewChange,
  taskListingControls,
}: {
  currentPage: TaskListingPage;
  toggleValue: string;
  handleViewChange: (value: string) => void;
  taskListingControls?: ReactNode;
}) {
  const pluginTaskFilters = usePluginTaskFilters();
  return (
    <>
      {taskListingControls}
      {currentPage === "kanban" && (
        <SharedTaskListingToolbar
          view={toggleValue === "kanban" ? "board" : undefined}
          handleViewChange={handleViewChange}
          pluginFilters={pluginTaskFilters.filters}
          pluginFilterSelections={pluginTaskFilters.selections}
          onPluginFilterChange={pluginTaskFilters.setFilterSelection}
        />
      )}
      {currentPage !== "tasks" && (
        <TooltipProvider>
          <ViewToggleGroup
            toggleValue={toggleValue}
            onValueChange={handleViewChange}
            values={currentPage === "kanban" ? ["pipeline", "graph", "threads"] : undefined}
            size="lg"
          />
        </TooltipProvider>
      )}
      {(currentPage === "threads" || (currentPage === "tasks" && !taskListingControls)) && (
        <KanbanDisplayDropdown
          triggerSize="icon-lg"
          currentPage={currentPage}
          pluginFilters={pluginTaskFilters.filters}
          pluginFilterSelections={pluginTaskFilters.selections}
          onPluginFilterChange={pluginTaskFilters.setFilterSelection}
        />
      )}
    </>
  );
}

const WRAPPED_TOPBAR = {
  className: "h-auto [&>div:first-child]:shrink-0",
  freeWidth: "actions",
  actionsClassName: "min-w-0 flex-1 flex-wrap justify-end gap-1",
} as const;

export function TabletHeader({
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

  return (
    <PageTopbar
      title={title}
      {...WRAPPED_TOPBAR}
      className={`${WRAPPED_TOPBAR.className} md:min-h-11`}
      actions={
        <>
          {onSearchChange && (
            <TaskSearchInput
              value={searchQuery}
              onChange={onSearchChange}
              placeholder={t("kanban:searchPlaceholder")}
              isLoading={isSearchLoading}
              inputTestId={currentPage === "tasks" ? "tasks-list-search" : undefined}
              className="hidden md:flex min-w-28 flex-1 max-w-56 [&_input]:h-8"
            />
          )}
          <MainTopBarPluginActions
            workspaceId={workspaceId}
            workspaceLabel={workspaceLabel}
            currentPage={currentPage}
          />
          <TopbarMetrics size="lg" />
          <TabletQuickActions workspaceId={workspaceId} />
          <div className="flex flex-wrap items-center justify-end gap-1">
            {" "}
            <TabletListingActions
              currentPage={currentPage}
              toggleValue={toggleValue}
              handleViewChange={handleViewChange}
              taskListingControls={taskListingControls}
            />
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
          </div>
        </>
      }
    />
  );
}

export function DesktopHeader({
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
      inputTestId={currentPage === "tasks" ? "tasks-list-search" : undefined}
      className={`${isNarrow ? "min-w-24 max-w-44 flex-1" : "w-72 xl:w-80"} [&_input]:h-8`}
    />
  ) : null;
  const centerSearch =
    searchInput && !isNarrow ? <div data-testid="kanban-header-search">{searchInput}</div> : null;
  const actionsSearch = isNarrow ? searchInput : null;

  return (
    <PageTopbar
      ref={headerRef}
      {...(isNarrow && WRAPPED_TOPBAR)}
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
          {currentPage === "kanban" && (
            <SharedTaskListingToolbar
              view={toggleValue === "kanban" ? "board" : undefined}
              handleViewChange={handleViewChange}
              pluginFilters={pluginTaskFilters.filters}
              pluginFilterSelections={pluginTaskFilters.selections}
              onPluginFilterChange={pluginTaskFilters.setFilterSelection}
            />
          )}
          {currentPage !== "tasks" && (
            <TooltipProvider>
              <ViewToggleGroup
                toggleValue={toggleValue}
                onValueChange={handleViewChange}
                values={currentPage === "kanban" ? ["pipeline", "graph", "threads"] : undefined}
                size="lg"
              />
            </TooltipProvider>
          )}
          {(currentPage === "threads" || (currentPage === "tasks" && !taskListingControls)) && (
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
        </>
      }
    />
  );
}
