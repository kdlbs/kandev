import { useCallback, useEffect, useRef, useState } from "react";
import type { DockviewApi, DockviewReadyEvent, SerializedDockview } from "dockview-react";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { ensureTaskSession } from "@/lib/services/session-launch-service";
import { panelPortalManager } from "@/lib/layout/panel-portal-manager";
import { applyLayout, resolveGroupIds } from "@/lib/state/layout-manager";
import { setupGroupTracking, setupPortalCleanup } from "@/components/task/dockview-layout-setup";
import {
  officeLayout,
  officeMobileLayout,
  isOfficeMobilePanel,
  type OfficeMobilePanel,
} from "./office-layouts";

type DesktopSnapshot = {
  layout: SerializedDockview;
  pinnedWidths: Map<string, number>;
};

type Args = {
  appStore: ReturnType<typeof useAppStoreApi>;
  isMobile: boolean;
};

export function useOfficeDockviewLayout({ appStore, isMobile }: Args) {
  const [activeMobilePanel, setActiveMobilePanel] = useState<OfficeMobilePanel>("chat");
  const [mobilePickerOpen, setMobilePickerOpen] = useState(false);
  const mobilePickerTriggerRef = useRef<HTMLButtonElement>(null);
  const appliedMobileRef = useRef<boolean | null>(null);
  const desktopSnapshotRef = useRef<DesktopSnapshot | null>(null);
  const setApi = useDockviewStore((s) => s.setApi);

  const applyOfficeLayout = useCallback((api: DockviewApi, mobile: boolean) => {
    if (mobile) {
      desktopSnapshotRef.current ??= {
        layout: api.toJSON(),
        pinnedWidths: new Map(useDockviewStore.getState().pinnedWidths),
      };
      const pinnedWidths = new Map<string, number>();
      const ids = applyLayout(api, officeMobileLayout(), pinnedWidths);
      useDockviewStore.setState({
        ...ids,
        currentLayoutEnvId: null,
        sidebarVisible: false,
        rightPanelsVisible: false,
        pinnedWidths,
      });
    } else {
      const snapshot = desktopSnapshotRef.current;
      desktopSnapshotRef.current = null;
      if (snapshot) {
        api.fromJSON(snapshot.layout);
        const ids = resolveGroupIds(api);
        useDockviewStore.setState({
          ...ids,
          currentLayoutEnvId: null,
          sidebarVisible: false,
          rightPanelsVisible: true,
          pinnedWidths: snapshot.pinnedWidths,
        });
      } else {
        const pinnedWidths = new Map<string, number>();
        const ids = applyLayout(api, officeLayout(), pinnedWidths);
        useDockviewStore.setState({
          ...ids,
          currentLayoutEnvId: null,
          sidebarVisible: false,
          rightPanelsVisible: true,
          pinnedWidths,
        });
      }
    }
    appliedMobileRef.current = mobile;
  }, []);

  const onReady = useCallback(
    (event: DockviewReadyEvent) => {
      const api = event.api;
      setApi(api);
      applyOfficeLayout(api, isMobile);
      api.onDidActivePanelChange((panel) => {
        const panelId = panel?.id;
        if (panelId && isOfficeMobilePanel(panelId)) setActiveMobilePanel(panelId);
      });
      setupGroupTracking(api);
      setupPortalCleanup(api, appStore);
    },
    [setApi, appStore, applyOfficeLayout, isMobile],
  );

  useEffect(() => {
    const api = useDockviewStore.getState().api;
    if (!api || appliedMobileRef.current === isMobile) return;
    applyOfficeLayout(api, isMobile);
    if (isMobile) setActiveMobilePanel("chat");
  }, [isMobile, applyOfficeLayout]);

  const selectMobilePanel = useCallback((panelId: OfficeMobilePanel) => {
    const api = useDockviewStore.getState().api;
    api?.getPanel(panelId)?.api.setActive();
    setActiveMobilePanel(panelId);
    setMobilePickerOpen(false);
    mobilePickerTriggerRef.current?.focus({ preventScroll: true });
  }, []);

  return {
    activeMobilePanel,
    mobilePickerOpen,
    setMobilePickerOpen,
    mobilePickerTriggerRef,
    onReady,
    selectMobilePanel,
  };
}

export function useOfficeSessionBinding(taskId: string, sessionId: string | null) {
  const setActiveSession = useAppStore((s) => s.setActiveSession);
  const setActiveTask = useAppStore((s) => s.setActiveTask);
  useEffect(() => {
    if (taskId && sessionId) setActiveSession(taskId, sessionId);
    else if (taskId) setActiveTask(taskId);
  }, [taskId, sessionId, setActiveSession, setActiveTask]);
}

export function useOfficeTaskExecution(taskId: string) {
  const appStore = useAppStoreApi();
  const setAgentctlStatus = useAppStore((s) => s.setSessionAgentctlStatus);
  const setTaskSession = useAppStore((s) => s.setTaskSession);
  useEffect(() => {
    if (!taskId) return;
    ensureTaskSession(taskId, { ensureExecution: true })
      .then((resp) => {
        if (!resp.session_id) return;
        setAgentctlStatus(resp.session_id, {
          status: "ready",
          updatedAt: new Date().toISOString(),
        });
        if (!resp.workspace_path) return;
        const existing = appStore.getState().taskSessions.items[resp.session_id];
        if (existing && !existing.workspace_path) {
          setTaskSession({ ...existing, workspace_path: resp.workspace_path });
        }
      })
      .catch(() => {
        // Non-fatal: panels will show appropriate empty/retry states.
      });
  }, [taskId, appStore, setAgentctlStatus, setTaskSession]);
}

export function useOfficePortalCleanup() {
  useEffect(() => () => panelPortalManager.releaseAll(), []);
}
