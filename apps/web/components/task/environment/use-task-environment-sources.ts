"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useRepositories } from "@/hooks/domains/workspace/use-repositories";
import { listSecrets } from "@/lib/api/domains/secrets-api";
import { getRepositoryActiveSessionCountAction } from "@/app/actions/workspaces";
import { getWebSocketClient } from "@/lib/ws/connection";
import { retryTaskEnvironmentFreshness } from "@/lib/state/task-environment-freshness";
import type { AppState } from "@/lib/state/store";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { TaskEnvironmentConflict, TaskEnvironmentSource } from "@/lib/types/task-environment";
import {
  buildRepositoryBindingGroups,
  type EnvironmentRepositoryRoot,
  type RepositoryBindingGroup,
  type SecretMetadataStatus,
} from "./environment-sources-model";
import { loadRemoteEnvironment, type RemoteEnvironment } from "./environment-remote";
import { LOADING_PENDING, type PendingState } from "./environment-pending";
import {
  loadAgentProfileSource,
  loadExecutorProfileSource,
  type ProfileSource,
} from "./environment-profiles";
import {
  environmentReloadKey,
  subscribeEnvironmentRefresh,
  type RefreshTargets,
} from "./environment-live-refresh";

export type SecretMetadataState = {
  items: SecretListItem[];
  status: SecretMetadataStatus;
};

export type TaskEnvironmentSources = {
  sessionId: string | null;
  taskId: string | null;
  workspaceId: string | null;
  roots: EnvironmentRepositoryRoot[];
  repositoriesLoaded: boolean;
  bindingGroups: RepositoryBindingGroup[];
  activeSessionCounts: Record<string, number>;
  secretMetadata: SecretMetadataState;
  conflicts: TaskEnvironmentConflict[];
  sources: TaskEnvironmentSource[];
  conflictsUnavailable: boolean;
  profiles: { executor: ProfileSource; agent: ProfileSource };
  pending: PendingState;
  reload: () => void;
  retryConflicts: () => void;
  retryPending: () => void;
  retryRepositories: () => void;
  retrySecretMetadata: () => void;
  retryExecutorProfile: () => void;
  retryAgentProfile: () => void;
};

const LOADING_SECRETS: SecretMetadataState = { items: [], status: "loading" };
const EMPTY_ACTIVE_SESSION_COUNTS: Record<string, number> = {};
type AttachedRepository = NonNullable<
  NonNullable<AppState["kanban"]["tasks"][number]>["repositories"]
>[number];
const EMPTY_ATTACHED_REPOSITORIES: AttachedRepository[] = [];
const LOADING_PROFILE: ProfileSource = { status: "loading" };
const LOADING_REMOTE: RemoteEnvironment = {
  conflicts: [],
  sources: [],
  conflictsUnavailable: false,
};

/** Resolves after each reload token; ignores results of superseded loads. */
function useReloadableLoad<T>(
  initial: T,
  load: (() => Promise<T>) | null,
  reloadToken: number | string,
): T {
  const [value, setValue] = useState<T>(initial);
  useEffect(() => {
    if (!load) return;
    let cancelled = false;
    setValue(initial);
    load()
      .then((next) => {
        if (!cancelled) setValue(next);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [initial, load, reloadToken]);
  return value;
}

function useBindableSecretMetadata(workspaceId: string | null, reloadToken: number) {
  const load = useMemo(
    () =>
      workspaceId
        ? async (): Promise<SecretMetadataState> => {
            try {
              const items = await listSecrets({
                scope: "workspace",
                workspaceId,
                includeGlobal: true,
                includeOrg: true,
                cache: "no-store",
              });
              return { items: items ?? [], status: "ready" };
            } catch {
              return { items: [], status: "not_visible" };
            }
          }
        : async () => ({ items: [], status: "ready" as const }),
    [workspaceId],
  );
  return useReloadableLoad(LOADING_SECRETS, load, reloadToken);
}

function useActiveSessionCounts(
  repositoryIds: string[],
  reloadToken: number,
): Record<string, number> {
  const key = repositoryIds.join(",");
  const load = useMemo(
    () =>
      key
        ? async () => {
            const ids = key.split(",");
            const results = await Promise.allSettled(
              ids.map((id) => getRepositoryActiveSessionCountAction(id)),
            );
            const counts: Record<string, number> = {};
            results.forEach((result, index) => {
              if (result.status === "fulfilled") {
                counts[ids[index]] = result.value.active_session_count;
              }
            });
            return counts;
          }
        : null,
    [key],
  );
  return useReloadableLoad(EMPTY_ACTIVE_SESSION_COUNTS, load, reloadToken);
}

function useEnvironmentRoots(
  taskId: string | null,
  repositories: { id: string; name: string }[],
): EnvironmentRepositoryRoot[] {
  const attachedRepositories = useAppStore((state) => {
    if (!taskId) return EMPTY_ATTACHED_REPOSITORIES;
    return (
      state.kanban?.tasks?.find((task) => task.id === taskId)?.repositories ??
      EMPTY_ATTACHED_REPOSITORIES
    );
  });
  const repositoryNames = useMemo(
    () => new Map(repositories.map((repository) => [repository.id, repository.name])),
    [repositories],
  );
  return useMemo(
    () =>
      [...attachedRepositories]
        .sort((left, right) => left.position - right.position)
        .map((repository) => ({
          repositoryId: repository.repository_id,
          repositoryName: repositoryNames.get(repository.repository_id) ?? repository.repository_id,
        })),
    [attachedRepositories, repositoryNames],
  );
}

/** Changes whenever a binding of a task repository changes, so derived conflicts re-run. */
function attachedBindingsKey(
  roots: EnvironmentRepositoryRoot[],
  repositories: { id: string; secret_bindings?: { key: string; secret_id: string }[] | null }[],
): string {
  const ids = new Set(roots.map((root) => root.repositoryId));
  return JSON.stringify(
    repositories
      .filter((repository) => ids.has(repository.id))
      .map((repository) => [repository.id, repository.secret_bindings ?? []]),
  );
}

function useReloadOnVisible(reload: () => void) {
  useEffect(() => {
    const onVisibility = () => {
      if (document.visibilityState === "visible") reload();
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => document.removeEventListener("visibilitychange", onVisibility);
  }, [reload]);
}

function useSessionIdentity(sessionId: string | null) {
  const session = useAppStore((state) =>
    sessionId ? (state.taskSessions.items[sessionId] ?? null) : null,
  );
  const taskId = session?.task_id ?? null;
  const workspaceId = useAppStore((state) =>
    taskId
      ? (state.taskOverview.byId[taskId]?.workspaceId ?? state.workspaces.activeId)
      : state.workspaces.activeId,
  );
  return { session, taskId, workspaceId: workspaceId ?? null };
}

function useEnvironmentReloadActions(
  sessionId: string | null,
  store: ReturnType<typeof useAppStoreApi>,
  refreshRepositories: () => void | Promise<void>,
) {
  const [reloadToken, setReloadToken] = useState(0);
  const [conflictRetry, setConflictRetry] = useState(0);
  const [secretRetry, setSecretRetry] = useState(0);
  const [executorRetry, setExecutorRetry] = useState(0);
  const [agentRetry, setAgentRetry] = useState(0);
  const retryConflicts = useCallback(() => setConflictRetry((value) => value + 1), []);
  const retrySecretMetadata = useCallback(() => setSecretRetry((value) => value + 1), []);
  const retryExecutorProfile = useCallback(() => setExecutorRetry((value) => value + 1), []);
  const retryAgentProfile = useCallback(() => setAgentRetry((value) => value + 1), []);
  const retryPending = useCallback(() => {
    if (sessionId) void retryTaskEnvironmentFreshness(store, sessionId);
  }, [sessionId, store]);
  const retryRepositories = useCallback(() => void refreshRepositories(), [refreshRepositories]);
  const reload = useCallback(() => {
    setReloadToken((token) => token + 1);
    void refreshRepositories();
    retryConflicts();
    retrySecretMetadata();
    retryExecutorProfile();
    retryAgentProfile();
  }, [
    refreshRepositories,
    retryAgentProfile,
    retryConflicts,
    retryExecutorProfile,
    retrySecretMetadata,
  ]);

  return {
    reloadToken,
    conflictRetry,
    secretRetry,
    executorRetry,
    agentRetry,
    retryConflicts,
    retrySecretMetadata,
    retryExecutorProfile,
    retryAgentProfile,
    retryPending,
    retryRepositories,
    reload,
  };
}

function useProfileSources(
  { executorProfileId, agentProfileId, executionProfileId }: RefreshTargets,
  reloadToken: number,
  executorRetry: number,
  agentRetry: number,
) {
  const executorLoad = useMemo(
    () => () => loadExecutorProfileSource(executorProfileId),
    [executorProfileId],
  );
  const agentLoad = useMemo(
    () => () => loadAgentProfileSource(agentProfileId, executionProfileId),
    [agentProfileId, executionProfileId],
  );
  return {
    executor: useReloadableLoad(LOADING_PROFILE, executorLoad, reloadToken + executorRetry),
    agent: useReloadableLoad(LOADING_PROFILE, agentLoad, reloadToken + agentRetry),
  };
}

function usePendingForSession(sessionId: string | null): PendingState {
  return (
    useAppStore((state) =>
      sessionId ? state.environmentFreshnessBySession[sessionId] : undefined,
    ) ?? LOADING_PENDING
  );
}

function useRefreshForTargets(targets: RefreshTargets, reload: () => void): void {
  useEffect(() => {
    const client = getWebSocketClient();
    if (!client) return;
    return subscribeEnvironmentRefresh(client, targets, reload);
  }, [targets, reload]);
}

/** Every authorized source for the active task session, grouped for Environment. */
export function useTaskEnvironmentSources(sessionId: string | null): TaskEnvironmentSources {
  const store = useAppStoreApi();
  const { session, taskId, workspaceId } = useSessionIdentity(sessionId);
  const {
    repositories,
    isLoaded: repositoriesLoaded,
    refresh: refreshRepositories,
  } = useRepositories(workspaceId, Boolean(workspaceId));
  const roots = useEnvironmentRoots(taskId, repositories);
  const reloadActions = useEnvironmentReloadActions(sessionId, store, refreshRepositories);
  const {
    reloadToken,
    conflictRetry,
    secretRetry,
    executorRetry,
    agentRetry,
    retryConflicts,
    retrySecretMetadata,
    retryExecutorProfile,
    retryAgentProfile,
    retryPending,
    retryRepositories,
    reload,
  } = reloadActions;
  useReloadOnVisible(reload);

  const secretMetadata = useBindableSecretMetadata(workspaceId, reloadToken + secretRetry);
  const loadRemote = useMemo(
    () =>
      sessionId
        ? () => {
            const client = getWebSocketClient();
            return client
              ? loadRemoteEnvironment(client, sessionId)
              : Promise.resolve({ conflicts: [], sources: [], conflictsUnavailable: true });
          }
        : null,
    [sessionId],
  );
  const bindingsKey = attachedBindingsKey(roots, repositories);
  const environmentKey = environmentReloadKey({
    sessionState: session?.state,
    taskEnvironmentId: session?.task_environment_id ?? null,
  });
  // A new dynamic selection changes which profile the conflict check reads.
  const executionProfileId = session?.execution_profile_id;
  const remoteKey = `${reloadToken}:${conflictRetry}:${bindingsKey}:${environmentKey}:${executionProfileId ?? ""}`;
  const remote = useReloadableLoad(LOADING_REMOTE, loadRemote, remoteKey);
  const pending = usePendingForSession(sessionId);
  const executorProfileId = session?.executor_profile_id;
  const agentProfileId = session?.agent_profile_id;
  const repositoryIds = useMemo(() => roots.map((root) => root.repositoryId), [roots]);
  const targets = useMemo<RefreshTargets>(
    () => ({
      executorProfileId,
      agentProfileId,
      executionProfileId,
      workspaceId: workspaceId ?? undefined,
      repositoryIds,
    }),
    [agentProfileId, executionProfileId, executorProfileId, repositoryIds, workspaceId],
  );
  useRefreshForTargets(targets, reload);
  const profiles = useProfileSources(targets, reloadToken, executorRetry, agentRetry);
  const activeSessionCounts = useActiveSessionCounts(repositoryIds, reloadToken);
  const bindingGroups = useMemo(
    () =>
      buildRepositoryBindingGroups(roots, repositories, secretMetadata.items, remote.conflicts, {
        secretStatus: secretMetadata.status,
        repositoriesLoaded,
        sources: remote.sources,
      }),
    [roots, repositories, bindingsKey, secretMetadata, remote.conflicts, remote.sources],
  );

  return {
    sessionId,
    taskId,
    workspaceId,
    roots,
    repositoriesLoaded,
    bindingGroups,
    activeSessionCounts,
    secretMetadata,
    conflicts: remote.conflicts,
    sources: remote.sources,
    conflictsUnavailable: remote.conflictsUnavailable,
    profiles,
    pending,
    reload,
    retryConflicts,
    retryPending,
    retryRepositories,
    retrySecretMetadata,
    retryExecutorProfile,
    retryAgentProfile,
  };
}
