"use client";

import { useKanbanOff } from "@/hooks/use-workspace-apps";
import { useCallback, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useOfficeModeState } from "@/hooks/use-in-office";
import { useAppStore } from "@/components/state-provider";
import { useSidebarShortcutCatalog } from "./use-sidebar-shortcut-catalog";
import { useShortcutActivity } from "./use-shortcut-activity";
import { useAutomationChanged } from "@/components/runs/use-automation-changed";
import { fromApiSidebarLayout, usesDefaultSidebarNodes } from "@/lib/sidebar/layout-types";
import { projectSidebarLayout } from "@/lib/sidebar/layout-projection";
import type { Automation, AutomationSummary } from "@/lib/types/automation";
import {
  BUILTIN_LAYOUT_NODES,
  builtinLayoutNodeLabelKey,
  type BuiltinLayoutContext,
} from "@/lib/sidebar/builtin-layout-nodes";

export type SidebarAutomationData = {
  automations: Automation[];
  definitionsLoading: boolean;
  definitionsError: string | null;
  summaries: AutomationSummary[];
  summariesLoading: boolean;
  summariesError: string | null;
  refresh: () => void;
};

export function useHasSavedSidebarLayout(): boolean {
  return useAppStore((state) => {
    const workspaceId = state.workspaces.activeId;
    return Boolean(workspaceId);
  });
}

export function useSidebarLayoutNavigation({ active = true }: { active?: boolean } = {}) {
  const { t } = useTranslation();
  const inOffice = useOfficeModeState() === "office";
  const kanbanOff = useKanbanOff();
  const needsYouInbox = useFeature("needsYouInbox");
  const canvasesEnabled = useFeature("canvases");
  const coordinatorEnabled = useFeature("coordinator");
  const workspaceId = useAppStore((state) => state.workspaces.activeId ?? undefined);
  const savedLayout = useAppStore((state) => {
    const activeWorkspaceId = state.workspaces.activeId;
    return activeWorkspaceId
      ? state.userSettings.sidebarLayoutsByWorkspace?.[activeWorkspaceId]
      : undefined;
  });
  const catalog = useSidebarShortcutCatalog({ active });
  const layout = useMemo(() => fromApiSidebarLayout(savedLayout), [savedLayout]);
  const builtinContext = useMemo<BuiltinLayoutContext>(
    () => ({
      hasWorkspace: Boolean(workspaceId),
      inOffice,
      features: {
        coordinator: coordinatorEnabled,
        canvases: canvasesEnabled,
        needsYouInbox,
      },
    }),
    [canvasesEnabled, coordinatorEnabled, inOffice, needsYouInbox, workspaceId],
  );
  const builtinLabels = useMemo(
    () =>
      Object.fromEntries(
        BUILTIN_LAYOUT_NODES.map((node) => [
          node.destinationId,
          t(builtinLayoutNodeLabelKey(node, builtinContext)),
        ]),
      ),
    [builtinContext, t],
  );
  const rawProjection = useMemo(
    () =>
      projectSidebarLayout(layout, catalog.catalog, {
        unavailableLabel: t("common:unavailable"),
        loadingLabel: t("common:loading"),
        chatCardPagesLoading: catalog.chatCardPagesLoading,
        builtinLabels,
        builtinContext,
      }),
    [builtinContext, builtinLabels, catalog.catalog, catalog.chatCardPagesLoading, layout, t],
  );
  const projection = useMemo(
    () => visibleProjection(rawProjection, kanbanOff),
    [kanbanOff, rawProjection],
  );
  const automationIds = useMemo(() => {
    const ids = new Set<string>();
    for (const node of projection.nodes) {
      if (!node.visible) continue;
      if (node.destinationId === "automations") {
        for (const automation of catalog.automations) ids.add(automation.id);
      }
      for (const shortcut of node.shortcuts) {
        if (shortcut.target.kind === "automation") ids.add(shortcut.target.id);
      }
    }
    return [...ids];
  }, [catalog.automations, projection.nodes]);
  const activity = useShortcutActivity({
    workspaceId,
    automations: catalog.automations,
    automationIds,
    definitionsLoading: catalog.definitionsLoading,
    definitionsError: catalog.definitionsError,
    active,
  });
  const refresh = useCallback(() => {
    catalog.refresh();
    activity.refresh();
  }, [activity.refresh, catalog.refresh]);
  // Definitions refresh through the catalog's own automation subscription.
  useAutomationChanged(active ? workspaceId : undefined, undefined, () => {
    activity.refresh();
  });
  const automationData: SidebarAutomationData = {
    automations: catalog.automations,
    definitionsLoading: catalog.definitionsLoading,
    definitionsError: catalog.definitionsError,
    summaries: activity.summaries,
    summariesLoading: activity.summariesLoading,
    summariesError: activity.summariesError,
    refresh,
  };

  return {
    workspaceId,
    showWorkspaceUtilities: hasVisibleActionRow(layout),
    catalog,
    layout,
    projection,
    activity,
    ...automationData,
  };
}

function hasVisibleActionRow(layout: ReturnType<typeof fromApiSidebarLayout>) {
  return (
    usesDefaultSidebarNodes(layout) ||
    (!layout.unsupportedVersion &&
      layout.nodes.some(
        (node) => node.kind === "builtin" && node.destinationId === "new_task" && node.visible,
      ))
  );
}

function visibleProjection(
  projection: ReturnType<typeof projectSidebarLayout>,
  kanbanOff: boolean,
) {
  const nodes = projection.nodes.filter((node) => node.available !== false);
  if (!kanbanOff) return { ...projection, nodes };
  return {
    ...projection,
    nodes: nodes
      .filter((node) => node.destinationId !== "new_task")
      .map((node) => ({
        ...node,
        shortcuts: node.shortcuts.filter(
          ({ target }) =>
            !(target.kind === "host_action" && target.id === "new_task") &&
            !(target.kind === "destination" && ["tasks", "threads"].includes(target.id)),
        ),
      }))
      .filter((node) => node.kind !== "shortcuts" || node.shortcuts.length > 0),
  };
}
