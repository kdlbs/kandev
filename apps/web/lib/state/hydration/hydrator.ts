import { mapSidebarWorkspaces } from "../slices/ui/sidebar-workspace-state";
import { timelineState } from "../slices/session/timeline";
/* eslint-disable max-lines -- Hydration owns the cross-slice merge boundary. */
import type { Draft } from "immer";
import type { AppState, HydrationState } from "../store";
import type { KanbanState } from "../slices/kanban/types";
import type { TaskNavigationSelectionOwner } from "../task-navigation-selection";
import type {
  ActiveTurnWindowObservation,
  TaskSessionHydrationEpoch,
} from "../slices/session/types";
import { migrateSidebarViewDraft, migrateView } from "../slices/ui/ui-slice";
import { normalizeThreadViews } from "../slices/ui/thread-view-builtins";
import {
  mergeHydratedQuickChatSessions,
  reconcileQuickTerminalTabs,
} from "@/lib/state/slices/ui/quick-chat-sync";
import {
  findRememberedQuickChatSession,
  restoreQuickChatSession,
} from "@/lib/state/slices/ui/quick-chat-selection";
import { getQuickChatSetupSessionId } from "@/lib/state/slices/ui/quick-chat-session";
import { compareUserSettingsRevisions } from "@/lib/settings/user-settings-revision";
import { mergeAgentProfileRecentUseState } from "@/lib/agent-profile-recent-use";
import { mergeRepositoryRecentUseState } from "@/lib/repository-recent-use";
import { mergeRuntimeStorageHealth } from "@/lib/session-delivery-storage";
import { mergeRecoverySummary } from "@/lib/session-recovery-summary";
import type { RuntimeStorageHealth, TaskSession } from "@/lib/types/http";
import { admitTaskSessionRows, isConfirmedSessionRemoved } from "@/lib/state/session-removal";
import {
  captureActiveTurnWindowObservation,
  mergeTurnRows,
  parseTurnTimestamp,
  reconcileActiveTurnAfterHydrationDraft,
  reconcileActiveTurnWindowDraft,
  seedSettledSessionBoundaries,
} from "@/lib/state/slices/session/turn-actions";
import type { MCPAttachmentHistory } from "@/lib/state/slices/session-runtime/types";
import {
  readMcpAttachmentHistory,
  shouldReplaceMcpAttachmentHistory,
} from "@/lib/state/slices/session-runtime/mcp-attachment-reconciliation";
import { normalizeAgentProfiles } from "@/lib/api/domains/agent-profile-normalize";
import { preserveOmittedExecutorFields } from "@/lib/kanban/map-task";
import { mergeTaskOverview } from "@/lib/state/slices/task-overview-merge";
import { newerAgentRuntimeSnapshot } from "@/lib/types/agent-runtime";
import {
  isStaleSessionStateEvent,
  sessionStateConfirmsAgentctlExecutionReady,
} from "@/lib/session-state";
import { mergeStepOrderRevisions } from "@/lib/kanban/workflow-step-order";
import { mergeTaskSession } from "@/lib/state/slices/session/session-merge";
import { syncPrepareProgress } from "@/lib/state/slices/session/session-environment-sync";
import { deepMerge, mergeSessionMap, mergeLoadingState } from "./merge-strategies";
import {
  acceptAgentOrdersFromSnapshot,
  acceptServerOrder,
  reconcileAgentOrders,
} from "@/lib/settings/agent-profile-order";
import { hydrateSelectorProfileOptions } from "@/lib/settings/agent-profile-selector-order";

/**
 * Hydration options for controlling merge behavior
 */
export type HydrationOptions = {
  /** Active session ID to avoid overwriting live data */
  activeSessionId?: string | null;
  /** Whether to skip hydrating session runtime state (shell, processes, git) */
  skipSessionRuntime?: boolean;
  /** Force merge this session even if it's active (for navigation refresh) */
  forceMergeSessionId?: string | null;
  turnWindowObservationsAtRequestStart?: Readonly<Record<string, ActiveTurnWindowObservation>>;
  /** Session generations captured when the hydration request started. */
  taskSessionHydrationEpochsAtRequestStart?: Readonly<Record<string, TaskSessionHydrationEpoch>>;
  /** Route identity may hydrate data, but not replace a newer selection owner. */
  taskSelectionAtRequestStart?: TaskNavigationSelectionOwner;
  preserveTaskSelection?: boolean;
};

/** Deep-merge a field with optional loading state preservation. */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
function mergeWithLoading(draft: any, source: any | undefined): void {
  if (!source) return;
  deepMerge(draft, source);
  mergeLoadingState(draft, source);
}

/** Merge kanban tasks by ID, keeping the version with the newer updatedAt timestamp. */
type KanbanTask = KanbanState["tasks"][number];

function mergeKanbanTasks(
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  draft: Draft<any>,
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  source: any[] | undefined,
): void {
  if (!source || source.length === 0) return;
  const draftTasks = draft.tasks as Draft<KanbanTask>[];
  const existingById = new Map<string, Draft<KanbanTask>>(
    draftTasks.map((task) => [task.id, task]),
  );

  for (const incoming of source) {
    const normalized = {
      ...incoming,
      projection: incoming.projection ?? "full",
    } as KanbanTask;
    const existing = existingById.get(incoming.id);
    if (!existing) {
      draftTasks.push(normalized);
    } else {
      const existingTime = existing.updatedAt ? new Date(existing.updatedAt).getTime() : 0;
      const incomingTime = incoming.updatedAt ? new Date(incoming.updatedAt).getTime() : 0;
      const idx = draftTasks.findIndex((t) => t.id === incoming.id);
      if (incomingTime >= existingTime) {
        if (idx >= 0) {
          const mergedIncoming = mergeTaskOverview(existing, normalized) as KanbanTask;
          preserveOmittedExecutorFields(mergedIncoming, existing);
          draftTasks[idx] = mergedIncoming;
        }
      } else if (idx >= 0) {
        backfillServerDerivedFields(draftTasks[idx], incoming);
      }
    }
  }
}

/**
 * Fields the server derives per read and lightweight WS events omit.
 *
 * A task.updated that arrives before hydration inserts a copy with a newer
 * `updatedAt` and no dependency projection, so the timestamp rule above would
 * keep that copy and the boot payload's edges would be lost for the rest of the
 * session — which is exactly how the dependency chip silently vanished on any
 * task whose agent had produced activity. Backfilling only fills gaps, so a real
 * WS-side value (including an explicit "no edges") still wins.
 */
const SERVER_DERIVED_TASK_FIELDS = [
  "blocked",
  "blockedReason",
  "dependsOn",
  "blocks",
  "startWhenUnblocked",
] as const;

/** Copy server-derived task fields (blocked and dependency edges) from source into target only where target lacks a value, so real WS values still win. */
function backfillServerDerivedFields(
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  target: any,
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  source: any,
): void {
  for (const field of SERVER_DERIVED_TASK_FIELDS) {
    if (target[field] === undefined && source[field] !== undefined) {
      target[field] = source[field];
    }
  }
}

/**
 * Seeds `kanbanMulti.orderRevisionByStepId` from a batch of freshly-hydrated
 * steps (REQ-TASKS-KANBAN-TASK-REORDERING-001.25/.37) so a `task.reordered`
 * WS event received right after this hydration is compared against the
 * step's real last-known revision instead of the "no revision recorded yet"
 * fallback, which would otherwise accept a stale event as the first order
 * this client has ever seen.
 */
function seedOrderRevisionsFromSteps(
  draft: Draft<AppState>,
  steps: KanbanState["steps"] | undefined,
): void {
  draft.kanbanMulti.orderRevisionByStepId = mergeStepOrderRevisions(
    draft.kanbanMulti.orderRevisionByStepId,
    steps,
  );
}

function hydrateTaskSelection(
  draft: Draft<AppState>,
  incoming: HydrationState["tasks"],
  options: HydrationOptions,
): void {
  if (!incoming || isConfirmedSessionRemoved(draft.taskSessions, incoming.activeSessionId ?? ""))
    return;
  if (options.preserveTaskSelection) return;
  const owner = options.taskSelectionAtRequestStart;
  if (
    owner &&
    (draft.taskRemoval.navigationRevision !== owner.navigationRevision ||
      draft.workflowSessionFocus.intent?.taskId === incoming.activeTaskId ||
      draft.workflowSessionFocus.request?.taskId === incoming.activeTaskId)
  )
    return;
  deepMerge(draft.tasks, incoming);
}

function hydrateRepositoryInventory(
  draft: Draft<AppState>,
  repositories: HydrationState["repositories"],
): void {
  if (!repositories) return;
  const { revisionByWorkspaceId, ...snapshot } = repositories;
  function currentEntries<T>(entries: Record<string, T> | undefined): Record<string, T> {
    return Object.fromEntries(
      Object.entries(entries ?? {}).filter(
        ([workspaceId]) =>
          (draft.repositories.revisionByWorkspaceId?.[workspaceId] ?? 0) ===
          (revisionByWorkspaceId?.[workspaceId] ?? 0),
      ),
    );
  }
  deepMerge(draft.repositories, {
    itemsByWorkspaceId: currentEntries(snapshot.itemsByWorkspaceId),
    loadingByWorkspaceId: currentEntries(snapshot.loadingByWorkspaceId),
    loadedByWorkspaceId: currentEntries(snapshot.loadedByWorkspaceId),
  });
}

/** Hydrated workflow items replace the hidden-inclusive coverage map they were loaded with. */
function hydrateWorkflows(
  draft: Draft<AppState>,
  workflows: NonNullable<HydrationState["workflows"]>,
) {
  deepMerge(draft.workflows, workflows);
  if (workflows.items) {
    draft.workflows.hiddenLoadedByWorkspaceId = { ...workflows.hiddenLoadedByWorkspaceId };
  }
}

/** Hydrate kanban and workspace slices. */
function hydrateKanbanAndWorkspace(
  draft: Draft<AppState>,
  state: HydrationState,
  options: HydrationOptions,
): void {
  if (state.kanban) {
    // Merge tasks by ID with timestamp comparison to avoid overwriting fresher WS data
    const { tasks, ...kanbanRest } = state.kanban;
    if (Object.keys(kanbanRest).length > 0) deepMerge(draft.kanban, kanbanRest);
    mergeKanbanTasks(draft.kanban, tasks);
    seedOrderRevisionsFromSteps(draft, state.kanban.steps);
  }
  if (state.kanbanMulti) {
    deepMerge(draft.kanbanMulti, state.kanbanMulti);
    for (const snapshot of Object.values(state.kanbanMulti.snapshots ?? {})) {
      seedOrderRevisionsFromSteps(draft, snapshot?.steps);
    }
    for (const snapshot of Object.values(draft.kanbanMulti.snapshots)) {
      for (const task of snapshot.tasks) {
        if (!task.projection) task.projection = "full";
      }
    }
  }
  if (state.workflows) hydrateWorkflows(draft, state.workflows);
  if (state.workspaceContextRead) deepMerge(draft.workspaceContextRead, state.workspaceContextRead);
  hydrateTaskSelection(draft, state.tasks, options);
  if (state.workspaces) deepMerge(draft.workspaces, state.workspaces);
  hydrateRepositoryInventory(draft, state.repositories);
  if (state.repositoryBranchPolicies)
    deepMerge(draft.repositoryBranchPolicies, state.repositoryBranchPolicies);
  if (state.repositoryBranches) deepMerge(draft.repositoryBranches, state.repositoryBranches);
}

function hydrateAgentProfileOrderState(
  draft: Draft<AppState>,
  state: HydrationState,
  preserveLiveAgentProfiles: boolean,
): void {
  if (!state.agentProfiles || preserveLiveAgentProfiles) return;
  for (const [agentId, incoming] of Object.entries(state.agentProfiles.orderByAgent ?? {})) {
    if (!incoming.order) continue;
    draft.agentProfiles.orderByAgent = acceptServerOrder(
      draft.agentProfiles.orderByAgent,
      agentId,
      incoming.order,
      incoming.revision,
    );
  }
  draft.agentProfiles.orderByAgent = acceptAgentOrdersFromSnapshot(
    draft.agentProfiles.orderByAgent,
    state.settingsAgents?.items ?? [],
  );
  const orderByAgent = { ...draft.agentProfiles.orderByAgent };
  deepMerge(draft.agentProfiles, state.agentProfiles);
  draft.agentProfiles.orderByAgent = orderByAgent;
}

function hydrateAgentProfileOrder(
  draft: Draft<AppState>,
  state: HydrationState,
  preserveLiveAgentProfiles: boolean,
): void {
  hydrateAgentProfileOrderState(draft, state, preserveLiveAgentProfiles);
  if (state.settingsAgents && !preserveLiveAgentProfiles) {
    deepMerge(draft.settingsAgents, {
      ...state.settingsAgents,
      items: reconcileAgentOrders(
        state.settingsAgents.items.map(normalizeAgentProfiles),
        draft.agentProfiles.orderByAgent,
      ),
    });
  } else if (state.settingsAgents && preserveLiveAgentProfiles) {
    draft.settingsAgents.items = reconcileAgentOrders(
      draft.settingsAgents.items,
      draft.agentProfiles.orderByAgent,
    );
  }
  if (state.agentProfiles && !preserveLiveAgentProfiles) {
    draft.agentProfiles.items = hydrateSelectorProfileOptions(
      draft.agentProfiles.items,
      draft.settingsAgents.items,
    );
  }
}

/** Hydrate settings slices, preserving loading states. */
function hydrateSettings(draft: Draft<AppState>, state: HydrationState): void {
  if (state.executors) deepMerge(draft.executors, state.executors);
  if (state.agentDiscovery) deepMerge(draft.agentDiscovery, state.agentDiscovery);
  mergeWithLoading(draft.availableAgents, state.availableAgents);
  const preserveLiveAgentProfiles =
    (state.agentProfiles?.version ?? 0) < draft.agentProfiles.version;
  hydrateAgentProfileOrder(draft, state, preserveLiveAgentProfiles);
  mergeWithLoading(draft.editors, state.editors);
  mergeWithLoading(draft.prompts, state.prompts);
  mergeWithLoading(draft.notificationProviders, state.notificationProviders);
  if (state.settingsData) {
    // A rejected agent snapshot is incomplete. Leave the loading marker false
    // so the settings data hook can retry the complete list.
    const settingsData = preserveLiveAgentProfiles
      ? { ...state.settingsData, agentsLoaded: false }
      : state.settingsData;
    deepMerge(draft.settingsData, settingsData);
  }
  if (state.sleepInhibition) deepMerge(draft.sleepInhibition, state.sleepInhibition);
  if (state.agentProfileRecentUse) {
    draft.agentProfileRecentUse = mergeAgentProfileRecentUseState(
      draft.agentProfileRecentUse as unknown as AppState["agentProfileRecentUse"],
      state.agentProfileRecentUse,
    ) as unknown as Draft<AppState["agentProfileRecentUse"]>;
  }
  if (state.repositoryRecentUse) {
    draft.repositoryRecentUse = mergeRepositoryRecentUseState(
      draft.repositoryRecentUse as unknown as AppState["repositoryRecentUse"],
      state.repositoryRecentUse,
    ) as unknown as Draft<AppState["repositoryRecentUse"]>;
  }
  if (state.userSettings && shouldHydrateUserSettings(draft.userSettings, state.userSettings)) {
    deepMerge(draft.userSettings, state.userSettings);
    bridgeSidebarViewsFromUserSettings(draft, state.userSettings);
    bridgeThreadViewsFromUserSettings(draft, state.userSettings);
  }
}

/** Whether the incoming user-settings revision should win over the current draft. */
function shouldHydrateUserSettings(
  current: Draft<AppState["userSettings"]>,
  incoming: Partial<AppState["userSettings"]>,
): boolean {
  const order = compareUserSettingsRevisions(incoming.revision, current.revision);
  return order === null ? !current.loaded : order >= 0;
}

/** Applies the server-side sidebar view preferences onto the draft (normalizing legacy view shapes). */
function bridgeSidebarViewsFromUserSettings(
  draft: Draft<AppState>,
  userSettings: Partial<AppState["userSettings"]>,
): void {
  draft.sidebarViewsByWorkspace = mapSidebarWorkspaces(
    userSettings.sidebarViewsByWorkspace,
    draft.sidebarViewsByWorkspace,
    userSettings.revision,
  );
  const serverViews = userSettings.sidebarViews;
  const normalized = serverViews?.map(migrateView) ?? [];
  if (normalized.length > 0) {
    draft.sidebarViews.views = normalized;
  }
  if (
    userSettings.sidebarActiveViewId &&
    draft.sidebarViews.views.some((v) => v.id === userSettings.sidebarActiveViewId)
  ) {
    draft.sidebarViews.activeViewId = userSettings.sidebarActiveViewId;
  } else if (
    draft.sidebarViews.views.length > 0 &&
    !draft.sidebarViews.views.some((v) => v.id === draft.sidebarViews.activeViewId)
  ) {
    draft.sidebarViews.activeViewId = draft.sidebarViews.views[0].id;
  }
  if (userSettings.sidebarDraft !== undefined) {
    draft.sidebarViews.draft = userSettings.sidebarDraft
      ? migrateSidebarViewDraft(userSettings.sidebarDraft)
      : null;
  }
  if (userSettings.sidebarTaskPrefs) {
    if (draft.sidebarTaskPrefs.syncPending) return;
    const nextPrefs = { ...userSettings.sidebarTaskPrefs };
    if (draft.sidebarTaskPrefs.syncError) nextPrefs.syncError = draft.sidebarTaskPrefs.syncError;
    draft.sidebarTaskPrefs = nextPrefs;
  }
}

/** Applies server-side Threads saved-view preferences without touching sidebar state. */
function bridgeThreadViewsFromUserSettings(
  draft: Draft<AppState>,
  userSettings: Partial<AppState["userSettings"]>,
): void {
  const serverViews = userSettings.threadViews;
  if (serverViews) {
    const normalized = normalizeThreadViews(serverViews);
    draft.threadViews.views = normalized;
  }
  if (
    userSettings.threadActiveViewId &&
    draft.threadViews.views.some((view) => view.id === userSettings.threadActiveViewId)
  ) {
    draft.threadViews.activeViewId = userSettings.threadActiveViewId;
  } else if (
    draft.threadViews.views.length > 0 &&
    !draft.threadViews.views.some((view) => view.id === draft.threadViews.activeViewId)
  ) {
    draft.threadViews.activeViewId = draft.threadViews.views[0].id;
  }
  if (userSettings.threadViewDraft !== undefined) {
    draft.threadViews.draft = userSettings.threadViewDraft;
  }
}

type HydratedTurnMarkerContext = {
  draft: Draft<AppState>;
  turns: NonNullable<HydrationState["turns"]>;
  activeSessionId: string | null;
  forceMergeSessionId: string | null;
  preMergeActiveSessions: Set<string>;
  reconciledTurnSessions: Set<string>;
};

/**
 * A server snapshot may still name a turn that an authoritative boundary
 * (source adoption / settled-session clear) retired client-side. Never let a
 * force-merge resurrect its marker. Only sweeps markers this merge actually
 * INSTALLED (mirroring mergeSessionMap's write predicate): the protected
 * active session's entries are skipped by the merge, so its live marker must
 * not be cleared, pre-existing non-force-merged markers are the client's
 * live state (not the snapshot's), and sessions whose markers were already
 * derived from merged rows are skipped.
 */
function clearHydratedRetiredActiveMarkers({
  draft,
  turns,
  activeSessionId,
  forceMergeSessionId,
  preMergeActiveSessions,
  reconciledTurnSessions,
}: HydratedTurnMarkerContext): void {
  for (const sessionId in turns.activeBySession) {
    const shouldForceMerge = sessionId === forceMergeSessionId;
    const skippedAsActive = !shouldForceMerge && sessionId === activeSessionId;
    if (skippedAsActive) continue;
    if (reconciledTurnSessions.has(sessionId)) continue;
    if (!shouldForceMerge && preMergeActiveSessions.has(sessionId)) continue;
    const hydrated = draft.turns.activeBySession[sessionId];
    if (!hydrated) continue;
    const boundary = parseTurnTimestamp(draft.turns.settledBoundaryBySession[sessionId]);
    if (boundary === null) continue;
    const hydratedTurn = turns.bySession?.[sessionId]?.find((turn) => turn.id === hydrated);
    const started = parseTurnTimestamp(hydratedTurn?.started_at);
    if (started !== null && started <= boundary) {
      draft.turns.activeBySession[sessionId] = null;
    }
  }
}

/**
 * Marks the sessions whose turn lists this merge actually installed as fully
 * loaded. The hydrated lists are complete server-side snapshots; the marker
 * keeps turn-derived UI from re-fetching or mistaking WS-seeded live turns
 * for the full history. Membership must be captured BEFORE the merge (the
 * merge writes the key, which would otherwise make every session look
 * pre-existing), and the merge's skip-as-active predicate must be mirrored
 * (active sessions keep their live state and marker).
 */
function mergeHydratedTurnCoverage(
  draft: Draft<AppState>,
  sessionId: string,
  windowCoverage: NonNullable<AppState["turns"]["windowCoverageBySession"]>[string] | undefined,
) {
  if (windowCoverage) {
    const retainedIds = new Set(
      (draft.messages.bySession[sessionId] ?? []).map((message) => message.id),
    );
    const existingCoverage = draft.turns.windowCoverageBySession?.[sessionId];
    const messageIds = new Set(
      (existingCoverage?.messageIds ?? []).filter((id) => retainedIds.has(id)),
    );
    for (const id of windowCoverage.messageIds) {
      if (retainedIds.has(id)) messageIds.add(id);
    }
    (draft.turns.windowCoverageBySession ??= {})[sessionId] = {
      messageIds: [...messageIds],
      activeTurnObserved: true,
    };
  } else {
    draft.turns.loadedBySession[sessionId] = true;
  }
}

function reconcileHydratedTurnMarker(
  draft: Draft<AppState>,
  turns: NonNullable<HydrationState["turns"]>,
  sessionId: string,
  hasWindow: boolean,
  observations?: {
    atRequestStart?: ActiveTurnWindowObservation;
    beforeMerge: ActiveTurnWindowObservation;
  },
) {
  const hydrationEpoch = draft.turns.reconcileEpochBySession[sessionId] ?? 0;
  if (hasWindow) {
    reconcileActiveTurnWindowDraft(
      draft,
      sessionId,
      turns.activeBySession?.[sessionId] ?? null,
      observations?.atRequestStart?.reconcileEpoch ?? hydrationEpoch,
      observations,
    );
  } else {
    reconcileActiveTurnAfterHydrationDraft(draft, sessionId, hydrationEpoch);
  }
}

function mergeHydratedTurns(
  draft: Draft<AppState>,
  turns: NonNullable<HydrationState["turns"]>,
  activeSessionId: string | null,
  forceMergeSessionId: string | null,
  observations?: Readonly<Record<string, ActiveTurnWindowObservation>>,
): Set<string> {
  const reconciledTurnSessions = new Set<string>();
  const preMergeActiveSessions = new Set(Object.keys(draft.turns.activeBySession));
  for (const [sessionId, incoming] of Object.entries(turns.bySession ?? {})) {
    const shouldForceMerge = sessionId === forceMergeSessionId;
    const skippedAsActive = !shouldForceMerge && sessionId === activeSessionId;
    if (skippedAsActive) continue;

    const beforeMerge = captureActiveTurnWindowObservation(draft, sessionId);
    const target = draft.turns.bySession[sessionId];
    // Preserve an existing non-active session's live list. Navigation uses the
    // force flag when it owns the refresh; background hydration must not
    // introduce a second merge policy for sessions already being edited.
    if (target && !shouldForceMerge) continue;
    if (target) {
      mergeTurnRows(target, incoming);
    } else {
      draft.turns.bySession[sessionId] = [...incoming];
    }
    reconciledTurnSessions.add(sessionId);
    const windowCoverage = turns.windowCoverageBySession?.[sessionId];
    mergeHydratedTurnCoverage(draft, sessionId, windowCoverage);

    // A pre-existing marker is live client state unless this is an explicit
    // route refresh. New installs and forced refreshes derive the marker from
    // the merged rows instead of trusting the snapshot's stale marker field.
    if (shouldForceMerge || !preMergeActiveSessions.has(sessionId)) {
      reconcileHydratedTurnMarker(draft, turns, sessionId, Boolean(windowCoverage), {
        atRequestStart: observations?.[sessionId],
        beforeMerge,
      });
    }
  }
  return reconciledTurnSessions;
}

/**
 * Merges the hydrated active-turn marker map for sessions whose turn lists
 * were NOT reconciled by mergeHydratedTurns (their markers were derived from
 * merged rows), then sweeps retired markers. Mirrors the merge write
 * predicate: the protected active session and pre-existing non-force markers
 * are client live state and are kept.
 */
function mergeHydratedActiveTurnMarkers(
  draft: Draft<AppState>,
  turns: NonNullable<HydrationState["turns"]>,
  activeSessionId: string | null,
  forceMergeSessionId: string | null,
  reconciledTurnSessions: Set<string>,
): void {
  if (!turns.activeBySession) return;
  const preMergeActiveSessions = new Set(Object.keys(draft.turns.activeBySession));
  for (const [sessionId, activeTurnId] of Object.entries(turns.activeBySession)) {
    const shouldForceMerge = sessionId === forceMergeSessionId;
    const skippedAsActive = !shouldForceMerge && sessionId === activeSessionId;
    if (skippedAsActive || reconciledTurnSessions.has(sessionId)) continue;
    if (shouldForceMerge || !(sessionId in draft.turns.activeBySession)) {
      draft.turns.activeBySession[sessionId] = activeTurnId;
    }
  }
  clearHydratedRetiredActiveMarkers({
    draft,
    turns,
    activeSessionId,
    forceMergeSessionId,
    preMergeActiveSessions,
    reconciledTurnSessions,
  });
}

/**
 * Hydrates the turns slice from the SSR payload: merges turn lists
 * freshness-guarded (protecting live WS data), derives active markers from
 * the merged rows, merges any remaining marker map entries, and sweeps
 * retired markers.
 */
function hydrateTurnState(
  draft: Draft<AppState>,
  turns: NonNullable<HydrationState["turns"]>,
  activeSessionId: string | null,
  forceMergeSessionId: string | null,
  observations?: Readonly<Record<string, ActiveTurnWindowObservation>>,
): void {
  const reconciledTurnSessions = turns.bySession
    ? mergeHydratedTurns(draft, turns, activeSessionId, forceMergeSessionId, observations)
    : new Set<string>();
  mergeHydratedActiveTurnMarkers(
    draft,
    turns,
    activeSessionId,
    forceMergeSessionId,
    reconciledTurnSessions,
  );
}

/**
 * Seeds settled boundaries for the hydrated task sessions (monotonically: a
 * valid, strictly-newer candidate wins; existing boundaries and their
 * precision are preserved otherwise). This is the production SSR path —
 * StateHydrator hydrates the root store through hydrateState, so settled
 * boundaries must be established here, not only in mergeInitialState, or an
 * old/unknown delayed WS start would pass the guard before any later
 * session-list refresh. Delegates to the shared turn-actions invariant used
 * by the SSR/boot merge path, so the two can never drift.
 */
function seedHydrationSettledBoundaries(
  draft: Draft<AppState>,
  taskSessions: HydrationState["taskSessions"],
): void {
  seedSettledSessionBoundaries(
    draft.turns.settledBoundaryBySession,
    Object.keys(taskSessions?.items ?? {}).map((id) => draft.taskSessions.items[id]),
  );
}

/** Merge route session rows without replacing a read cursor changed after fetch began. */
function hasNewerReadCursor(
  currentEpoch: number,
  requestEpoch: TaskSessionHydrationEpoch | undefined,
): boolean {
  return requestEpoch ? currentEpoch > requestEpoch.readCursor : currentEpoch > 0;
}

type HydrationSessionAcceptance = {
  accepted: Set<string>;
  removed: Set<string>;
};

type HydratedSessionItemState = {
  previousCursors: Map<string, string | undefined>;
  previousStorage: Map<string, RuntimeStorageHealth | null | undefined>;
  incomingStorage: Map<string, RuntimeStorageHealth | null | undefined>;
  previousSummary: Map<string, TaskSession["recovery_summary"]>;
  incomingSummary: Map<string, TaskSession["recovery_summary"]>;
  acceptance: HydrationSessionAcceptance;
};

function hydrateTaskSessions(
  draft: Draft<AppState>,
  incoming: NonNullable<HydrationState["taskSessions"]>,
  requestEpochs: Readonly<Record<string, TaskSessionHydrationEpoch>> | undefined,
  acceptance: HydrationSessionAcceptance,
): void {
  const previousCursors = new Map<string, string | undefined>();
  const previousStorage = new Map<string, RuntimeStorageHealth | null | undefined>();
  const incomingStorage = new Map<string, RuntimeStorageHealth | null | undefined>();
  const previousSummary = new Map<string, TaskSession["recovery_summary"]>();
  const incomingSummary = new Map<string, TaskSession["recovery_summary"]>();
  const items = prepareHydratedSessionItems(draft, incoming.items ?? {}, requestEpochs, {
    previousCursors,
    previousStorage,
    incomingStorage,
    previousSummary,
    incomingSummary,
    acceptance,
  });

  const {
    confirmedRemovals: _ignoredRemovals,
    authoritativeBySessionId: _ignoredAuthority,
    ...snapshot
  } = incoming;
  deepMerge(draft.taskSessions, { ...snapshot, items });
  applyHydratedRuntimeStorage(draft, previousStorage, incomingStorage);
  applyHydratedRecoverySummary(draft, previousSummary, incomingSummary);
  for (const sessionId of acceptance.accepted) {
    const session = draft.taskSessions.items[sessionId];
    if (session) syncPrepareProgress(draft, session);
  }

  for (const [sessionId, previousCursor] of previousCursors) {
    if (draft.taskSessions.items[sessionId]?.last_read_message_id !== previousCursor) {
      const epochs = (draft.taskSessions.readCursorEpochBySession ??= {});
      epochs[sessionId] = (epochs[sessionId] ?? 0) + 1;
    }
  }
}

function prepareHydratedSessionItems(
  draft: Draft<AppState>,
  incomingItems: NonNullable<HydrationState["taskSessions"]>["items"],
  requestEpochs: Readonly<Record<string, TaskSessionHydrationEpoch>> | undefined,
  state: HydratedSessionItemState,
): NonNullable<HydrationState["taskSessions"]>["items"] {
  const items = { ...incomingItems };
  for (const [sessionId, session] of Object.entries(incomingItems)) {
    const existing = draft.taskSessions.items[sessionId];
    if (isConfirmedSessionRemoved(draft.taskSessions, sessionId)) {
      delete items[sessionId];
      state.acceptance.removed.add(sessionId);
      continue;
    }
    if (isStaleSessionStateEvent(existing, session.updated_at)) {
      delete items[sessionId];
      continue;
    }
    state.acceptance.accepted.add(sessionId);
    const requestEpoch = requestEpochs?.[sessionId];
    const currentEpoch = draft.taskSessions.readCursorEpochBySession?.[sessionId] ?? 0;
    state.previousCursors.set(sessionId, existing?.last_read_message_id);
    state.previousStorage.set(sessionId, existing?.runtime_storage_health);
    state.incomingStorage.set(sessionId, session.runtime_storage_health);
    const summary = existing?.recovery_summary;
    state.previousSummary.set(sessionId, summary ? { ...summary } : summary);
    state.incomingSummary.set(sessionId, session.recovery_summary);
    if (existing && hasNewerReadCursor(currentEpoch, requestEpoch)) {
      items[sessionId] = {
        ...session,
        last_read_message_id: existing.last_read_message_id,
      };
    }
  }
  return items;
}

function applyHydratedRuntimeStorage(
  draft: Draft<AppState>,
  previousStorage: ReadonlyMap<string, RuntimeStorageHealth | null | undefined>,
  incomingStorage: ReadonlyMap<string, RuntimeStorageHealth | null | undefined>,
): void {
  for (const [sessionId, storage] of previousStorage) {
    const merged = draft.taskSessions.items[sessionId];
    if (!merged) continue;
    const chosen = mergeRuntimeStorageHealth(storage, incomingStorage.get(sessionId));
    if (chosen) merged.runtime_storage_health = chosen;
    else delete merged.runtime_storage_health;
  }
}

function applyHydratedRecoverySummary(
  draft: Draft<AppState>,
  previousSummary: ReadonlyMap<string, TaskSession["recovery_summary"]>,
  incomingSummary: ReadonlyMap<string, TaskSession["recovery_summary"]>,
): void {
  for (const [sessionId, summary] of previousSummary) {
    const merged = draft.taskSessions.items[sessionId];
    if (!merged) continue;
    const chosen = mergeRecoverySummary(summary, incomingSummary.get(sessionId));
    if (chosen !== undefined) merged.recovery_summary = chosen;
    else delete merged.recovery_summary;
  }
}

/** Keep task-list session copies aligned with the canonical hydrated session rows. */
function hydrateTaskSessionsByTask(
  draft: Draft<AppState>,
  incoming: NonNullable<HydrationState["taskSessionsByTask"]>,
  hydratedSessionIds: ReadonlySet<string>,
  acceptance: HydrationSessionAcceptance,
): void {
  const itemsByTaskId: NonNullable<HydrationState["taskSessionsByTask"]>["itemsByTaskId"] = {};
  for (const [taskId, sessions] of Object.entries(incoming.itemsByTaskId ?? {})) {
    const incomingIds = new Set(sessions.map((session) => session.id));
    for (const session of sessions) {
      if (isConfirmedSessionRemoved(draft.taskSessions, session.id)) {
        acceptance.removed.add(session.id);
      }
    }
    const admitted = admitTaskSessionRows(
      draft.taskSessions,
      draft.taskSessionsByTask.itemsByTaskId[taskId] ?? [],
      sessions,
    );
    itemsByTaskId[taskId] = admitted.map((session) => {
      if (!incomingIds.has(session.id)) return session;
      if (isConfirmedSessionRemoved(draft.taskSessions, session.id)) return session;
      const canonical = draft.taskSessions.items[session.id];
      if (hydratedSessionIds.has(session.id)) return canonical ?? session;
      if (canonical && isStaleSessionStateEvent(canonical, session.updated_at)) return canonical;
      acceptance.accepted.add(session.id);
      const accepted = canonical ? mergeTaskSession(canonical, session) : session;
      draft.taskSessions.items[session.id] = accepted;
      return accepted;
    });
  }
  deepMerge(draft.taskSessionsByTask, { ...incoming, itemsByTaskId });
}

function hydrateSessionAgentctlStatuses(
  draft: Draft<AppState>,
  incoming: NonNullable<HydrationState["sessionAgentctl"]>,
  activeSessionId: string | null,
  forceMergeSessionId: string | null,
): void {
  mergeSessionMap(
    draft.sessionAgentctl.itemsBySessionId,
    incoming.itemsBySessionId,
    activeSessionId,
    forceMergeSessionId,
  );
}

function reconcileSessionAgentctlStatusesWithLiveSessions(draft: Draft<AppState>): void {
  for (const [sessionId, status] of Object.entries(draft.sessionAgentctl.itemsBySessionId)) {
    if (status.status !== "starting") continue;
    const session = draft.taskSessions.items[sessionId];
    if (
      sessionStateConfirmsAgentctlExecutionReady(
        session?.state,
        session?.agent_execution_id,
        status.agentExecutionId,
      )
    ) {
      status.status = "ready";
    }
  }
}

function applyHydratedSessionAcceptance(
  draft: Draft<AppState>,
  acceptance: HydrationSessionAcceptance,
): void {
  const authoritative = { ...draft.taskSessions.authoritativeBySessionId };
  for (const sessionId of acceptance.removed) delete authoritative[sessionId];
  for (const sessionId of acceptance.accepted) authoritative[sessionId] = true;
  draft.taskSessions.authoritativeBySessionId = authoritative;
}

function seedBootTimeline(draft: Draft<AppState>, state: HydrationState) {
  const seed = state.timelineBoot;
  const id = state.tasks?.activeSessionId;
  if (!id || seed?.sessionId !== id || seed.window?.projection !== "timeline_v1") return;
  if (!canSeedTimeline(draft, id, state.tasks?.activeTaskId)) return;
  const data = timelineState({ ...seed.window, turns: state.turns?.bySession[id] ?? [] });
  if (data.readerMessages.some((message) => message.session_id !== id)) return;
  (draft.messages.timelineBySession ??= {})[id] = data;
}

function canSeedTimeline(draft: Draft<AppState>, id: string, taskId: string | null | undefined) {
  const session = draft.taskSessions.items[id];
  return (
    session &&
    session.task_id === taskId &&
    !session.is_passthrough &&
    !draft.messages.timelineBySession?.[id] &&
    !draft.messages.metaBySession[id]?.historyInitialized
  );
}

function bootMessageMeta({ bySession, metaBySession }: AppState["messages"]) {
  let result = metaBySession;
  for (const [id, meta] of Object.entries(metaBySession)) {
    // Older task documents sent pagination metadata without the initialization bit.
    if (
      meta.historyInitialized === undefined &&
      meta.isLoading === false &&
      typeof meta.hasMore === "boolean" &&
      Array.isArray(bySession?.[id])
    ) {
      if (result === metaBySession) result = { ...metaBySession };
      result[id] = { ...meta, isLoadingMore: false, historyInitialized: true };
    }
  }
  return result;
}

/** Hydrate session slices, protecting active sessions. */
function hydrateSession(
  draft: Draft<AppState>,
  state: HydrationState,
  activeSessionId: string | null,
  forceMergeSessionId: string | null,
  options: Pick<
    HydrationOptions,
    "taskSessionHydrationEpochsAtRequestStart" | "turnWindowObservationsAtRequestStart"
  >,
): void {
  const { taskSessionHydrationEpochsAtRequestStart, turnWindowObservationsAtRequestStart } =
    options;
  if (state.messages) {
    if (state.messages.bySession)
      mergeSessionMap(
        draft.messages.bySession,
        state.messages.bySession,
        activeSessionId,
        forceMergeSessionId,
      );
    if (state.messages.metaBySession)
      mergeSessionMap(
        draft.messages.metaBySession,
        bootMessageMeta(state.messages),
        activeSessionId,
        forceMergeSessionId,
      );
  }
  // Seed settled boundaries BEFORE the marker merge/clear: the stale-marker
  // sweep reads the boundary, so a settled SSR session must have it installed
  // first or a pre-boundary active marker survives (see
  // clearHydratedRetiredActiveMarkers).
  const sessionAcceptance: HydrationSessionAcceptance = {
    accepted: new Set(),
    removed: new Set(),
  };
  if (state.taskSessions) {
    hydrateTaskSessions(
      draft,
      state.taskSessions,
      taskSessionHydrationEpochsAtRequestStart,
      sessionAcceptance,
    );
    seedHydrationSettledBoundaries(draft, state.taskSessions);
  }
  if (state.turns) {
    hydrateTurnState(
      draft,
      state.turns,
      activeSessionId,
      forceMergeSessionId,
      turnWindowObservationsAtRequestStart,
    );
  }
  if (state.taskSessionsByTask) {
    hydrateTaskSessionsByTask(
      draft,
      state.taskSessionsByTask,
      sessionAcceptance.accepted,
      sessionAcceptance,
    );
  }
  if (state.taskSessions || state.taskSessionsByTask) {
    applyHydratedSessionAcceptance(draft, sessionAcceptance);
  }
  seedBootTimeline(draft, state);
  if (state.sessionAgentctl)
    hydrateSessionAgentctlStatuses(
      draft,
      state.sessionAgentctl,
      activeSessionId,
      forceMergeSessionId,
    );
  reconcileSessionAgentctlStatusesWithLiveSessions(draft);
  if (state.worktrees) deepMerge(draft.worktrees, state.worktrees);
  if (state.sessionWorktreesBySessionId)
    deepMerge(draft.sessionWorktreesBySessionId, state.sessionWorktreesBySessionId);
  if (state.pendingModel) deepMerge(draft.pendingModel, state.pendingModel);
  if (state.activeModel) deepMerge(draft.activeModel, state.activeModel);
}

/** Hydrate session runtime slices (volatile state). */
function hydrateSessionRuntime(
  draft: Draft<AppState>,
  state: HydrationState,
  activeSessionId: string | null,
  forceMergeSessionId: string | null,
): void {
  /** Merge a `{ bySessionId }`-shaped slice from hydration state into the draft, protecting the active session. */
  const mergeBySession = (key: keyof AppState & keyof HydrationState): void => {
    const source = state[key] as { bySessionId?: Record<string, unknown> } | undefined;
    if (!source) return;
    const target = draft[key] as { bySessionId?: Record<string, unknown> } | undefined;
    if (!target?.bySessionId) return;
    mergeSessionMap(target.bySessionId, source.bySessionId, activeSessionId, forceMergeSessionId);
  };

  /** Hydrate MCP history without allowing a stale forced route snapshot to regress live evidence. */
  const mergeHydratedMcpStatus = (source: Record<string, unknown> | undefined): void => {
    if (!source) return;
    const target = draft.sessionMcpStatus.bySessionId as unknown as Record<
      string,
      MCPAttachmentHistory
    >;
    for (const [sessionId, rawHistory] of Object.entries(source)) {
      const shouldForceMerge = forceMergeSessionId === sessionId;
      if (!shouldForceMerge && sessionId === activeSessionId) continue;

      const incoming = readMcpAttachmentHistory(rawHistory);
      if (!incoming) continue;

      const existing = target[sessionId];
      if (!shouldForceMerge && existing) continue;
      if (shouldReplaceMcpAttachmentHistory(existing, incoming)) {
        target[sessionId] = incoming;
      }
    }
  };

  if (state.terminal) deepMerge(draft.terminal, state.terminal);
  if (state.shell) {
    mergeSessionMap(
      draft.shell.outputs,
      state.shell?.outputs,
      activeSessionId,
      forceMergeSessionId,
    );
    mergeSessionMap(
      draft.shell.statuses,
      state.shell?.statuses,
      activeSessionId,
      forceMergeSessionId,
    );
  }
  if (state.processes) deepMerge(draft.processes, state.processes);
  if (state.gitStatus) {
    mergeSessionMap(
      draft.gitStatus.byEnvironmentId,
      state.gitStatus?.byEnvironmentId,
      activeSessionId,
      forceMergeSessionId,
    );
  }
  mergeBySession("contextWindow");
  mergeBySession("sessionMode");
  if (state.environmentIdBySessionId) {
    Object.assign(draft.environmentIdBySessionId, state.environmentIdBySessionId);
  }
  mergeBySession("sessionModels");
  mergeHydratedMcpStatus(
    state.sessionMcpStatus?.bySessionId as Record<string, unknown> | undefined,
  );
  if (state.agents) deepMerge(draft.agents, state.agents);
  mergeBySession("prepareProgress");
}

/** Hydrate UI slices without overwriting active connection state. */
export function hydrateUI(draft: Draft<AppState>, state: HydrationState): void {
  if (state.previewPanel) deepMerge(draft.previewPanel, state.previewPanel);
  if (state.rightPanel) deepMerge(draft.rightPanel, state.rightPanel);
  if (state.diffs) deepMerge(draft.diffs, state.diffs);
  if (state.quickChat) hydrateQuickChatState(draft, state.quickChat);
  if (state.connection) {
    const { status: _status, ...rest } = state.connection || {};
    if (Object.keys(rest).length > 0) {
      Object.assign(draft.connection, rest);
    }
  }
}

function hydrateQuickChatState(
  draft: Draft<AppState>,
  quickChat: NonNullable<HydrationState["quickChat"]>,
): void {
  // SSR snapshots may arrive after live WebSocket updates. Hydration only
  // adopts previously unseen sessions and never removes or regresses tabs.
  if (quickChat.sessions) {
    draft.quickChat = mergeHydratedQuickChatSessions(draft.quickChat, quickChat.sessions);
    const readyWorkspaceIds = new Set(quickChat.sessions.map((session) => session.workspaceId));
    if (quickChat.sessions.length === 0 && draft.workspaces?.activeId) {
      readyWorkspaceIds.add(draft.workspaces.activeId);
    }
    for (const workspaceId of readyWorkspaceIds) {
      draft.quickChat.selectionReadyByWorkspace[workspaceId] = true;
    }
    restoreQuickChatSelection(draft, draft.quickChat.sessions, draft.quickChat.activeSessionId);
    for (const workspaceId of readyWorkspaceIds) {
      resolveHydratedPendingOpen(draft, workspaceId, quickChat.sessions);
    }
  }
  if (quickChat.terminalTabs) hydrateQuickTerminalState(draft, quickChat);
}

/** Merge SSR quick-chat terminal tabs per workspace, restoring the active and last-used terminal tab when they still exist. */
function hydrateQuickTerminalState(
  draft: Draft<AppState>,
  quickChat: NonNullable<HydrationState["quickChat"]>,
): void {
  const terminalTabs = quickChat.terminalTabs;
  if (!terminalTabs) return;
  const workspaceIds = new Set(terminalTabs.map((tab) => tab.workspaceId));
  for (const tab of draft.quickChat.terminalTabs) workspaceIds.add(tab.workspaceId);
  for (const session of quickChat.sessions ?? []) workspaceIds.add(session.workspaceId);
  for (const workspaceId of workspaceIds) {
    const tabs = terminalTabs.filter((tab) => tab.workspaceId === workspaceId);
    draft.quickChat = reconcileQuickTerminalTabs(draft.quickChat, workspaceId, tabs);
  }

  const activeTerminalTabId = quickChat.activeTerminalTabId;
  if (
    quickChat.activeKind === "terminal" &&
    activeTerminalTabId &&
    draft.quickChat.terminalTabs.some((tab) => tab.tabId === activeTerminalTabId)
  ) {
    draft.quickChat.activeKind = "terminal";
    draft.quickChat.activeTerminalTabId = activeTerminalTabId;
  }
  for (const [workspaceId, tabId] of Object.entries(quickChat.lastTerminalTabIdByWorkspace ?? {})) {
    if (draft.quickChat.terminalTabs.some((tab) => tab.tabId === tabId)) {
      draft.quickChat.lastTerminalTabIdByWorkspace[workspaceId] = tabId;
    }
  }
}

/** After merging quick-chat sessions, keep the client's active chat/terminal selection, falling back to the previous workspace's session or terminal tab when the selection no longer exists. */
function restoreQuickChatSelection(
  draft: Draft<AppState>,
  previousSessions: AppState["quickChat"]["sessions"],
  previousActiveSessionId: string | null,
): void {
  draft.quickChat.terminalTabs ??= [];
  draft.quickChat.activeKind ??= "conversation";
  draft.quickChat.activeTerminalTabId ??= null;
  draft.quickChat.lastTerminalTabIdByWorkspace ??= {};
  if (preserveHydratedTerminalSelection(draft)) return;
  const workspaceId = previousWorkspaceId(previousSessions, previousActiveSessionId);
  if (preserveExplicitHydratedConversationSelection(draft, workspaceId)) return;
  if (restoreRememberedHydrationSelection(draft, workspaceId)) return;
  if (restoreHydratedConversationFallback(draft, workspaceId)) return;
  if (restoreHydratedTerminalFallback(draft, workspaceId)) return;
  draft.quickChat.activeSessionId = null;
  if (draft.quickChat.terminalTabs.length === 0) draft.quickChat.isOpen = false;
}

function preserveHydratedTerminalSelection(draft: Draft<AppState>): boolean {
  if (draft.quickChat.activeKind !== "terminal") return false;
  const activeTerminalTabId = draft.quickChat.activeTerminalTabId;
  if (
    activeTerminalTabId &&
    draft.quickChat.terminalTabs.some((tab) => tab.tabId === activeTerminalTabId)
  ) {
    return true;
  }
  draft.quickChat.activeKind = "conversation";
  return false;
}

function preserveExplicitHydratedConversationSelection(
  draft: Draft<AppState>,
  workspaceId: string | undefined,
): boolean {
  if (!workspaceId || (draft.quickChat.selectionRevisionByWorkspace[workspaceId] ?? 0) <= 0) {
    return false;
  }
  const activeSessionId = draft.quickChat.activeSessionId;
  return Boolean(
    activeSessionId &&
    draft.quickChat.sessions.some((session) => session.sessionId === activeSessionId),
  );
}

function restoreRememberedHydrationSelection(
  draft: Draft<AppState>,
  workspaceId: string | undefined,
): boolean {
  const rememberedSession = findRememberedHydrationSession(draft, workspaceId);
  if (!rememberedSession) return false;
  draft.quickChat.activeSessionId = rememberedSession.sessionId;
  draft.quickChat.activeKind = "conversation";
  return true;
}

function restoreHydratedConversationFallback(
  draft: Draft<AppState>,
  workspaceId: string | undefined,
): boolean {
  const fallbackSession =
    draft.quickChat.sessions.find((session) => session.workspaceId === workspaceId) ??
    draft.quickChat.sessions[0];
  if (!fallbackSession) return false;
  draft.quickChat.activeSessionId = fallbackSession.sessionId;
  draft.quickChat.activeKind = "conversation";
  return true;
}

function restoreHydratedTerminalFallback(
  draft: Draft<AppState>,
  workspaceId: string | undefined,
): boolean {
  const fallbackTerminal = draft.quickChat.terminalTabs.find(
    (tab) => tab.workspaceId === workspaceId,
  );
  if (!fallbackTerminal) return false;
  draft.quickChat.activeKind = "terminal";
  draft.quickChat.activeTerminalTabId = fallbackTerminal.tabId;
  return true;
}

function resolveHydratedPendingOpen(
  draft: Draft<AppState>,
  workspaceId: string,
  hydratedSessions: AppState["quickChat"]["sessions"],
): void {
  const pending = draft.quickChat.pendingOpen;
  if (
    !pending ||
    pending.workspaceId !== workspaceId ||
    pending.selectionRevision !== (draft.quickChat.selectionRevisionByWorkspace[workspaceId] ?? 0)
  ) {
    return;
  }
  const tabOrder =
    pending.tabOrder ??
    draft.quickChat.tabOrderByWorkspace[workspaceId] ??
    draft.userSettings.quickChatTabOrderByWorkspace[workspaceId];
  const sessionId = restoreQuickChatSession(
    hydratedSessions,
    draft.quickChat.rememberedSelectionByWorkspace,
    workspaceId,
    pending.kind,
    tabOrder,
  );
  if (sessionId) {
    draft.quickChat.activeSessionId = sessionId;
  } else {
    const setupSessionId = getQuickChatSetupSessionId(workspaceId, pending.kind);
    if (!draft.quickChat.sessions.some((session) => session.sessionId === setupSessionId)) {
      draft.quickChat.sessions.push({
        sessionId: setupSessionId,
        workspaceId,
        kind: pending.kind,
      });
    }
    draft.quickChat.activeSessionId = setupSessionId;
  }
  draft.quickChat.activeKind = "conversation";
  draft.quickChat.isOpen = true;
  draft.quickChat.pendingOpen = null;
}

function previousWorkspaceId(
  sessions: AppState["quickChat"]["sessions"],
  activeSessionId: string | null,
): string | undefined {
  return sessions.find((session) => session.sessionId === activeSessionId)?.workspaceId;
}

function findRememberedHydrationSession(
  draft: Draft<AppState>,
  preferredWorkspaceId: string | undefined,
): AppState["quickChat"]["sessions"][number] | undefined {
  const workspaceIds = [
    preferredWorkspaceId,
    ...draft.quickChat.rememberedSelectionOrder,
    ...Object.keys(draft.quickChat.rememberedSelectionByWorkspace),
  ];
  const seen = new Set<string>();
  for (const workspaceId of workspaceIds) {
    if (!workspaceId || seen.has(workspaceId)) continue;
    seen.add(workspaceId);
    for (const kind of ["chat", "config"] as const) {
      const remembered = findRememberedQuickChatSession(
        draft.quickChat.sessions,
        draft.quickChat.rememberedSelectionByWorkspace,
        workspaceId,
        kind,
      );
      if (remembered) return remembered;
    }
  }
  return undefined;
}

/**
 * Hydrates the app state with SSR data using smart merge strategies.
 *
 * Features:
 * - Deep merge for nested objects
 * - Avoids overwriting active sessions
 * - Preserves loading states to prevent flickering
 * - Partial hydration support
 */
export function hydrateState(
  draft: Draft<AppState>,
  state: HydrationState,
  options: HydrationOptions = {},
): void {
  const {
    activeSessionId = null,
    skipSessionRuntime = false,
    forceMergeSessionId = null,
    taskSessionHydrationEpochsAtRequestStart,
    turnWindowObservationsAtRequestStart,
  } = options;

  if (
    state.themeInventory &&
    (!draft.themeInventory ||
      (draft.themeInventory.boot_id === state.themeInventory.boot_id &&
        state.themeInventory.revision >= draft.themeInventory.revision))
  )
    draft.themeInventory = state.themeInventory;
  hydrateKanbanAndWorkspace(draft, state, options);
  hydrateSettings(draft, state);
  hydrateSession(draft, state, activeSessionId, forceMergeSessionId, {
    taskSessionHydrationEpochsAtRequestStart,
    turnWindowObservationsAtRequestStart,
  });

  if (!skipSessionRuntime) {
    hydrateSessionRuntime(draft, state, activeSessionId, forceMergeSessionId);
  }

  hydrateGitHub(draft, state);
  hydrateUI(draft, state);

  // Office slice — shallow merge SSR-provided data into the store.
  if (state.office) {
    Object.assign(draft.office, state.office);
  }

  // Feature flags - overwrite whole map. SSR is authoritative; the backend
  // is the only source of truth for what's enabled in this deployment.
  if (state.features) {
    Object.assign(draft.features, state.features);
  }

  // System slice - shallow-merge whichever fields the caller supplied.
  // `system` aggregates many independently-fetched fields (info, updates,
  // jobs, metrics, ...); callers only ever provide the
  // subset they fetched, so use the same leaf-level deepMerge as the other
  // multi-field slices above rather than overwriting the whole object.
  if (state.system) deepMerge(draft.system, state.system);
  if (state.agentRuntime !== undefined) {
    draft.agentRuntime = newerAgentRuntimeSnapshot(draft.agentRuntime, state.agentRuntime);
  }
}

/** Hydrate GitHub slices, preserving loading states. */
function hydrateGitHub(draft: Draft<AppState>, state: HydrationState): void {
  if (state.githubStatus) mergeWithLoading(draft.githubStatus, state.githubStatus);
  if (state.githubAppRegistrations) {
    mergeWithLoading(draft.githubAppRegistrations, state.githubAppRegistrations);
  }
  if (state.taskPRs) {
    deepMerge(draft.taskPRs, state.taskPRs);
    // Older boot payloads contain only byTaskId. Stamp those records with the
    // workspace context that was hydrated alongside them so a later workspace
    // switch cannot treat them as current data.
    draft.taskPRs.workspaceId = state.taskPRs.workspaceId ?? draft.workspaces.activeId;
    draft.taskPRs.workspaceContextGeneration =
      state.taskPRs.workspaceContextGeneration ?? draft.workspaceContextGeneration;
  }
  if (state.prWatches) mergeWithLoading(draft.prWatches, state.prWatches);
  if (state.reviewWatches) mergeWithLoading(draft.reviewWatches, state.reviewWatches);
}
