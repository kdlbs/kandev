import { useRef, useState } from "react";
import { ApiError } from "@/lib/api/client";
import { sendAgentChat } from "@/lib/api/domains/office-agent-chat";
import { useMarkChatRead, notifyChatChanged } from "./use-agent-chat-status";
import { useAgentChatDraft } from "./use-agent-chat-draft";
import { useAgentChatHistory } from "./use-agent-chat-history";

const byteLimit = 32_000;

function submissionError(error: unknown) {
  const body: unknown = error instanceof ApiError ? error.body : null;
  const saved = Boolean(
    body && typeof body === "object" && "message_id" in body && body.message_id,
  );
  const code = body && typeof body === "object" && "code" in body ? body.code : "";
  if (code === "invalid_project") return { saved, label: "office:chatProjectUnavailable" };
  if (code === "workspace_paused") return { saved, label: "office:workspacePausedTitle" };
  if (code === "unsupported_executor") return { saved, label: "office:chatUnsupportedExecutor" };
  if (code === "agent_pending_approval") return { saved, label: "office:pendingApproval" };
  if (code === "agent_paused" || code === "agent_stopped")
    return { saved, label: "office:chatAgentUnavailable" };
  return { saved, label: saved ? "office:chatMessageSaved" : "task:failedToSendMessage" };
}

export function useAgentChat(path: string, projects: { id: string }[]) {
  const history = useAgentChatHistory(path);
  const composer = useAgentChatDraft(path);
  const [sendError, setSendError] = useState("");
  const [sending, setSending] = useState(false);
  const inFlight = useRef(false);
  const fallbackProject = projects.length === 1 ? projects[0].id : "";
  const projectId = projects.some((p) => p.id === composer.project)
    ? composer.project
    : fallbackProject;
  const tooLong = new TextEncoder().encode(composer.draft.trim()).length > byteLimit;
  useMarkChatRead(
    path,
    history.history?.messages.filter((m) => m.author_type === "agent").at(-1)?.id,
  );

  async function send(retryId?: string) {
    if (inFlight.current || (!retryId && (!composer.draft.trim() || tooLong))) return;
    const message = retryId ? { retry_id: retryId } : composer.submission(projectId);
    inFlight.current = true;
    setSending(true);
    setSendError("");
    try {
      await sendAgentChat(path, message);
      if ("submission_id" in message) composer.acknowledge(message.submission_id);
    } catch (e) {
      const { saved, label } = submissionError(e);
      // The persisted entry now owns delivery and can be retried by message ID.
      if (saved && "submission_id" in message) composer.acknowledge(message.submission_id);
      setSendError(label);
    } finally {
      notifyChatChanged();
      await history.refresh();
      inFlight.current = false;
      setSending(false);
    }
  }

  return {
    ...history,
    draft: composer.draft,
    setDraft: composer.setDraft,
    projectId,
    setProject: composer.setProject,
    tooLong,
    sendError,
    sending,
    send,
  };
}
