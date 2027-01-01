import { useCallback, useEffect, useRef, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useForegroundRefresh } from "@/hooks/use-foreground-refresh";
import { listInboxUpdates, markInboxUpdatesRead } from "@/lib/api/domains/inbox-api";
import type { InboxUpdateItem, InboxUpdatesPage } from "@/lib/types/inbox";
import type { BackendMessageType } from "@/lib/types/backend";
import {
  INBOX_PERIODIC_REFRESH_MS,
  useInboxWsRefresh,
} from "../needs-you-inbox/use-inbox-ws-refresh";

const UPDATE_WS_EVENTS: readonly BackendMessageType[] = [
  "session.message.added",
  "session.state_changed",
  "session.turn.completed",
  "task.deleted",
  "task.state_changed",
  "task.updated",
];

export type InboxUpdatesController = {
  page: InboxUpdatesPage | null;
  status: "idle" | "loading" | "ready" | "error";
  actionPending: boolean;
  actionError: boolean;
  refresh: (targetWorkspaceId: string) => Promise<void>;
  markRead: (updates: InboxUpdateItem[]) => Promise<void>;
};

export function useInboxUpdatesController(): InboxUpdatesController {
  const enabled = useFeature("needsYouInbox");
  const workspaceId = useAppStore((state) => state.workspaces.activeId);
  const connectionStatus = useAppStore((state) => state.connection.status);
  const [page, setPage] = useState<InboxUpdatesPage | null>(null);
  const [status, setStatus] = useState<InboxUpdatesController["status"]>("idle");
  const [actionPending, setActionPending] = useState(false);
  const [actionError, setActionError] = useState(false);
  const generationRef = useRef(0);
  const controllerRef = useRef<AbortController | null>(null);
  const scopeKey = `${enabled}|${workspaceId ?? ""}`;

  const refresh = useCallback(
    async (targetWorkspaceId: string) => {
      if (!enabled || !workspaceId || targetWorkspaceId !== workspaceId) return;
      controllerRef.current?.abort();
      const controller = new AbortController();
      controllerRef.current = controller;
      const generation = ++generationRef.current;
      setStatus((current) => (current === "ready" ? "ready" : "loading"));
      try {
        const nextPage = await listInboxUpdates(targetWorkspaceId, {
          init: { signal: controller.signal },
        });
        if (controller.signal.aborted || generationRef.current !== generation) return;
        setPage(nextPage);
        setStatus("ready");
        setActionError(false);
      } catch {
        if (controller.signal.aborted || generationRef.current !== generation) return;
        setPage(null);
        setStatus("error");
      } finally {
        if (controllerRef.current === controller) controllerRef.current = null;
      }
    },
    [enabled, workspaceId],
  );

  const markRead = useCallback(
    async (updates: InboxUpdateItem[]) => {
      if (!enabled || !workspaceId || updates.length === 0 || actionPending) return;
      setActionPending(true);
      setActionError(false);
      try {
        await markInboxUpdatesRead(workspaceId, updates);
        await refresh(workspaceId);
      } catch {
        setActionError(true);
      } finally {
        setActionPending(false);
      }
    },
    [actionPending, enabled, refresh, workspaceId],
  );

  useEffect(() => {
    setPage(null);
    setStatus("idle");
    setActionError(false);
    if (enabled && workspaceId) void refresh(workspaceId);
  }, [enabled, workspaceId, refresh]);

  useEffect(
    () => () => {
      controllerRef.current?.abort();
      controllerRef.current = null;
    },
    [scopeKey],
  );

  const refreshRef = useRef(refresh);
  useEffect(() => {
    refreshRef.current = refresh;
  }, [refresh]);

  const refreshCurrent = useCallback(() => {
    if (workspaceId) void refreshRef.current(workspaceId);
  }, [workspaceId]);

  useInboxWsRefresh({
    enabled,
    workspaceId,
    connectionStatus,
    scopeKey,
    events: UPDATE_WS_EVENTS,
    onEvent: refreshCurrent,
    onReconnect: (targetWorkspaceId) => void refreshRef.current(targetWorkspaceId),
  });

  useForegroundRefresh(refreshCurrent, enabled && Boolean(workspaceId), scopeKey);

  useEffect(() => {
    if (!enabled || !workspaceId) return;
    const interval = window.setInterval(() => {
      if (document.visibilityState === "visible") void refresh(workspaceId);
    }, INBOX_PERIODIC_REFRESH_MS);
    return () => window.clearInterval(interval);
  }, [enabled, workspaceId, refresh]);

  return { page, status, actionPending, actionError, refresh, markRead };
}
