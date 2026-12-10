import { useEffect, useState } from "react";
import { ApiError, fetchJson } from "@/lib/api/client";
import { useAppStore } from "@/components/state-provider";

const changed = "office-agent-chat-updated";
const readPrefix = "office-agent-chat-read:";
type Status = { status?: string; reply_id?: string };
type Statuses = Record<string, Status>;

export function notifyChatChanged() {
  window.dispatchEvent(new Event(changed));
}

function lastRead(key: string) {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function useMarkChatRead(path: string, replyId?: string) {
  const user = useAppStore((s) => s.auth.user?.id ?? "local");
  useEffect(() => {
    const key = readPrefix + user + ":" + path;
    function mark() {
      if (!replyId || document.hidden || !document.hasFocus() || lastRead(key) === replyId) return;
      try {
        localStorage.setItem(key, replyId);
      } catch {
        return;
      }
      notifyChatChanged();
    }
    mark();
    window.addEventListener("focus", mark);
    document.addEventListener("visibilitychange", mark);
    return () => {
      window.removeEventListener("focus", mark);
      document.removeEventListener("visibilitychange", mark);
    };
  }, [user, path, replyId]);
}

export function useAgentChatStatuses(workspaceId?: string) {
  const user = useAppStore((s) => s.auth.user?.id ?? "local");
  const [snapshot, setSnapshot] = useState<{
    workspaceId: string;
    user: string;
    items: Statuses;
  }>();
  useEffect(() => {
    if (!workspaceId) return;
    const id = workspaceId;
    const controller = new AbortController();
    let version = 0;
    async function refresh() {
      if (document.hidden) return;
      const request = ++version;
      try {
        const items = await fetchJson<Statuses>(
          "/api/v1/office/workspaces/" + encodeURIComponent(id) + "/chat-status",
          { cache: "no-store", init: { signal: controller.signal } },
        );
        if (!controller.signal.aborted && request === version)
          setSnapshot({ workspaceId: id, user, items });
      } catch (e) {
        if (
          !controller.signal.aborted &&
          request === version &&
          e instanceof ApiError &&
          [401, 403].includes(e.status)
        )
          setSnapshot(undefined);
      }
    }
    function onStorage(e: StorageEvent) {
      if (e.key?.startsWith(readPrefix)) void refresh();
    }
    void refresh();
    const timer = window.setInterval(refresh, 5000);
    window.addEventListener(changed, refresh);
    window.addEventListener("storage", onStorage);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      controller.abort();
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", refresh);
      window.removeEventListener(changed, refresh);
      window.removeEventListener("storage", onStorage);
    };
  }, [user, workspaceId]);
  return (agentId: string, path: string) => {
    const data =
      snapshot && snapshot.workspaceId === workspaceId && snapshot.user === user
        ? snapshot.items[agentId]
        : undefined;
    return {
      status: data?.status,
      unread: Boolean(data?.reply_id && lastRead(readPrefix + user + ":" + path) !== data.reply_id),
    };
  };
}
