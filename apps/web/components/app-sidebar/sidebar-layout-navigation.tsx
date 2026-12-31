"use client";

import { useKanbanOff } from "@/hooks/use-workspace-apps";
import { useCallback, useMemo } from "react";
import { SidebarCustomizeMenu } from "./sidebar-customize-menu";
import { SidebarDraggableNavigation } from "./sidebar-draggable-navigation";
import { AppSidebarNavItem } from "./app-sidebar-nav-item";
import { AppSidebarFixedNav, AppSidebarHomeItem } from "./app-sidebar-primary-nav";
import { AppSidebarNewTaskItem, AppSidebarWorkspaceUtilities } from "./app-sidebar-new-task-item";
import { AutomationsSection } from "./sections/automations-section";
import { CoordinatorsSection } from "./sections/coordinators-section";
import { CanvasesSection } from "./sections/canvases-section";
import { IntegrationsSection } from "./sections/integrations-section";
import { ShortcutSection } from "./shortcut-section";
import { useQuickChatLauncher } from "@/hooks/use-quick-chat-launcher";
import { useQuickTerminalLauncher } from "@/hooks/use-quick-terminal-launcher";
import {
  useSidebarLayoutNavigation,
  type SidebarAutomationData,
} from "@/hooks/domains/sidebar/use-sidebar-layout-navigation";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { requestNewTaskCreation } from "@/lib/desktop/new-task-request";
import type { ProjectedSidebarNode, ProjectedShortcut } from "@/lib/sidebar/layout-projection";

import {
  integrationPluginLayout,
  integrationPluginDestinations,
} from "@/lib/sidebar/integration-plugin-layout";
import type { ResolvedDestination } from "@/lib/navigation/types";

type SidebarLayoutNavigationProps = {
  collapsed: boolean;
  inOffice: boolean;
};

function LayoutPluginItem({
  node,
  href,
  collapsed,
}: {
  node: ProjectedSidebarNode;
  href?: string;
  collapsed: boolean;
}) {
  return (
    <AppSidebarNavItem
      icon={node.icon}
      label={node.label}
      href={href}
      disabled={!node.destinationId || !href}
      collapsed={collapsed}
      testId={`plugin-nav-item-${node.pluginItemId ?? node.destinationId ?? node.id}`}
    />
  );
}

function builtinNode(
  node: ProjectedSidebarNode,
  collapsed: boolean,
  plugins: ResolvedDestination[],
  catalog: ReturnType<typeof useSidebarLayoutNavigation>["catalog"]["catalog"],
  automationData: SidebarAutomationData,
): React.ReactNode {
  switch (node.destinationId) {
    case "inbox":
      return (
        <AppSidebarFixedNav collapsed={collapsed} showNeedsYouInbox={false} showQuickChat={false} />
      );
    case "needs_you_inbox":
      return (
        <AppSidebarFixedNav collapsed={collapsed} showOfficeInbox={false} showQuickChat={false} />
      );
    case "home":
      return <AppSidebarHomeItem collapsed={collapsed} />;
    case "new_task":
      return <AppSidebarNewTaskItem collapsed={collapsed} />;
    case "automations":
      return (
        <AutomationsSection
          collapsed={collapsed}
          automations={automationData.automations}
          summaries={automationData.summaries}
          summariesLoading={automationData.summariesLoading}
          summariesError={automationData.summariesError}
          definitionsError={automationData.definitionsError}
        />
      );
    case "coordinators":
      return <CoordinatorsSection collapsed={collapsed} />;
    case "canvases":
      return <CanvasesSection collapsed={collapsed} />;
    case "integrations":
      return (
        <IntegrationsSection collapsed={collapsed} pluginDestinations={plugins} catalog={catalog} />
      );
    default:
      return null;
  }
}

export function SidebarLayoutNavigation({ collapsed, inOffice }: SidebarLayoutNavigationProps) {
  const { isMobile } = useResponsiveBreakpoint();
  const kanbanOff = useKanbanOff();
  const navigation = useSidebarLayoutNavigation({ active: !isMobile });
  const { workspaceId, showWorkspaceUtilities, catalog, projection, activity } = navigation;
  const openQuickChat = useQuickChatLauncher(workspaceId);
  const openQuickTerminal = useQuickTerminalLauncher(workspaceId);
  const destinationHrefs = useMemo(
    () =>
      new Map(
        catalog.catalog
          .filter((entry) => entry.target.kind === "destination")
          .map((entry) => [entry.target.id, entry.href]),
      ),
    [catalog.catalog],
  );

  const activateShortcut = useCallback(
    (shortcut: ProjectedShortcut) => {
      if (shortcut.target.kind !== "host_action") return;
      if (!kanbanOff && shortcut.target.id === "new_task") requestNewTaskCreation();
      if (shortcut.target.id === "quick_chat") openQuickChat();
      if (shortcut.target.id === "quick_terminal") void openQuickTerminal();
    },
    [kanbanOff, openQuickChat, openQuickTerminal],
  );

  const plugins = integrationPluginDestinations(projection.nodes, catalog.catalog);
  const renderNodes = inOffice
    ? projection.nodes
    : integrationPluginLayout(projection.nodes).topLevel;
  const visibleNodes = renderNodes.filter(
    (node) => node.visible && (!inOffice || !isKanbanOnlyNode(node)),
  );
  const pinnedActions = pinnedHostActions(visibleNodes);
  const hasVisibleNewTask = visibleNodes.some((node) => node.destinationId === "new_task");
  const items: { id: string; content: React.ReactNode }[] = [];

  for (const node of visibleNodes) {
    if (node.kind === "builtin") {
      items.push({
        id: node.id,
        content: builtinNode(node, collapsed, plugins, catalog.catalog, navigation),
      });
      continue;
    }
    if (node.kind === "plugin") {
      items.push({
        id: node.id,
        content: (
          <LayoutPluginItem
            key={node.id}
            node={node}
            href={node.destinationId ? destinationHrefs.get(node.destinationId) : undefined}
            collapsed={collapsed}
          />
        ),
      });
      continue;
    }
    items.push({
      id: node.id,
      content: (
        <ShortcutSection
          key={node.id}
          node={node}
          collapsed={collapsed}
          getActivity={activity.getActivity}
          onActivateShortcut={activateShortcut}
        />
      ),
    });
  }

  return (
    <>
      {kanbanOff && showWorkspaceUtilities && !collapsed && (
        <AppSidebarWorkspaceUtilities
          hideChat={pinnedActions.has("quick_chat")}
          hideTerminal={pinnedActions.has("quick_terminal")}
        />
      )}
      <SidebarCustomizeMenu nodes={projection.nodes} catalog={catalog.catalog}>
        <SidebarDraggableNavigation rows={items} catalog={catalog.catalog} disabled={collapsed} />
      </SidebarCustomizeMenu>
      {collapsed &&
        (!kanbanOff || (showWorkspaceUtilities && !pinnedActions.has("quick_chat"))) && (
          <AppSidebarFixedNav
            collapsed={collapsed}
            showOfficeInbox={false}
            showNeedsYouInbox={false}
          />
        )}
      {!hasVisibleNewTask && !kanbanOff && (
        <div className="hidden" aria-hidden="true">
          <AppSidebarNewTaskItem collapsed={collapsed} />
        </div>
      )}
    </>
  );
}

function isKanbanOnlyNode(node: ProjectedSidebarNode): boolean {
  return (
    node.destinationId === "automations" ||
    node.destinationId === "canvases" ||
    node.destinationId === "integrations"
  );
}

function pinnedHostActions(visibleNodes: ProjectedSidebarNode[]) {
  return new Set(
    visibleNodes.flatMap((node) =>
      node.shortcuts
        .filter((shortcut) => shortcut.available && shortcut.target.kind === "host_action")
        .map((shortcut) => shortcut.target.id),
    ),
  );
}
