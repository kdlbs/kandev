"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { useTaskRepositoryRootsForSession } from "@/hooks/domains/session/use-task-repository-roots";
import { useRepositories } from "@/hooks/domains/workspace/use-repositories";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import { listSecrets } from "@/lib/api/domains/secrets-api";
import { getRepositoryActiveSessionCountAction } from "@/app/actions/workspaces";
import { getWebSocketClient } from "@/lib/ws/connection";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { TaskEnvironmentConflict } from "@/lib/types/task-environment";
import {
  buildEnvFileGroups,
  buildRepositoryBindingGroups,
  type EnvFileGroup,
  type EnvironmentRepositoryRoot,
  type RepositoryBindingGroup,
} from "./environment-sources-model";
import {
  LOADING_ENV_FILES,
  loadEnvironmentPending,
  loadRemoteEnvironment,
  type EnvFilesState,
  type RemoteEnvironment,
} from "./environment-remote";
import { LOADING_PROFILES, loadProfileSources, type ProfileSources } from "./environment-profiles";
import { LOADING_PENDING, UNAVAILABLE_PENDING, type PendingState } from "./environment-pending";
import { subscribeEnvironmentRefresh, type RefreshTargets } from "./environment-live-refresh";

export type SecretListState = {
  items: SecretListItem[];
  status: "loading" | "ready" | "not_visible";
};

export type TaskEnvironmentSources = {
  sessionId: string | null;
  taskId: string | null;
  workspaceId: string | null;
  taskEnvironmentId: string | null;
  roots: EnvironmentRepositoryRoot[];
  bindingGroups: RepositoryBindingGroup[];
  activeSessionCounts: Record<string, number>;
  workspaceSecrets: SecretListState;
  globalSecrets: SecretListState;
  envFiles: EnvFilesState;
  envFileGroups: EnvFileGroup[];
  conflicts: TaskEnvironmentConflict[];
  conflictsUnavailable: boolean;
  profiles: ProfileSources;
  /** Reset-needed keys of the running session. */
  pending: PendingState;
  reload: () => void;
};

const LOADING_REMOTE: RemoteEnvironment = {
  envFiles: LOADING_ENV_FILES,
  conflicts: [],
  conflictsUnavailable: false,
};

const UNAVAILABLE_REMOTE: RemoteEnvironment = {
  envFiles: { status: "unavailable", truncated: false, files: [] },
  conflicts: [],
  conflictsUnavailable: true,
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
    load()
      .then((next) => {
        if (!cancelled) setValue(next);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [load, reloadToken]);
  return value;
}

function useWorkspaceSecrets(workspaceId: string | null, reloadToken: number): SecretListState {
  const load = useMemo(
    () =>
      workspaceId
        ? (): Promise<SecretListState> =>
            listSecrets({ scope: "workspace", workspaceId, cache: "no-store" })
              .then((items): SecretListState => ({ items: items ?? [], status: "ready" }))
              .catch((): SecretListState => ({ items: [], status: "not_visible" }))
        : null,
    [workspaceId],
  );
  return useReloadableLoad<SecretListState>({ items: [], status: "loading" }, load, reloadToken);
}

/** Every secret a repository binding may reference, including Org secrets the workspace can use. */
function useBindableSecrets(workspaceId: string | null, reloadToken: number): SecretListItem[] {
  const load = useMemo(
    () =>
      workspaceId
        ? () =>
            listSecrets({
              scope: "workspace",
              workspaceId,
              includeGlobal: true,
              includeOrg: true,
              cache: "no-store",
            }).then((items) => items ?? [])
        : null,
    [workspaceId],
  );
  return useReloadableLoad<SecretListItem[]>([], load, reloadToken);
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
  return useReloadableLoad<Record<string, number>>({}, load, reloadToken);
}

function useEnvironmentRoots(sessionId: string | null): EnvironmentRepositoryRoot[] {
  const { roots } = useTaskRepositoryRootsForSession(sessionId);
  return useMemo(
    () =>
      roots.map((root) => ({
        repositoryId: root.repositoryId,
        repositoryName: root.repositoryName,
        trackerName: root.trackerName,
      })),
    [roots],
  );
}

/** Re-reads the shared Global secret inventory into the store. */
function useRefreshGlobalSecrets() {
  const setSecrets = useAppStore((state) => state.setSecrets);
  return useCallback(() => {
    listSecrets({ cache: "no-store" })
      .then((items) => setSecrets(items ?? []))
      .catch(() => undefined);
  }, [setSecrets]);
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

/**
 * The reset-needed check. Besides the panel's own reload triggers it re-runs
 * when the session state or the task environment identity changes, so a reset
 * relaunch clears the marks.
 */
function useEnvironmentPendingState(
  sessionId: string | null,
  reloadKey: string,
  sessionState: string | undefined,
  taskEnvironmentId: string | null,
): PendingState {
  const load = useMemo(
    () =>
      sessionId
        ? () => {
            const client = getWebSocketClient();
            return client
              ? loadEnvironmentPending(client, sessionId)
              : Promise.resolve(UNAVAILABLE_PENDING);
          }
        : null,
    [sessionId],
  );
  return useReloadableLoad(
    LOADING_PENDING,
    load,
    `${reloadKey}:${sessionState ?? ""}:${taskEnvironmentId ?? ""}`,
  );
}

/** Reloads on profile and secret change events made elsewhere. */
function useLiveRefresh({ executorProfileId, agentProfileId }: RefreshTargets, reload: () => void) {
  useEffect(() => {
    const client = getWebSocketClient();
    if (!client) return;
    return subscribeEnvironmentRefresh(client, { executorProfileId, agentProfileId }, reload);
  }, [executorProfileId, agentProfileId, reload]);
}

/** Every environment source of a task session, grouped for the Environment panel. */
export function useTaskEnvironmentSources(sessionId: string | null): TaskEnvironmentSources {
  const { session, taskId, workspaceId } = useSessionIdentity(sessionId);
  const roots = useEnvironmentRoots(sessionId);
  const { repositories, refresh: refreshRepositories } = useRepositories(
    workspaceId,
    Boolean(workspaceId),
  );
  const global = useSecrets("global");
  const refreshGlobalSecrets = useRefreshGlobalSecrets();
  const [reloadToken, setReloadToken] = useState(0);
  const reload = useCallback(() => {
    setReloadToken((token) => token + 1);
    void refreshRepositories();
    refreshGlobalSecrets();
  }, [refreshRepositories, refreshGlobalSecrets]);
  useReloadOnVisible(reload);

  const workspaceSecrets = useWorkspaceSecrets(workspaceId, reloadToken);
  const bindableSecrets = useBindableSecrets(workspaceId, reloadToken);
  const loadRemote = useMemo(
    () =>
      sessionId
        ? () => {
            const client = getWebSocketClient();
            return client
              ? loadRemoteEnvironment(client, sessionId)
              : Promise.resolve(UNAVAILABLE_REMOTE);
          }
        : null,
    [sessionId],
  );
  const bindingsKey = attachedBindingsKey(roots, repositories);
  const remote = useReloadableLoad(LOADING_REMOTE, loadRemote, `${reloadToken}:${bindingsKey}`);
  const taskEnvironmentId = session?.task_environment_id ?? null;
  const pending = useEnvironmentPendingState(
    sessionId,
    `${reloadToken}:${bindingsKey}`,
    session?.state,
    taskEnvironmentId,
  );
  const executorProfileId = session?.executor_profile_id;
  const agentProfileId = session?.agent_profile_id;
  useLiveRefresh({ executorProfileId, agentProfileId }, reload);
  const loadProfiles = useMemo(
    () => () => loadProfileSources(executorProfileId, agentProfileId),
    [executorProfileId, agentProfileId],
  );
  const profiles = useReloadableLoad(LOADING_PROFILES, loadProfiles, reloadToken);
  const repositoryIds = useMemo(() => roots.map((root) => root.repositoryId), [roots]);
  const activeSessionCounts = useActiveSessionCounts(repositoryIds, reloadToken);

  const globalSecrets = useMemo<SecretListState>(() => {
    if (global.error) return { items: [], status: "not_visible" };
    return { items: global.items, status: global.loaded ? "ready" : "loading" };
  }, [global.error, global.items, global.loaded]);
  const bindingGroups = useMemo(
    () =>
      buildRepositoryBindingGroups(
        roots,
        repositories,
        [...bindableSecrets, ...globalSecrets.items, ...workspaceSecrets.items],
        remote.conflicts,
      ),
    [
      roots,
      repositories,
      bindableSecrets,
      globalSecrets.items,
      workspaceSecrets.items,
      remote.conflicts,
    ],
  );
  const envFileGroups = useMemo(
    () => buildEnvFileGroups(remote.envFiles.files, roots),
    [remote.envFiles.files, roots],
  );

  return {
    sessionId,
    taskId,
    workspaceId,
    taskEnvironmentId,
    roots,
    bindingGroups,
    activeSessionCounts,
    workspaceSecrets,
    globalSecrets,
    envFiles: remote.envFiles,
    envFileGroups,
    conflicts: remote.conflicts,
    conflictsUnavailable: remote.conflictsUnavailable,
    profiles,
    pending,
    reload,
  };
}
