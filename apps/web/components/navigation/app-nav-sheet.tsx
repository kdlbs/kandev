"use client";

import { useKanbanOff } from "@/hooks/use-workspace-apps";
import { MobileTaskSearchAction } from "./mobile-task-search-action";

import { useArchivedTaskState } from "@/components/task/task-archived-context";
import { useOptionalPortForwardingVisibility } from "@/components/task/port-forwarding-visibility-provider";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type MouseEvent,
  type ReactNode,
  type RefObject,
} from "react";
import { useTranslation } from "react-i18next";
import { IconLayoutList, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { DrawerClose, DrawerHeader, DrawerTitle } from "@kandev/ui/drawer";
import Link from "@/components/routing/app-link";
import { MobileWorkspaceActionsSection } from "@/components/app-sidebar/app-sidebar-workspace-actions";
import { AppSidebarWorkspacePicker } from "@/components/app-sidebar/app-sidebar-workspace-picker";
import { MobileQuickActions } from "@/components/kanban/mobile-listing-menu-actions";
import { StatusSurfaceMetrics } from "@/components/system-metrics/status-surface-metrics";
import { useAppStore } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useBackDismiss } from "@/hooks/use-back-dismiss";
import { useInOffice } from "@/hooks/use-in-office";
import { usePathname } from "@/lib/routing/client-router";
import {
  useHasSavedSidebarLayout,
  useSidebarLayoutNavigation,
} from "@/hooks/domains/sidebar/use-sidebar-layout-navigation";
import { AppNavSections, useAppNavDialogs } from "./app-nav-sections";
import { MobileAutomationsSection } from "./mobile-automations-section";
import { MobileCoordinatorsSection } from "./mobile-coordinators-section";
import { AppNavTrigger } from "./app-nav-trigger";
import { AppNavSurface } from "./app-nav-surface";
import { ProjectsSection } from "@/components/app-sidebar/sections/projects-section";

import { useMobileTaskNavigationOutlet } from "./mobile-task-navigation-provider";
import { useWorkbenchTaskSelection } from "@/components/task/mobile/task-sheet-selection-context";
import { useRouter } from "@/lib/routing/client-router";
import { linkToTask } from "@/lib/links";
import { useIntegratedControl } from "@/components/integrated-control/integrated-control-provider";
import { IntegratedControlNavigation } from "@/components/integrated-control/integrated-control-navigation";
import { SIDEBAR_LAYOUT_TAB_HREF } from "@/lib/settings-discovery/catalog/preferences";

type AppNavSheetProps = {
  pageNav?: ReactNode | ((close: () => void) => ReactNode);
  /** Page-scoped plugin controls grouped with plugin navigation on phones. */
  pluginActions?: ReactNode;
  /** Task-scoped controls grouped with task navigation on phones. */
  taskActions?: ReactNode | ((close: () => void) => ReactNode);
  omitDestinations?: string[];
  /** Reuse a workbench's existing task picker and selection controller. */
  onOpenTaskViews?: () => void;
  /** Open a selected task disclosure after the navigation focus trap releases. */
  onMenuClosed?: (opener: HTMLButtonElement | null) => void;
  /** Control the menu from another phone surface, such as task context. */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** Focus the task action group when it is opened from task context. */
  focusTaskActionsOnOpen?: boolean;
};

function renderScopedSlot(
  slot: ReactNode | ((close: () => void) => ReactNode),
  close: () => void,
): ReactNode {
  return typeof slot === "function" ? slot(close) : slot;
}

function useRenderedSlots(
  pageNav: AppNavSheetProps["pageNav"],
  taskActions: AppNavSheetProps["taskActions"],
  close: () => void,
) {
  return {
    pageNav: renderScopedSlot(pageNav, close),
    taskActions: renderScopedSlot(taskActions, close),
  };
}

/** Shared phone app navigation; wider page shells retain their side sheet. */
export function AppNavSheet(props: AppNavSheetProps) {
  const { pageNav, pluginActions, taskActions, omitDestinations, onOpenTaskViews } = props;
  const { isMobile } = useResponsiveBreakpoint();
  const pathname = usePathname();
  const inOffice = useInOffice();
  const workspace = useActiveNavigationWorkspace();
  const [localOpen, setLocalOpen] = useState(false);
  const [sidebarCustomizationTarget, setSidebarCustomizationTarget] =
    useState<HTMLDivElement | null>(null);
  const open = props.open ?? localOpen;
  const setOpen = useCallback(
    (next: boolean) => {
      if (props.open === undefined) setLocalOpen(next);
      props.onOpenChange?.(next);
    },
    [props.onOpenChange, props.open],
  );
  useBackDismiss(isMobile && open, setOpen);
  const opener = useRef<HTMLButtonElement | null>(null);
  const restoreFocus = useRef(true);
  const close = useCallback(() => setOpen(false), []);
  const controls = useAppNavDialogs(close, onOpenTaskViews);
  const rendered = useRenderedSlots(pageNav, taskActions, close);
  const currentPage = listingPageForPath(pathname);
  useEffect(() => {
    if (!open || !props.focusTaskActionsOnOpen) return;
    const frame = requestAnimationFrame(() => {
      const actions = document.querySelector<HTMLElement>(
        '[data-testid="mobile-navigation-task-actions"]',
      );
      const heading = actions?.querySelector<HTMLElement>("h3");
      actions?.scrollIntoView({ block: "nearest" });
      heading?.focus({ preventScroll: true });
    });
    return () => cancelAnimationFrame(frame);
  }, [open, props.focusTaskActionsOnOpen]);
  const closeMenu = (focus = false) => {
    restoreFocus.current = focus;
    close();
  };

  return (
    <>
      <AppNavSurface
        isMobile={isMobile}
        open={open}
        onOpenChange={(next) => {
          if (next) restoreFocus.current = true;
          setOpen(next);
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          if (restoreFocus.current && opener.current?.isConnected)
            opener.current.focus({ preventScroll: true });
          controls.onMenuCloseAutoFocus?.(event);
          props.onMenuClosed?.(opener.current);
        }}
        trigger={<AppNavTrigger ref={opener} aria-expanded={open} />}
        mobileHeader={
          <MobileNavigationHeader
            close={close}
            sidebarCustomizationRef={setSidebarCustomizationTarget}
          />
        }
      >
        <AppNavMenuContents
          isMobile={isMobile}
          open={open}
          currentPage={currentPage}
          inOffice={inOffice}
          workspace={workspace}
          rendered={rendered}
          close={close}
          closeMenu={closeMenu}
          omitDestinations={omitDestinations}
          pluginActions={pluginActions}
          controls={controls}
          returnFocusRef={opener}
          sidebarCustomizationTarget={isMobile ? sidebarCustomizationTarget : undefined}
        />
      </AppNavSurface>
      {controls.dialogs}
    </>
  );
}

function AppNavMenuContents({
  isMobile,
  open,
  currentPage,
  inOffice,
  workspace,
  rendered,
  close,
  closeMenu,
  omitDestinations,
  pluginActions,
  controls,
  returnFocusRef,
  sidebarCustomizationTarget,
}: {
  isMobile: boolean;
  open: boolean;
  currentPage: ReturnType<typeof listingPageForPath>;
  inOffice: boolean;
  workspace: ReturnType<typeof useActiveNavigationWorkspace>;
  rendered: ReturnType<typeof useRenderedSlots>;
  close: () => void;
  closeMenu: (focus?: boolean) => void;
  omitDestinations?: string[];
  pluginActions?: ReactNode;
  controls: ReturnType<typeof useAppNavDialogs>;
  returnFocusRef: RefObject<HTMLButtonElement | null>;
  sidebarCustomizationTarget?: HTMLDivElement | null;
}) {
  const kanbanOff = useKanbanOff();
  return (
    <>
      <nav
        className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto overscroll-contain p-4 pb-[max(1rem,env(safe-area-inset-bottom,0px))] md:gap-6"
        onClick={(event) => closeMenuOnLinkClick(event, close)}
      >
        <AppNavigationMode close={close}>
          {isMobile && <MobileTaskSearchAction closeMenu={closeMenu} />}
          {!isMobile && rendered.pageNav}
          <AppNavSections
            onNavigate={close}
            phoneNavigation={isMobile}
            sidebarCustomizationTarget={sidebarCustomizationTarget}
            omitDestinations={navigationOmissions(isMobile, omitDestinations)}
            quickActions={
              <NavigationQuickActions
                isMobile={isMobile}
                workspaceId={workspace?.id}
                returnFocusRef={returnFocusRef}
                closeMenu={closeMenu}
              />
            }
            taskNavigation={
              isMobile ? (
                <MobileNavigationExtras
                  localNav={rendered.pageNav}
                  taskActions={rendered.taskActions}
                  workspaceId={workspace?.id}
                  showTasks={open && !inOffice && !kanbanOff}
                  listContext={currentPage === "tasks"}
                  close={close}
                />
              ) : undefined
            }
            workspaceActions={
              <>
                <NavigationAutomations
                  isMobile={isMobile}
                  open={open}
                  inOffice={inOffice}
                  workspaceId={workspace?.id}
                  close={close}
                />
                <MobileWorkspaceActionsSection
                  includePluginActions={!isMobile}
                  collapseCanvases={isMobile}
                />
              </>
            }
            pluginActions={pluginActions}
            pluginWorkspaceContext={
              isMobile
                ? { workspaceId: workspace?.id, workspaceLabel: workspace?.name, currentPage }
                : undefined
            }
            resources={isMobile && <NavigationMetrics open={open} />}
            controls={isMobile ? { ...controls, openTaskViews: undefined } : controls}
          />
        </AppNavigationMode>
      </nav>
    </>
  );
}

function AppNavigationMode({ close, children }: { close: () => void; children: ReactNode }) {
  const control = useIntegratedControl();
  return control?.active ? (
    <IntegratedControlNavigation scrollable={false} onNavigate={close} />
  ) : (
    children
  );
}

function NavigationMetrics({ open }: { open: boolean }) {
  const statusBarEnabled = useAppStore((state) => state.userSettings.appStatusBarEnabled);
  if (statusBarEnabled) return null;
  return (
    <StatusSurfaceMetrics
      presentation="mobile-drawer"
      density="compact"
      drawerOpen={open}
      iconSize="size-4"
    />
  );
}

function useActiveNavigationWorkspace() {
  return useAppStore((state) =>
    state.workspaces.items.find((workspace) => workspace.id === state.workspaces.activeId),
  );
}

function closeMenuOnLinkClick(event: MouseEvent<HTMLElement>, close: () => void) {
  if (event.target instanceof Element && event.target.closest("a[href]")) close();
}

function NavigationWorkspacePicker({ close }: { close: () => void }) {
  const { t } = useTranslation();
  return (
    <section className="flex flex-col gap-2">
      <h3 className="sr-only">{t("common:workspace")}</h3>
      <AppSidebarWorkspacePicker
        modal={false}
        onActionComplete={close}
        triggerClassName="phone-action w-full flex-none"
        triggerTestId="mobile-workspace-trigger"
        chevronTestId="mobile-workspace-trigger-chevron"
        itemTestIdPrefix="mobile-workspace-item"
        contentClassName="w-80 max-w-[calc(100vw-2rem)]"
      />
    </section>
  );
}

function MobileNavigationHeader({
  close,
  sidebarCustomizationRef,
}: {
  close: () => void;
  sidebarCustomizationRef: (element: HTMLDivElement | null) => void;
}) {
  const { t } = useTranslation();
  const hasSidebarLayout = useHasSavedSidebarLayout();
  const integratedControl = useIntegratedControl();
  return (
    <DrawerHeader className="shrink-0 border-b border-border/70 px-4 pb-3 pt-4 text-left">
      <DrawerTitle className="sr-only">{t("common:menu")}</DrawerTitle>
      <div
        className="flex min-w-0 items-center gap-2"
        data-testid="mobile-navigation-workspace-section"
      >
        <div className="min-w-0 flex-1">
          <NavigationWorkspacePicker close={close} />
        </div>
        {hasSidebarLayout && !integratedControl?.active ? (
          <div className="shrink-0" ref={sidebarCustomizationRef} />
        ) : (
          <Button
            asChild
            type="button"
            variant="ghost"
            size="icon"
            className="phone-action shrink-0"
            aria-label={t("settings:sidebarCustomize")}
            data-testid="mobile-customize-sidebar-button"
          >
            <Link href={SIDEBAR_LAYOUT_TAB_HREF} onClick={close}>
              <IconLayoutList className="size-4 shrink-0" aria-hidden />
            </Link>
          </Button>
        )}
        <DrawerClose asChild>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="phone-action shrink-0"
            aria-label={t("common:close")}
          >
            <IconX className="size-4" aria-hidden />
          </Button>
        </DrawerClose>
      </div>
    </DrawerHeader>
  );
}

function NavigationQuickActions({
  isMobile,
  workspaceId,
  ...props
}: {
  isMobile: boolean;
  workspaceId?: string;
} & Omit<Parameters<typeof MobileQuickActions>[0], "workspaceId">) {
  return isMobile && workspaceId ? (
    <MobileQuickActions {...props} workspaceId={workspaceId} inline />
  ) : null;
}

function MobileNavigationExtras({
  localNav,
  taskActions,
  workspaceId,
  showTasks,
  listContext,
  close,
}: {
  localNav: ReactNode;
  taskActions?: ReactNode;
  workspaceId?: string;
  showTasks: boolean;
  listContext: boolean;
  close: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      {localNav && (
        <section className="flex flex-col gap-3" aria-label={t("common:pageNavigation")}>
          <h3 className="text-sm font-medium">{t("common:pageNavigation")}</h3>
          {localNav}
        </section>
      )}
      {taskActions && (
        <section
          className="flex flex-col gap-3"
          aria-label={t("task:taskActions")}
          data-testid="mobile-navigation-task-actions"
        >
          <h3 className="text-sm font-medium" tabIndex={-1}>
            {t("task:taskActions")}
          </h3>
          {taskActions}
        </section>
      )}
      <ProjectsSection collapsed={false} onNavigate={close} />
      {showTasks && workspaceId && (
        <MobileTaskOutlet key={workspaceId} close={close} listContext={listContext} />
      )}
    </>
  );
}

function listingPageForPath(pathname: string) {
  if (pathname === "/tasks") return "tasks";
  if (pathname === "/threads") return "threads";
  return "kanban";
}

function MobileTaskOutlet({ close, listContext }: { close: () => void; listContext: boolean }) {
  const register = useMobileTaskNavigationOutlet();
  const archivedState = useArchivedTaskState();
  const portForwarding = useOptionalPortForwardingVisibility();
  const selection = useWorkbenchTaskSelection();
  const router = useRouter();
  const element = useRef<HTMLDivElement>(null);
  const navigate = useCallback(
    (id: string, sessionId?: string) => {
      const href = linkToTask(id, { sessionId });
      if (selection) router.replace(href);
      else router.push(href);
    },
    [router, selection],
  );
  useEffect(() => {
    if (element.current)
      register({
        element: element.current,
        close,
        navigate,
        selection,
        archivedState,
        portForwarding,
        listContext,
      });
    return () => register(null);
  }, [register, close, navigate, selection, archivedState, portForwarding, listContext]);
  return <section ref={element} data-testid="mobile-navigation-tasks" />;
}

function DefaultMobileAutomations({
  workspaceId,
  close,
}: {
  workspaceId: string;
  close: () => void;
}) {
  const navigation = useSidebarLayoutNavigation();
  return (
    <MobileAutomationsSection
      workspaceId={workspaceId}
      onNavigate={close}
      automations={navigation.automations}
      definitionsLoading={navigation.definitionsLoading}
      definitionsError={navigation.definitionsError}
      summaries={navigation.summaries}
      summariesLoading={navigation.summariesLoading}
      summariesError={navigation.summariesError}
      refresh={navigation.refresh}
    />
  );
}

function NavigationAutomations({
  isMobile,
  open,
  inOffice,
  workspaceId,
  close,
}: {
  isMobile: boolean;
  open: boolean;
  inOffice: boolean;
  workspaceId?: string;
  close: () => void;
}) {
  const hasSavedSidebarLayout = useHasSavedSidebarLayout();
  if (!isMobile || !open || inOffice || !workspaceId || hasSavedSidebarLayout) return null;
  return (
    <>
      <MobileCoordinatorsSection onNavigate={close} />
      <DefaultMobileAutomations key={workspaceId} workspaceId={workspaceId} close={close} />
    </>
  );
}

function navigationOmissions(isMobile: boolean, omitted: string[] = []) {
  return isMobile ? [...omitted, "tasks", "threads"] : omitted;
}
