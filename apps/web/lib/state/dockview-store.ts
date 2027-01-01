/* eslint-disable max-lines -- zustand god-store; splitting is a separate refactor. */
import { create } from "zustand";
import type { DockviewApi, AddPanelOptions, SerializedDockview } from "dockview-react";
import {
  setEnvLayout,
  getEnvLayout,
  getEnvLayoutProfile,
  setEnvLayoutProfile,
  getEnvMaximizeState,
  setEnvMaximizeState,
  removeEnvMaximizeState,
  clearGlobalSidebarWidth,
  setGlobalSidebarWidth,
  getManualRightWidth,
} from "@/lib/local-storage";
import { getLayoutProfileIdentity, type LayoutProfileIdentity } from "@/lib/layout/layout-profiles";
import {
  getEnvHiddenSessions,
  getLayoutHiddenSessions,
  resolveVisibleSessionId,
} from "@/lib/env-hidden-sessions";
import { setPinnedTarget, clearPinnedTarget } from "./layout-manager";
import { applyLayoutFixups, focusOrAddPanel } from "./dockview-layout-builders";
import {
  SIDEBAR_GROUP,
  CENTER_GROUP,
  RIGHT_TOP_GROUP,
  RIGHT_BOTTOM_GROUP,
  getPresetLayout,
  applyLayout,
  computePinnedMaxPxFor,
  getPinnedWidth,
  getRootSplitview,
  LAYOUT_PINNED_MIN_PX,
  fromDockviewApi,
  isRightColumn as isLayoutRightColumn,
  filterEphemeral,
  mergeCurrentPanelsIntoPreset,
  toSerializedDockview,
  normalizeReusableSessionPanels,
  materializeReusableChatPanel,
  setReusableRightTarget,
  clearReusableRightTarget,
} from "./layout-manager";
import type {
  BuiltInPreset,
  LayoutGroup,
  LayoutGroupIds,
  LayoutNode,
  LayoutOrientation,
  LayoutPanel,
  LayoutState,
} from "./layout-manager";
import type {
  ChangeLayer,
  CommitDetailTarget,
  HistoricalTurnDiffTarget,
} from "@/lib/state/diff-target-types";
import type { ReviewItemSummary } from "@/lib/plugins/types";
import {
  performEnvSwitch,
  replaceStaleSessionPanels,
  type EnvSwitchOptions,
  type SessionListRestoreState,
} from "./dockview-env-switch";
import {
  captureRightPane,
  getRightPaneToggleState,
  readHiddenRightPane,
  restoreRightPane,
  withHiddenRightPaneMetadata,
  type HiddenRightPane,
} from "./dockview-right-pane";
import {
  filterLayoutStateByComponents,
  maximizedGroupIdOf,
  sanitizeSerializedLayout,
  serializedGridGroupIds,
} from "./layout-manager/sanitize-serialized-layout";
import { enforcePinnedTargets } from "./dockview-pinned-enforce";
import {
  injectIntentPanels,
  applyActivePanelOverrides,
  resolveNamedIntent,
} from "./layout-manager";
import { buildFileStateActions } from "./dockview-file-state";
import {
  buildPanelActions,
  type OpenPanelOpts,
  type PreviewType,
  type ReviewPanelOptions,
} from "./dockview-panel-actions";
import { buildExtraPanelActions } from "./dockview-extra-panel-actions";
import { preserveChatScrollDuringLayout } from "./dockview-scroll-preserve";
import { measureDockviewContainer } from "./dockview-measure";
import { panelPortalManager } from "@/lib/layout/panel-portal-manager";
import { createDebugLogger, isDebug } from "@/lib/debug/log";
import {
  snapshotColumnWidths,
  formatWidthsSnapshot,
  formatJsonRootSizes,
} from "./dockview-widths-debug";

import { normalizeRightColumnOwnership } from "./layout-manager/serializer";
import { getReusableRightWidth } from "./layout-manager/pinned-targets";
import { resolveEnvRightWidth } from "./layout-manager/right-width";
const debugSwitch = createDebugLogger("dockview:store-switch");
const debugSave = createDebugLogger("dockview:save");
const debugWidths = createDebugLogger("dockview:widths");

const DEFAULT_LAYOUT_PROFILE: LayoutProfileIdentity = { kind: "built-in", id: "default" };

export type PendingChatScrollRestore = {
  scrollTop: number;
  sessionId: string | null;
  token: number;
};

function profileForCustomLayout(layout: Pick<SavedLayoutConfig, "id">): LayoutProfileIdentity {
  return getLayoutProfileIdentity(layout);
}

function inferLayoutProfileFromApi(api: DockviewApi): LayoutProfileIdentity {
  const changesPanel = api.getPanel("changes");
  const panelIds = changesPanel?.group.panels.map((panel) => panel.id) ?? [];
  if (
    changesPanel?.group.id === RIGHT_TOP_GROUP &&
    panelIds.length === 2 &&
    panelIds.includes("files")
  ) {
    return DEFAULT_LAYOUT_PROFILE;
  }
  return { kind: "custom", id: "restored-layout" };
}

/** Resolve the profile identity for an env restore, with a legacy shape fallback. */
export function resolveRestoredLayoutProfile(
  api: DockviewApi,
  envId: string | null,
): LayoutProfileIdentity {
  return (envId && getEnvLayoutProfile(envId)) || inferLayoutProfileFromApi(api);
}

function resolveEnvSwitchProfile(args: {
  hasFirstAdoptionRouteLayout: boolean;
  savedEnvLayout: object | null;
  savedLayoutProfile: LayoutProfileIdentity | null;
  currentLayoutProfile: LayoutProfileIdentity;
  api: DockviewApi;
}): LayoutProfileIdentity {
  if (args.hasFirstAdoptionRouteLayout) return args.currentLayoutProfile;
  if (args.savedLayoutProfile) return args.savedLayoutProfile;
  if (args.savedEnvLayout) return inferLayoutProfileFromApi(args.api);
  return args.currentLayoutProfile;
}

function resolveDefaultLayoutProfile(
  basePreset: BuiltInPreset | undefined,
  userDefaultLayout: LayoutState | null,
  userDefaultLayoutProfile: LayoutProfileIdentity,
  defaultPreset: BuiltInPreset,
): LayoutProfileIdentity {
  if (basePreset) return { kind: "built-in", id: basePreset };
  if (userDefaultLayout) return userDefaultLayoutProfile;
  return { kind: "built-in", id: defaultPreset };
}

// Re-export types and constants used by other modules
export type { BuiltInPreset } from "./layout-manager";
export {
  LAYOUT_SIDEBAR_RATIO,
  LAYOUT_RIGHT_RATIO,
  computeSidebarMaxPx,
  computeRightMaxPx,
  LAYOUT_PINNED_MIN_PX,
} from "./layout-manager";
export { applyLayoutFixups } from "./dockview-layout-builders";

export type FileEditorState = {
  /** No editor body was loaded; use the host preview admission flow. */
  previewOnly?: boolean;
  /** The file is above the editor read limit; no content was loaded. */
  tooLarge?: { size: number };
  /** Transient buffer lifetime, preserved by edits and never persisted. */
  instanceId?: symbol;
  path: string;
  /**
   * Multi-repo subpath (the repository_name, e.g. "enrichment-commons") this
   * file belongs to; `path` is interpreted relative to it. Undefined for
   * single-repo tasks. Threaded into every workspace file request so the
   * backend resolves the file under the right repository directory instead of
   * the bare task root.
   */
  repo?: string;
  name: string;
  content: string;
  originalContent: string;
  originalHash: string;
  isDirty: boolean;
  isBinary?: boolean;
  resolvedPath?: string;
  hasRemoteUpdate?: boolean;
  remoteContent?: string;
  remoteOriginalHash?: string;
  /** Last changed workspace observation; transient and never persisted. */
  workspaceSnapshot?: { content: string; hash: string };
  /** Last workspace snapshot accepted as baseline; warnings do not replace it. */
  acceptedWorkspaceSnapshot?: { content: string; hash: string };
  renderedPreview?: boolean;
};

/** Direction relative to a reference panel or group. */
export type PanelDirection = "left" | "right" | "above" | "below";

/** A deferred panel operation applied after the next layout build / restore. */
export type DeferredPanelAction = {
  id: string;
  component: string;
  title: string;
  placement: "tab" | PanelDirection;
  referencePanel?: string;
  params?: Record<string, unknown>;
};

/** Saved layout configuration persisted to user settings. */
export type SavedLayoutConfig = {
  id: string;
  name: string;
  isDefault: boolean;
  layout: Record<string, unknown>;
  createdAt: string;
};

export type ApplyCustomLayoutOptions = {
  activeSessionId?: string | null;
  sessionIds?: string[];
  envId?: string | null;
};
export type TranscriptScrollTarget = {
  sessionId: string;
  messageId: string;
  token: number;
  hostPanelId: string;
};

type DockviewStore = {
  api: DockviewApi | null;
  setApi: (api: DockviewApi | null) => void;
  openFiles: Map<string, FileEditorState>;
  setFileState: (path: string, state: FileEditorState) => void;
  updateFileState: (path: string, updates: Partial<FileEditorState>) => void;
  removeFileState: (path: string) => void;
  clearFileStates: () => void;
  buildDefaultLayout: (api: DockviewApi, intentName?: string) => void;
  resetLayout: () => void;
  addChatPanel: () => void;
  addChangesPanel: (groupId?: string) => void;
  addFilesPanel: (groupId?: string) => void;
  addDiffViewerPanel: (path?: string, content?: string, groupId?: string) => void;
  addFileDiffPanel: (
    path: string,
    opts?: OpenPanelOpts & {
      content?: string;
      groupId?: string;
      source?: string;
      repositoryName?: string;
      prKey?: string;
      changeLayer?: ChangeLayer;
    },
  ) => void;
  addCommitDetailPanel: (
    target: CommitDetailTarget | string,
    opts?: OpenPanelOpts & {
      groupId?: string;
      repo?: string;
      fileNavigation?: import("@/lib/state/diff-target-types").CommitFileNavigationRequest;
    },
  ) => void;
  addFileEditorPanel: (path: string, name: string, opts?: OpenPanelOpts) => void;
  promotePreviewToPinned: (type: PreviewType) => void;
  addBrowserPanel: (url?: string, groupId?: string) => void;
  /** Focus the existing preview browser, or open one when there is none. */
  focusOrAddBrowserPanel: (groupId?: string) => void;
  openBrowserPanel: (url: string) => void;
  addVscodePanel: () => void;
  openInternalVscode: (goto_: { file: string; line: number; col: number } | null) => void;
  addPlanPanel: (opts?: { groupId?: string; quiet?: boolean; inCenter?: boolean }) => void;
  /** Open a plugin-contributed task panel (Approach A1). title comes from the plugin's registration. */
  addPluginPanel: (
    pluginId: string,
    panelKey: string,
    title: string,
    opts?: { groupId?: string; quiet?: boolean; inCenter?: boolean },
  ) => void;
  /** Close every currently-open panel contributed by pluginId (disable/uninstall — AC4). */
  closePluginPanels: (pluginId: string) => void;
  addTodosPanel: (opts?: { groupId?: string; quiet?: boolean; inCenter?: boolean }) => void;
  addEnvironmentPanel: (opts?: { groupId?: string; quiet?: boolean; inCenter?: boolean }) => void;
  addEnvironmentSetupPanel: (opts?: {
    groupId?: string;
    quiet?: boolean;
    inCenter?: boolean;
  }) => void;
  addSubscriptionsPanel: (opts?: { groupId?: string; quiet?: boolean; inCenter?: boolean }) => void;
  /** Open (or focus) the Task graph tab beside Chat. */
  addTaskGraphPanel: (opts?: { groupId?: string; quiet?: boolean; inCenter?: boolean }) => void;
  addWorkflowUsagePanel: (opts?: { groupId?: string; quiet?: boolean; inCenter?: boolean }) => void;
  addBackgroundWorkPanel: (opts?: {
    groupId?: string;
    quiet?: boolean;
    inCenter?: boolean;
    sessionId?: string;
    workId?: string;
    title?: string;
    history?: boolean;
  }) => void;
  addSubagentPanel: (opts?: {
    groupId?: string;
    quiet?: boolean;
    inCenter?: boolean;
    sessionId?: string;
    callId?: string;
    title?: string;
  }) => void;
  /** Open (or focus) the workbench's single Agents panel for a session. */
  addAgentsPanel: (opts?: {
    groupId?: string;
    quiet?: boolean;
    inCenter?: boolean;
    sessionId?: string;
  }) => void;
  /** Open a PR detail panel. prKey (owner/repo/pr_number) gives multi-repo tasks one tab per PR. */
  addPRPanel: (prKey?: string, opts?: ReviewPanelOptions) => void;
  /** Open a GitLab merge request detail panel keyed by host/project/iid. */
  addMRPanel: (mrKey: string, opts?: ReviewPanelOptions) => void;
  /** Open a provider-neutral review detail panel. */
  addReviewPanel: (
    review: Pick<
      ReviewItemSummary,
      | "providerId"
      | "reviewKey"
      | "connectionScope"
      | "repositoryId"
      | "changeRequestNumber"
      | "title"
    >,
    opts?: ReviewPanelOptions,
  ) => void;
  addTerminalPanel: (
    terminalId?: string,
    groupId?: string,
    environmentId?: string,
    taskID?: string,
    title?: string,
  ) => void;
  /** Read-only output panel for the repository dev script. */
  addDevServerPanel: (groupId?: string) => void;
  selectedDiff: { path: string; content?: string; historical?: HistoricalTurnDiffTarget } | null;
  setSelectedDiff: (
    diff: { path: string; content?: string; historical?: HistoricalTurnDiffTarget } | null,
  ) => void;
  scrollTarget: TranscriptScrollTarget | null;
  scrollTranscriptToMessage: (sessionId: string, messageId: string, title: string) => boolean;
  clearScrollTarget: (token: number) => void;
  clearScrollTargetForOwner: (sessionId: string, hostPanelId: string) => void;
  activeGroupId: string | null;
  centerGroupId: string;
  rightTopGroupId: string;
  rightBottomGroupId: string;
  sidebarGroupId: string;
  sidebarVisible: boolean;
  rightPanelsVisible: boolean;
  rightPaneVisible: boolean;
  rightPaneAvailable: boolean;
  hiddenRightPane: HiddenRightPane | null;
  /** Identity of the active built-in or saved custom layout profile. */
  activeLayoutProfile: LayoutProfileIdentity;
  toggleRightPanels: () => void;
  setSidebarVisible: (visible: boolean) => void;
  setRightPanelsVisible: (visible: boolean) => void;
  refreshRightPaneState: () => void;
  applyBuiltInPreset: (preset: BuiltInPreset, resetWidths?: boolean) => void;
  defaultPreset: BuiltInPreset;
  setDefaultPreset: (preset: BuiltInPreset) => void;
  applyCustomLayout: (layout: SavedLayoutConfig, opts?: ApplyCustomLayoutOptions) => void;
  captureCurrentLayout: () => Record<string, unknown>;
  isRestoringLayout: boolean;
  /** ID of the task environment whose layout is currently rendered. Layouts are
   *  keyed by env so sessions sharing an env reuse one layout. */
  currentLayoutEnvId: string | null;
  /** Switch the rendered layout to a new task environment. Same-env switches
   *  are a no-op (the layout already belongs to that env). `activeSessionId`
   *  is the session whose chat panel should be present in the new env. */
  switchEnvLayout: (
    oldEnvId: string | null,
    newEnvId: string,
    activeSessionId: string | null,
    currentSessionIds?: string[],
    options?: EnvSwitchOptions,
  ) => void;
  deferredPanelActions: DeferredPanelAction[];
  queuePanelAction: (action: DeferredPanelAction) => void;
  pinnedWidths: Map<string, number>;
  setPinnedWidth: (columnId: string, width: number) => void;
  userDefaultLayout: LayoutState | null;
  userDefaultLayoutProfile: LayoutProfileIdentity;
  setUserDefaultLayout: (layout: LayoutState | null, profile: LayoutProfileIdentity) => void;
  activeFilePath: string | null;
  activeFileRepo: string | null;
  activePanelComponent: string | null;
  pendingChatScrollTop: PendingChatScrollRestore | null;
  completedChatScrollRestore: { sessionId: string | null; token: number } | null;
  setPendingChatScrollTop: (value: PendingChatScrollRestore) => void;
  completePendingChatScrollTop: (token: number, applied: boolean) => void;
  pendingChatInitialPlacement: { sessionId: string; token: number } | null;
  completePendingChatInitialPlacement: (token: number) => void;
  /** Saved layout from before a manual maximize. Null when not maximized. */
  preMaximizeLayout: LayoutState | null;
  /** The group ID that was maximized (used for session restore). */
  maximizedGroupId: string | null;
  maximizeGroup: (groupId: string) => void;
  exitMaximizedLayout: () => void;
  reconcileMaximizeSessionList: (
    activeSessionId: string | null,
    currentSessionIds: string[],
  ) => void;
};

type StoreGet = () => DockviewStore;
type StoreSet = (
  partial: Partial<DockviewStore> | ((s: DockviewStore) => Partial<DockviewStore>),
) => void;

let chatInitialPlacementToken = 0;

function nextChatInitialPlacementToken(): number {
  chatInitialPlacementToken += 1;
  return chatInitialPlacementToken;
}

function createChatInitialPlacement(sessionId: string | null) {
  return sessionId ? { sessionId, token: nextChatInitialPlacementToken() } : null;
}

/**
 * Apply queued deferred panel actions to the dockview API after a layout
 * build/restore. "tab" placements land in the reference panel's group; other
 * placements position the new panel relative to the reference panel
 * (defaulting to the chat panel).
 */
function applyDeferredPanelActions(api: DockviewApi, actions: DeferredPanelAction[]): void {
  for (const action of actions) {
    const ref = action.referencePanel ?? "chat";
    let position: AddPanelOptions["position"];
    if (action.placement === "tab") {
      const groupId = api.getPanel(ref)?.group?.id;
      if (groupId) position = { referenceGroup: groupId };
    } else {
      position = { referencePanel: ref, direction: action.placement };
    }
    focusOrAddPanel(api, {
      id: action.id,
      component: action.component,
      title: action.title,
      position,
      ...(action.params ? { params: action.params } : {}),
    });
  }
}

/**
 * Build the pinnedWidths updates for a width sync, tracking only the VISIBLE
 * default right column.
 *
 * In plan/preview/vscode layouts a side column can inherit merged files or
 * changes panels. The serializer preserves the center/right ownership before
 * this sync runs, so only the canonical right column receives the override.
 *
 * Sidebar is intentionally excluded: its persisted width is a global pref
 * written only by explicit sash drag, and syncing live layout-change widths
 * would overwrite the raw pref with viewport-clamped transient widths.
 * Widths <= 50px are treated as transient/collapsed and skipped.
 */
export function collectPinnedWidthUpdates(
  columns: { id: string }[],
  getSize: (index: number) => number,
  visibility: { rightPanelsVisible: boolean; rootOrientation?: LayoutOrientation },
): Map<string, number> {
  const updates = new Map<string, number>();
  // A vertical root's child extents are heights, never a right width.
  if (visibility.rootOrientation === "VERTICAL") return updates;
  columns.forEach((col, i) => {
    if (col.id !== "right" || !visibility.rightPanelsVisible) return;
    const w = getSize(i);
    if (w > 50) updates.set(col.id, w);
  });
  return updates;
}

/** Read live column widths from dockview's splitview and persist the visible
 *  right width as a pinned override (see `collectPinnedWidthUpdates`). */
function syncPinnedWidthsFromApi(api: DockviewApi, set: StoreSet): void {
  if (api.hasMaximizedGroup()) return;
  const sv = getRootSplitview(api);
  if (!sv || sv.length < 2) return;
  try {
    const state = fromDockviewApi(api);
    if (state.columns.length !== sv.length) return;
    const { rightPanelsVisible, currentLayoutEnvId } = useDockviewStore.getState();
    if (getManualRightWidth(currentLayoutEnvId) === null) return;
    const updates = collectPinnedWidthUpdates(state.columns, (i) => sv.getViewSize(i), {
      rightPanelsVisible,
      rootOrientation: state.rootOrientation,
    });
    if (updates.size > 0) {
      if (isDebug()) {
        const pairs = Array.from(updates.entries())
          .map(([k, v]) => `${k}=${Math.round(v)}`)
          .join(",");
        debugWidths(`store-sync ${pairs} ${formatWidthsSnapshot(snapshotColumnWidths(api))}`);
      }
      set((prev) => {
        const m = new Map(prev.pinnedWidths);
        for (const [k, v] of updates) m.set(k, v);
        return { pinnedWidths: m };
      });
    }
  } catch {
    /* noop */
  }
}

/**
 * Decide which pinned-width overrides to apply when switching to a preset.
 *
 * - `resetWidths` (explicit layout pick from the selector): return each pinned
 *   column's computed DEFAULT width (ratio clamped to its initial cap). These
 *   are passed as explicit overrides — NOT an empty map — so `applyLayout`'s
 *   resize-to-target path is used. An empty map makes it read the
 *   post-`fromJSON` live size instead, which is fragile: dockview can lay
 *   `fromJSON` out at a transient narrower width, and that shrunken size would
 *   be captured as the pinned target and then enforced, leaving the columns
 *   too narrow.
 * - otherwise (programmatic switch, e.g. plan-mode toggle): keep the live right
 *   width, minus overrides for columns absent in the target layout. Sidebar is
 *   always resolved from the global pref/default instead of an in-memory
 *   override.
 */
export function resolvePresetPinnedWidths(
  liveWidths: Map<string, number>,
  columns: LayoutState["columns"],
  totalWidth: number,
  resetWidths: boolean,
): Map<string, number> {
  if (resetWidths) {
    // "Default layout" is the reset gesture: drop any custom global sidebar
    // width (and its runtime target) so getPinnedWidth returns the fresh
    // ratio default for the current screen instead of re-reading the pref.
    clearGlobalSidebarWidth();
    clearPinnedTarget("sidebar");
    const defaults = new Map<string, number>();
    for (const col of columns) {
      if (col.pinned) defaults.set(col.id, getPinnedWidth(col, totalWidth, undefined));
    }
    return defaults;
  }
  const targetColumnIds = new Set(columns.map((c) => c.id));
  const cleaned = new Map(liveWidths);
  for (const key of cleaned.keys()) {
    if (key === "sidebar" || !targetColumnIds.has(key)) cleaned.delete(key);
  }
  return cleaned;
}

/**
 * Resolve pinned widths stored by a reusable/custom layout for the current
 * workbench. Selecting a saved layout is an explicit geometry change, so its
 * own widths take precedence over the task's currently live pinned widths. A
 * complete snapshot is scaled proportionally to the current workbench before
 * runtime caps apply. Incomplete snapshots retain valid absolute pinned widths;
 * invalid/missing pinned widths are omitted so the normal ratio default applies.
 */
export function resolveCustomLayoutPinnedWidths(
  columns: LayoutState["columns"],
  totalWidth: number,
  rootOrientation?: LayoutOrientation,
): Map<string, number> {
  const widths = new Map<string, number>();
  // Pinned widths are a horizontal policy; vertical row extents are heights.
  if (rootOrientation === "VERTICAL") return widths;
  /** True when the column carries a finite, positive saved width. */
  const hasValidWidth = (column: LayoutState["columns"][number]): boolean =>
    typeof column.width === "number" && Number.isFinite(column.width) && column.width > 0;
  const hasCompleteGeometry =
    columns.length > 0 && columns.every((column) => hasValidWidth(column));
  const savedTotal = hasCompleteGeometry
    ? columns.reduce((total, column) => total + (column.width ?? 0), 0)
    : 0;

  /**
   * Resolve a column's saved width to a pixel width: scaled proportionally to
   * the current workbench when every column has a valid saved width, otherwise
   * used as-is, then clamped to the column's min/max bounds.
   */
  const resolveColumn = (column: LayoutState["columns"][number], sidebarWidth = 0): number => {
    const savedWidth = column.width;
    if (typeof savedWidth !== "number") return 0;
    const requestedWidth = hasCompleteGeometry
      ? Math.round((savedWidth / savedTotal) * totalWidth)
      : savedWidth;
    const min = column.minWidth ?? LAYOUT_PINNED_MIN_PX;
    const max =
      column.maxWidth ?? computePinnedMaxPxFor(column.id, totalWidth, sidebarWidth || undefined);
    return Math.max(min, Math.min(requestedWidth, max));
  };

  const sidebar = columns.find(
    (column) => column.id === "sidebar" && column.pinned && hasValidWidth(column),
  );
  const sidebarWidth = sidebar ? resolveColumn(sidebar) : 0;
  if (sidebarWidth > 0) widths.set("sidebar", sidebarWidth);

  for (const column of columns) {
    if (column.id === "sidebar" || !column.pinned || !hasValidWidth(column)) continue;
    widths.set(column.id, resolveColumn(column, sidebarWidth));
  }
  return widths;
}

/** Capture the live right pixel width into pinnedWidths before a layout rebuild. */
function captureLiveWidths(api: DockviewApi, set: StoreSet): Map<string, number> {
  if (api.hasMaximizedGroup()) {
    api.exitMaximizedGroup();
  }
  syncPinnedWidthsFromApi(api, set);
  return useDockviewStore.getState().pinnedWidths;
}

/** Revealing retained panes resolves owned source geometry at the current container, not old pixels. */
function resolveRestoredPinnedWidths(
  state: LayoutState,
  totalWidth: number,
  widths: Map<string, number>,
  envId: string | null,
): Map<string, number> {
  if (state.rootOrientation === "VERTICAL" || getReusableRightWidth(envId, totalWidth) === null)
    return widths;
  const sidebar = state.columns.find((column) => column.id === "sidebar" && column.pinned);
  const sidebarWidth = sidebar ? getPinnedWidth(sidebar, totalWidth, widths.get("sidebar")) : 0;
  return new Map(widths).set(
    "right",
    resolveEnvRightWidth(totalWidth, sidebarWidth, getManualRightWidth(envId), envId),
  );
}

/**
 * Snap pinned columns to their targets using the current store state.
 *
 * Called inside every programmatic layout path's post-`api.layout` rAF
 * before flipping `isRestoringLayout` false - dockview's proportional
 * rebalance can grow pinned columns up to their loose `setConstraints` max,
 * and the reactive enforcement (wired via `onDidLayoutChange`) is gated by
 * `isRestoringLayout`, so without this synchronous call the correction
 * would only land on the next user-triggered layout-change event,
 * producing a visible jerk once env prep settles.
 */
function enforceFromStore(api: DockviewApi, get: StoreGet): void {
  const s = get();
  enforcePinnedTargets(api, {
    sidebarVisible: s.sidebarVisible,
    rightPanelsVisible: s.rightPanelsVisible,
    maximized: s.preMaximizeLayout !== null,
    envId: s.currentLayoutEnvId,
    hiddenRightPane: s.hiddenRightPane,
  });
}

const layoutVersions = new WeakMap<DockviewApi, number>();

/** A delayed layout action/completion cannot borrow a replacement grid's owner. */
export function captureLayoutApplication(): () => boolean {
  const { api, currentLayoutEnvId } = useDockviewStore.getState();
  const version = api ? layoutVersions.get(api) : undefined;
  return () => {
    const current = useDockviewStore.getState();
    return (
      !!api &&
      current.api === api &&
      current.currentLayoutEnvId === currentLayoutEnvId &&
      layoutVersions.get(api) === version
    );
  };
}

/**
 * Apply a layout state to the dockview API and persist the resulting group
 * IDs to the store. Uses the caller-provided `preMeasured` container size when
 * supplied, otherwise measures the dockview container itself.
 */
function applyLayoutAndSet(
  api: DockviewApi,
  state: LayoutState,
  pinnedWidths: Map<string, number>,
  set: StoreSet,
  preMeasured?: { width: number; height: number },
): LayoutGroupIds {
  layoutVersions.set(api, (layoutVersions.get(api) ?? 0) + 1);
  // Pass measured container dims so fromJSON's grid.width matches the live
  // container — avoids the proportional rescale that would otherwise grow
  // pinned columns past their legacy initial caps on the next api.layout.
  //
  // Callers can pre-measure and pass `preMeasured` to avoid re-measuring inside
  // the middle of a layout transition. The visibility toggles below take that
  // path because `set({ sidebarVisible: ... })` runs before this call and can
  // trigger React to repaint the host shell, momentarily shrinking the
  // dockview parent's `clientWidth` — re-measuring then would read the
  // transient narrow width and clamp pinned columns to it (the
  // `pane-resize-sidebar.spec.ts:41` flake mode: cap=301 from a 601px stale
  // measurement clamps the 430px sidebar override down to 301).
  const measured = preMeasured ?? measureDockviewContainer(api);
  const previousLayout = typeof api.toJSON === "function" ? api.toJSON() : undefined;
  try {
    const ids = applyLayout(api, state, pinnedWidths, measured.width, measured.height);
    set(ids);
    return ids;
  } catch (error) {
    // Dockview can clear its grid before reporting a deserialization error. Roll back once so
    // every programmatic layout transition either commits completely or leaves the live grid intact.
    try {
      if (previousLayout) {
        api.fromJSON(previousLayout);
      }
    } catch {
      // A failed rollback cannot be repaired by retrying without risking another partial mutation.
    }
    throw error;
  }
}

function restoreSerializedDockview(api: DockviewApi, next: SerializedDockview): void {
  const previous = api.toJSON();
  try {
    api.fromJSON(next);
  } catch (error) {
    try {
      api.fromJSON(previous);
    } catch {
      // A failed rollback cannot be repaired by retrying without risking another partial mutation.
    }
    throw error;
  }
}

/** True when the column belongs to the right-side workbench surface. */
export const isRightColumn = isLayoutRightColumn;

export function hasRightColumn(state: LayoutState): boolean {
  return state.columns.some(isRightColumn);
}

function visibilityForLayout(
  layout: LayoutState,
  hiddenRightPane: HiddenRightPane | null,
): Pick<DockviewStore, "rightPanelsVisible" | "rightPaneVisible" | "rightPaneAvailable"> {
  if (!Array.isArray(layout.columns)) {
    return {
      rightPanelsVisible: false,
      rightPaneVisible: false,
      rightPaneAvailable: false,
    };
  }
  const paneState = getRightPaneToggleState(layout, hiddenRightPane);
  return {
    rightPanelsVisible: hasRightColumn(layout),
    rightPaneVisible: paneState.visible,
    rightPaneAvailable: paneState.available,
  };
}

/** Build the store's visibility actions for the contextual right pane. */
function buildVisibilityActions(set: StoreSet, get: StoreGet) {
  return {
    toggleRightPanels: () => {
      const { api, hiddenRightPane, preMaximizeLayout } = get();
      if (!api || preMaximizeLayout) return;
      const targetEnvId = get().currentLayoutEnvId;
      const liveWidths = captureLiveWidths(api, set);
      preserveChatScrollDuringLayout();
      const { width: safeWidth, height: safeHeight } = measureDockviewContainer(api);
      const current = fromDockviewApi(api);
      let nextLayout: LayoutState;
      let nextHiddenRightPane: HiddenRightPane | null;
      if (hiddenRightPane) {
        const restored = restoreRightPane(current, hiddenRightPane, {
          totalWidth: safeWidth,
          pinnedWidths: liveWidths,
        });
        if (!restored) {
          set({ hiddenRightPane: null, ...visibilityForLayout(current, null) });
          return;
        }
        nextLayout = restored;
        nextHiddenRightPane = null;
      } else {
        const captured = captureRightPane(current);
        if (!captured) {
          set({ hiddenRightPane: null, ...visibilityForLayout(current, null) });
          return;
        }
        nextLayout = captured.layout;
        nextHiddenRightPane = captured.hiddenRightPane;
      }

      set({
        isRestoringLayout: true,
        hiddenRightPane: nextHiddenRightPane,
        ...visibilityForLayout(nextLayout, nextHiddenRightPane),
      });

      try {
        const restoredWidths = resolveRestoredPinnedWidths(
          nextLayout,
          safeWidth,
          liveWidths,
          targetEnvId,
        );
        applyLayoutAndSet(api, nextLayout, restoredWidths, set);
      } catch {
        set({
          isRestoringLayout: false,
          hiddenRightPane,
          ...visibilityForLayout(current, hiddenRightPane),
        });
        return;
      }

      requestAnimationFrame(() => {
        api.layout(safeWidth, safeHeight);
        enforceFromStore(api, get);
        syncPinnedWidthsFromApi(api, set);
        set({ isRestoringLayout: false });
        const { currentLayoutEnvId, preMaximizeLayout } = get();
        if (currentLayoutEnvId === targetEnvId) {
          persistEnvLayoutNow(api, targetEnvId, preMaximizeLayout);
        }
      });
    },

    setSidebarVisible: (_visible: boolean) => {
      /* moved to UI slice: setAppSidebarCollapsed */
    },
    setRightPanelsVisible: (visible: boolean) => {
      const { rightPaneVisible } = get();
      if (rightPaneVisible === visible) return;
      get().toggleRightPanels();
    },
    refreshRightPaneState: () => {
      const { api, hiddenRightPane } = get();
      if (!api) return;
      const current = fromDockviewApi(api);
      const paneState = getRightPaneToggleState(current, hiddenRightPane);
      const nextHidden = hiddenRightPane && !paneState.hidden ? null : hiddenRightPane;
      set({ hiddenRightPane: nextHidden, ...visibilityForLayout(current, nextHidden) });
    },
  };
}

/**
 * Build the store's preset/custom-layout actions. `applyBuiltInPreset`
 * switches to a built-in preset (merging current panels, optionally resetting
 * widths), `applyCustomLayout` restores a saved custom layout, and
 * `captureCurrentLayout` snapshots the current layout for reuse.
 */
function buildPresetActions(set: StoreSet, get: StoreGet) {
  return {
    applyBuiltInPreset: (preset: BuiltInPreset, resetWidths = false) => {
      const { api } = get();
      if (!api) return;
      const liveWidths = captureLiveWidths(api, set);
      clearReusableRightTarget();
      preserveChatScrollDuringLayout();
      // Capture before layout change; api.width can become stale in rAF.
      const { width: safeWidth, height: safeHeight } = measureDockviewContainer(api);
      set({
        isRestoringLayout: true,
        hiddenRightPane: null,
        activeLayoutProfile: { kind: "built-in", id: preset },
      });
      const presetState = getPresetLayout(preset);
      const state = mergeCurrentPanelsIntoPreset(api, presetState);
      // resetWidths (explicit pick from the layout selector) → preset defaults;
      // otherwise carry live widths minus columns absent in the target layout.
      const cleanedWidths = resolvePresetPinnedWidths(
        liveWidths,
        state.columns,
        safeWidth,
        resetWidths,
      );
      const ids = applyLayoutAndSet(api, state, cleanedWidths, set, {
        width: safeWidth,
        height: safeHeight,
      });
      if (isDebug()) {
        const applied =
          [...cleanedWidths].map(([k, v]) => `${k}:${Math.round(v)}`).join(",") || "-";
        debugWidths(
          `preset-apply preset=${preset} reset=${resetWidths} safeW=${safeWidth} ` +
            `applied=${applied} postApply=${formatWidthsSnapshot(snapshotColumnWidths(api))}`,
        );
      }
      set({
        ...ids,
        sidebarVisible: !!api.getPanel("sidebar"),
        ...visibilityForLayout(state, null),
        pinnedWidths: cleanedWidths,
      });
      const targetEnvId = get().currentLayoutEnvId;
      requestAnimationFrame(() => {
        api.layout(safeWidth, safeHeight);
        if (isDebug()) {
          debugWidths(
            `preset-post-layout preset=${preset} ${formatWidthsSnapshot(snapshotColumnWidths(api))}`,
          );
        }
        enforceFromStore(api, get);
        syncPinnedWidthsFromApi(api, set);
        set({ isRestoringLayout: false });
        const { currentLayoutEnvId, preMaximizeLayout } = get();
        if (currentLayoutEnvId === targetEnvId) {
          persistEnvLayoutNow(api, targetEnvId, preMaximizeLayout);
        }
      });
    },
    applyCustomLayout: (layout: SavedLayoutConfig, opts?: ApplyCustomLayoutOptions) =>
      performApplyCustomLayout(set, get, layout, opts),
    captureCurrentLayout: () => captureReusableLayout(get),
  };
}

function performApplyCustomLayout(
  set: StoreSet,
  get: StoreGet,
  layout: SavedLayoutConfig,
  opts?: ApplyCustomLayoutOptions,
): void {
  const { api } = get();
  if (!api) return;
  const raw = layout.layout as unknown as LayoutState;
  const serialized = raw?.columns
    ? null
    : (sanitizeSerializedLayout(layout.layout) as SerializedDockview | null);
  if (!raw?.columns && !serialized) return;
  const previous = get();
  const previousVersion = layoutVersions.get(api);
  captureLiveWidths(api, set);
  preserveChatScrollDuringLayout();
  const { width: safeWidth, height: safeHeight } = measureDockviewContainer(api);
  set({
    isRestoringLayout: true,
    hiddenRightPane: null,
    activeLayoutProfile: profileForCustomLayout(layout),
  });
  let result: ReturnType<typeof restoreCustomLayout> | undefined;
  try {
    result = restoreCustomLayout({ api, layout, opts, serialized, safeWidth, safeHeight, set });
  } finally {
    if (!result || result.restoreFailed) {
      if (previousVersion === undefined) layoutVersions.delete(api);
      else layoutVersions.set(api, previousVersion);
      set({
        isRestoringLayout: previous.isRestoringLayout,
        hiddenRightPane: previous.hiddenRightPane,
        activeLayoutProfile: previous.activeLayoutProfile,
        pinnedWidths: previous.pinnedWidths,
      });
    }
  }
  if (result.restoreFailed) return;
  const { appliedState } = result;
  set({ preMaximizeLayout: null, maximizedGroupId: null });
  if (get().currentLayoutEnvId) removeEnvMaximizeState(get().currentLayoutEnvId!);
  syncReusableRightTarget(
    get().currentLayoutEnvId,
    appliedState?.columns ? appliedState : null,
    get().pinnedWidths,
  );
  const hasSidebar = !!api.getPanel("sidebar");
  const restoredLayout = fromDockviewApi(api);
  const effectiveLayout = restoredLayout.columns.length > 0 ? restoredLayout : appliedState;
  set({
    sidebarVisible: hasSidebar,
    ...visibilityForLayout(effectiveLayout, null),
  });
  const targetEnvId = get().currentLayoutEnvId;
  const version = layoutVersions.get(api);
  requestAnimationFrame(() => {
    const current = get();
    if (
      current.api !== api ||
      current.currentLayoutEnvId !== targetEnvId ||
      layoutVersions.get(api) !== version
    )
      return;
    api.layout(safeWidth, safeHeight);
    enforceFromStore(api, get);
    syncPinnedWidthsFromApi(api, set);
    set({ isRestoringLayout: false });
    const { currentLayoutEnvId, preMaximizeLayout } = get();
    if (currentLayoutEnvId === targetEnvId) {
      persistEnvLayoutNow(api, targetEnvId, preMaximizeLayout);
    }
  });
}

type RestoreCustomLayoutParams = {
  api: DockviewApi;
  layout: SavedLayoutConfig;
  opts: ApplyCustomLayoutOptions | undefined;
  safeWidth: number;
  serialized: SerializedDockview | null;
  safeHeight: number;
  set: StoreSet;
};

function visibleCustomLayoutSessions(opts: ApplyCustomLayoutOptions | undefined): {
  activeSessionId: string | null;
  sessionIds: string[];
} {
  const hiddenSessionIds = new Set(opts?.envId ? getEnvHiddenSessions(opts.envId) : []);
  const activeSessionId = opts?.activeSessionId ?? null;
  return {
    activeSessionId: resolveVisibleSessionId(
      activeSessionId,
      opts?.sessionIds ?? [],
      hiddenSessionIds,
    ),
    sessionIds: (opts?.sessionIds ?? []).filter((sessionId) => !hiddenSessionIds.has(sessionId)),
  };
}

/**
 * Restore a saved custom layout onto the dockview API. New-format layouts
 * (with columns) are normalized (reusable session panels, chat materialization)
 * and applied with resolved pinned widths; legacy serialized blobs are
 * restored via `api.fromJSON`. Both shapes report failure to the same rollback boundary.
 */
function restoreCustomLayout({
  api,
  layout,
  opts,
  serialized,
  safeWidth,
  safeHeight,
  set,
}: RestoreCustomLayoutParams): { appliedState: LayoutState; restoreFailed: boolean } {
  const state = layout.layout as unknown as LayoutState;
  try {
    if (state?.columns) {
      // Normalize first so both old saved layouts with session-specific panels
      // and newer reusable layouts with chat placeholders apply through one path.
      // Panels whose component is no longer renderable are dropped here as well
      // as during profile validation, because this explicit apply path does not
      // go through the settings normalizer.
      const visibleSessions = visibleCustomLayoutSessions(opts);
      const materializedState = materializeReusableChatPanel(
        normalizeReusableSessionPanels(filterLayoutStateByComponents(state)),
        visibleSessions.activeSessionId,
        visibleSessions.sessionIds,
      );
      const columns = normalizeRightColumnOwnership(materializedState.columns);
      const activeState =
        columns === materializedState.columns
          ? materializedState
          : { ...materializedState, columns };
      const savedWidths = resolveCustomLayoutPinnedWidths(
        activeState.columns,
        safeWidth,
        activeState.rootOrientation,
      );
      const ids = applyLayoutAndSet(api, activeState, savedWidths, set, {
        width: safeWidth,
        height: safeHeight,
      });
      set({ ...ids, pinnedWidths: savedWidths });
      return { appliedState: activeState, restoreFailed: false };
    }

    if (!serialized) return { appliedState: state, restoreFailed: true };
    restoreCustomSerializedLayout(api, serialized, opts, set);
    return { appliedState: state, restoreFailed: false };
  } catch (e) {
    // i18n-exempt: Internal layout restoration diagnostic.
    console.warn("applyCustomLayout: restore failed:", e);
    return { appliedState: state, restoreFailed: true };
  }
}

function restoreCustomSerializedLayout(
  api: DockviewApi,
  serialized: SerializedDockview,
  opts: ApplyCustomLayoutOptions | undefined,
  set: StoreSet,
) {
  const previous = api.toJSON();
  layoutVersions.set(api, (layoutVersions.get(api) ?? 0) + 1);
  try {
    api.fromJSON(serialized);
    const visible = visibleCustomLayoutSessions(opts);
    replaceStaleSessionPanels(
      api,
      visible.activeSessionId,
      visible.sessionIds,
      undefined,
      opts?.envId ?? null,
    );
    set(applyLayoutFixups(api));
  } catch (error) {
    try {
      api.fromJSON(previous);
    } catch (rollbackError) {
      console.warn(rollbackError);
    }
    throw error;
  }
}

/**
 * Capture the current layout as a reusable snapshot: ephemeral panels are
 * filtered out and session panels are normalized to reusable placeholders.
 */
function captureReusableLayout(get: StoreGet): Record<string, unknown> {
  const { api } = get();
  if (!api) return {};
  const state = fromDockviewApi(api);
  const filtered = filterEphemeral(state);
  return normalizeReusableSessionPanels(filtered) as unknown as Record<string, unknown>;
}

// Preserve the active session's slot when the saved group contains a stale session panel.
function replaceStaleSessionPanelWithActive(
  layout: LayoutState,
  activeSessionId: string,
  validSessionIds: ReadonlySet<string>,
): LayoutState {
  const activePanelId = `session:${activeSessionId}`;
  const findPanel = (predicate: (panel: LayoutPanel) => boolean): LayoutPanel | null => {
    const findInGroup = (group: LayoutGroup): LayoutPanel | null =>
      group.panels.find(predicate) ?? null;
    const findInNode = (node: LayoutNode): LayoutPanel | null => {
      if (node.type === "leaf") return findInGroup(node.group);
      for (const child of node.children) {
        const panel = findInNode(child);
        if (panel) return panel;
      }
      return null;
    };

    for (const column of layout.columns) {
      if (column.tree) {
        const panel = findInNode(column.tree);
        if (panel) return panel;
        continue;
      }
      for (const group of column.groups) {
        const panel = findInGroup(group);
        if (panel) return panel;
      }
    }
    return null;
  };

  if (findPanel((panel) => panel.id === activePanelId && panel.component === "chat")) {
    return layout;
  }
  const stalePanel = findPanel(
    (panel) =>
      panel.component === "chat" &&
      panel.id.startsWith("session:") &&
      !validSessionIds.has(panel.id.slice("session:".length)),
  );
  if (!stalePanel) return layout;

  const replaceGroup = (group: LayoutGroup): LayoutGroup => ({
    ...group,
    panels: group.panels.map((panel) =>
      panel === stalePanel
        ? {
            ...panel,
            id: activePanelId,
            params: { ...panel.params, sessionId: activeSessionId },
          }
        : panel,
    ),
    ...(group.activePanel === stalePanel.id ? { activePanel: activePanelId } : {}),
  });
  const replaceNode = (node: LayoutNode): LayoutNode =>
    node.type === "leaf"
      ? { ...node, group: replaceGroup(node.group) }
      : { ...node, children: node.children.map(replaceNode) };

  return {
    ...layout,
    columns: layout.columns.map((column) =>
      column.tree
        ? { ...column, tree: replaceNode(column.tree) }
        : { ...column, groups: column.groups.map(replaceGroup) },
    ),
  };
}

function collectSessionIdsFromLayout(layout: LayoutState): Set<string> {
  const sessionIds = new Set<string>();
  const collectGroup = (group: LayoutGroup) => {
    for (const panel of group.panels) {
      if (panel.id.startsWith("session:")) {
        sessionIds.add(panel.id.slice("session:".length));
      }
    }
  };
  const collectNode = (node: LayoutNode) => {
    if (node.type === "leaf") {
      collectGroup(node.group);
      return;
    }
    node.children.forEach(collectNode);
  };
  for (const column of layout.columns) {
    column.groups.forEach(collectGroup);
    if (column.tree) collectNode(column.tree);
  }
  return sessionIds;
}

export function filterPreMaximizeLayout(
  savedLayout: LayoutState,
  activeSessionId: string | null,
  currentSessionIds: string[] | null,
  sessionListRestoreState?: SessionListRestoreState,
): LayoutState {
  const sessionListLoaded = sessionListRestoreState?.loaded ?? currentSessionIds !== null;
  const validSessionIds = sessionListLoaded
    ? new Set(currentSessionIds ?? [])
    : collectSessionIdsFromLayout(savedLayout);
  for (const foreignSessionId of sessionListRestoreState?.knownForeignSessionIds ?? []) {
    if (foreignSessionId !== activeSessionId) validSessionIds.delete(foreignSessionId);
  }
  if (activeSessionId) validSessionIds.add(activeSessionId);
  const layout =
    activeSessionId === null
      ? savedLayout
      : replaceStaleSessionPanelWithActive(savedLayout, activeSessionId, validSessionIds);
  return filterLayoutStateByComponents(layout, undefined, validSessionIds);
}

function restorePreMaximizeFallback({
  api,
  envId,
  set,
  savedLayout,
  activeSessionId,
  currentSessionIds,
  sessionListRestoreState,
}: {
  api: DockviewApi;
  envId: string;
  set: StoreSet;
  savedLayout: LayoutState;
  activeSessionId: string | null;
  currentSessionIds: string[];
  sessionListRestoreState?: SessionListRestoreState;
}): void {
  const preMaximizeLayout = filterPreMaximizeLayout(
    savedLayout,
    activeSessionId,
    sessionListRestoreState?.loaded === false ? null : currentSessionIds,
    sessionListRestoreState,
  );
  const { width, height } = measureDockviewContainer(api);
  const manualRightWidth = getManualRightWidth(envId);
  const pinnedWidths =
    manualRightWidth === null ? new Map() : new Map([["right", manualRightWidth]]);
  const serialized = toSerializedDockview(preMaximizeLayout, width, height, pinnedWidths);
  restoreSerializedDockview(api, serialized);
  replaceStaleSessionPanels(
    api,
    activeSessionId,
    currentSessionIds,
    sessionListRestoreState,
    envId,
  );
  api.layout(width, height);
  const ids = applyLayoutFixups(api, undefined, manualRightWidth);
  const hiddenRightPane = readHiddenRightPane(getEnvLayout(envId));
  set({
    ...ids,
    preMaximizeLayout: null,
    maximizedGroupId: null,
    ...visibilityForLayout(preMaximizeLayout, hiddenRightPane),
  });
  try {
    if (setEnvLayout(envId, withHiddenRightPaneMetadata(api.toJSON(), hiddenRightPane))) {
      removeEnvMaximizeState(envId);
    }
  } catch {
    // Keep the maximize snapshot until its replacement layout is durable.
  }
  const isCurrent = captureLayoutApplication();
  requestAnimationFrame(() => {
    if (isCurrent()) set({ isRestoringLayout: false });
  });
}

/** Restore a saved maximize state from sessionStorage onto the dockview API. */
type MaximizeRestoreOptions = {
  currentSessionIds?: string[];
  sessionListRestoreState?: SessionListRestoreState;
};

function restoreMaximizeFromStorage(
  api: DockviewApi,
  envId: string,
  set: StoreSet,
  activeSessionId: string | null,
  options: MaximizeRestoreOptions = {},
): boolean {
  const currentSessionIds = options.currentSessionIds ?? [];
  const sessionListRestoreState = options.sessionListRestoreState;
  const saved = getEnvMaximizeState(envId);
  if (!saved) return false;
  try {
    const rawMaximized = saved.maximizedDockviewJson;
    const sanitizeOptions = sessionListRestoreState?.knownForeignSessionIds.size
      ? { excludeSessionIds: sessionListRestoreState.knownForeignSessionIds }
      : {};
    const sanitizedMaximized = sanitizeSerializedLayout(rawMaximized, undefined, sanitizeOptions);
    const maximizedGroupId = maximizedGroupIdOf(rawMaximized);
    if (
      !sanitizedMaximized ||
      (maximizedGroupId &&
        !serializedGridGroupIds(sanitizedMaximized.grid?.root).has(maximizedGroupId))
    ) {
      restorePreMaximizeFallback({
        api,
        envId,
        set,
        savedLayout: saved.preMaximizeLayout as unknown as LayoutState,
        activeSessionId,
        currentSessionIds,
        sessionListRestoreState,
      });
      return true;
    }
    restoreSerializedDockview(api, sanitizedMaximized as SerializedDockview);
    replaceStaleSessionPanels(
      api,
      activeSessionId,
      currentSessionIds,
      sessionListRestoreState,
      envId,
    );
    // After fromJSON, `api.width/height` reflect the JSON's recorded grid
    // dims, which may not match the live container. Always lay out against
    // the measured DOM size so a stale value can't pin the dockview at the
    // wrong width on subsequent restores.
    const { width, height } = measureDockviewContainer(api);
    api.layout(width, height);
    const ids = applyLayoutFixups(
      api,
      undefined,
      getManualRightWidth(envId),
      undefined,
      maximizedGroupId,
    );
    const preMax = filterPreMaximizeLayout(
      saved.preMaximizeLayout as unknown as LayoutState,
      activeSessionId,
      sessionListRestoreState?.loaded === false ? null : currentSessionIds,
      sessionListRestoreState,
    );
    // The verified overlay retains its logical group identity across restoration.
    set({
      ...ids,
      preMaximizeLayout: preMax,
      maximizedGroupId: maximizedGroupId ?? ids.centerGroupId,
      ...visibilityForLayout(preMax, readHiddenRightPane(getEnvLayout(envId))),
    });
  } catch {
    // Drop the bad blob so the next switch/reload doesn't keep reattempting
    // the same failing fromJSON before falling back. Self-healing.
    removeEnvMaximizeState(envId);
    return false;
  }
  const isCurrent = captureLayoutApplication();
  requestAnimationFrame(() => {
    if (isCurrent()) set({ isRestoringLayout: false });
  });
  return true;
}

function restoreIncomingMaximize(args: {
  api: DockviewApi;
  envId: string;
  set: StoreSet;
  activeSessionId: string | null;
  currentSessionIds: string[];
  sessionListRestoreState?: SessionListRestoreState;
  hasFirstAdoptionRouteLayout: boolean;
  savedLayoutProfile: LayoutProfileIdentity | null;
}): boolean {
  if (args.hasFirstAdoptionRouteLayout) return false;
  if (
    !restoreMaximizeFromStorage(args.api, args.envId, args.set, args.activeSessionId, {
      currentSessionIds: args.currentSessionIds,
      sessionListRestoreState: args.sessionListRestoreState,
    })
  ) {
    return false;
  }
  args.set({
    activeLayoutProfile: args.savedLayoutProfile ?? inferLayoutProfileFromApi(args.api),
  });
  return true;
}

// Persist settled layout to env storage; auto-save in setupLayoutPersistence is gated by isRestoringLayout, so preset/custom actions must call this after the flag clears.
/**
 * Persist the settled layout to the env's storage slot. No-op when maximized
 * (the maximize overlay is saved separately) or when envId is null; called
 * after preset/custom actions clear `isRestoringLayout`, since the auto-save
 * in setupLayoutPersistence is gated during restore.
 */
export function persistEnvLayoutNow(
  api: DockviewApi,
  envId: string | null,
  preMaximizeLayout: LayoutState | null,
): void {
  if (!envId) return;
  // While maximized, api.toJSON() is the 2-column overlay; the regular layout has its own slot via saveOutgoingEnv.
  if (preMaximizeLayout !== null) return;
  try {
    const state = useDockviewStore.getState();
    setEnvLayout(envId, withHiddenRightPaneMetadata(api.toJSON(), state.hiddenRightPane));
    setEnvLayoutProfile(envId, useDockviewStore.getState().activeLayoutProfile);
  } catch {
    /* ignore serialization/storage failures */
  }
}

function resolveEnvDefaultPinnedWidths(get: StoreGet, width: number): Map<string, number> {
  const defaultLayout = get().userDefaultLayout;
  return defaultLayout
    ? resolveCustomLayoutPinnedWidths(defaultLayout.columns, width, defaultLayout.rootOrientation)
    : new Map();
}

/**
 * Enter the incoming environment. A reusable right width belongs to one
 * environment's build, so switching releases it before the incoming build may
 * claim its own.
 */
function beginEnvSwitchState(
  set: StoreSet,
  newEnvId: string,
  hiddenRightPane: HiddenRightPane | null,
  manualRightWidth: number | null,
): void {
  clearReusableRightTarget();
  set({
    isRestoringLayout: true,
    currentLayoutEnvId: newEnvId,
    hiddenRightPane,
    pinnedWidths: manualRightWidth === null ? new Map() : new Map([["right", manualRightWidth]]),
  });
}

/** Save the outgoing env's layout & maximize state, then release its portals. */
function saveOutgoingEnv(
  api: DockviewApi,
  oldEnvId: string | null,
  preMaximizeLayout: LayoutState | null,
  pinnedWidths: Map<string, number>,
): void {
  if (!oldEnvId) {
    debugSave("saveOutgoingEnv: skip (no oldEnvId)");
    return;
  }
  if (isDebug()) {
    debugSave("saveOutgoingEnv: entry", {
      oldEnvId,
      livePanelIds: api.panels.map((p) => p.id),
      maximized: !!preMaximizeLayout,
    });
  }
  if (preMaximizeLayout) {
    // While maximized, `api.toJSON()` is the 2-column maximize overlay, NOT
    // the user's intended layout. Persist the pre-max layout under both keys:
    //  - max state: maximizedDockviewJson is what the user sees (the overlay);
    //  - env layout: pre-max serialized so a reload that misses the max state
    //    (e.g. cleared maximize) falls back to the user's real layout, not a
    //    truncated 2-column slice.
    // Wrapped in try/catch so a serialization throw can't skip releaseByEnv at
    // the bottom (which would re-leak env-scoped portals).
    try {
      setEnvMaximizeState(oldEnvId, {
        preMaximizeLayout: preMaximizeLayout as unknown as object,
        maximizedDockviewJson: api.toJSON(),
      });
    } catch (err) {
      removeEnvMaximizeState(oldEnvId);
      console.warn("saveOutgoingEnv: failed to persist maximize state", err);
    }
    try {
      // Use measured container size — `api.width/height` can be drifted from
      // the live container, and serializing with stale dims would persist a
      // shrunken layout that resurfaces on the next reload.
      const { width, height } = measureDockviewContainer(api);
      const preMaxSerialized = toSerializedDockview(preMaximizeLayout, width, height, pinnedWidths);
      setEnvLayout(
        oldEnvId,
        withHiddenRightPaneMetadata(
          preMaxSerialized as unknown as object,
          useDockviewStore.getState().hiddenRightPane,
        ),
      );
      setEnvLayoutProfile(oldEnvId, useDockviewStore.getState().activeLayoutProfile);
    } catch (err) {
      console.warn("saveOutgoingEnv: serialize failed", err);
      /* fall back: skip writing rather than overwrite with maximized JSON */
    }
  } else {
    removeEnvMaximizeState(oldEnvId);
    try {
      const json = api.toJSON();
      setEnvLayout(
        oldEnvId,
        withHiddenRightPaneMetadata(json, useDockviewStore.getState().hiddenRightPane),
      );
      setEnvLayoutProfile(oldEnvId, useDockviewStore.getState().activeLayoutProfile);
      if (isDebug()) {
        debugWidths(
          `save-outgoing env=${oldEnvId} ${formatWidthsSnapshot(snapshotColumnWidths(api))} ` +
            `jsonSizes=${formatJsonRootSizes(json)}`,
        );
      }
    } catch {
      /* ignore */
    }
  }
  panelPortalManager.releaseByEnv(oldEnvId);
}

/**
 * Build the `switchEnvLayout` action: persists and releases the outgoing
 * env's layout/portals, then restores the new env's saved layout (or a saved
 * maximized state), falling back to the default layout. Same-env switches
 * are a no-op.
 */
function buildEnvSwitchAction(set: StoreSet, get: StoreGet) {
  return (
    oldEnvId: string | null,
    newEnvId: string,
    activeSessionId: string | null,
    currentSessionIds: string[] = [],
    options?: EnvSwitchOptions,
  ) => {
    const initialLayout = options?.initialLayout;
    const sessionListRestoreState = options?.sessionListRestoreState;
    const { api, currentLayoutEnvId, preMaximizeLayout } = get();
    if (!api) {
      debugSwitch("envSwitch: skip (no api)", { oldEnvId, newEnvId, activeSessionId });
      return;
    }
    if (isDebug()) {
      debugSwitch("envSwitch: entry", {
        oldEnvId,
        newEnvId,
        activeSessionId,
        currentLayoutEnvId,
        maximized: !!preMaximizeLayout,
        livePanelIds: api.panels.map((p) => p.id),
      });
    }
    // Same-env switch (e.g. between sessions of the same task) is a no-op.
    // The layout, terminals, and env-scoped portals already belong to this env.
    if (currentLayoutEnvId === newEnvId) {
      debugSwitch("envSwitch: skip (same env)", { newEnvId });
      return;
    }
    layoutVersions.set(api, (layoutVersions.get(api) ?? 0) + 1);
    set({ pendingChatInitialPlacement: createChatInitialPlacement(activeSessionId) });
    // First adoption (oldEnvId and currentLayoutEnvId both null) falls through
    // to the general path below. We deliberately do NOT "just adopt" whatever
    // onReady rendered: this branch only fires when onReady ran with a null
    // env (otherwise currentLayoutEnvId would equal newEnvId and we'd have
    // skipped above as same-env), so onReady built the cross-env GLOBAL
    // FALLBACK layout — not this env's saved/default layout. Adopting it gave a
    // fresh task the previous env's stale proportions instead of the defaults,
    // and `setEnvLayout(newEnvId, api.toJSON())` even overwrote the env's real
    // saved layout with that stale one. `performEnvSwitch` instead restores the
    // env's saved layout (or builds defaults for a brand-new task), and
    // `saveOutgoingEnv(null)` below is a no-op so there is nothing to lose.
    //
    // When oldEnvId is null but there IS a live layout env (the
    // useEnvSwitchCleanup hook firing after passing through a null state),
    // fall back to currentLayoutEnvId so we correctly save and release the
    // outgoing env rather than silently skipping it.
    // The mounted grid's owner is the source for a save, not a caller's
    // session→environment mapping, which can already point at the successor.
    const effectiveOld = currentLayoutEnvId;
    saveOutgoingEnv(api, effectiveOld, preMaximizeLayout, get().pinnedWidths);
    set({ preMaximizeLayout: null, maximizedGroupId: null });
    const manualRightWidth = getManualRightWidth(newEnvId);
    const savedEnvLayout = getEnvLayout(newEnvId);
    const hiddenRightPane = readHiddenRightPane(savedEnvLayout);
    const savedLayoutProfile = getEnvLayoutProfile(newEnvId);
    beginEnvSwitchState(set, newEnvId, hiddenRightPane, manualRightWidth);
    try {
      const hasFirstAdoptionRouteLayout = effectiveOld === null && Boolean(initialLayout);
      if (
        restoreIncomingMaximize({
          api,
          envId: newEnvId,
          set,
          activeSessionId,
          currentSessionIds,
          sessionListRestoreState,
          hasFirstAdoptionRouteLayout,
          savedLayoutProfile,
        })
      )
        return;
      const measured = measureDockviewContainer(api);
      const ids = performEnvSwitch({
        api,
        oldEnvId: effectiveOld,
        newEnvId,
        activeSessionId,
        currentSessionIds,
        sessionListRestoreState,
        safeWidth: measured.width,
        safeHeight: measured.height,
        buildDefault: (a, intentName) => get().buildDefaultLayout(a, intentName),
        getDefaultLayout: () => get().userDefaultLayout ?? getPresetLayout(get().defaultPreset),
        getDefaultPinnedWidths: (width) => resolveEnvDefaultPinnedWidths(get, width),
        initialLayout,
      });
      const restoredLayout = fromDockviewApi(api);
      set({
        ...ids,
        ...visibilityForLayout(restoredLayout, get().hiddenRightPane),
        activeLayoutProfile: resolveEnvSwitchProfile({
          hasFirstAdoptionRouteLayout,
          savedEnvLayout,
          savedLayoutProfile,
          currentLayoutProfile: get().activeLayoutProfile,
          api,
        }),
      });
      enforceFromStore(api, get);
      set({ isRestoringLayout: false });
      if (isDebug()) {
        debugWidths(
          `env-switch-done old=${effectiveOld ?? "-"} new=${newEnvId} ` +
            `${formatWidthsSnapshot(snapshotColumnWidths(api))}`,
        );
      }
      panelPortalManager.reconcile(new Set(api.panels.map((p) => p.id)));
    } catch {
      set({ isRestoringLayout: false });
    }
  };
}

function hasStaleSessionPanels(layout: LayoutState, validSessionIds: ReadonlySet<string>): boolean {
  for (const sessionId of collectSessionIdsFromLayout(layout)) {
    if (!validSessionIds.has(sessionId)) return true;
  }
  return false;
}

function reconcileMaximizeSessionList(
  set: StoreSet,
  get: StoreGet,
  activeSessionId: string | null,
  currentSessionIds: string[],
): void {
  const { api, currentLayoutEnvId, preMaximizeLayout } = get();
  if (!api || !preMaximizeLayout) return;

  const validSessionIds = new Set(currentSessionIds);
  if (activeSessionId) validSessionIds.add(activeSessionId);

  const memoryNeedsFiltering = hasStaleSessionPanels(preMaximizeLayout, validSessionIds);
  const filteredLayout = memoryNeedsFiltering
    ? filterPreMaximizeLayout(preMaximizeLayout, activeSessionId, currentSessionIds)
    : preMaximizeLayout;
  if (memoryNeedsFiltering) set({ preMaximizeLayout: filteredLayout });

  if (!currentLayoutEnvId) return;
  const savedMaximizeState = getEnvMaximizeState(currentLayoutEnvId);
  if (!savedMaximizeState) return;
  const savedPreMaximizeLayout = savedMaximizeState.preMaximizeLayout as unknown as LayoutState;
  if (!hasStaleSessionPanels(savedPreMaximizeLayout, validSessionIds)) return;
  const filteredSavedLayout = filterPreMaximizeLayout(
    savedPreMaximizeLayout,
    activeSessionId,
    currentSessionIds,
  );

  let maximizedDockviewJson = savedMaximizeState.maximizedDockviewJson;
  try {
    maximizedDockviewJson = api.toJSON();
  } catch {
    // Keep the previously persisted overlay when serialization fails.
  }
  setEnvMaximizeState(currentLayoutEnvId, {
    ...savedMaximizeState,
    preMaximizeLayout: filteredSavedLayout as unknown as object,
    maximizedDockviewJson,
  });
}

/** Layout-only restoration retains each still-live group's chosen panel. */
function withLiveGroupSelection(layout: LayoutState, api: DockviewApi): LayoutState {
  const savedGroups = layout.columns.flatMap((column) => column.groups);
  const selectGroup = (group: LayoutGroup): LayoutGroup => {
    const sameId = group.id ? api.groups.find((live) => live.id === group.id) : undefined;
    const candidates = sameId
      ? [sameId]
      : api.groups.filter((live) => {
          const id = live.activePanel?.id;
          return (
            id &&
            group.panels.some((panel) => panel.id === id) &&
            savedGroups.filter((saved) => saved.panels.some((panel) => panel.id === id)).length ===
              1
          );
        });
    const selected = candidates.length === 1 ? candidates[0].activePanel?.id : undefined;
    return selected && group.panels.some((panel) => panel.id === selected)
      ? { ...group, activePanel: selected }
      : group;
  };
  const selectTree = (node: LayoutNode): LayoutNode =>
    node.type === "leaf"
      ? { ...node, group: selectGroup(node.group) }
      : { ...node, children: node.children.map(selectTree) };
  return {
    ...layout,
    columns: layout.columns.map((column) => ({
      ...column,
      groups: column.groups.map(selectGroup),
      tree: column.tree ? selectTree(column.tree) : undefined,
    })),
  };
}

/**
 * Build the maximize actions. `maximizeGroup` collapses the layout to the
 * sidebar plus the requested group, persisting the pre-maximize layout (and
 * a saved maximize state for the current env); `exitMaximizedLayout` restores
 * that pre-maximize layout and clears the saved maximize state.
 */
function buildMaximizeActions(set: StoreSet, get: StoreGet) {
  return {
    maximizeGroup: (groupId: string) => {
      const { api, preMaximizeLayout, currentLayoutEnvId } = get();
      if (!api) return;
      if (preMaximizeLayout) {
        get().exitMaximizedLayout();
        return;
      }
      const liveWidths = captureLiveWidths(api, set);
      preserveChatScrollDuringLayout();
      const current = fromDockviewApi(api);
      let targetGroup: {
        panels: LayoutState["columns"][0]["groups"][0]["panels"];
        activePanel?: string;
      } | null = null;
      for (const col of current.columns) {
        for (const g of col.groups) {
          if (g.id === groupId) {
            targetGroup = { panels: g.panels, activePanel: g.activePanel };
            break;
          }
        }
        if (targetGroup) break;
      }
      if (!targetGroup || targetGroup.panels.length === 0) return;
      const sidebarCol = current.columns.find((c) => c.id === "sidebar");
      const columns: LayoutState["columns"] = [];
      if (sidebarCol) columns.push(sidebarCol);
      columns.push({
        id: "maximized",
        groups: [{ id: groupId, panels: targetGroup.panels, activePanel: targetGroup.activePanel }],
      });
      const maximizedLayout: LayoutState = { columns };
      set({
        isRestoringLayout: true,
        preMaximizeLayout: current,
        maximizedGroupId: groupId,
        ...visibilityForLayout(current, get().hiddenRightPane),
      });
      const { width: safeWidth, height: safeHeight } = measureDockviewContainer(api);
      applyLayoutAndSet(api, maximizedLayout, liveWidths, set);
      requestAnimationFrame(() => {
        api.layout(safeWidth, safeHeight);
        const latest = get();
        if (latest.currentLayoutEnvId === currentLayoutEnvId && latest.preMaximizeLayout) {
          if (currentLayoutEnvId) {
            setEnvMaximizeState(currentLayoutEnvId, {
              preMaximizeLayout: latest.preMaximizeLayout as unknown as object,
              maximizedDockviewJson: api.toJSON(),
            });
          }
          set({ isRestoringLayout: false });
        }
      });
    },
    exitMaximizedLayout: () => exitMaximizedLayout(set, get),
    reconcileMaximizeSessionList: (activeSessionId: string | null, currentSessionIds: string[]) =>
      reconcileMaximizeSessionList(set, get, activeSessionId, currentSessionIds),
  };
}

function exitMaximizedLayout(set: StoreSet, get: StoreGet): void {
  const { api, preMaximizeLayout: savedLayout, currentLayoutEnvId } = get();
  if (!api || !savedLayout) return;
  const hidden = getLayoutHiddenSessions(api, currentLayoutEnvId);
  const visibleLayout = hidden.size
    ? filterPreMaximizeLayout(
        savedLayout,
        null,
        [...collectSessionIdsFromLayout(savedLayout)].filter((id) => !hidden.has(id)),
      )
    : savedLayout;
  const preMaximizeLayout = withLiveGroupSelection(visibleLayout, api);
  preserveChatScrollDuringLayout();
  const measured = measureDockviewContainer(api);
  const safeWidth = measured.width;
  const safeHeight = measured.height;
  const liveWidths = resolveRestoredPinnedWidths(
    preMaximizeLayout,
    safeWidth,
    get().pinnedWidths,
    currentLayoutEnvId,
  );
  set({
    isRestoringLayout: true,
    preMaximizeLayout: null,
    maximizedGroupId: null,
    ...visibilityForLayout(preMaximizeLayout, get().hiddenRightPane),
  });
  if (currentLayoutEnvId) removeEnvMaximizeState(currentLayoutEnvId);
  const version = (layoutVersions.get(api) ?? 0) + 1;
  applyLayoutAndSet(api, preMaximizeLayout, liveWidths, set);
  requestAnimationFrame(() => {
    if (
      get().api !== api ||
      get().currentLayoutEnvId !== currentLayoutEnvId ||
      layoutVersions.get(api) !== version
    )
      return;
    api.layout(safeWidth, safeHeight);
    enforceFromStore(api, get);
    syncPinnedWidthsFromApi(api, set);
    set({ isRestoringLayout: false });
    persistEnvLayoutNow(api, currentLayoutEnvId, null);
  });
}

/**
 * Retain the reusable source geometry for `envId`, so fixups and automatic
 * refresh resolve its original share at each workbench size. Never retain
 * the safety-clamped pixel result as the source. Horizontal roots only;
 * an actual manual width still wins at every consumer.
 */
function syncReusableRightTarget(
  envId: string | null,
  state: LayoutState | null,
  pinnedWidths: ReadonlyMap<string, number>,
): void {
  const right = pinnedWidths.get("right");
  if (!state || right === undefined || state.rootOrientation === "VERTICAL") {
    clearReusableRightTarget();
    return;
  }
  setReusableRightTarget(envId, state);
}

function resolveBuildDefaultPinnedWidths(
  state: LayoutState,
  userDefaultLayout: LayoutState | null,
  basePreset: BuiltInPreset | undefined,
  availableWidth: number,
): Map<string, number> {
  if (!userDefaultLayout || basePreset) return new Map();
  // Intent panel injection preserves column widths, so the effective state
  // still carries the saved custom-default geometry used for scaling.
  return resolveCustomLayoutPinnedWidths(state.columns, availableWidth, state.rootOrientation);
}

/**
 * Build and apply the default layout — the user's saved default or the active
 * preset, optionally injected with an intent's panels/active-panel overrides —
 * then flush any deferred panel actions and re-enforce pinned targets once
 * the layout settles.
 */
function performBuildDefault(
  api: DockviewApi,
  set: StoreSet,
  get: StoreGet,
  intentName?: string,
): void {
  const { userDefaultLayout, userDefaultLayoutProfile } = get();
  const intent = intentName ? resolveNamedIntent(intentName) : null;
  // Capture dimensions before layout change — api.width can become stale
  // after fromJSON inside applyLayout
  const { width: safeWidth, height: safeHeight } = measureDockviewContainer(api);
  if (isDebug()) {
    debugWidths(
      `build-default-entry intent=${intentName ?? "-"} ` +
        `measured=${safeWidth}x${safeHeight} ` +
        `pre=${formatWidthsSnapshot(snapshotColumnWidths(api))}`,
    );
  }
  const basePreset = intent?.preset as BuiltInPreset | undefined;
  const activeLayoutProfile = resolveDefaultLayoutProfile(
    basePreset,
    userDefaultLayout,
    userDefaultLayoutProfile,
    get().defaultPreset,
  );

  let state = basePreset
    ? getPresetLayout(basePreset)
    : (userDefaultLayout ?? getPresetLayout(get().defaultPreset));

  if (intent?.panels?.length) {
    state = injectIntentPanels(state, intent.panels);
  }
  if (intent?.activePanels) {
    state = applyActivePanelOverrides(state, intent.activePanels);
  }

  const pinnedWidths = resolveBuildDefaultPinnedWidths(
    state,
    userDefaultLayout,
    basePreset,
    safeWidth,
  );
  syncReusableRightTarget(get().currentLayoutEnvId, state, pinnedWidths);
  set({
    isRestoringLayout: true,
    pinnedWidths,
    activeLayoutProfile,
    hiddenRightPane: null,
  });

  const ids = applyLayoutAndSet(api, state, pinnedWidths, set, {
    width: safeWidth,
    height: safeHeight,
  });
  const hasSidebar = state.columns.some((c) => c.id === "sidebar");
  set({ ...ids, sidebarVisible: hasSidebar, ...visibilityForLayout(state, null) });

  const pending = get().deferredPanelActions;
  if (pending.length > 0) {
    set({ deferredPanelActions: [] });
    applyDeferredPanelActions(api, pending);
  }

  const isCurrent = captureLayoutApplication();
  requestAnimationFrame(() => {
    // A later handoff may have replaced this application before the frame.
    // Clearing the restore flag then would unblock panel mutations against
    // the successor grid mid-restore.
    if (!isCurrent()) return;
    api.layout(safeWidth, safeHeight);
    enforceFromStore(api, get);
    syncPinnedWidthsFromApi(api, set);
    if (isDebug()) {
      debugWidths(`build-default-done ${formatWidthsSnapshot(snapshotColumnWidths(api))}`);
    }
    set({ isRestoringLayout: false });
  });
}

/**
 * Reset the dockview to the effective default layout: clear any maximize
 * state, rebuild the default layout, and persist the settled layout to the
 * current env's storage.
 */
function resetToEffectiveDefault(set: StoreSet, get: StoreGet): void {
  const { api, currentLayoutEnvId, preMaximizeLayout } = get();
  if (!api) {
    useDockviewStore.setState({ pendingChatInitialPlacement: null });
    return;
  }
  if (preMaximizeLayout) {
    set({ preMaximizeLayout: null, maximizedGroupId: null, hiddenRightPane: null });
    if (currentLayoutEnvId) removeEnvMaximizeState(currentLayoutEnvId);
  } else {
    set({ hiddenRightPane: null });
  }
  get().buildDefaultLayout(api);
  requestAnimationFrame(() => {
    const { currentLayoutEnvId: activeEnvId, preMaximizeLayout } = get();
    if (activeEnvId === currentLayoutEnvId) {
      persistEnvLayoutNow(api, currentLayoutEnvId, preMaximizeLayout);
    }
  });
}

type ActiveFileState = Pick<
  DockviewStore,
  "activeFilePath" | "activeFileRepo" | "activePanelComponent"
>;

/**
 * Infer the panel component from its id when the panel is not live in
 * dockview: `file-editor` for file/preview-editor ids and `diff-viewer` for
 * diff ids, otherwise null.
 */
function inferPanelComponent(panelId: string): string | null {
  if (panelId === "preview:file-editor" || panelId.startsWith("file:")) return "file-editor";
  if (panelId === "preview:file-diff" || panelId.startsWith("diff:file:")) return "diff-viewer";
  return null;
}

/** Build the active-file state slice (path, repo, and panel component). */
function activeFileState(
  activeFilePath: string | null,
  activeFileRepo: string | null,
  activePanelComponent: string | null,
): ActiveFileState {
  return { activeFilePath, activeFileRepo, activePanelComponent };
}

/**
 * Resolve the active file identity for a panel id: reads path/repo from the
 * panel's params, falling back to legacy bare-path `file:`/`diff:file:` ids.
 */
function resolveActiveFile(api: DockviewApi, panelId: string | undefined): ActiveFileState {
  if (!panelId) return activeFileState(null, null, null);
  const panel = api.getPanel(panelId);
  const activePanelComponent = panel?.api.component ?? inferPanelComponent(panelId);
  const params = panel?.params as Record<string, unknown> | undefined;
  const panelPath = typeof params?.path === "string" ? params.path : null;
  let panelRepo: string | null = null;
  if (typeof params?.repo === "string") panelRepo = params.repo;
  else if (typeof params?.repositoryName === "string") panelRepo = params.repositoryName;
  if (panelPath) return activeFileState(panelPath, panelRepo, activePanelComponent);

  // Legacy bare-path panel IDs did not encode repository scope. Modern
  // file/diff panels resolve through params above.
  if (panelId.startsWith("file:")) {
    return activeFileState(panelId.slice(5), null, activePanelComponent);
  }
  if (panelId.startsWith("diff:file:")) {
    return activeFileState(panelId.slice("diff:file:".length), null, activePanelComponent);
  }
  return activeFileState(null, null, activePanelComponent);
}

function buildSetApiAction(set: StoreSet, get: StoreGet): DockviewStore["setApi"] {
  return (api) => {
    const replacedOwner = get().api !== api;
    // Reusable geometry belongs to the Dockview instance that claimed it.
    // A later mount must restore from its saved layout instead of inheriting
    // the previous instance's transient source.
    if (api === null || replacedOwner) clearReusableRightTarget();
    set({
      api,
      // A pending restore frame from a retired owner must not leave the next
      // workbench masked or carrying its transient maximize overlay.
      // Replacement initialization starts from a settled state before it
      // restores or builds its own layout.
      ...(replacedOwner
        ? { isRestoringLayout: false, preMaximizeLayout: null, maximizedGroupId: null }
        : {}),
      activeFilePath: null,
      activeFileRepo: null,
      activePanelComponent: null,
    });
    if (typeof window !== "undefined") {
      // Exposed for E2E tests to assert on panel/group placement. Harmless in
      // prod; the DockviewApi is already reachable via the store in devtools.
      type TestWindow = {
        __dockviewApi__: DockviewApi | null;
        __setPinnedTarget__?: typeof setPinnedTarget;
        __setGlobalSidebarWidth__?: typeof setGlobalSidebarWidth;
      };
      const w = window as unknown as TestWindow;
      w.__dockviewApi__ = api;
      // E2E test helpers: let `resizeColumnViaSplitview` update the target
      // width after a programmatic resize (mirroring the sash-drag mouseup),
      // including persisting the global sidebar-width pref like a real drag.
      w.__setPinnedTarget__ = setPinnedTarget;
      w.__setGlobalSidebarWidth__ = setGlobalSidebarWidth;
    }
    if (!api) return;

    api.onDidActivePanelChange((event) => {
      set(resolveActiveFile(api, event?.id));
    });
    // Track per-panel param-change subscriptions so they can be disposed when
    // the panel is removed instead of relying on dockview's internal cleanup.
    const paramSubs = new Map<string, { dispose: () => void }>();
    api.onDidAddPanel((panel) => {
      // The preview file-editor panel reuses a single dockview panel and swaps
      // its params.path when the user previews a different file. Dockview does
      // not refire onDidActivePanelChange for params-only updates.
      if (panel.id !== "preview:file-editor" && panel.id !== "preview:file-diff") return;
      paramSubs.get(panel.id)?.dispose();
      const sub = panel.api.onDidParametersChange(() => {
        if (!panel.api.isActive) return;
        set(resolveActiveFile(api, panel.id));
      });
      paramSubs.set(panel.id, sub);
    });
    api.onDidRemovePanel((panel) => {
      const sub = paramSubs.get(panel.id);
      if (!sub) return;
      sub.dispose();
      paramSubs.delete(panel.id);
    });
  };
}

export const useDockviewStore = create<DockviewStore>((set, get) => ({
  api: null,
  activeFilePath: null,
  activeFileRepo: null,
  activePanelComponent: null,
  setApi: buildSetApiAction(set, get),
  activeGroupId: null,
  selectedDiff: null,
  setSelectedDiff: (diff) => set({ selectedDiff: diff }),
  scrollTarget: null,
  openFiles: new Map(),
  ...buildFileStateActions(set),
  centerGroupId: CENTER_GROUP,
  rightTopGroupId: RIGHT_TOP_GROUP,
  rightBottomGroupId: RIGHT_BOTTOM_GROUP,
  // Legacy saved layouts can still contain a sidebar panel. Visibility follows
  // the applied layout so its width is reserved only when the panel exists.
  sidebarGroupId: SIDEBAR_GROUP,
  sidebarVisible: false,
  rightPanelsVisible: true,
  rightPaneVisible: true,
  rightPaneAvailable: false,
  hiddenRightPane: null,
  activeLayoutProfile: DEFAULT_LAYOUT_PROFILE,
  pinnedWidths: new Map(),
  setPinnedWidth: (columnId, width) => {
    set((prev) => {
      const m = new Map(prev.pinnedWidths);
      m.set(columnId, width);
      return { pinnedWidths: m };
    });
  },
  userDefaultLayout: null,
  userDefaultLayoutProfile: DEFAULT_LAYOUT_PROFILE,
  setUserDefaultLayout: (layout, profile) =>
    set({ userDefaultLayout: layout, userDefaultLayoutProfile: profile }),
  ...buildVisibilityActions(set, get),
  ...buildPresetActions(set, get),
  defaultPreset: "default",
  setDefaultPreset: (preset) => set({ defaultPreset: preset }),
  isRestoringLayout: false,
  currentLayoutEnvId: null,
  deferredPanelActions: [],
  queuePanelAction: (action) =>
    set((prev) => ({
      deferredPanelActions: [...prev.deferredPanelActions, action],
    })),
  switchEnvLayout: buildEnvSwitchAction(set, get),
  buildDefaultLayout: (api, intentName) => performBuildDefault(api, set, get, intentName),
  resetLayout: () => resetToEffectiveDefault(set, get),
  pendingChatScrollTop: null,
  completedChatScrollRestore: null,
  setPendingChatScrollTop: (value) =>
    set({ pendingChatScrollTop: value, completedChatScrollRestore: null }),
  completePendingChatScrollTop: (token, applied) =>
    set((state) => {
      const pending = state.pendingChatScrollTop;
      if (!pending || pending.token !== token) return {};
      return {
        pendingChatScrollTop: null,
        completedChatScrollRestore: applied ? { sessionId: pending.sessionId, token } : null,
      };
    }),
  pendingChatInitialPlacement: null,
  completePendingChatInitialPlacement: (token) =>
    set((state) =>
      state.pendingChatInitialPlacement?.token === token
        ? { pendingChatInitialPlacement: null }
        : {},
    ),
  preMaximizeLayout: null,
  maximizedGroupId: null,
  ...buildMaximizeActions(set, get),
  ...buildPanelActions(set, get),
  ...buildExtraPanelActions(set, get),
}));

/**
 * Perform a layout switch between task environments. Same-env (e.g. between
 * sessions of the same task) is a no-op — terminals + layout stay put.
 *
 * `activeSessionId` is the session whose chat panel should be present in the
 * resulting layout. It can differ across sessions of the same env, but layout
 * reuse means we just ensure the right session: chat panel is visible.
 */
export function performLayoutSwitch(
  oldEnvId: string | null,
  newEnvId: string,
  activeSessionId: string | null,
  currentSessionIds: string[] = [],
  options?: EnvSwitchOptions,
): void {
  useDockviewStore
    .getState()
    .switchEnvLayout(oldEnvId, newEnvId, activeSessionId, currentSessionIds, options);
}

/**
 * Release the dockview to a clean default layout — used when selecting a task
 * that has no session (and prepare failed to launch one). Without this the
 * dockview keeps the outgoing env's panels live but disconnected from any
 * active session, and the corrupted state can be persisted on the next save.
 *
 * Pre-setting `isRestoringLayout: true` suppresses `setupSessionTabSync` from
 * firing during the synchronous setState/saveOutgoingEnv window. Without this,
 * dockview can synchronously activate a stale `session:<sid>` panel (still
 * mounted from the outgoing env) while we rebuild defaults — poisoning
 * `lastSessionByTaskId[newTaskId]` with the previous task's session id.
 *
 * `buildDefaultLayout` (`performBuildDefault`) owns the success-path reset: it
 * re-asserts the flag synchronously and clears it inside its own rAF. We only
 * clear here on a synchronous throw so the flag does not get stuck.
 *
 */
export function releaseLayoutToDefault(): void {
  const { api, currentLayoutEnvId, preMaximizeLayout, buildDefaultLayout, pinnedWidths } =
    useDockviewStore.getState();
  if (!api) return;
  // Persist under the mounted grid's owner. A caller's previous session
  // mapping can already belong to the successor and must not receive this grid.
  saveOutgoingEnv(api, currentLayoutEnvId, preMaximizeLayout, pinnedWidths);
  useDockviewStore.setState({
    preMaximizeLayout: null,
    maximizedGroupId: null,
    currentLayoutEnvId: null,
    isRestoringLayout: true,
    pendingChatInitialPlacement: null,
  });
  try {
    buildDefaultLayout(api);
  } catch (e) {
    useDockviewStore.setState({ isRestoringLayout: false });
    throw e;
  }
}
