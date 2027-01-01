"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useChatCard } from "@/lib/plugins/chat-card";
import { isChatCardPageNavLoading } from "@/lib/plugins/chat-card-page-nav";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useStaticDestinations, useAppDestinations } from "@/hooks/use-app-destinations";
import { listWorkspaceCanvases, type Canvas } from "@/lib/api/domains/canvas-api";
import { buildShortcutCatalog, type ShortcutCatalogEntry } from "@/lib/sidebar/shortcut-catalog";
import { useAutomationChanged } from "@/components/runs/use-automation-changed";
import { useWorkspaceAutomations } from "@/components/runs/use-workspace-automations";
import { useLiveRefresh } from "@/components/runs/use-live-refresh";
import { useForegroundRefresh } from "@/hooks/use-foreground-refresh";
import { useReconnectRefresh } from "@/hooks/use-reconnect-refresh";
import { useCanvasLifecycleRevision } from "@/lib/canvas-lifecycle";
import { useInFlightRefresh } from "@/components/runs/use-in-flight-refresh";

const EMPTY_CANVASES: Canvas[] = [];

type CanvasState = {
  workspaceId: string | undefined;
  items: Canvas[];
  settled: boolean;
  failed: boolean;
  error: string | null;
};

function initialCanvasState(workspaceId: string | undefined, enabled: boolean): CanvasState {
  return {
    workspaceId,
    items: EMPTY_CANVASES,
    settled: !workspaceId || !enabled,
    failed: false,
    error: null,
  };
}

function useSidebarCanvases(workspaceId: string | undefined, enabled: boolean, active: boolean) {
  const lifecycleRevision = useCanvasLifecycleRevision();
  const [state, setState] = useState<CanvasState>(() => initialCanvasState(workspaceId, enabled));
  const requestRef = useRef(0);

  const load = useCallback((): Promise<void> => {
    const requestId = ++requestRef.current;
    if (!workspaceId || !enabled || !active) {
      setState({
        workspaceId,
        items: EMPTY_CANVASES,
        settled: !workspaceId || !enabled,
        failed: false,
        error: null,
      });
      return Promise.resolve();
    }
    return listWorkspaceCanvases(workspaceId)
      .then((response) => {
        if (requestRef.current !== requestId) return;
        setState({
          workspaceId,
          items: response.canvases ?? EMPTY_CANVASES,
          settled: true,
          failed: false,
          error: null,
        });
      })
      .catch((error: unknown) => {
        if (requestRef.current !== requestId) return;
        const message = error instanceof Error ? error.message : null;
        setState((current) =>
          current.workspaceId === workspaceId
            ? { ...current, settled: true, failed: true, error: message }
            : {
                workspaceId,
                items: EMPTY_CANVASES,
                settled: true,
                failed: true,
                error: message,
              },
        );
      });
  }, [active, enabled, workspaceId]);

  const { refresh, refreshIfIdle } = useInFlightRefresh(load);

  useEffect(() => {
    void refresh();
  }, [lifecycleRevision, refresh]);

  const canRead = Boolean(workspaceId && enabled && active);
  const switching = state.workspaceId !== workspaceId;
  const retrying = canRead && !switching && state.failed;
  useLiveRefresh(retrying, refreshIfIdle);
  useForegroundRefresh(refreshIfIdle, canRead, workspaceId);
  useReconnectRefresh(refresh, canRead);

  return {
    items: switching ? EMPTY_CANVASES : state.items,
    loading: canRead && (switching || !state.settled),
    error: switching ? null : state.error,
    refresh,
  };
}

export function useSidebarShortcutCatalog({ active = true }: { active?: boolean } = {}) {
  const { t } = useTranslation();
  const workspaceId = useAppStore((state) => state.workspaces.activeId) ?? undefined;
  const account = useAppStore((state) => state.auth.user?.id ?? "");
  const chatCardSnapshot = useChatCard();
  const workbenchEnabled = useFeature("workbench");
  const chatCardPagesLoading =
    workbenchEnabled &&
    isChatCardPageNavLoading(chatCardSnapshot, { account, workspaceId: workspaceId ?? null });
  const automationStoreItems = useAppStore((state) => state.automations.items);
  const canvasesEnabled = useFeature("canvases");
  const staticDestinations = useStaticDestinations("sidebar", ["primary", "plugins", "insights"]);
  const integrationDestinations = useAppDestinations("sidebar", "integrations");
  const automations = useWorkspaceAutomations(workspaceId, { active });
  const canvases = useSidebarCanvases(workspaceId, canvasesEnabled, active);
  const canReadAutomations = Boolean(workspaceId && active);
  const previousAutomationItems = useRef(automationStoreItems);
  useEffect(() => {
    if (previousAutomationItems.current === automationStoreItems) return;
    previousAutomationItems.current = automationStoreItems;
    if (canReadAutomations) void automations.refresh();
  }, [automationStoreItems, automations.refresh, canReadAutomations]);
  const definitionsRetrying = canReadAutomations && automations.error != null;
  useLiveRefresh(definitionsRetrying, automations.refreshIfIdle);
  useForegroundRefresh(automations.refreshIfIdle, canReadAutomations, workspaceId);
  useReconnectRefresh(automations.refresh, canReadAutomations);
  useAutomationChanged(
    canReadAutomations ? workspaceId : undefined,
    undefined,
    automations.refresh,
  );
  const catalog = useMemo<ShortcutCatalogEntry[]>(
    () =>
      buildShortcutCatalog({
        workspaceId,
        destinations: [...staticDestinations, ...integrationDestinations],
        canvases: canvases.items,
        automations: automations.automations,
        translate: t,
      }),
    [
      automations.automations,
      canvases.items,
      integrationDestinations,
      staticDestinations,
      t,
      workspaceId,
    ],
  );
  const refreshAutomations = useCallback(() => {
    return automations.refresh();
  }, [automations.refresh]);
  const refresh = useCallback(() => {
    void automations.refresh();
    void canvases.refresh();
  }, [automations.refresh, canvases.refresh]);

  return {
    workspaceId,
    catalog,
    automations: automations.automations,
    // Canvas availability is independent from the automation definitions and
    // from the built-in/plugin destination catalog. Keep those source states
    // separate so a disabled or unavailable canvas API cannot hide choices or
    // turn a pinned automation's activity bubble into an error.
    loading: automations.loading,
    error: automations.error,
    definitionsLoading: automations.loading,
    definitionsError: automations.error,
    canvasLoading: canvases.loading,
    canvasError: canvases.error,
    chatCardPagesLoading,
    refresh,
    refreshAutomations,
  };
}
