"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { DockviewReact, type DockviewReadyEvent } from "dockview-react";
import { themeKandev } from "@/lib/layout/dockview-theme";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { applyLayout } from "@/lib/state/layout-manager";
import { setupGroupTracking, setupPortalCleanup } from "@/components/task/dockview-layout-setup";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { selectOfficeAgentProfiles } from "@/lib/state/slices/office/selectors";
import {
  resolveTaskPullRequestProps,
  selectWorkspaceRepositories,
} from "@/components/task/task-page-content-helpers";
import {
  CENTER_GROUP,
  RIGHT_TOP_GROUP,
  RIGHT_BOTTOM_GROUP,
  panel,
} from "@/lib/state/layout-manager/constants";
import type { LayoutState } from "@/lib/state/layout-manager/types";

import { LeftHeaderActions, RightHeaderActions } from "@/components/task/dockview-header-actions";
import { DockviewWatermark } from "@/components/task/dockview-watermark";

import { VcsDialogsProvider } from "@/components/vcs/vcs-dialogs";
import { ensureTaskSession } from "@/lib/services/session-launch-service";

import { panelPortalManager } from "@/lib/layout/panel-portal-manager";
import { PanelPortalHost } from "@/lib/layout/panel-portal-host";
import { OfficeAdvancedSendProvider } from "@/components/task/office-advanced-send-context";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { IconChevronDown } from "@tabler/icons-react";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  dockviewComponents,
  dockviewTabComponents,
  ContextMenuTab,
  renderPanel,
} from "@/components/task/dockview-shared";
import type { Task as OfficeTask, TaskComment } from "./types";
import { useOfficeAdvancedSend } from "./use-office-advanced-send";

// ---------------------------------------------------------------------------
// OFFICE LAYOUT — no sidebar, no persistence, no multi-session
// ---------------------------------------------------------------------------

const OFFICE_MOBILE_PANELS = ["chat", "files", "changes", "terminal-default"] as const;
type OfficeMobilePanel = (typeof OFFICE_MOBILE_PANELS)[number];

function isOfficeMobilePanel(panelId: string): panelId is OfficeMobilePanel {
  return (OFFICE_MOBILE_PANELS as readonly string[]).includes(panelId);
}

const OFFICE_MOBILE_PANEL_LABEL_KEYS: Record<OfficeMobilePanel, string> = {
  chat: "task:chat",
  files: "task:panelFiles",
  changes: "task:panelChanges",
  "terminal-default": "task:terminal",
};

function officeMobileLayout(): LayoutState {
  return {
    columns: [
      {
        id: "center",
        groups: [
          {
            id: CENTER_GROUP,
            panels: OFFICE_MOBILE_PANELS.map((panelId) => panel(panelId)),
          },
        ],
      },
    ],
  };
}

function officeLayout(): LayoutState {
  return {
    columns: [
      {
        id: "center",
        groups: [{ id: CENTER_GROUP, panels: [panel("chat")] }],
      },
      {
        id: "right",
        pinned: true,
        width: 350,
        groups: [
          { id: RIGHT_TOP_GROUP, panels: [panel("files"), panel("changes")] },
          { id: RIGHT_BOTTOM_GROUP, panels: [panel("terminal-default")] },
        ],
      },
    ],
  };
}

function commentDelivery(comment: TaskComment, t: (key: string) => string): string | null {
  switch (comment.runStatus) {
    case "queued":
      return t("task:queued");
    case "claimed":
      return t("task:commentRunAwaitingActivity");
    case "failed":
      return t("office:agentRunFailed");
    case "cancelled":
      return t("office:failed");
    default:
      return null;
  }
}

type OfficeDockviewLayoutProps = {
  taskId: string;
  sessionId: string | null;
  task?: OfficeTask;
  comments?: TaskComment[];
};

// eslint-disable-next-line max-lines-per-function, complexity -- this host owns the desktop/mobile layout, portal lifetime, and phone picker for one panel set.
export function OfficeDockviewLayout({
  taskId,
  sessionId,
  task,
  comments = [],
}: OfficeDockviewLayoutProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const [activeMobilePanel, setActiveMobilePanel] = useState<OfficeMobilePanel>("chat");
  const [mobilePickerOpen, setMobilePickerOpen] = useState(false);
  const mobilePickerTriggerRef = useRef<HTMLButtonElement>(null);
  const appliedMobileRef = useRef<boolean | null>(null);
  const setApi = useDockviewStore((s) => s.setApi);
  const appStore = useAppStoreApi();
  const setActiveSession = useAppStore((s) => s.setActiveSession);
  const setActiveTask = useAppStore((s) => s.setActiveTask);
  const storedOfficeTask = useAppStore((s) =>
    s.office.tasks.items.find((item) => item.id === taskId),
  );
  const officeTask = task ?? storedOfficeTask;
  const officeAgents = useAppStore(selectOfficeAgentProfiles);
  const assigneeName = officeAgents.find(
    (agent) => agent.id === officeTask?.assigneeAgentProfileId,
  )?.name;
  const latestUserComment = [...comments]
    .reverse()
    .find((comment) => comment.authorType === "user" && comment.runId);
  const delivery = latestUserComment ? commentDelivery(latestUserComment, t) : null;
  const workspaceRepositories = useAppStore((s) =>
    selectWorkspaceRepositories(s.repositories.itemsByWorkspaceId, officeTask?.workspaceId),
  );
  const pullRequestProps = resolveTaskPullRequestProps(officeTask ?? null, workspaceRepositories);

  const submitAdvanced = useOfficeAdvancedSend({
    taskId,
    sessionId,
    assigneeAgentProfileId: officeTask?.assigneeAgentProfileId,
    appStore,
    t,
  });

  // Wire office session into the global store so shared panels can read it.
  useEffect(() => {
    if (taskId && sessionId) {
      setActiveSession(taskId, sessionId);
    } else if (taskId) {
      setActiveTask(taskId);
    }
  }, [taskId, sessionId, setActiveSession, setActiveTask]);

  const setAgentctlStatus = useAppStore((s) => s.setSessionAgentctlStatus);
  const setTaskSession = useAppStore((s) => s.setTaskSession);

  // Ensure the execution (agentctl) is running so file/terminal/changes panels work.
  // Office tasks are one-off — the execution may have been torn down after completion.
  // After ensure resolves, mark agentctl as ready — the WS event may have fired
  // before this page subscribed to the session.
  useEffect(() => {
    if (!taskId) return;
    ensureTaskSession(taskId, { ensureExecution: true })
      .then((resp) => {
        if (resp.session_id) {
          setAgentctlStatus(resp.session_id, {
            status: "ready",
            updatedAt: new Date().toISOString(),
          });
          // Populate workspace_path for quick-chat sessions so the file
          // browser and chat links use the effective task root.
          if (resp.workspace_path) {
            const existing = appStore.getState().taskSessions.items[resp.session_id];
            if (existing && !existing.workspace_path) {
              setTaskSession({ ...existing, workspace_path: resp.workspace_path });
            }
          }
        }
      })
      .catch(() => {
        // Non-fatal: panels will show appropriate empty/retry states.
      });
  }, [taskId, setAgentctlStatus, setTaskSession, appStore]);

  // Clean up on unmount — release portals and clear active session.
  useEffect(() => {
    return () => {
      panelPortalManager.releaseAll();
    };
  }, []);

  const applyOfficeLayout = useCallback((api: DockviewReadyEvent["api"], mobile: boolean) => {
    const pinnedWidths = new Map<string, number>();
    const ids = applyLayout(api, mobile ? officeMobileLayout() : officeLayout(), pinnedWidths);

    useDockviewStore.setState({
      ...ids,
      currentLayoutEnvId: null,
      sidebarVisible: false,
      rightPanelsVisible: !mobile,
      pinnedWidths,
    });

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
    setActiveMobilePanel("chat");
  }, [isMobile, applyOfficeLayout]);

  const selectMobilePanel = useCallback((panelId: OfficeMobilePanel) => {
    const api = useDockviewStore.getState().api;
    api?.getPanel(panelId)?.api.setActive();
    setActiveMobilePanel(panelId);
    setMobilePickerOpen(false);
    mobilePickerTriggerRef.current?.focus({ preventScroll: true });
  }, []);

  return (
    <VcsDialogsProvider
      sessionId={sessionId}
      taskId={taskId}
      baseBranch={pullRequestProps.baseBranch}
      pullRequestBaseBranch={pullRequestProps.pullRequestTarget}
      pullRequestTargetsByRepository={pullRequestProps.pullRequestTargetsByRepository}
      taskTitle={pullRequestProps.taskTitle}
      displayBranch={officeTask?.repositories?.[0]?.checkout_branch}
    >
      <div className="flex-1 min-h-0 flex flex-col">
        {assigneeName && (
          <div className="flex shrink-0 items-center gap-1 border-b border-border px-3 py-1.5 text-xs text-muted-foreground">
            <span>{t("office:toRecipient", { name: assigneeName })}</span>
          </div>
        )}
        {delivery && (
          <div
            className="shrink-0 border-b border-border px-3 py-1.5 text-xs text-muted-foreground"
            data-testid="advanced-delivery-status"
            data-delivery-state={latestUserComment?.runStatus}
          >
            {delivery}
            {latestUserComment?.runError ? `: ${latestUserComment.runError}` : ""}
          </div>
        )}
        {isMobile && (
          <div className="flex shrink-0 items-center gap-2 border-b border-border px-3 py-2">
            <Button
              ref={mobilePickerTriggerRef}
              type="button"
              variant="outline"
              size="sm"
              className="min-h-11 cursor-pointer gap-1.5"
              aria-label={t("office:mobilePanelPicker")}
              aria-haspopup="dialog"
              onClick={() => setMobilePickerOpen(true)}
            >
              {t(OFFICE_MOBILE_PANEL_LABEL_KEYS[activeMobilePanel])}
              <IconChevronDown className="h-4 w-4" aria-hidden="true" />
            </Button>
          </div>
        )}
        <OfficeAdvancedSendProvider value={submitAdvanced}>
          <div
            className={
              isMobile
                ? "flex-1 min-h-0 [&_.dv-tabs-and-actions-container]:hidden"
                : "flex-1 min-h-0"
            }
          >
            <DockviewReact
              theme={themeKandev}
              components={dockviewComponents}
              tabComponents={dockviewTabComponents}
              defaultTabComponent={ContextMenuTab}
              leftHeaderActionsComponent={LeftHeaderActions}
              rightHeaderActionsComponent={RightHeaderActions}
              watermarkComponent={DockviewWatermark}
              onReady={onReady}
              defaultRenderer="always"
              className="h-full"
            />
            <PanelPortalHost renderPanel={renderPanel} />
          </div>
        </OfficeAdvancedSendProvider>
      </div>
      <MobilePickerSheet
        open={mobilePickerOpen}
        onOpenChange={setMobilePickerOpen}
        title={t("office:mobilePanelPicker")}
        contentTestId="office-mobile-panel-picker"
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          mobilePickerTriggerRef.current?.focus({ preventScroll: true });
        }}
      >
        {OFFICE_MOBILE_PANELS.map((panelId) => (
          <button
            key={panelId}
            type="button"
            className="flex min-h-11 w-full items-center rounded-md px-3 text-left text-sm cursor-pointer hover:bg-accent"
            aria-pressed={activeMobilePanel === panelId}
            onClick={() => selectMobilePanel(panelId)}
          >
            {t(OFFICE_MOBILE_PANEL_LABEL_KEYS[panelId])}
          </button>
        ))}
      </MobilePickerSheet>
    </VcsDialogsProvider>
  );
}
