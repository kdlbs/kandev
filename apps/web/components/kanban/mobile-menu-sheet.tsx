"use client";
import { MobileListingOptionsContext } from "./mobile-listing-options-context";
import {
  MobileConfirmationHost,
  MobileConfirmationHostBody,
} from "@/components/confirmation/mobile-confirmation-host";
import { type ReactNode, type RefObject } from "react";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@kandev/ui/sheet";
import { Drawer, DrawerContent, DrawerHeader, DrawerTitle } from "@kandev/ui/drawer";
import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import {
  IconColumns,
  IconLayoutKanban,
  IconList,
  IconHierarchy3,
  IconTimeline,
} from "@tabler/icons-react";
import { MobileWorkspaceActionsSection } from "@/components/app-sidebar/app-sidebar-workspace-actions";
import { AppSidebarWorkspacePicker } from "@/components/app-sidebar/app-sidebar-workspace-picker";
import {
  AppNavSections,
  useAppNavDialogs,
  type AppNavDialogControls,
} from "@/components/navigation/app-nav-sections";
import { TaskSearchInput } from "./task-search-input";
import type { TasksListDisplayOptions } from "./mobile-menu-task-list-options";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";
import { useMobileMenuSheetState } from "@/hooks/use-mobile-menu-sheet-state";
import { MobileDisplayOptions } from "./mobile-display-options";
import type { MobileDisplayOptionsProps } from "./mobile-display-options";
import { TaskListingToolbarControls } from "@/components/task-listing-toolbar-controls";
import { MobileSidebarViewEditor } from "@/components/task/sidebar-filter/mobile-sidebar-view-editor";
export type { MobileDisplayOptionsProps, MobileColumnsSection } from "./mobile-display-options";
import {
  mobileControlClass,
  mobileControlIconClass,
  mobileSectionClass,
  mobileSectionTitleClass,
} from "./mobile-menu-styles";
import type { TaskListingPage } from "@/lib/task-listing/view-navigation";
import type { MobileListFacetSettings } from "@/lib/tasks/mobile-list-query";
export type MobileMenuSheetProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCloseAutoFocus?: (event: Event) => void;
  workspaceId?: string;
  currentPage?: TaskListingPage;
  searchQuery?: string;
  onSearchChange?: (query: string) => void;
  workflowScope?: string | null;
  repositoryScope?: string | null;
  isSearchLoading?: boolean;
  tasksListOptions?: TasksListDisplayOptions;
  taskListFilterContent?: ReactNode;
  pageActions?: ReactNode;
  listingOnly?: boolean;
  listingControls?: ReactNode;
  mobileListFacets?: MobileListFacetSettings;
};

function MobileSearchSection({
  searchQuery,
  onSearchChange,
  isSearchLoading,
}: {
  searchQuery: string;
  onSearchChange?: (query: string) => void;
  isSearchLoading: boolean;
}) {
  const { t } = useTranslation();
  if (!onSearchChange) return null;

  return (
    <div className={mobileSectionClass}>
      <label className={mobileSectionTitleClass}>{t("kanban:searchSection")}</label>
      <TaskSearchInput
        value={searchQuery}
        onChange={onSearchChange}
        placeholder={t("kanban:searchTasksPlaceholder")}
        isLoading={isSearchLoading}
        className="w-full [&_[data-slot=input]]:h-10 [&_[data-slot=input]]:pl-9 [&_[data-slot=input]]:pr-9 [&_[data-slot=input]]:text-sm"
      />
    </div>
  );
}

function MobileWorkspaceSection({ onOpenChange }: { onOpenChange: (open: boolean) => void }) {
  const { t } = useTranslation();
  return (
    <div className={mobileSectionClass}>
      <label className={mobileSectionTitleClass}>{t("common:workspace")}</label>
      <AppSidebarWorkspacePicker
        modal={false}
        onActionComplete={() => onOpenChange(false)}
        triggerClassName={cn("flex-none", mobileControlClass)}
        triggerTestId="mobile-workspace-trigger"
        chevronTestId="mobile-workspace-trigger-chevron"
        itemTestIdPrefix="mobile-workspace-item"
        contentClassName="w-80 max-w-[calc(100vw-2rem)]"
      />
    </div>
  );
}

function MobileViewSection({
  viewValue,
  onViewChange,
  showPipeline,
  includeBoardList = true,
  boardLabel = false,
}: {
  viewValue: string;
  onViewChange: (value: string) => void;
  showPipeline: boolean;
  includeBoardList?: boolean;
  boardLabel?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className={mobileSectionClass}>
      <label className={mobileSectionTitleClass}>{t("kanban:view")}</label>
      <ToggleGroup
        type="single"
        value={viewValue}
        onValueChange={onViewChange}
        variant="outline"
        className="w-full justify-start"
      >
        {includeBoardList && (
          <ToggleGroupItem
            value="kanban"
            className="h-11 min-h-11 min-w-0 flex-1 cursor-pointer gap-2 text-sm data-[state=on]:bg-muted data-[state=on]:text-foreground"
          >
            <IconLayoutKanban className={mobileControlIconClass} />
            {boardLabel ? t("kanban:board") : t("kanban:kanban")}
          </ToggleGroupItem>
        )}
        {showPipeline && (
          <ToggleGroupItem
            value="pipeline"
            className="h-11 min-h-11 min-w-0 flex-1 cursor-pointer gap-2 text-sm data-[state=on]:bg-muted data-[state=on]:text-foreground"
          >
            <IconTimeline className={mobileControlIconClass} />
            {t("kanban:pipeline")}
          </ToggleGroupItem>
        )}
        {showPipeline && (
          <ToggleGroupItem
            value="graph"
            className="h-11 min-h-11 min-w-0 flex-1 cursor-pointer gap-2 text-sm data-[state=on]:bg-muted data-[state=on]:text-foreground"
          >
            <IconHierarchy3 className={mobileControlIconClass} />
            {t("kanban:graph")}
          </ToggleGroupItem>
        )}
        <ToggleGroupItem
          value="threads"
          className="h-11 min-h-11 min-w-0 flex-1 cursor-pointer gap-2 text-sm data-[state=on]:bg-muted data-[state=on]:text-foreground"
        >
          <IconColumns className={mobileControlIconClass} />
          {t("kanban:threads")}
        </ToggleGroupItem>
        {includeBoardList && (
          <ToggleGroupItem
            value="list"
            className="h-11 min-h-11 min-w-0 flex-1 cursor-pointer gap-2 text-sm data-[state=on]:bg-muted data-[state=on]:text-foreground"
          >
            <IconList className={mobileControlIconClass} />
            {t("kanban:list")}
          </ToggleGroupItem>
        )}
      </ToggleGroup>
    </div>
  );
}

function ResponsiveMenuSurface({
  isMobile,
  listingOnly,
  isPhoneListViewOptions,
  open,
  onOpenChange,
  contentRef,
  onOpenAutoFocus,
  onCloseAutoFocus,
  children,
}: {
  isMobile: boolean;
  listingOnly?: boolean;
  isPhoneListViewOptions: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  contentRef: RefObject<HTMLDivElement | null>;
  onOpenAutoFocus: (event: Event) => void;
  onCloseAutoFocus?: (event: Event) => void;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  if (isMobile) {
    return (
      <MobileConfirmationHost open={open} surface="drawer">
        {({ contentProps }) => (
          <Drawer open={open} onOpenChange={onOpenChange}>
            <DrawerContent
              {...contentProps}
              ref={contentRef}
              tabIndex={-1}
              onOpenAutoFocus={onOpenAutoFocus}
              onCloseAutoFocus={onCloseAutoFocus}
              data-testid="mobile-menu-drawer-content"
              className={cn(
                "outline-none",
                isPhoneListViewOptions
                  ? "h-auto max-h-[calc(100dvh-2rem-env(safe-area-inset-bottom,0px))] data-[vaul-drawer-direction=bottom]:inset-x-2 data-[vaul-drawer-direction=bottom]:bottom-2"
                  : "h-[calc(100dvh-16px-env(safe-area-inset-bottom,0px))] !max-h-[calc(100dvh-16px-env(safe-area-inset-bottom,0px))]",
              )}
            >
              <MobileConfirmationHostBody>
                <div
                  data-testid="mobile-home-menu-card"
                  className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl bg-background shadow-2xl shadow-black/20"
                >
                  <DrawerHeader className="shrink-0 border-b border-border/70 pb-3 text-left">
                    <DrawerTitle>
                      {t(listingOnly ? "common:viewOptions" : "kanban:menu")}
                    </DrawerTitle>
                  </DrawerHeader>
                  <div
                    data-testid={
                      isPhoneListViewOptions ? "mobile-home-menu-layout" : "mobile-home-menu-scroll"
                    }
                    className={cn(
                      "min-h-0 flex-1 pb-[env(safe-area-inset-bottom,0px)]",
                      isPhoneListViewOptions
                        ? "flex flex-col overflow-hidden"
                        : "overflow-y-auto overscroll-contain",
                    )}
                  >
                    {children}
                  </div>
                </div>
              </MobileConfirmationHostBody>
            </DrawerContent>
          </Drawer>
        )}
      </MobileConfirmationHost>
    );
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        ref={contentRef}
        side="right"
        tabIndex={-1}
        onOpenAutoFocus={onOpenAutoFocus}
        onCloseAutoFocus={onCloseAutoFocus}
        className="w-full overflow-y-auto outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 sm:max-w-sm"
      >
        <SheetHeader>
          <SheetTitle>{t("kanban:menu")}</SheetTitle>
        </SheetHeader>
        {children}
      </SheetContent>
    </Sheet>
  );
}

function MobileMenuContent({
  isMobile,
  open,
  workspaceId,
  searchQuery,
  onSearchChange,
  isSearchLoading,
  onOpenChange,
  viewValue,
  onViewChange,
  showPipeline,
  displayOptions,
  navControls,
  pageActions,
  listingOnly,
  mobileListFacets,
  currentPage,
  listingControls,
  taskListFilterContent,
}: Pick<
  MobileMenuSheetProps,
  | "workspaceId"
  | "searchQuery"
  | "onSearchChange"
  | "isSearchLoading"
  | "onOpenChange"
  | "pageActions"
  | "listingOnly"
  | "mobileListFacets"
  | "currentPage"
  | "listingControls"
  | "taskListFilterContent"
> & {
  isMobile: boolean;
  open: boolean;
  viewValue: string;
  onViewChange: (value: string) => void;
  showPipeline: boolean;
  displayOptions: MobileDisplayOptionsProps;
  navControls: AppNavDialogControls;
}) {
  if (isMobile && listingOnly && currentPage === "tasks") {
    return (
      <div className="flex min-h-0 flex-1 flex-col" data-testid="mobile-list-view-options-content">
        <div className="shrink-0 px-4 pb-2 pt-3">
          <MobileViewSection
            viewValue={viewValue}
            onViewChange={onViewChange}
            showPipeline={false}
            boardLabel
          />
        </div>
        <MobileSidebarViewEditor
          key={workspaceId ?? "no-workspace"}
          workspaceId={workspaceId ?? null}
          facets={mobileListFacets}
        />
      </div>
    );
  }
  return (
    <div className="flex min-h-full flex-col gap-6 p-4">
      {pageActions === undefined ? (
        <MobileSearchSection
          searchQuery={searchQuery ?? ""}
          onSearchChange={onSearchChange}
          isSearchLoading={isSearchLoading ?? false}
        />
      ) : (
        pageActions
      )}
      {!listingOnly && <MobileWorkspaceSection onOpenChange={onOpenChange} />}
      <MobileListingSections
        open={open}
        currentPage={currentPage}
        viewValue={viewValue}
        onViewChange={onViewChange}
        showPipeline={showPipeline}
        displayOptions={displayOptions}
        taskListFilterContent={taskListFilterContent}
      />
      {listingControls && (
        <MobileListingOptionsContext.Provider value={{ close: () => onOpenChange(false) }}>
          {listingControls}
        </MobileListingOptionsContext.Provider>
      )}
      {/* Phone Home lives in this menu; the View toggle owns listing modes. */}
      {!listingOnly && (
        <AppNavSections
          onNavigate={() => onOpenChange(false)}
          omitSections={isMobile || viewValue === "threads" ? [] : ["primary"]}
          omitDestinations={["tasks", "threads"]}
          workspaceActions={<MobileWorkspaceActionsSection workspaceId={workspaceId} />}
          controls={navControls}
        />
      )}
    </div>
  );
}

function MobileListingSections({
  open,
  currentPage,
  viewValue,
  onViewChange,
  showPipeline,
  displayOptions,
  taskListFilterContent,
}: Pick<MobileMenuSheetProps, "currentPage" | "taskListFilterContent"> & {
  open: boolean;
  viewValue: string;
  onViewChange: (value: string) => void;
  showPipeline: boolean;
  displayOptions: MobileDisplayOptionsProps;
}) {
  if (currentPage === "threads") {
    return (
      <>
        <MobileViewSection
          viewValue={viewValue}
          onViewChange={onViewChange}
          showPipeline={showPipeline}
        />
        <MobileDisplayOptions open={open} {...displayOptions} />
      </>
    );
  }

  return (
    <>
      <TaskListingToolbarControls
        view={currentPage === "tasks" ? "list" : "board"}
        onViewChange={(view) => onViewChange(view === "list" ? "list" : "kanban")}
        presentation="menu"
        filterContent={
          currentPage === "tasks" && taskListFilterContent ? (
            taskListFilterContent
          ) : (
            <MobileDisplayOptions open={open} section="filters" {...displayOptions} />
          )
        }
        displayContent={<MobileDisplayOptions open={open} section="display" {...displayOptions} />}
      />
      <MobileViewSection
        viewValue={viewValue === "kanban" || viewValue === "list" ? "" : viewValue}
        onViewChange={onViewChange}
        showPipeline={showPipeline}
        includeBoardList={false}
      />
    </>
  );
}

export function MobileMenuSheet({
  open,
  onOpenChange,
  onCloseAutoFocus,
  workspaceId,
  currentPage = "kanban",
  searchQuery = "",
  onSearchChange,
  workflowScope,
  repositoryScope,
  isSearchLoading = false,
  tasksListOptions,
  taskListFilterContent,
  pageActions,
  listingOnly = false,
  mobileListFacets,
  listingControls,
}: MobileMenuSheetProps) {
  const navControls = useAppNavDialogs(() => onOpenChange(false));
  const { contentRef, isMobile, viewValue, handleViewChange, displayOptions, focusMenu } =
    useMobileMenuSheetState({
      open,
      onOpenChange,
      workspaceId,
      currentPage,
      searchQuery,
      workflowScope,
      repositoryScope,
      tasksListOptions,
    });

  return (
    <MobileMenuRender
      isMobile={isMobile}
      open={open}
      onOpenChange={onOpenChange}
      contentRef={contentRef}
      onOpenAutoFocus={focusMenu}
      onCloseAutoFocus={(event) => {
        onCloseAutoFocus?.(event);
        navControls.onMenuCloseAutoFocus?.(event);
      }}
      workspaceId={workspaceId}
      currentPage={currentPage}
      searchQuery={searchQuery}
      onSearchChange={onSearchChange}
      isSearchLoading={isSearchLoading}
      viewValue={viewValue}
      onViewChange={handleViewChange}
      displayOptions={displayOptions}
      navControls={navControls}
      pageActions={pageActions}
      listingOnly={listingOnly}
      mobileListFacets={mobileListFacets}
      listingControls={listingControls}
      taskListFilterContent={taskListFilterContent}
    />
  );
}

function MobileMenuRender(
  props: Pick<
    MobileMenuSheetProps,
    | "open"
    | "onOpenChange"
    | "onCloseAutoFocus"
    | "workspaceId"
    | "currentPage"
    | "taskListFilterContent"
    | "searchQuery"
    | "onSearchChange"
    | "isSearchLoading"
    | "pageActions"
    | "listingOnly"
    | "mobileListFacets"
    | "listingControls"
  > & {
    isMobile: boolean;
    contentRef: RefObject<HTMLDivElement | null>;
    onOpenAutoFocus: (event: Event) => void;
    viewValue: string;
    onViewChange: (value: string) => void;
    displayOptions: MobileDisplayOptionsProps;
    navControls: AppNavDialogControls;
  },
) {
  const { isMobile, navControls } = props;
  return (
    <>
      <ResponsiveMenuSurface
        {...props}
        isMobile={isMobile}
        isPhoneListViewOptions={
          isMobile && props.listingOnly === true && props.currentPage === "tasks"
        }
      >
        <MobileMenuContent {...props} showPipeline={!isMobile} />
      </ResponsiveMenuSurface>
      {navControls.dialogs}
    </>
  );
}
