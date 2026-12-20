import { useCallback, useEffect, useState, type Dispatch, type SetStateAction } from "react";
import type {
  TaskDeletePreflightScope,
  TaskWorkspaceCleanup,
  DeleteTaskParams,
} from "@/lib/api/domains/kanban-api";
import { getTaskDeletePreflight } from "@/lib/api";
import { resolveTaskDeleteKeepFilesState } from "@/lib/task-delete-keep-files";

export type TaskDeletePreflightStatus = "idle" | "loading" | "resolved" | "error";

export type TaskDeletePreflightResult = {
  status: TaskDeletePreflightStatus;
  workspaceInspection?: "complete" | "unknown" | "not_requested";
  requiresDiscardConsent: boolean;
  confirmationId: string;
  scope?: TaskDeletePreflightScope;
  hideKeepFiles: boolean;
  effectiveKeepFiles: boolean;
  requestKey: string;
  scopeKey: string;
  retry: () => void;
};

type StoredPreflightResult = {
  key: string;
  scopeKey?: string;
  status: TaskDeletePreflightStatus;
  workspaceInspection?: "complete" | "unknown" | "not_requested";
  requiresDiscardConsent: boolean;
  confirmationId: string;
  scope?: TaskDeletePreflightScope;
};

type CachedPreflightScope = {
  scope: TaskDeletePreflightScope;
  requiresDiscardConsent: boolean;
  workspaceInspection?: "complete" | "unknown" | "not_requested";
};

type PreflightScopeCache = Map<string, CachedPreflightScope>;
type PreflightScopeSummary = Omit<CachedPreflightScope, "scope"> & {
  scope?: TaskDeletePreflightScope;
};

export function useTaskDeletePreflight(
  open: boolean,
  taskId?: string,
  taskIds?: string[],
  cascade = false,
  options: {
    discardWorktreeChanges?: boolean;
    keepFiles?: boolean;
    workspaceCleanup?: TaskWorkspaceCleanup;
    allowUnverifiedWorkspaceChanges?: boolean;
  } = {},
): TaskDeletePreflightResult {
  const {
    discardWorktreeChanges = false,
    workspaceCleanup = "delete",
    allowUnverifiedWorkspaceChanges = false,
    keepFiles,
  } = options;
  const requestIds = taskIds ?? (taskId ? [taskId] : []);
  const scopeKey = JSON.stringify({ ids: requestIds, cascade });
  const [scopeCache, setScopeCache] = useState<PreflightScopeCache>(() => new Map());
  const selectedKeepFiles = keepFiles ?? workspaceCleanup === "retain";
  const cachedSummary = scopeCache.get(scopeKey);
  const effectiveWorkspaceCleanup = getEffectiveWorkspaceCleanup({
    keepFiles,
    selectedKeepFiles,
    workspaceCleanup,
    scope: cachedSummary?.scope,
    requiresDiscardConsent: cachedSummary?.requiresDiscardConsent ?? false,
    workspaceInspection: cachedSummary?.workspaceInspection,
  });
  const idsKey = JSON.stringify({
    ids: requestIds,
    cascade,
    discardWorktreeChanges,
    workspaceCleanup: effectiveWorkspaceCleanup,
    allowUnverifiedWorkspaceChanges,
  });
  const { result, requestKey, retry } = usePreflightRequest({
    open,
    requestIds,
    cascade,
    idsKey,
    scopeKey,
    discardWorktreeChanges,
    effectiveWorkspaceCleanup,
    allowUnverifiedWorkspaceChanges,
    setScopeCache,
  });
  const visibleSummary = getVisiblePreflightSummary(scopeKey, result, scopeCache);
  return buildVisiblePreflightResult({
    open,
    requestKey,
    scopeKey,
    result,
    cachedScope: scopeCache.get(scopeKey)?.scope,
    selectedKeepFiles,
    visibleSummary,
    retry,
  });
}

function getEffectiveWorkspaceCleanup({
  keepFiles,
  selectedKeepFiles,
  workspaceCleanup,
  scope,
  requiresDiscardConsent,
  workspaceInspection,
}: {
  keepFiles: boolean | undefined;
  selectedKeepFiles: boolean;
  workspaceCleanup: TaskWorkspaceCleanup;
  scope?: TaskDeletePreflightScope;
  requiresDiscardConsent: boolean;
  workspaceInspection?: StoredPreflightResult["workspaceInspection"];
}): TaskWorkspaceCleanup {
  if (keepFiles === undefined) return workspaceCleanup;
  const state = resolveTaskDeleteKeepFilesState(
    selectedKeepFiles,
    scope,
    requiresDiscardConsent,
    workspaceInspection,
  );
  return state.effectiveKeepFiles ? "retain" : "delete";
}

function usePreflightRequest({
  open,
  requestIds,
  cascade,
  idsKey,
  scopeKey,
  discardWorktreeChanges,
  effectiveWorkspaceCleanup,
  allowUnverifiedWorkspaceChanges,
  setScopeCache,
}: {
  open: boolean;
  requestIds: string[];
  cascade: boolean;
  idsKey: string;
  scopeKey: string;
  discardWorktreeChanges: boolean;
  effectiveWorkspaceCleanup: TaskWorkspaceCleanup;
  allowUnverifiedWorkspaceChanges: boolean;
  setScopeCache: Dispatch<SetStateAction<PreflightScopeCache>>;
}) {
  const [retryVersion, setRetryVersion] = useState(0);
  const requestKey = `${idsKey}:${retryVersion}`;
  const [result, setResult] = useState<StoredPreflightResult>(emptyPreflight());

  useEffect(() => {
    if (!open) {
      setResult(emptyPreflight());
      return;
    }
    if (requestIds.length === 0) {
      setResult(emptyPreflight(requestKey, "error"));
      return;
    }
    let cancelled = false;
    setResult(emptyPreflight(requestKey, "loading"));
    requestPreflight(requestIds, cascade, {
      workspaceCleanup: effectiveWorkspaceCleanup,
      discardWorktreeChanges,
      allowUnverifiedWorkspaceChanges,
    })
      .then((response) => {
        if (cancelled) return;
        const scope = response.scope;
        if (scope) {
          setScopeCache((current) => {
            const previous = current.get(scopeKey);
            const retainPreview = response.workspace_inspection === "not_requested";
            return new Map(current).set(scopeKey, {
              scope,
              requiresDiscardConsent:
                retainPreview && previous
                  ? previous.requiresDiscardConsent
                  : response.requires_discard_consent,
              workspaceInspection:
                retainPreview && previous
                  ? previous.workspaceInspection
                  : response.workspace_inspection,
            });
          });
        }
        setResult({
          key: requestKey,
          scopeKey,
          status: "resolved",
          requiresDiscardConsent: response.requires_discard_consent,
          confirmationId: response.confirmation_id,
          workspaceInspection: response.workspace_inspection,
          scope,
        });
      })
      .catch(() => {
        if (!cancelled) {
          setResult(emptyPreflight(requestKey, "error"));
        }
      });
    return () => {
      cancelled = true;
    };
    // taskId / taskIds intentionally excluded; idsKey is their stable summary.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, requestKey]);

  const retry = useCallback(() => setRetryVersion((version) => version + 1), []);
  return { result, requestKey, retry };
}

function getVisiblePreflightSummary(
  scopeKey: string,
  result: StoredPreflightResult,
  scopeCache: PreflightScopeCache,
): PreflightScopeSummary {
  const cachedSummary = scopeCache.get(scopeKey);
  if (result.scopeKey !== scopeKey) {
    return {
      scope: cachedSummary?.scope,
      requiresDiscardConsent: cachedSummary?.requiresDiscardConsent ?? false,
      workspaceInspection: cachedSummary?.workspaceInspection,
    };
  }
  const retainPreview = result.workspaceInspection === "not_requested";
  return {
    scope: result.scope ?? cachedSummary?.scope,
    requiresDiscardConsent:
      retainPreview && cachedSummary
        ? cachedSummary.requiresDiscardConsent
        : result.requiresDiscardConsent,
    workspaceInspection:
      retainPreview && cachedSummary
        ? cachedSummary.workspaceInspection
        : (result.workspaceInspection ?? cachedSummary?.workspaceInspection),
  };
}

function buildVisiblePreflightResult({
  open,
  requestKey,
  scopeKey,
  result,
  cachedScope,
  selectedKeepFiles,
  visibleSummary,
  retry,
}: {
  open: boolean;
  requestKey: string;
  scopeKey: string;
  result: StoredPreflightResult;
  cachedScope?: TaskDeletePreflightScope;
  selectedKeepFiles: boolean;
  visibleSummary: PreflightScopeSummary;
  retry: () => void;
}): TaskDeletePreflightResult {
  const visibleKeepFilesState = resolveTaskDeleteKeepFilesState(
    selectedKeepFiles,
    visibleSummary.scope,
    visibleSummary.requiresDiscardConsent,
    visibleSummary.workspaceInspection,
  );
  if (!open || result.key !== requestKey) {
    return {
      status: "idle",
      requiresDiscardConsent: false,
      confirmationId: "",
      workspaceInspection: open ? visibleSummary.workspaceInspection : undefined,
      scope: open ? visibleSummary.scope : undefined,
      hideKeepFiles: open && visibleKeepFilesState.hideKeepFiles,
      effectiveKeepFiles: open && visibleKeepFilesState.effectiveKeepFiles,
      requestKey,
      scopeKey,
      retry,
    };
  }
  return {
    status: result.status,
    requiresDiscardConsent: result.requiresDiscardConsent,
    confirmationId: result.confirmationId,
    workspaceInspection: result.workspaceInspection,
    scope: result.scope ?? cachedScope,
    hideKeepFiles: visibleKeepFilesState.hideKeepFiles,
    effectiveKeepFiles: visibleKeepFilesState.effectiveKeepFiles,
    requestKey,
    scopeKey,
    retry,
  };
}

function emptyPreflight(
  key = "",
  status: TaskDeletePreflightStatus = "idle",
): StoredPreflightResult {
  return { key, status, requiresDiscardConsent: false, confirmationId: "" };
}
function requestPreflight(ids: string[], cascade: boolean, options: DeleteTaskParams) {
  if (options.workspaceCleanup === "retain")
    return getTaskDeletePreflight(ids, cascade, false, undefined, { workspaceCleanup: "retain" });
  if (options.allowUnverifiedWorkspaceChanges)
    return getTaskDeletePreflight(ids, cascade, options.discardWorktreeChanges, undefined, {
      workspaceCleanup: "delete",
      allowUnverifiedWorkspaceChanges: true,
    });
  return getTaskDeletePreflight(ids, cascade, options.discardWorktreeChanges);
}
