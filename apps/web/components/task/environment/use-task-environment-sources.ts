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
  loadRemoteEnvironment,
  type EnvFilesState,
  type RemoteEnvironment,
} from "./environment-remote";
import { LOADING_PROFILES, loadProfileSources, type ProfileSources } from "./environment-profiles";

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
function useReloadableLoad<T>(initial: T, load: (() => Promise<T>) | null, reloadToken: number): T {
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

/** Every environment source of a task session, grouped for the Environment panel. */
export function useTaskEnvironmentSources(sessionId: string | null): TaskEnvironmentSources {
  const { session, taskId, workspaceId } = useSessionIdentity(sessionId);
  const roots = useEnvironmentRoots(sessionId);
  const { repositories, refresh: refreshRepositories } = useRepositories(
    workspaceId,
    Boolean(workspaceId),
  );
  const global = useSecrets("global");
  const [reloadToken, setReloadToken] = useState(0);
  const reload = useCallback(() => {
    setReloadToken((token) => token + 1);
    void refreshRepositories();
  }, [refreshRepositories]);
  useReloadOnVisible(reload);

  const workspaceSecrets = useWorkspaceSecrets(workspaceId, reloadToken);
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
  const remote = useReloadableLoad(LOADING_REMOTE, loadRemote, reloadToken);
  const executorProfileId = session?.executor_profile_id;
  const agentProfileId = session?.agent_profile_id;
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
        [...globalSecrets.items, ...workspaceSecrets.items],
        remote.conflicts,
      ),
    [roots, repositories, globalSecrets.items, workspaceSecrets.items, remote.conflicts],
  );
  const envFileGroups = useMemo(
    () => buildEnvFileGroups(remote.envFiles.files, roots),
    [remote.envFiles.files, roots],
  );

  return {
    sessionId,
    taskId,
    workspaceId,
    taskEnvironmentId: session?.task_environment_id ?? null,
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
    reload,
  };
}
