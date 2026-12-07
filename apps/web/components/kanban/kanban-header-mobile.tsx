"use client";

import { useRef, type MouseEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import { PageTopbar } from "@/components/page-topbar";
import { MobileMenuSheet } from "./mobile-menu-sheet";
import { MobileListingContext } from "./mobile-listing-context";
import { AppNavSheet } from "@/components/navigation/app-nav-sheet";
import { MobileListingMenuActions } from "./mobile-listing-menu-actions";
import type { TasksListDisplayOptions } from "./mobile-menu-task-list-options";
import { useAppStore } from "@/components/state-provider";
import type { TaskListingPage } from "@/lib/task-listing/view-navigation";

type KanbanHeaderMobileProps = {
  workspaceId?: string;
  currentPage?: TaskListingPage;
  title: string;
  workspaceLabel: string;
  searchQuery?: string;
  onSearchChange?: (query: string) => void;
  workflowScope?: string | null;
  repositoryScope?: string | null;
  isSearchLoading?: boolean;
  tasksListOptions?: TasksListDisplayOptions;
  taskListFilterContent?: ReactNode;
  taskListingControls?: ReactNode;
  mobileListingStatus?: ReactNode;
  mobileActions?: ReactNode;
};

const MODE_LABELS: Record<TaskListingPage, string> = {
  kanban: "kanban:board",
  tasks: "kanban:list",
  threads: "threads:title",
};

function useMobileListingSearch(onSearchChange: KanbanHeaderMobileProps["onSearchChange"]) {
  const isSearchOpen = useAppStore((state) => state.mobileKanban.isSearchOpen);
  const setSearchOpen = useAppStore((state) => state.setMobileKanbanSearchOpen);

  function toggleSearch() {
    setSearchOpen(!isSearchOpen);
    // A hidden search must not leave the listing filtered.
    if (isSearchOpen) onSearchChange?.("");
  }

  return { isSearchOpen, toggleSearch };
}

export function KanbanHeaderMobile({
  workspaceId,
  currentPage = "kanban",
  title,
  workspaceLabel,
  searchQuery = "",
  onSearchChange,
  workflowScope,
  repositoryScope,
  isSearchLoading = false,
  tasksListOptions,
  taskListFilterContent,
  taskListingControls,
  mobileListingStatus,
  mobileActions,
}: KanbanHeaderMobileProps) {
  const { t } = useTranslation();
  const isMenuOpen = useAppStore((state) => state.mobileKanban.isMenuOpen);
  const setMenuOpen = useAppStore((state) => state.setMobileKanbanMenuOpen);
  const { isSearchOpen, toggleSearch } = useMobileListingSearch(onSearchChange);
  const openerRef = useRef<HTMLButtonElement | null>(null);
  const restoreFocusRef = useRef(true);

  function openMenu(event: MouseEvent<HTMLButtonElement>) {
    openerRef.current = event.currentTarget;
    restoreFocusRef.current = true;
    setMenuOpen(true);
  }

  function closeMenuForAction(restoreFocus = false) {
    restoreFocusRef.current = restoreFocus;
    setMenuOpen(false);
  }

  function restoreMenuFocus(event: Event) {
    event.preventDefault();
    if (restoreFocusRef.current && openerRef.current?.isConnected) {
      openerRef.current.focus({ preventScroll: true });
    }
  }

  return (
    <>
      <PageTopbar
        title={title}
        testId={currentPage === "threads" ? "threads-mobile-topbar" : undefined}
        titleSlot={
          <div className="flex min-w-0 items-center">
            <MobileListingContext
              context={workspaceLabel}
              label={t(MODE_LABELS[currentPage])}
              status={currentPage === "threads" ? <ThreadViewSyncStatus /> : undefined}
              onClick={openMenu}
              aria-haspopup="dialog"
              aria-expanded={isMenuOpen}
              data-testid="mobile-topbar-page-context"
            />
            {mobileListingStatus}
          </div>
        }
        className="h-14 min-h-14"
        showStatusTrigger={false}
        homeAffordance="none"
        freeWidth="lead"
        actions={
          <>
            {mobileActions}
            <AppNavSheet />
          </>
        }
      />
      <MobileMenuSheet
        listingOnly
        open={isMenuOpen}
        onOpenChange={setMenuOpen}
        onCloseAutoFocus={restoreMenuFocus}
        workspaceId={workspaceId}
        currentPage={currentPage}
        workflowScope={workflowScope}
        repositoryScope={repositoryScope}
        searchQuery={searchQuery}
        onSearchChange={onSearchChange}
        isSearchLoading={isSearchLoading}
        tasksListOptions={tasksListOptions}
        taskListFilterContent={taskListFilterContent}
        listingControls={taskListingControls}
        pageActions={
          <MobileListingMenuActions
            showWorkspaceActions={false}
            workspaceId={workspaceId}
            workspaceLabel={workspaceLabel}
            currentPage={currentPage}
            open={isMenuOpen}
            closeMenu={closeMenuForAction}
            onToggleSearch={currentPage !== "tasks" && onSearchChange ? toggleSearch : undefined}
            isSearchOpen={isSearchOpen}
            returnFocusRef={openerRef}
          />
        }
      />
    </>
  );
}

function ThreadViewSyncStatus() {
  const { t } = useTranslation();
  const error = useAppStore((state) => state.threadViews.syncError);
  if (!error) return null;
  return (
    <span
      role="status"
      className="shrink-0 text-destructive"
      data-testid="threads-mobile-view-sync-status"
    >
      <IconAlertTriangle aria-hidden="true" className="size-4" />
      <span className="sr-only">{t("threads:failedToSyncViews")}</span>
    </span>
  );
}
