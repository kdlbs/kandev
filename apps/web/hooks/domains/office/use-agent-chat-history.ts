import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError } from "@/lib/api/client";
import { readAgentChat, type ChatHistory } from "@/lib/api/domains/office-agent-chat";

function isActive(state?: string) {
  return state === "queued" || state === "claimed" || state === "running";
}

function combine(older: ChatHistory, newer: ChatHistory): ChatHistory {
  const updated = new Set(newer.messages.map((m) => m.id));
  const delivery = { ...older.delivery };
  for (const id of updated) delete delivery[id];
  return {
    // Both pages already follow the server's timestamp and ID order.
    messages: [...older.messages.filter((m) => !updated.has(m.id)), ...newer.messages],
    delivery: { ...delivery, ...newer.delivery },
    before: older.before,
  };
}

async function readLatest(path: string, previous: ChatHistory | null, signal: AbortSignal) {
  let page = await readAgentChat(path, undefined, signal);
  const target =
    previous?.messages.find((m) => isActive(previous.delivery[m.id]?.status)) ??
    previous?.messages.at(-1);
  // Refresh through the oldest outstanding message, even if newer messages pushed it off page one.
  while (page.before && target && !page.messages.some((m) => m.id === target.id)) {
    const older = await readAgentChat(path, page.before, signal);
    page = combine(older, page);
  }
  return page;
}

export function useAgentChatHistory(path: string) {
  const [history, setHistory] = useState<ChatHistory | null>(null);
  const [readError, setReadError] = useState(false);
  const [loadingOlder, setLoadingOlder] = useState(false);
  const latest = useRef<ChatHistory | null>(null);
  const latestRequest = useRef<AbortController | null>(null);
  const olderRequest = useRef<AbortController | null>(null);
  const commit = useCallback((data: ChatHistory | null) => {
    latest.current = data;
    setHistory(data);
  }, []);

  const onError = useCallback(
    (e: unknown) => {
      if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
        latestRequest.current?.abort();
        olderRequest.current?.abort();
        commit(null);
      }
      setReadError(true);
    },
    [commit],
  );

  const refresh = useCallback(async () => {
    latestRequest.current?.abort();
    const controller = new AbortController();
    latestRequest.current = controller;
    try {
      const page = await readLatest(path, latest.current, controller.signal);
      if (controller.signal.aborted) return;
      const current = latest.current;
      commit(
        current && page.before && !page.messages.some((m) => m.id === current.messages[0]?.id)
          ? combine(current, page)
          : page,
      );
      setReadError(false);
    } catch (e) {
      if (!controller.signal.aborted) onError(e);
    }
  }, [path, commit, onError]);

  async function older() {
    const before = latest.current?.before;
    if (!before || olderRequest.current) return;
    const controller = new AbortController();
    olderRequest.current = controller;
    setLoadingOlder(true);
    try {
      const page = await readAgentChat(path, before, controller.signal);
      if (controller.signal.aborted || latest.current?.before !== before) return;
      commit(combine(page, latest.current));
      setReadError(false);
    } catch (e) {
      if (!controller.signal.aborted) onError(e);
    } finally {
      olderRequest.current = null;
      setLoadingOlder(false);
    }
  }
  const active = history?.messages.some((m) => isActive(history.delivery[m.id]?.status));
  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      if (!document.hidden) await refresh();
      if (!stopped) timer = setTimeout(poll, active ? 2500 : 30000);
    }
    function onVisible() {
      if (!document.hidden) void refresh();
    }
    void poll();
    window.addEventListener("focus", onVisible);
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      stopped = true;
      clearTimeout(timer);
      latestRequest.current?.abort();
      window.removeEventListener("focus", onVisible);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [refresh, active]);
  useEffect(() => () => olderRequest.current?.abort(), []);
  return { history, readError, loadingOlder, refresh, older };
}
