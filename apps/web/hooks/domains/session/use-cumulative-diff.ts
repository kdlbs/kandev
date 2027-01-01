import { useEffect, useRef } from "react";
import type { StoreApi } from "zustand";
import { useAppStore } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import { getSessionReadScope } from "@/lib/state/session-read-coordinator";
import { getWebSocketClient } from "@/lib/ws/connection";
import type { CumulativeDiff } from "@/lib/state/slices/session-runtime/types";
import { useSessionRead } from "./use-session-read";
import { t } from "@/lib/i18n";
import { SESSION_GIT_READ_TIMEOUT_MS, withSessionGitReadRetry } from "./session-git-read";
import { useSessionGitReadDelay } from "./session-git-pressure";
import { isSessionGitReadPaused } from "@/lib/session-recovery-flow";

export function invalidateCumulativeDiffCache(store: StoreApi<AppState>, envKey: string) {
  getSessionReadScope(store).invalidate("diff", envKey, 200);
}

export function useCumulativeDiff(sessionId: string | null) {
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
  const { read, snapshot, scope } = useSessionRead<CumulativeDiff | null>(
    sessionId && envKey
      ? {
          resource: "diff",
          key: JSON.stringify([sessionId, envKey]),
          environmentId: envKey,
          sessionId,
          backgroundDelay: () => backgroundDelay,
          fetch: withSessionGitReadRetry(
            async (isCurrent) => {
              const response = await getWebSocketClient()!.request<{
                cumulative_diff?: CumulativeDiff | null;
                ready?: boolean;
                reason?: string;
              }>("session.cumulative_diff", { session_id: sessionId }, SESSION_GIT_READ_TIMEOUT_MS);
              if (!isCurrent()) return {};
              if (response?.ready === false) {
                return response.reason === "session_terminal" || pausedRef.current
                  ? {}
                  : { retryAfter: 2000 };
              }
              return { data: response?.cumulative_diff ?? null };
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
    read?.ensure();
  }, [read, scope, backgroundDelay, paused]);
  useEffect(() => {
    if (paused || !wasPausedRef.current) return;
    wasPausedRef.current = false;
    if (read) void read.refetch();
  }, [paused, read]);
  let error: string | null = null;
  if (snapshot.error) {
    error =
      snapshot.error instanceof Error
        ? snapshot.error.message
        : t("task:failedToFetchCumulativeDiff");
  }
  return {
    diff: snapshot.data ?? null,
    loading: snapshot.loading,
    error,
    paused,
    stale: paused && snapshot.data !== undefined,
    refetch: read?.refetch ?? noRefetch,
  };
}

async function noRefetch() {}
