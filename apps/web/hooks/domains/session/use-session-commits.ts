import { useEffect, useRef } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import type { SessionCommit } from "@/lib/state/slices/session-runtime/types";
import { useSessionRead } from "./use-session-read";
import { getWebSocketClient } from "@/lib/ws/connection";
import { SESSION_GIT_READ_TIMEOUT_MS, withSessionGitReadRetry } from "./session-git-read";
import { useSessionGitReadDelay } from "./session-git-pressure";
import { isSessionGitReadPaused } from "@/lib/session-recovery-flow";

export function useSessionCommits(sessionId: string | null) {
  const store = useAppStoreApi();
  const backgroundDelay = useSessionGitReadDelay(sessionId);
  const paused = useAppStore((state) =>
    sessionId ? isSessionGitReadPaused(state.taskSessions.items[sessionId]) : false,
  );
  const pausedRef = useRef(paused);
  pausedRef.current = paused;
  const wasPausedRef = useRef(false);
  const envKey = useAppStore((state) =>
    sessionId ? (state.environmentIdBySessionId[sessionId] ?? sessionId) : null,
  );
  const commits = useAppStore((state) =>
    envKey ? state.sessionCommits.byEnvironmentId[envKey] : undefined,
  );
  const refetchTrigger = useAppStore((state) =>
    envKey ? (state.sessionCommits.refetchTrigger[envKey] ?? 0) : 0,
  );
  const { read, snapshot, scope } = useSessionRead<SessionCommit[]>(
    sessionId && envKey
      ? {
          resource: "commits",
          key: JSON.stringify([sessionId, envKey]),
          environmentId: envKey,
          sessionId,
          backgroundDelay: () => backgroundDelay,
          onLoading: (loading) => store.getState().setSessionCommitsLoading(sessionId, loading),
          fetch: withSessionGitReadRetry(
            async (isCurrent) => {
              const commitsBeforeRead = store.getState().sessionCommits.byEnvironmentId[envKey];
              const response = await getWebSocketClient()!.request<{
                commits?: SessionCommit[];
                ready?: boolean;
                reason?: string;
              }>("session.git.commits", { session_id: sessionId }, SESSION_GIT_READ_TIMEOUT_MS);
              if (!isCurrent()) return {};
              if (store.getState().sessionCommits.byEnvironmentId[envKey] !== commitsBeforeRead) {
                // A live commit replaced the cached list while this read was in
                // flight; keep it and retry instead of applying a stale snapshot.
                return { retryAfter: 0 };
              }
              if (response?.ready === false) {
                return response.reason === "session_terminal" || pausedRef.current
                  ? {}
                  : { retryAfter: 2000 };
              }
              if (response?.commits) {
                // Reset/branch invalidations may authoritatively remove every commit.
                store
                  .getState()
                  .setSessionCommits(
                    sessionId,
                    response.commits,
                    store.getState().sessionCommits.refetchTrigger[envKey]
                      ? { allowEmpty: true }
                      : undefined,
                  );
              }
              return { data: response?.commits };
            },
            () => !pausedRef.current,
          ),
        }
      : null,
  );
  useEffect(() => {
    if (!read) return;
    if (paused) read.pauseAutomatic();
    else read.resumeAutomatic();
  }, [read, paused]);
  useEffect(() => {
    if (paused) {
      wasPausedRef.current = true;
      return;
    }
    if (wasPausedRef.current) return;
    read?.ensure(refetchTrigger, commits === undefined);
  }, [read, scope, refetchTrigger, commits, backgroundDelay, paused]);
  useEffect(() => {
    if (paused || !wasPausedRef.current) return;
    wasPausedRef.current = false;
    if (!read) return;
    read.observeRevision(refetchTrigger);
    void read.refetch();
  }, [paused, read, refetchTrigger]);
  return {
    commits: commits ?? [],
    loaded: snapshot.data !== undefined || commits !== undefined,
    loading: snapshot.loading,
    paused,
    stale: paused && (snapshot.data !== undefined || commits !== undefined),
    refetch: read?.refetch ?? noRefetch,
  };
}

async function noRefetch() {}
