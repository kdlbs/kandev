"use client";

import { useCallback, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useRouter } from "@/lib/routing/client-router";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
  DropdownMenuItem,
  DropdownMenuSeparator,
} from "@kandev/ui/dropdown-menu";
import { IconLayoutDashboard, IconLayoutList } from "@tabler/icons-react";
import { usePathname } from "@/lib/routing/client-router";
import {
  INTEGRATED_CONTROL_HREF,
  WORKSPACE_OVERVIEW_HREF,
  isIntegratedControlPath,
  isWorkspaceOverviewPath,
} from "@/lib/navigation/integrated-control";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { cn } from "@/lib/utils";
import {
  WorkspacePickerContent,
  WorkspaceTrigger,
  type WorkspaceItem,
} from "@/components/workspaces/workspace-picker-content";
import { resolveWorkspacePickerHome } from "@/lib/navigation/workspace-home";
import { useSelectWorkspace } from "@/hooks/use-select-workspace";
import { requestNavigation } from "@/lib/routing/navigation-guard";
import { isKanbanOff } from "@/lib/navigation/workspace-apps";

/**
 * Compact, secondary workspace switcher inlined after the Kandev brand in the
 * sidebar header. Muted by default so the brand stays primary; the active
 * workspace name truncates with a small chevron hinting the dropdown. Only
 * rendered while the sidebar is expanded — the collapsed rail omits it.
 *
 * The trigger and the rows come from `workspace-picker-content`, shared with
 * the workspace settings switcher; only the selection behaviour below is this
 * surface's own.
 */

type WorkspacePickerProps = {
  triggerClassName?: string;
  contentClassName?: string;
  contentAlign?: "start" | "center" | "end";
  triggerTestId?: string;
  chevronTestId?: string;
  itemTestIdPrefix?: string;
  modal?: boolean;
  onActionComplete?: () => void;
  /**
   * Controlled open state. Omit for the default self-managed menu; the
   * sidebar-header instance passes the store flag so the global
   * WORKSPACE_PICKER shortcut can open it.
   */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
};

/**
 * Open state that is self-managed by default and controlled when the caller
 * passes `open`. `onOpenChange` fires in both modes, so a controlled owner sees
 * every dismissal (item select, outside click, Escape).
 *
 * A caller must pick one mode and keep it for the component's lifetime. Going
 * from a defined `open` to `undefined` (or back) silently swaps which state
 * wins and strands the other — the usual React controlled/uncontrolled
 * anti-pattern. Both current callers are static: the sidebar header always
 * passes the store flag, the mobile sheet never passes one.
 */
function useMenuOpenState(controlledOpen?: boolean, onOpenChange?: (open: boolean) => void) {
  const [uncontrolledOpen, setUncontrolledOpen] = useState(false);
  const isControlled = controlledOpen !== undefined;
  const setOpen = useCallback(
    (next: boolean) => {
      if (!isControlled) setUncontrolledOpen(next);
      onOpenChange?.(next);
    },
    [isControlled, onOpenChange],
  );
  return { open: isControlled ? controlledOpen : uncontrolledOpen, setOpen };
}

function useControlledMenuFocus(controlledOpen: boolean | undefined) {
  const contentRef = useRef<HTMLDivElement>(null);
  const handleOpenAutoFocus = useCallback(
    (event: Event) => {
      if (controlledOpen === undefined) return;
      event.preventDefault();
      contentRef.current?.focus({ preventScroll: true });
    },
    [controlledOpen],
  );
  const handleEntryFocus = useCallback(
    (event: Event) => {
      if (controlledOpen !== undefined) event.preventDefault();
    },
    [controlledOpen],
  );
  return {
    ref: contentRef,
    onOpenAutoFocus: handleOpenAutoFocus,
    onEntryFocus: handleEntryFocus,
  };
}

function navigateWorkspacePicker(
  router: ReturnType<typeof useRouter>,
  href: string,
  onActionComplete?: () => void,
) {
  router.push(href);
  onActionComplete?.();
}

export function AppSidebarWorkspacePicker({
  triggerClassName,
  contentClassName,
  contentAlign = "start",
  triggerTestId = "sidebar-workspace-trigger",
  chevronTestId = "sidebar-workspace-trigger-chevron",
  itemTestIdPrefix = "sidebar-workspace-item",
  modal = true,
  onActionComplete,
  open: controlledOpen,
  onOpenChange,
}: WorkspacePickerProps = {}) {
  const { t } = useTranslation();
  const router = useRouter();
  const officeEnabled = useFeature("office");
  const coordinatorEnabled = useFeature("coordinator");
  const workbenchEnabled = useFeature("workbench");
  const pathname = usePathname();
  const inControl =
    isWorkspaceOverviewPath(pathname) || (coordinatorEnabled && isIntegratedControlPath(pathname));
  const workspaces = useAppStore((s) => s.workspaces);
  const startupPage = useAppStore((s) => s.userSettings.startupPage);
  const sidebarLayouts = useAppStore((s) => s.userSettings.sidebarLayoutsByWorkspace);
  const selectWorkspace = useSelectWorkspace();
  const { open, setOpen } = useMenuOpenState(controlledOpen, onOpenChange);

  const activeWorkspace = workspaces.items.find((w) => w.id === workspaces.activeId);
  const activeId = activeWorkspace?.id ?? null;
  const activeName = inControl
    ? t(controlPickerTitle(pathname))
    : (activeWorkspace?.name ?? t("sidebar:workspaceFallback"));
  const menuFocus = useControlledMenuFocus(controlledOpen);

  const handleSelect = useCallback(
    (workspace: WorkspaceItem) => {
      requestNavigation(() => {
        const { select, href } = resolveWorkspacePickerHome({
          workspace,
          alreadySelected: workspace.id === activeId && !inControl,
          officeEnabled,
          startupPage,
          startPageId: workbenchEnabled ? sidebarLayouts?.[workspace.id]?.start_page_id : undefined,
        });
        setOpen(false);
        if (select) selectWorkspace(workspace);
        if (href) router.push(href);
        onActionComplete?.();
      });
    },
    [
      activeId,
      startupPage,
      sidebarLayouts,
      workbenchEnabled,
      router,
      selectWorkspace,
      officeEnabled,
      inControl,
      onActionComplete,
      setOpen,
    ],
  );
  const handleNavigate = (href: string) => navigateWorkspacePicker(router, href, onActionComplete);

  return (
    <DropdownMenu modal={modal} open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger asChild>
        <WorkspaceTrigger
          activeName={activeName}
          chevronTestId={chevronTestId}
          // The name fades in with the sidebar's expand animation; the shared
          // trigger stays animation-free for surfaces that never collapse.
          nameClassName="sidebar-fade-in"
          data-testid={triggerTestId}
          className={triggerClassName}
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent
        {...menuFocus}
        align={contentAlign}
        className={cn("w-72", contentClassName)}
      >
        <WorkspacePickerNavigationEntries
          onSelected={() => {
            setOpen(false);
            onActionComplete?.();
          }}
        />
        <WorkspacePickerContent
          workspaces={workspaces.items}
          activeId={inControl ? null : activeId}
          itemTestIdPrefix={itemTestIdPrefix}
          officeEnabled={officeEnabled}
          onWorkspaceSelect={handleSelect}
          onNavigate={handleNavigate}
          onRequestClose={() => setOpen(false)}
        />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function controlPickerTitle(pathname: string) {
  return isWorkspaceOverviewPath(pathname)
    ? "sidebar:workspaceOverview.title"
    : "sidebar:integratedControl.title";
}

function WorkspacePickerNavigationEntries({ onSelected }: { onSelected: () => void }) {
  const { t } = useTranslation();
  const coordinatorEnabled = useFeature("coordinator");
  // Kanban overview compares boards, so it needs at least two readable Kanban workspaces.
  const overview = useAppStore(
    (s) =>
      s.workspaces.items.filter(
        (workspace) => !workspace.office_workflow_id && !isKanbanOff(workspace, s.features.office),
      ).length >= 2,
  );
  const router = useRouter();
  if (!overview && !coordinatorEnabled) return null;
  const open = (href: string) =>
    requestNavigation(() => {
      router.push(href);
      onSelected();
    });
  return (
    <>
      {overview && (
        <DropdownMenuItem
          data-testid="workspace-picker-workspace-overview"
          onSelect={() => open(WORKSPACE_OVERVIEW_HREF)}
          className="cursor-pointer gap-2"
        >
          <IconLayoutList className="size-3.5" aria-hidden />
          {t("sidebar:workspaceOverview.title")}
        </DropdownMenuItem>
      )}
      {coordinatorEnabled && (
        <DropdownMenuItem
          data-testid="workspace-picker-integrated-control"
          onSelect={() => open(INTEGRATED_CONTROL_HREF)}
          className="cursor-pointer gap-2"
        >
          <IconLayoutDashboard className="size-3.5" aria-hidden />
          {t("sidebar:integratedControl.title")}
        </DropdownMenuItem>
      )}
      <DropdownMenuSeparator />
    </>
  );
}
