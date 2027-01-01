"use client";

import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, memo } from "react";
import {
  DockviewReact,
  DockviewDefaultTab,
  type IDockviewPanelProps,
  type IDockviewPanelHeaderProps,
  type DockviewReadyEvent,
} from "dockview-react";
import { themeKandev } from "@/lib/layout/dockview-theme";
import {
  resolveRestoredLayoutProfile,
  useDockviewStore,
  performLayoutSwitch,
  releaseLayoutToDefault,
  hasRightColumn,
} from "@/lib/state/dockview-store";
import type { SessionListRestoreState } from "@/lib/state/dockview-env-switch";
import { collectPhantomSessionIdsForEnv, restoreEnvLayout } from "./dockview-layout-restore";
import {
  setupContainerResizeSync,
  setupGroupTracking,
  setupLayoutPersistence,
  setupPortalCleanup,
  setupSashDragCapToggle,
  syncDockviewContainerSize,
} from "./dockview-layout-setup";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useLspFileOpener } from "@/hooks/use-lsp-file-opener";
import { useEditorKeybinds } from "@/hooks/use-editor-keybinds";
import { usePlanPanelAutoOpen } from "@/hooks/use-plan-panel-auto-open";
import { useEnvironmentSetupPanelAutoOpen } from "./environment-setup/use-environment-setup-task";
import { RENDERABLE_COMPONENT_NAMES } from "@/lib/state/layout-manager/renderable-components";

// Panel components (rendered via portals, not directly by dockview)
import { LeftHeaderActions, RightHeaderActions } from "./dockview-header-actions";
import { DockviewWatermark } from "./dockview-watermark";
import { ContextMenuTab } from "./tab-context-menu";
import { ChangesTab } from "./changes-tab";
import { useChangesPanelAutoFocus } from "./changes-panel-focus";
import { PlanTab } from "./plan-tab";
import { EnvironmentSetupTab } from "./environment-setup/environment-setup-tab";
import { PreviewFileTab, PreviewDiffTab, PreviewCommitTab, PinnedDefaultTab } from "./preview-tab";
import { PluginPanelTab } from "./plugin-panel-tab";
import { useCloseRevokedPluginPanels } from "./use-close-revoked-plugin-panels";
import { SessionTab } from "./session-tab";
import { TerminalTab } from "./terminal-tab";
import { useTabMaximizeOnDoubleClick } from "./use-tab-maximize";
import { setupSessionTabSync } from "./dockview-session-tab-sync";
import { setupChatPanelSafetyNet, useAutoSessionTab } from "./dockview-session-tabs";
import { useSyncReviewPanel } from "./dockview-review-panel-sync";
import { useSyncTodoPanel } from "./dockview-todo-panel-sync";
import { useSyncAgentsPanel } from "./dockview-agents-panel-sync";
import {
  useCompactDockviewDefault,
  useDockviewUnmountCleanup,
  useOwnedDockviewSessionId,
} from "./dockview-desktop-layout-hooks";
import { renderPanel } from "./dockview-panel-content";
import { PreviewController } from "./preview-controller";
import { BottomTerminalPanel } from "./bottom-terminal-panel";
import { TaskReviewDialogMount } from "./dockview-review-dialog";

import type { Repository, RepositoryScript } from "@/lib/types/http";
import type { Terminal } from "@/hooks/domains/session/use-terminals";

// Portal system
import { PanelPortalHost, usePortalSlot } from "@/lib/layout/panel-portal-host";
import { ENV_SCOPED_DOCKVIEW_COMPONENTS } from "@/lib/state/dockview-env-scoped-components";
import {
  getLayoutProfileIdentity,
  resolveEffectiveDefaultLayout,
  type LayoutProfileIdentity,
} from "@/lib/layout/layout-profiles";
import { fromDockviewApi, type LayoutState } from "@/lib/state/layout-manager";
import { getEnvLayout } from "@/lib/local-storage";
import { getRightPaneToggleState, readHiddenRightPane } from "@/lib/state/dockview-right-pane";
import { registerDockviewRoot, unregisterDockviewRoot } from "@/lib/state/dockview-measure";

// ---------------------------------------------------------------------------
// PORTAL SLOT — generic dockview component that adopts a persistent portal
// ---------------------------------------------------------------------------

/**
 * Components whose portals are tied to a specific task environment.
 *
 * When the user switches task envs, portals for these components are released
 * via `panelPortalManager.releaseByEnv()` so stale state (WebSocket
 * connections, iframes, editor buffers) from the old env doesn't leak
 * into the new one. Same-env session switches are a no-op — these portals
 * persist because the underlying workspace, container, and git history all
 * belong to the env, not the session.
 *
 * A component belongs here if its content is bound to env-specific runtime
 * state that can't be swapped by simply reading a new `activeSessionId` from
 * the store:
 *
 *  - file-editor   — editing a file in the env's worktree
 *  - browser       — iframe preview of the env's dev server URL
 *  - vscode        — VS Code Server iframe running in the env's container
 *  - commit-detail — displays a commit from the env's git history
 *  - diff-viewer   — shows file diffs from the env's working tree
 *  - pr-detail / mr-detail — review linked to the env's task
 *
 * Components NOT listed here are **global** — they read `activeSessionId`
 * reactively from the store and automatically reflect the current session:
 *
 *  - sidebar  — workspace/task navigation, not session-specific
 *  - chat     — subscribes to `activeSessionId`, re-renders for new session
 *  - terminal — uses `useEnvironmentSessionId()`, reconnects only on env change
 *  - changes  — uses `useEnvironmentSessionId()` for stable git state
 *  - files    — uses `useEnvironmentSessionId()` for stable file tree
 *  - plan     — reads `activeTaskId` from the store
 */
const ENV_SCOPED_COMPONENTS = ENV_SCOPED_DOCKVIEW_COMPONENTS;

/**
 * Every entry in the dockview `components` map uses this wrapper.
 * It renders an empty container and attaches the persistent portal element
 * managed by PanelPortalManager.  The actual panel content is rendered by
 * PanelPortalHost outside the dockview tree.
 *
 * Env-scoped panels are tagged with the current task-env ID so they can be
 * cleaned up on env switch.
 */
function PortalSlot(props: IDockviewPanelProps) {
  const component = props.api.component;
  const activeEnvId = useAppStore((s) => {
    const sid = s.tasks.activeSessionId;
    return sid ? (s.environmentIdBySessionId[sid] ?? null) : null;
  });
  const envId = ENV_SCOPED_COMPONENTS.has(component) ? (activeEnvId ?? undefined) : undefined;
  const containerRef = usePortalSlot(props, envId);
  return <div ref={containerRef} className="h-full w-full overflow-hidden" />;
}

// --- COMPONENT MAP ---
// All panel types use the same PortalSlot wrapper — dockview only manages
// layout positioning.  Actual rendering happens in PanelPortalHost below.
// Built from the static renderable-component list so the registered set and
// the restore/validation predicate cannot diverge.
const components: Record<string, React.FunctionComponent<IDockviewPanelProps>> = Object.fromEntries(
  RENDERABLE_COMPONENT_NAMES.map((name) => [name, PortalSlot]),
);

/** Component names this renderer registers; must equal
 *  `RENDERABLE_COMPONENT_NAMES`. */
export const DESKTOP_COMPONENT_NAMES: readonly string[] = Object.keys(components);

// --- TAB COMPONENTS ---
/** Tab header for permanent panels: renders the default dockview tab without
 * a close button and maximizes the panel on double-click. */
function PermanentTab(props: IDockviewPanelHeaderProps) {
  const onDoubleClick = useTabMaximizeOnDoubleClick(props.api);
  return (
    <div
      className="flex h-full items-center cursor-pointer select-none"
      onDoubleClick={onDoubleClick}
    >
      <DockviewDefaultTab {...props} hideClose />
    </div>
  );
}

/** Sync the user's default saved layout from settings into the dockview store. */
type SyncedUserDefaultLayout = {
  layout: LayoutState | null;
  profile: LayoutProfileIdentity;
};

function useSyncUserDefaultLayout(): SyncedUserDefaultLayout {
  const savedLayouts = useAppStore((s) => s.userSettings.savedLayouts);
  const setUserDefaultLayout = useDockviewStore((s) => s.setUserDefaultLayout);
  const userDefaultLayout = useMemo<SyncedUserDefaultLayout>(() => {
    const effectiveDefault = resolveEffectiveDefaultLayout(savedLayouts);
    return {
      layout: effectiveDefault.source === "custom" ? effectiveDefault.layout : null,
      profile:
        effectiveDefault.source === "custom"
          ? getLayoutProfileIdentity(effectiveDefault.profile)
          : { kind: "built-in", id: effectiveDefault.profile.id },
    };
  }, [savedLayouts]);
  useEffect(() => {
    setUserDefaultLayout(userDefaultLayout.layout, userDefaultLayout.profile);
  }, [setUserDefaultLayout, userDefaultLayout]);
  return userDefaultLayout;
}

const tabComponents: Record<string, React.FunctionComponent<IDockviewPanelHeaderProps>> = {
  permanentTab: PermanentTab,
  changesTab: ChangesTab,
  planTab: PlanTab,
  environmentSetupTab: EnvironmentSetupTab,
  sessionTab: SessionTab,
  terminalTab: TerminalTab,
  previewFileTab: PreviewFileTab,
  previewDiffTab: PreviewDiffTab,
  previewCommitTab: PreviewCommitTab,
  pinnedDefaultTab: PinnedDefaultTab,
  pluginPanelTab: PluginPanelTab,
};

// ---------------------------------------------------------------------------
// LAYOUT RESTORATION HELPERS
// ---------------------------------------------------------------------------

/** Exported seam for registry-membership tests (Office exports the same
 *  set from `dockview-shared.tsx`). */
export const DESKTOP_VALID_COMPONENTS = new Set(Object.keys(components));

// ---------------------------------------------------------------------------
// useEnvSwitchCleanup — backup layout switch for external session changes
// ---------------------------------------------------------------------------

type EnvSwitchHandoff = {
  newEnvId: string | null;
  effectiveSessionId: string | null;
  activeTaskId: string | null;
  initialLayout?: string | null;
  appStore: ReturnType<typeof useAppStoreApi>;
};

/** Apply the handoff between the mounted grid's owner and the rendered task. */
function handOffLayout({
  newEnvId,
  effectiveSessionId,
  activeTaskId,
  initialLayout,
  appStore,
}: EnvSwitchHandoff): void {
  const state = appStore.getState();
  const ownerEnvId = useDockviewStore.getState().currentLayoutEnvId;
  if (!newEnvId) {
    // The destination has no environment yet, or never will. Save and release
    // the mounted owner before session reconciliation may touch its grid.
    releaseLayoutToDefault();
    return;
  }
  if (ownerEnvId === newEnvId) return;
  const currentSessionIds: string[] = activeTaskId
    ? (state.taskSessionsByTask.itemsByTaskId[activeTaskId] ?? []).map((session) =>
        String(session.id),
      )
    : [];
  if (effectiveSessionId && !currentSessionIds.includes(effectiveSessionId)) {
    currentSessionIds.unshift(effectiveSessionId);
  }
  const sessionListRestoreState: SessionListRestoreState = {
    loaded: activeTaskId ? (state.taskSessionsByTask.loadedByTaskId[activeTaskId] ?? false) : false,
    knownForeignSessionIds: collectPhantomSessionIdsForEnv(state, newEnvId),
  };
  performLayoutSwitch(ownerEnvId, newEnvId, effectiveSessionId, currentSessionIds, {
    initialLayout,
    sessionListRestoreState,
  });
}

/**
 * Backup layout-switch hook for navigation that doesn't go through the
 * sidebar/dropdown switch helpers. It compares the rendered task and its
 * owned environment against the mounted grid owner:
 *
 * - A known target environment adopts its saved layout before session
 *   reconciliation can mutate the outgoing one.
 * - A same-environment task switch keeps the live grid.
 * - A task change with no resolved session or environment saves the mounted
 *   grid once and releases it to an unowned default workbench. A later
 *   environment id adopts its own layout without writing the temporary grid
 *   under the previous or incoming environment.
 * - Same-task environment changes between real envs are launch races and are
 *   ignored, preserving the task's stable environment for a later real switch.
 */
export function useEnvSwitchCleanup(
  effectiveSessionId: string | null,
  effectiveEnvId: string | null,
  activeTaskId: string | null,
  initialLayout?: string | null,
  renderedTaskId?: string | null,
) {
  const prevEnvRef = useRef<string | null | undefined>(undefined);
  const prevTaskRef = useRef<string | null | undefined>(undefined);
  const appStore = useAppStoreApi();
  const currentSessionIdsKey = useAppStore((state) => {
    if (!activeTaskId) return "";
    return (state.taskSessionsByTask.itemsByTaskId[activeTaskId] ?? [])
      .map((session) => session.id)
      .join(",");
  });
  // A route-owned session can lag the application's task selection. Its
  // environment belongs to the outgoing task, so treat the target as
  // unresolved until the session belongs to the rendered task.
  const effectiveSessionTaskId = useAppStore((state) =>
    effectiveSessionId ? (state.taskSessions.items[effectiveSessionId]?.task_id ?? null) : null,
  );
  const targetEnvId =
    effectiveSessionId &&
    activeTaskId &&
    effectiveSessionTaskId &&
    effectiveSessionTaskId !== activeTaskId
      ? null
      : effectiveEnvId;
  // A retained route keeps rendering the previous task and its owned session
  // while the sidebar has already selected the next task and switched the
  // grid. That mismatch is not an envless destination: the explicit switch
  // owns the handoff, so do not release its freshly adopted grid.
  const routeMismatch = Boolean(renderedTaskId && activeTaskId && renderedTaskId !== activeTaskId);
  useEffect(() => {
    const newEnvId = targetEnvId;
    const newTaskId = activeTaskId;
    if (prevEnvRef.current === undefined) {
      prevEnvRef.current = newEnvId;
      prevTaskRef.current = newTaskId;
      return;
    }
    if (routeMismatch) return;
    const taskChanged = prevTaskRef.current !== newTaskId;
    const envChanged = prevEnvRef.current !== newEnvId;
    if (!taskChanged && !envChanged) return;

    // Every session of a task shares ONE task_environment_id by design — the
    // backend reuses the task's environment for each session it launches (see
    // assignLaunchTaskEnvironmentID). A same-task env-id *change* between two
    // real envs therefore only happens via a launch race, and acting on it is
    // destructive: performEnvSwitch rebuilds the env-keyed layout and strips
    // the sibling session's chat panel (keepSessionId). With the active session
    // bouncing between the two envs the session tabs are repeatedly removed and
    // re-added — the "flicker between the old and new session". Sessions of one
    // task render in one shared layout, so keep the current layout and do NOT
    // advance prevEnvRef (preserve the task's stable env for a later real
    // task switch).
    if (!taskChanged && prevEnvRef.current && newEnvId) return;
    // A missing environment while the task is unchanged is transient hydration.
    // Keep the mounted grid; a later task change owns the handoff.
    if (!taskChanged && !newEnvId) return;

    prevEnvRef.current = newEnvId;
    prevTaskRef.current = newTaskId;
    handOffLayout({
      newEnvId,
      effectiveSessionId,
      activeTaskId,
      initialLayout,
      appStore,
    });
  }, [
    targetEnvId,
    effectiveSessionId,
    activeTaskId,
    routeMismatch,
    currentSessionIdsKey,
    initialLayout,
    appStore,
  ]);
}

// ---------------------------------------------------------------------------
// MAIN LAYOUT COMPONENT
// ---------------------------------------------------------------------------

type DockviewDesktopLayoutProps = {
  taskId?: string | null;
  workspaceId: string | null;
  workflowId: string | null;
  sessionId?: string | null;
  repository?: Repository | null;
  initialScripts?: RepositoryScript[];
  initialTerminals?: Terminal[];
  initialLayout?: string | null;
  compact?: boolean;
};

type ReadyDockviewLayoutSetup = {
  buildDefaultLayout: (api: DockviewReadyEvent["api"], intentName?: string) => void;
  compact: boolean;
  initialLayout?: string | null;
  userDefaultLayout: LayoutState | null;
  userDefaultLayoutProfile: LayoutProfileIdentity;
};

type ReadyDockviewRefs = {
  envIdRef: React.MutableRefObject<string | null>;
  readyDisposersRef: React.MutableRefObject<Array<() => void>>;
  saveTimerRef: React.MutableRefObject<ReturnType<typeof setTimeout> | null>;
  setApi: (api: DockviewReadyEvent["api"] | null) => void;
  layoutRootRef: React.MutableRefObject<HTMLDivElement | null>;
};

type ReadyDockviewSetup = {
  api: DockviewReadyEvent["api"];
  appStore: ReturnType<typeof useAppStoreApi>;
  layout: ReadyDockviewLayoutSetup;
  refs: ReadyDockviewRefs;
};

/**
 * One-time dockview-ready setup: seeds the store's user default layout,
 * registers the layout root for size measurement, restores the env's saved
 * layout (or builds the default one), and installs the group-tracking,
 * session-tab sync, chat-panel safety net, layout persistence, portal
 * cleanup, container resize, and sash-drag-cap disposers — all recorded on
 * `refs.readyDisposersRef`.
 */
export function setupReadyDockview({ api, appStore, layout, refs }: ReadyDockviewSetup): void {
  // Dockview can become ready before the parent passive effect synchronizes
  // settings. Seed the store before exposing the API or building a cold layout.
  useDockviewStore
    .getState()
    .setUserDefaultLayout(layout.userDefaultLayout, layout.userDefaultLayoutProfile);
  refs.setApi(api);
  const layoutRoot = refs.layoutRootRef.current;
  if (layoutRoot) {
    registerDockviewRoot(api, layoutRoot);
    refs.readyDisposersRef.current.push(() => unregisterDockviewRoot(api));
  }

  const currentEnvId = refs.envIdRef.current;
  useDockviewStore.setState({ currentLayoutEnvId: currentEnvId, isRestoringLayout: false });
  const restored =
    !layout.initialLayout &&
    restoreEnvLayout(api, currentEnvId, appStore, DESKTOP_VALID_COMPONENTS);
  const hiddenRightPane =
    restored && currentEnvId ? readHiddenRightPane(getEnvLayout(currentEnvId)) : null;
  useDockviewStore.setState({ hiddenRightPane });
  if (!restored) {
    layout.buildDefaultLayout(
      api,
      layout.initialLayout ?? (layout.compact ? "compact" : undefined),
    );
  } else {
    const restoredLayout = fromDockviewApi(api);
    const preMaximizeLayout = useDockviewStore.getState().preMaximizeLayout;
    const paneState = getRightPaneToggleState(preMaximizeLayout ?? restoredLayout, hiddenRightPane);
    useDockviewStore.setState({
      activeLayoutProfile: resolveRestoredLayoutProfile(api, currentEnvId),
      rightPanelsVisible: hasRightColumn(preMaximizeLayout ?? restoredLayout),
      rightPaneVisible: paneState.visible,
      rightPaneAvailable: paneState.available,
    });
  }

  refs.readyDisposersRef.current.push(setupGroupTracking(api));
  const sessionTabSyncDisposable = setupSessionTabSync(api, appStore);
  refs.readyDisposersRef.current.push(() => sessionTabSyncDisposable.dispose());
  const chatPanelSafetyNetDisposable = setupChatPanelSafetyNet(api, appStore);
  refs.readyDisposersRef.current.push(() => chatPanelSafetyNetDisposable.dispose());
  refs.readyDisposersRef.current.push(setupLayoutPersistence(api, refs.saveTimerRef));
  setupPortalCleanup(api, appStore);
  refs.readyDisposersRef.current.push(setupContainerResizeSync(api));
  refs.readyDisposersRef.current.push(setupSashDragCapToggle(api));
}

type DockviewMainAreaProps = {
  effectiveSessionId: string | null;
  hasDevScript: boolean;
  onReady: (event: DockviewReadyEvent) => void;
};

/** Renders the dockview surface itself: the preview controller above the
 * `DockviewReact` grid wired with the desktop component/tab maps, header
 * actions, watermark, and default tab; forwards the ready event via `onReady`. */
function DockviewMainArea({ effectiveSessionId, hasDevScript, onReady }: DockviewMainAreaProps) {
  return (
    <div className="min-h-0 min-w-0 overflow-hidden flex flex-col">
      <PreviewController sessionId={effectiveSessionId} hasDevScript={hasDevScript} />
      <DockviewReact
        theme={themeKandev}
        components={components}
        tabComponents={tabComponents}
        defaultTabComponent={ContextMenuTab}
        leftHeaderActionsComponent={LeftHeaderActions}
        rightHeaderActionsComponent={RightHeaderActions}
        watermarkComponent={DockviewWatermark}
        onReady={onReady}
        defaultRenderer="always"
        className="flex-1 min-h-0"
      />
    </div>
  );
}

function useDockviewSidebarSizeSync(
  api: DockviewReadyEvent["api"] | null,
  layoutRootRef: React.RefObject<HTMLDivElement | null>,
) {
  const appSidebarCollapsed = useAppStore((state) => state.appSidebar.collapsed);
  const appSidebarWidth = useAppStore((state) => state.appSidebar.width);
  useLayoutEffect(() => {
    if (!api) return;
    const dockview = layoutRootRef.current?.querySelector<HTMLElement>(".dv-dockview");
    const container = dockview?.parentElement;
    if (container) syncDockviewContainerSize(api, container);
  }, [api, appSidebarCollapsed, appSidebarWidth]);
}

export const DockviewDesktopLayout = memo(function DockviewDesktopLayout({
  taskId = null,
  workspaceId,
  sessionId,
  repository,
  initialLayout,
  compact = false,
}: DockviewDesktopLayoutProps) {
  const setApi = useDockviewStore((s) => s.setApi);
  const api = useDockviewStore((s) => s.api);
  const buildDefaultLayout = useDockviewStore((s) => s.buildDefaultLayout);
  const layoutRootRef = useRef<HTMLDivElement>(null);
  const saveTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const readyDisposersRef = useRef<Array<() => void>>([]);
  const ownedApiRef = useRef<DockviewReadyEvent["api"] | null>(null);
  const appStore = useAppStoreApi();

  const effectiveSessionId = useOwnedDockviewSessionId(taskId, sessionId);
  const activeTaskId = useAppStore((state) => state.tasks.activeTaskId);
  useEnvironmentSetupPanelAutoOpen(activeTaskId);
  const effectiveEnvId = useAppStore((state) =>
    effectiveSessionId ? (state.environmentIdBySessionId[effectiveSessionId] ?? null) : null,
  );
  const changesFocusKey = effectiveEnvId ?? effectiveSessionId;
  const envIdRef = useRef<string | null>(effectiveEnvId);
  const hasDevScript = Boolean(repository?.dev_script?.trim());

  const { layout: userDefaultLayout, profile: userDefaultLayoutProfile } =
    useSyncUserDefaultLayout();
  useLspFileOpener();
  useEditorKeybinds();
  useCompactDockviewDefault(compact);
  useCloseRevokedPluginPanels(api);

  useEffect(() => {
    envIdRef.current = effectiveEnvId;
  }, [effectiveEnvId]);

  useDockviewSidebarSizeSync(api, layoutRootRef);

  const onReady = useCallback(
    (event: DockviewReadyEvent) => {
      ownedApiRef.current = event.api;
      setupReadyDockview({
        api: event.api,
        appStore,
        layout: {
          buildDefaultLayout,
          compact,
          initialLayout,
          userDefaultLayout,
          userDefaultLayoutProfile,
        },
        refs: { envIdRef, readyDisposersRef, saveTimerRef, setApi, layoutRootRef },
      });
    },
    [
      setApi,
      buildDefaultLayout,
      initialLayout,
      compact,
      userDefaultLayout,
      userDefaultLayoutProfile,
      appStore,
    ],
  );

  // Release session-scoped portals + trigger layout switch on session change.
  // IMPORTANT: this must run BEFORE useAutoSessionTab so the old layout is
  // saved before a new session tab is created — otherwise the new session's
  // panel could leak into the old session's persisted layout.
  useEnvSwitchCleanup(effectiveSessionId, effectiveEnvId, activeTaskId, initialLayout, taskId);

  useAutoSessionTab(effectiveSessionId);
  // Task-scoped auto-open effects must run after the outgoing snapshot. A
  // sidebar switch can select the next task before its route renders, and
  // adding that task's Plan first would persist it into the departing layout.
  usePlanPanelAutoOpen();
  useChangesPanelAutoFocus(changesFocusKey);

  useSyncReviewPanel();
  useSyncTodoPanel();
  useSyncAgentsPanel();
  useDockviewUnmountCleanup(saveTimerRef, readyDisposersRef, ownedApiRef);

  // Visual masking: hide the dockview container during slow-path layout
  // switches (full fromJSON rebuild) to prevent the old layout from flashing.
  const isRestoringLayout = useDockviewStore((s) => s.isRestoringLayout);

  return (
    <div
      ref={layoutRootRef}
      data-testid="dockview-task-layout"
      className="flex-1 min-h-0 grid grid-rows-[1fr_auto]"
      aria-busy={isRestoringLayout}
      style={{
        opacity: isRestoringLayout ? 0 : 1,
        pointerEvents: isRestoringLayout ? "none" : undefined,
        transition: isRestoringLayout ? "none" : "opacity 60ms ease-out",
      }}
    >
      <DockviewMainArea
        effectiveSessionId={effectiveSessionId}
        hasDevScript={hasDevScript}
        onReady={onReady}
      />
      <BottomTerminalPanel />
      <PanelPortalHost
        renderPanel={(panelId, component, params) =>
          renderPanel(panelId, component, params, workspaceId)
        }
      />
      <TaskReviewDialogMount taskId={activeTaskId} sessionId={effectiveSessionId} />
    </div>
  );
});
