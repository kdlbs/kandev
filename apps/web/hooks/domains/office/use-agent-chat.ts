import { useCallback, useEffect, useRef, useState } from "react";
import {
  readAgentChat,
  sendAgentChat,
  type ChatHistory,
  type ChatSubmission,
} from "@/lib/api/domains/office-agent-chat";
import { useAppStore } from "@/components/state-provider";
import { getSessionStorage, removeSessionStorage, setSessionStorage } from "@/lib/local-storage";
import { generateUUID } from "@/lib/uuid";
import { useMarkChatRead, notifyChatChanged } from "./use-agent-chat-status";
import { ApiError } from "@/lib/api/client";

function mergeHistory(
  current: ChatHistory | null,
  incoming: ChatHistory,
  older: boolean,
): ChatHistory {
  if (!current) return incoming;
  const messages = new Map(current.messages.map((m) => [m.id, m]));
  for (const m of incoming.messages) messages.set(m.id, m);
  const items = Array.from(messages.values()).sort(
    (a, b) => a.created_at.localeCompare(b.created_at) || a.id.localeCompare(b.id),
  );
  const before =
    older || items[0]?.id === incoming.messages[0]?.id ? incoming.before : current.before;
  return { messages: items, delivery: { ...current.delivery, ...incoming.delivery }, before };
}

function hasActiveDelivery(history: ChatHistory | null) {
  return (
    history?.messages.some((message) => {
      const status = history.delivery[message.id]?.status;
      return status === "queued" || status === "claimed" || status === "running";
    }) ?? false
  );
}

function useChatDraft(path: string) {
  const user = useAppStore((s) => s.auth.user?.id ?? "local");
  const draftKey = `kandev.officeAgentChatDraft:${user}:${path}`;
  const [draftState, setDraftState] = useState(() => ({
    key: draftKey,
    text: getSessionStorage<string>(draftKey, ""),
  }));
  const draft =
    draftState.key === draftKey ? draftState.text : getSessionStorage<string>(draftKey, "");
  function setDraft(text: string) {
    setDraftState({ key: draftKey, text });
    if (text) setSessionStorage(draftKey, text);
    else removeSessionStorage(draftKey);
  }
  function clearSentDraft() {
    // A send may finish after the user reopens the chat and types a new draft.
    if (getSessionStorage(draftKey, "") === draft) removeSessionStorage(draftKey);
    setDraftState((current) =>
      current.key === draftKey && current.text === draft ? { key: draftKey, text: "" } : current,
    );
  }
  return { draft, setDraft, clearSentDraft };
}

export function useAgentChat(path: string, projectId: string) {
  const [history, setHistory] = useState<ChatHistory | null>(null);
  const [readError, setReadError] = useState("");
  const [sendError, setSendError] = useState("");
  const { draft, setDraft, clearSentDraft } = useChatDraft(path);
  const [sending, setSending] = useState(false);
  const [loadingOlder, setLoadingOlder] = useState(false);
  useMarkChatRead(path, history?.messages.filter((m) => m.author_type === "agent").at(-1)?.id);
  const pending = useRef<{ submission_id: string; body: string; project_id?: string } | null>(null);
  const inFlight = useRef(false);
  const refresh = useCallback(
    async (before?: string, signal?: AbortSignal) => {
      try {
        const data = await readAgentChat(path, before, signal);
        if (signal?.aborted) return;
        setHistory((current) => mergeHistory(current, data, Boolean(before)));
        setReadError("");
      } catch (e) {
        if (signal?.aborted) return;
        if (e instanceof ApiError && [401, 403, 404].includes(e.status)) setHistory(null);
        setReadError(String(e));
      }
    },
    [path],
  );
  const active = hasActiveDelivery(history);
  useEffect(() => {
    const controller = new AbortController();
    let timeout: ReturnType<typeof setTimeout>;
    async function poll() {
      if (!document.hidden) await refresh(undefined, controller.signal);
      if (!controller.signal.aborted) timeout = setTimeout(poll, active ? 2500 : 30000);
    }
    void poll();
    const onVisible = () => {
      if (!document.hidden) void refresh(undefined, controller.signal);
    };
    window.addEventListener("focus", onVisible);
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      controller.abort();
      clearTimeout(timeout);
      window.removeEventListener("focus", onVisible);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [refresh, active]);
  async function send(retryId?: string) {
    if (inFlight.current) return;
    let message: ChatSubmission;
    if (retryId) message = { retry_id: retryId };
    else {
      const body = draft.trim();
      if (!body) return;
      if (pending.current?.body !== body || pending.current?.project_id !== projectId) {
        pending.current = { submission_id: generateUUID(), body, project_id: projectId };
      }
      message = pending.current;
    }
    inFlight.current = true;
    setSending(true);
    setSendError("");
    try {
      await sendAgentChat(path, message);
      if (!retryId) {
        clearSentDraft();
        pending.current = null;
      }
    } catch (e) {
      setSendError(String(e));
    } finally {
      notifyChatChanged();
      await refresh();
      inFlight.current = false;
      setSending(false);
    }
  }
  async function older() {
    if (!history?.before || loadingOlder) return;
    setLoadingOlder(true);
    try {
      await refresh(history.before);
    } finally {
      setLoadingOlder(false);
    }
  }
  return {
    history,
    readError,
    sendError,
    draft,
    setDraft,
    sending,
    send,
    refresh,
    older,
    loadingOlder,
  };
}
