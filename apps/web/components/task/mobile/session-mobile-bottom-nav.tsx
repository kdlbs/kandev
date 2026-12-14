"use client";

import { useMemo, useState } from "react";
import {
  IconMessage,
  IconListCheck,
  IconGitBranch,
  IconFolder,
  IconTerminal2,
  IconGitMerge,
  IconActivity,
  IconLayoutGrid,
} from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { Badge } from "@kandev/ui/badge";
import type { Canvas } from "@/lib/api/domains/canvas-api";
import type { MobileSessionPanel } from "@/lib/state/slices/ui/types";
import type { ConnectionIssueSeverity } from "@/lib/types/connection";
import { useConnectionIssueCopy } from "@/components/app-status-bar/connection-status-item";
import { pluginRegistry, usePluginRegistry } from "@/lib/plugins/registry";
import type { PluginTaskPanelContext } from "@/lib/plugins/types";
import { parsePluginPanelId } from "@/lib/state/layout-manager/plugin-panels";
import { PluginPanelPicker } from "./plugin-panel-picker";
import { registrationIsVisible } from "../plugin-task-panel";
import { useTaskPanelContext } from "../task-panel-context";
import { useOptionalPortForwardingVisibility } from "../port-forwarding-visibility-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";

type SessionMobileBottomNavProps = {
  activePanel: MobileSessionPanel;
  onPanelChange: (panel: MobileSessionPanel) => void;
  planBadge?: boolean;
  changesBadge?: number;
  hasReview?: boolean;
  showStatus: boolean;
  onOpenStatus: () => void;
  connectionIssueSeverity?: ConnectionIssueSeverity;
  taskCanvases?: Canvas[];
  onOpenCanvas?: (canvasId: string) => void;
  taskId?: string | null;
  sessionId?: string | null;
  sessionKind?: "managed" | "passthrough" | null;
};

type NavItem = {
  label: string;
  testId?: string;
  icon: React.ReactNode;
  badge?: React.ReactNode;
  active?: boolean;
  connectionIssueSeverity?: Exclude<ConnectionIssueSeverity, "none">;
} & ({ panel: MobileSessionPanel; onClick?: never } | { panel?: never; onClick: () => void });

function hasMobilePluginPanels(context: PluginTaskPanelContext | null): boolean {
  if (!context) return false;
  return pluginRegistry
    .getTaskPanels()
    .some(
      (registration) => registration.mobileEnabled && registrationIsVisible(registration, context),
    );
}

/** Panels shown through the picker rather than their own navigation item. */
function isPickerPanel(panel: MobileSessionPanel): boolean {
  return (
    parsePluginPanelId(panel) !== undefined ||
    panel === "background-work" ||
    panel === "environment"
  );
}

function panelsNavItem(
  activePanel: MobileSessionPanel,
  onOpenPluginPicker: () => void,
  t: (key: string) => string,
): NavItem {
  return {
    label: t("common:panels"),
    testId: "mobile-session-nav-panels",
    icon: <IconLayoutGrid className="h-5 w-5" />,
    active: isPickerPanel(activePanel),
    onClick: onOpenPluginPicker,
  };
}

function buildMobileNavItems({
  activePanel,
  planBadge,
  changesBadge,
  hasReview,
  showStatus,
  onOpenStatus,
  onOpenPluginPicker,
  hasTaskCanvases,
  hasPortForwarding,
  hasBackgroundWork,
  hasEnvironment,
  mobilePluginPanelsAvailable,
  connectionIssueSeverity,
  t,
}: {
  activePanel: MobileSessionPanel;
  planBadge: boolean;
  changesBadge: number;
  hasReview: boolean;
  showStatus: boolean;
  onOpenStatus: () => void;
  onOpenPluginPicker: () => void;
  hasTaskCanvases: boolean;
  hasPortForwarding: boolean;
  hasBackgroundWork: boolean;
  hasEnvironment: boolean;
  connectionIssueSeverity: ConnectionIssueSeverity;
  t: (key: string) => string;
  mobilePluginPanelsAvailable: boolean;
}): NavItem[] {
  return [
    {
      panel: "chat",
      label: t("task:chat"),
      icon: <IconMessage className="h-5 w-5" />,
    },
    {
      panel: "plan",
      label: t("task:plan"),
      icon: <IconListCheck className="h-5 w-5" />,
      badge: planBadge ? (
        <span className="absolute -top-0.5 -right-0.5 h-2 w-2 rounded-full bg-amber-500" />
      ) : undefined,
    },
    {
      panel: "changes",
      label: t("task:changes"),
      icon: <IconGitBranch className="h-5 w-5" />,
      badge:
        changesBadge > 0 ? (
          <Badge
            variant="secondary"
            className="absolute -top-1 -right-2 h-4 min-w-4 px-1 text-[10px]"
          >
            {changesBadge > 99 ? "99+" : changesBadge}
          </Badge>
        ) : undefined,
    },
    {
      panel: "files",
      label: t("task:files"),
      icon: <IconFolder className="h-5 w-5" />,
    },
    ...(hasReview
      ? [
          {
            panel: "review" as const,
            label: t("task:review"),
            icon: <IconGitMerge className="h-5 w-5" />,
          },
        ]
      : []),
    {
      panel: "terminal",
      label: t("task:terminal"),
      icon: <IconTerminal2 className="h-5 w-5" />,
    },
    ...(hasTaskCanvases ||
    mobilePluginPanelsAvailable ||
    hasPortForwarding ||
    hasBackgroundWork ||
    hasEnvironment
      ? [panelsNavItem(activePanel, onOpenPluginPicker, t)]
      : []),
    ...(showStatus
      ? [
          {
            label: t("task:status"),
            icon: <IconActivity className="h-5 w-5" />,
            onClick: onOpenStatus,
            ...(connectionIssueSeverity !== "none" && { connectionIssueSeverity }),
          },
        ]
      : []),
  ];
}

export function SessionMobileBottomNav({
  activePanel,
  onPanelChange,
  planBadge = false,
  changesBadge = 0,
  hasReview = false,
  showStatus,
  onOpenStatus,
  connectionIssueSeverity = "none",
  taskCanvases = [],
  onOpenCanvas,
  taskId = null,
  sessionId = null,
  sessionKind = null,
}: SessionMobileBottomNavProps) {
  const { t } = useTranslation();
  const portForwarding = useOptionalPortForwardingVisibility();
  const hasPortForwarding = Boolean(taskId && portForwarding);
  const backgroundWorkEnabled = useFeature("agentBackgroundWork");
  const hasBackgroundWork = Boolean(
    taskId && sessionId && sessionKind === "managed" && backgroundWorkEnabled,
  );
  const hasEnvironment = Boolean(taskId && sessionId);
  usePluginRegistry();
  const registryVersion = pluginRegistry.getVersion();
  const [pluginPickerOpen, setPluginPickerOpen] = useState(false);
  const pluginContext = useTaskPanelContext(taskId, sessionId, sessionKind, "mobile");
  const mobilePluginPanelsAvailable = hasMobilePluginPanels(pluginContext);
  const items: NavItem[] = useMemo(
    () =>
      buildMobileNavItems({
        activePanel,
        planBadge,
        changesBadge,
        hasReview,
        showStatus,
        onOpenStatus,
        onOpenPluginPicker: () => setPluginPickerOpen(true),
        hasTaskCanvases: taskCanvases.length > 0,
        hasPortForwarding,
        hasBackgroundWork,
        hasEnvironment,
        mobilePluginPanelsAvailable,
        connectionIssueSeverity,
        t,
      }),
    [
      planBadge,
      changesBadge,
      hasReview,
      showStatus,
      onOpenStatus,
      connectionIssueSeverity,
      registryVersion,
      activePanel,
      taskCanvases.length,
      mobilePluginPanelsAvailable,
      hasPortForwarding,
      hasBackgroundWork,
      hasEnvironment,
      t,
    ],
  );

  return (
    <nav
      className="fixed bottom-0 left-0 right-0 z-40 flex items-center overflow-x-auto overscroll-x-contain border-t border-border bg-background"
      data-testid="session-mobile-bottom-nav"
      style={{ paddingBottom: "env(safe-area-inset-bottom, 0px)" }}
    >
      {items.map((item) => (
        <MobileNavButton
          key={item.panel ?? item.label}
          item={item}
          activePanel={activePanel}
          onPanelChange={onPanelChange}
        />
      ))}
      <PluginPanelPicker
        open={pluginPickerOpen}
        onOpenChange={setPluginPickerOpen}
        onSelect={onPanelChange}
        taskCanvases={taskCanvases}
        onOpenCanvas={onOpenCanvas}
        taskId={taskId}
        pluginContext={pluginContext}
        backgroundWorkAvailable={hasBackgroundWork}
        environmentAvailable={hasEnvironment}
      />
    </nav>
  );
}

function MobileNavButton({
  item,
  activePanel,
  onPanelChange,
}: {
  item: NavItem;
  activePanel: MobileSessionPanel;
  onPanelChange: (panel: MobileSessionPanel) => void;
}) {
  const issueDetails = useConnectionIssueCopy(item.connectionIssueSeverity ?? "none");

  return (
    <button
      type="button"
      onClick={item.onClick ?? (() => onPanelChange(item.panel))}
      className={cn(
        "flex min-h-11 min-w-11 flex-1 shrink-0 cursor-pointer flex-col items-center justify-center gap-0.5 px-2 py-2 transition-colors",
        mobileNavColorClass(item, activePanel, issueDetails !== null),
      )}
      aria-label={issueDetails?.description}
      onFocus={(event) =>
        event.currentTarget.scrollIntoView?.({ block: "nearest", inline: "nearest" })
      }
      data-testid={item.panel === "changes" ? "mobile-session-nav-changes" : item.testId}
      data-connection-severity={item.connectionIssueSeverity}
    >
      <span className="relative">
        {item.icon}
        {item.badge}
        {issueDetails && (
          <span
            className={cn(
              "absolute -right-1 -top-1 size-2 rounded-full ring-2 ring-background",
              issueDetails.dotClass,
            )}
            aria-hidden="true"
          />
        )}
      </span>
      <span className="text-[10px] font-medium truncate">{item.label}</span>
    </button>
  );
}

function mobileNavColorClass(
  item: NavItem,
  activePanel: MobileSessionPanel,
  hasConnectionIssue: boolean,
) {
  if (hasConnectionIssue) {
    return item.connectionIssueSeverity === "lost" ? "text-destructive" : "text-amber-500";
  }
  return activePanel === item.panel || item.active === true
    ? "text-primary"
    : "text-muted-foreground hover:text-foreground";
}
