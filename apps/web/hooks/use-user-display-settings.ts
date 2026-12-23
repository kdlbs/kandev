import { useCallback, useEffect, useMemo, useRef } from "react";
import { useRouteWorkflowOverride } from "@/hooks/use-route-workflow-override";
import { mapSelectedRepositoryIds } from "@/lib/kanban/filters";
import { normalizePathname } from "@/lib/links";
import { normalizeIds, scopedSelection } from "@/lib/kanban/workflow-selection";
import { enqueueSettingsSave } from "@/lib/settings/settings-save-queue";
import {
  buildQueuedSettingsPayload,
  buildSettingsUpdatePayload,
} from "@/lib/settings/display-settings-payload";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useRepositories } from "@/hooks/domains/workspace/use-repositories";
import { useEnsureUserSettings } from "@/hooks/use-ensure-user-settings";
import { repositoryId, type Repository, type TaskPriority } from "@/lib/types/http";
import { TASK_PRIORITY_TOKENS } from "@/lib/tasks/task-priority";
import type { UserSettingsState } from "@/lib/state/slices/settings/types";
import type { KanbanSort } from "@/lib/kanban/kanban-sort";

type DisplaySettings = UserSettingsState;

type UseUserDisplaySettingsInput = {
  workspaceId: string | null;
  workflowId: string | null;
  onWorkspaceChange?: (workspaceId: string | null) => void;
  onWorkflowChange?: (workflowId: string | null) => void;
};

type CommitPayload = {
  workspaceId: string | null;
  workflowFilterIds: string[];
  repositoryIds: string[];
  preferredShell?: string | null;
  enablePreviewOnClick?: boolean;
  tasksListShowDetails?: boolean;
  kanbanViewMode?: string | null;
  hiddenWorkflowStepIds?: Record<string, string[]>;
  workflowIdsWithAutoHideEmptySteps?: string[];
  kanbanSort?: KanbanSort;
  kanbanPriorityFilterTokens?: TaskPriority[];
};

export function normalizeWorkflowIds(ids: string[]): string[] {
  return Array.from(new Set(ids)).sort();
}

export function normalizeHiddenStepIds(raw: Record<string, string[]>): Record<string, string[]> {
  const result: Record<string, string[]> = {};
  for (const [workflowId, ids] of Object.entries(raw)) {
    const sorted = Array.from(new Set(ids)).sort();
    if (sorted.length > 0) {
      result[workflowId] = sorted;
    }
  }
  return result;
}

function hiddenStepIdsEqual(
  a: Record<string, string[]> | undefined,
  b: Record<string, string[]> | undefined,
): boolean {
  const left = a ?? {};
  const right = b ?? {};
  const aKeys = Object.keys(left).sort();
  const bKeys = Object.keys(right).sort();
  if (aKeys.length !== bKeys.length) return false;
  return aKeys.every((key, i) => {
    if (key !== bKeys[i]) return false;
    const aIds = [...left[key]].sort();
    const bIds = [...right[key]].sort();
    return aIds.length === bIds.length && aIds.every((id, j) => id === bIds[j]);
  });
}

function normalizePriorityFilterTokens(tokens: TaskPriority[]): TaskPriority[] {
  const selected = new Set(tokens);
  return TASK_PRIORITY_TOKENS.filter((token) => selected.has(token));
}

function workflowIdsUnchanged(a: string[] | undefined, b: string[] | undefined): boolean {
  return normalizeWorkflowIds(a ?? []).join("\0") === normalizeWorkflowIds(b ?? []).join("\0");
}

function priorityFilterTokensUnchanged(
  a: TaskPriority[] | undefined,
  b: TaskPriority[] | undefined,
): boolean {
  return (
    normalizePriorityFilterTokens(a ?? []).join("\0") ===
    normalizePriorityFilterTokens(b ?? []).join("\0")
  );
}

/** @internal Exported for testing the snapshot-not-delta commit semantics. */
export function buildNormalizedSettings(
  next: CommitPayload,
  current: DisplaySettings,
): DisplaySettings {
  const workflowFilterIds = normalizeIds(next.workflowFilterIds);
  return {
    ...current,
    workspaceId: next.workspaceId,
    workflowId: workflowFilterIds.length === 1 ? workflowFilterIds[0] : null,
    workflowFilterIds,
    selectionWorkspaceId: next.workspaceId,
    repositoryIds: Array.from(new Set(next.repositoryIds)).sort(),
    preferredShell: next.preferredShell ?? current.preferredShell,
    enablePreviewOnClick: next.enablePreviewOnClick ?? current.enablePreviewOnClick,
    tasksListShowDetails: next.tasksListShowDetails ?? current.tasksListShowDetails,
    hiddenWorkflowStepIds: normalizeHiddenStepIds(
      next.hiddenWorkflowStepIds ?? current.hiddenWorkflowStepIds ?? {},
    ),
    workflowIdsWithAutoHideEmptySteps: normalizeWorkflowIds(
      next.workflowIdsWithAutoHideEmptySteps ?? current.workflowIdsWithAutoHideEmptySteps ?? [],
    ),
    kanbanSort: next.kanbanSort ?? current.kanbanSort,
    kanbanPriorityFilterTokens: normalizePriorityFilterTokens(
      next.kanbanPriorityFilterTokens ?? current.kanbanPriorityFilterTokens ?? [],
    ),
    loaded: true,
  };
}

export function isSettingsUnchanged(
  normalized: DisplaySettings,
  current: DisplaySettings,
): boolean {
  if (!current.loaded) return false;
  return (
    normalized.workspaceId === current.workspaceId &&
    normalized.workflowFilterIds.join("\0") === current.workflowFilterIds.join("\0") &&
    normalized.selectionWorkspaceId === current.selectionWorkspaceId &&
    normalized.enablePreviewOnClick === current.enablePreviewOnClick &&
    normalized.tasksListShowDetails === current.tasksListShowDetails &&
    normalized.repositoryIds.length === current.repositoryIds.length &&
    normalized.repositoryIds.every((id, index) => id === current.repositoryIds[index]) &&
    hiddenStepIdsEqual(normalized.hiddenWorkflowStepIds, current.hiddenWorkflowStepIds) &&
    workflowIdsUnchanged(
      normalized.workflowIdsWithAutoHideEmptySteps,
      current.workflowIdsWithAutoHideEmptySteps,
    ) &&
    normalized.kanbanSort === current.kanbanSort &&
    priorityFilterTokensUnchanged(
      normalized.kanbanPriorityFilterTokens,
      current.kanbanPriorityFilterTokens,
    )
  );
}

export { buildSettingsUpdatePayload };

function usePruneStaleRepositoryIds(
  userSettings: DisplaySettings,
  repositories: Repository[],
  commitSettings: (next: CommitPayload) => void,
) {
  useEffect(() => {
    if (!userSettings.loaded || repositories.length === 0) return;
    const repoIds = repositories.map((repo: Repository) => repo.id);
    const validIds = userSettings.repositoryIds.filter((id: string) =>
      repoIds.includes(repositoryId(id)),
    );
    const isSame =
      validIds.length === userSettings.repositoryIds.length &&
      validIds.every((id: string, index: number) => id === userSettings.repositoryIds[index]);
    if (!isSame) {
      queueMicrotask(() => {
        commitSettings({
          workspaceId: userSettings.workspaceId,
          workflowFilterIds: userSettings.workflowFilterIds,
          repositoryIds: validIds,
        });
      });
    }
  }, [
    commitSettings,
    repositories,
    userSettings.workflowFilterIds,
    userSettings.loaded,
    userSettings.repositoryIds,
    userSettings.workspaceId,
  ]);
}

function usePruneStaleWorkflowIds(
  userSettings: DisplaySettings,
  workspaceId: string | null,
  commitSettings: (next: CommitPayload) => void,
) {
  const items = useAppStore((state) => state.workflows.items);
  const hiddenLoaded = useAppStore((state) =>
    workspaceId ? state.workflows.hiddenLoadedByWorkspaceId?.[workspaceId] === true : false,
  );
  useEffect(() => {
    // The Tasks list owns its own scope; its option lists are not authoritative here.
    if (normalizePathname(window.location.pathname) === "/tasks") return;
    if (!userSettings.loaded || !hiddenLoaded || !workspaceId) return;
    const known = new Set(items.filter((wf) => wf.workspaceId === workspaceId).map((wf) => wf.id));
    const scoped = scopedSelection(
      userSettings.workflowFilterIds,
      userSettings.selectionWorkspaceId,
      workspaceId,
    );
    const valid = scoped.filter((id) => known.has(id));
    if (valid.length === scoped.length) return;
    queueMicrotask(() =>
      commitSettings({
        workspaceId: userSettings.workspaceId,
        workflowFilterIds: valid,
        repositoryIds: userSettings.repositoryIds,
      }),
    );
  }, [commitSettings, hiddenLoaded, items, userSettings, workspaceId]);
}

/** A local active-workspace change clears the selections; remote events never do. */
function useClearSelectionOnLocalWorkspaceChange(
  userSettings: DisplaySettings,
  workspaceId: string | null,
  commitSettings: (next: CommitPayload) => void,
) {
  const previousRef = useRef(workspaceId);
  useEffect(() => {
    const previous = previousRef.current;
    previousRef.current = workspaceId;
    if (!userSettings.loaded || !workspaceId || !previous || previous === workspaceId) return;
    if (userSettings.workspaceId === workspaceId) return;
    commitSettings({ workspaceId, workflowFilterIds: [], repositoryIds: [] });
  }, [commitSettings, userSettings.loaded, userSettings.workspaceId, workspaceId]);
}

function useScopedSelections(userSettings: DisplaySettings, workspaceId: string | null) {
  const { workflowFilterIds, repositoryIds, selectionWorkspaceId } = userSettings;
  return useMemo(
    () => ({
      scopedWorkflowIds: scopedSelection(workflowFilterIds, selectionWorkspaceId, workspaceId),
      scopedRepositoryIds: scopedSelection(repositoryIds, selectionWorkspaceId, workspaceId),
    }),
    [workflowFilterIds, repositoryIds, selectionWorkspaceId, workspaceId],
  );
}

export function useUserDisplaySettings({
  workspaceId,
  workflowId,
  onWorkspaceChange,
  onWorkflowChange,
}: UseUserDisplaySettingsInput) {
  const store = useAppStoreApi();
  const userSettings = useAppStore((state) => state.userSettings);
  const setUserSettings = useAppStore((state) => state.setUserSettings);
  const {
    repositories,
    isLoading: repositoriesLoading,
    isLoaded: repositoriesLoaded,
  } = useRepositories(workspaceId, true);
  const routeWorkflowId = useRouteWorkflowOverride();

  const settingsLoadedOnMountRef = useRef(userSettings.loaded);

  const commitSettings = useCallback(
    (next: CommitPayload) => {
      const current = store.getState().userSettings;
      const normalized = buildNormalizedSettings(next, current);
      if (isSettingsUnchanged(normalized, current)) return;
      setUserSettings(normalized);
      enqueueSettingsSave(() => buildQueuedSettingsPayload(store.getState().userSettings));
    },
    [setUserSettings, store],
  );

  useEnsureUserSettings();

  useEffect(() => {
    if (!userSettings.loaded) return;
    if (routeWorkflowId) return;
    if (settingsLoadedOnMountRef.current) return;
    settingsLoadedOnMountRef.current = true;
    if (userSettings.workspaceId && userSettings.workspaceId !== workspaceId) {
      onWorkspaceChange?.(userSettings.workspaceId);
    }
  }, [
    onWorkspaceChange,
    routeWorkflowId,
    userSettings.loaded,
    userSettings.workspaceId,
    workspaceId,
  ]);

  const { scopedWorkflowIds, scopedRepositoryIds } = useScopedSelections(userSettings, workspaceId);

  useEffect(() => {
    if (!userSettings.loaded || !(!userSettings.workspaceId && workspaceId)) return;
    queueMicrotask(() => {
      commitSettings({
        workspaceId,
        workflowFilterIds: userSettings.workflowFilterIds,
        repositoryIds: userSettings.repositoryIds,
      });
    });
  }, [
    commitSettings,
    userSettings.workflowFilterIds,
    userSettings.loaded,
    userSettings.repositoryIds,
    userSettings.workspaceId,
    workspaceId,
  ]);

  useEffect(() => {
    if (!userSettings.loaded) return;
    if (routeWorkflowId) return;
    if (settingsLoadedOnMountRef.current) return;
    const sole = scopedWorkflowIds.length === 1 ? scopedWorkflowIds[0] : null;
    if (sole && sole !== workflowId) onWorkflowChange?.(sole);
  }, [workflowId, onWorkflowChange, routeWorkflowId, scopedWorkflowIds, userSettings.loaded]);

  usePruneStaleRepositoryIds(userSettings, repositories, commitSettings);
  usePruneStaleWorkflowIds(userSettings, workspaceId, commitSettings);
  useClearSelectionOnLocalWorkspaceChange(userSettings, workspaceId, commitSettings);

  const allRepositoriesSelected = scopedRepositoryIds.length === 0;
  const selectedRepositoryIds = useMemo(
    () => mapSelectedRepositoryIds(repositories, scopedRepositoryIds, repositoriesLoaded),
    [repositories, scopedRepositoryIds, repositoriesLoaded],
  );

  const scopedSettings = useMemo(
    () => ({
      ...userSettings,
      workflowFilterIds: scopedWorkflowIds,
      repositoryIds: scopedRepositoryIds,
    }),
    [userSettings, scopedWorkflowIds, scopedRepositoryIds],
  );

  return {
    settings: scopedSettings,
    workflowFilterIds: scopedWorkflowIds,
    repositoryIds: scopedRepositoryIds,
    commitSettings,
    repositories,
    repositoriesLoading,
    allRepositoriesSelected,
    selectedRepositoryIds,
  };
}
