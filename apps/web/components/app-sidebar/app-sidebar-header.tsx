"use client";

import { forwardRef, type ComponentPropsWithoutRef } from "react";
import Link from "@/components/routing/app-link";
import { useTranslation } from "react-i18next";
import { IconLayoutSidebarLeftCollapse, IconLayoutSidebarLeftExpand } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { selectWorkspaceStartPageId } from "@/lib/navigation/workspace-start-page";
import { useAppStore } from "@/components/state-provider";
import { useOfficeModeState } from "@/hooks/use-in-office";
import { cn } from "@/lib/utils";
import { workspaceHomeHref } from "./app-sidebar-workspace-navigation";
import { AppSidebarWorkspacePicker } from "./app-sidebar-workspace-picker";
import { macTauriDragRegionProps } from "@/lib/desktop/window-chrome";

type AppSidebarHeaderProps = {
  collapsed: boolean;
  hoverRevealed?: boolean;
  onToggleCollapse: () => void;
};

const COLLAPSE_BUTTON_CLASS = "h-7 w-7 shrink-0 cursor-pointer";

function sidebarHeaderAttributes(collapsed: boolean) {
  return {
    "data-testid": "app-sidebar-header",
    "data-window-controls-overlay-region": "sidebar",
    "data-sidebar-header-collapsed": collapsed ? "true" : "false",
    ...macTauriDragRegionProps(),
  };
}

const SidebarBrandLink = forwardRef<
  HTMLAnchorElement,
  {
    href: string;
    disabled: boolean;
    label: string;
    collapsed: boolean;
  } & Omit<ComponentPropsWithoutRef<typeof Link>, "href" | "aria-label" | "className">
>(function SidebarBrandLink({ href, disabled, label, collapsed, onClick, ...rest }, ref) {
  return (
    <Link
      ref={ref}
      {...rest}
      href={href}
      aria-disabled={disabled || undefined}
      onClick={(event) => {
        if (disabled) event.preventDefault();
        onClick?.(event);
      }}
      aria-label={label}
      className={
        collapsed
          ? "flex h-7 w-7 items-center justify-center rounded-md text-foreground/80 hover:bg-muted/60 cursor-pointer"
          : cn(
              "shrink-0 cursor-pointer text-lg font-bold tracking-tight",
              "text-foreground hover:text-foreground/80 transition-colors",
            )
      }
    >
      {collapsed ? <span className="text-base font-bold tracking-tight">K</span> : "Kandev"}
    </Link>
  );
});

export function AppSidebarHeader({
  collapsed,
  hoverRevealed = false,
  onToggleCollapse,
}: AppSidebarHeaderProps) {
  const { t } = useTranslation();
  const toggleLabel = t(hoverRevealed ? "sidebar:expandSidebar" : "sidebar:collapseSidebar");
  const ToggleIcon = hoverRevealed ? IconLayoutSidebarLeftExpand : IconLayoutSidebarLeftCollapse;
  const workspaces = useAppStore((s) => s.workspaces);
  const officeEnabled = useAppStore((s) => s.features?.office ?? false);
  const startupPage = useAppStore((s) => s.userSettings.startupPage);
  const startPageId = useAppStore((s) => selectWorkspaceStartPageId(s, s.workspaces.activeId));
  // The global WORKSPACE_PICKER shortcut opens this instance (and only this
  // one) through the store; the mobile sheet keeps its own local open state.
  const pickerOpen = useAppStore((s) => s.appSidebar.workspacePickerOpen);
  const setPickerOpen = useAppStore((s) => s.setWorkspacePickerOpen);
  const pickerProps = hoverRevealed ? {} : { open: pickerOpen, onOpenChange: setPickerOpen };
  const mode = useOfficeModeState();
  const activeWorkspace = workspaces.items.find(
    (workspace) => workspace.id === workspaces.activeId,
  );
  const homeDisabled = mode === "unknown";
  const homeHref = homeDisabled
    ? "#"
    : workspaceHomeHref(activeWorkspace, startupPage, undefined, officeEnabled, startPageId);

  if (collapsed) {
    // Minimal rail: brand home + expand. The workspace switcher lives only in
    // the expanded header — a lone workspace glyph here read as noise.
    return (
      <div
        {...sidebarHeaderAttributes(true)}
        className="flex flex-col items-center gap-1 px-1 py-1.5 border-b border-border shrink-0"
      >
        <Tooltip>
          <TooltipTrigger asChild>
            <SidebarBrandLink
              href={homeHref}
              disabled={homeDisabled}
              label={t("sidebar:kandevHome")}
              collapsed
            />
          </TooltipTrigger>
          <TooltipContent side="right">Kandev</TooltipContent>
        </Tooltip>
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              variant="ghost"
              size="icon"
              className={COLLAPSE_BUTTON_CLASS}
              data-sidebar-toggle
              onClick={onToggleCollapse}
              aria-label={t("sidebar:expandSidebar")}
            >
              <IconLayoutSidebarLeftExpand className="h-4 w-4" />
            </Button>
          </TooltipTrigger>
          <TooltipContent side="right">{t("sidebar:expandSidebar")}</TooltipContent>
        </Tooltip>
      </div>
    );
  }

  // The fixed header aligns with the page/dockview top bar. The larger brand
  // and compact workspace control stay vertically centered within the row.
  return (
    <div
      {...sidebarHeaderAttributes(false)}
      className="flex items-center gap-1.5 h-10 px-3 shrink-0 border-b border-border"
    >
      <SidebarBrandLink
        href={homeHref}
        disabled={homeDisabled}
        label={t("sidebar:kandevHome")}
        collapsed={false}
      />
      <span aria-hidden className="shrink-0 select-none text-muted-foreground/30">
        /
      </span>
      {/* Hover already provides an anchor; the global picker action persistently expands the rail. */}
      <AppSidebarWorkspacePicker {...pickerProps} triggerClassName="text-xs" />
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            variant="ghost"
            size="icon"
            className={COLLAPSE_BUTTON_CLASS}
            data-sidebar-toggle
            onClick={onToggleCollapse}
            aria-label={toggleLabel}
          >
            <ToggleIcon className="h-4 w-4" />
          </Button>
        </TooltipTrigger>
        <TooltipContent side="top">{toggleLabel}</TooltipContent>
      </Tooltip>
    </div>
  );
}
