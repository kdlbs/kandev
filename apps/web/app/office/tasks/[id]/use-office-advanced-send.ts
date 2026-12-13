"use client";

import { useCallback, useRef } from "react";
import type { useTranslation } from "react-i18next";
import type { useAppStoreApi } from "@/components/state-provider";
import { createComment } from "@/lib/api/domains/office-api";
import { toast } from "@/lib/toast/sonner";
import { generateUUID } from "@/lib/utils";

type SubmitPayload = {
  message: string;
  clientMessageId?: string;
  attachments?: unknown[];
  inlineMentions?: unknown[];
  entityReferences?: unknown[];
};

type Args = {
  taskId: string;
  sessionId: string | null;
  assigneeAgentProfileId?: string;
  appStore: ReturnType<typeof useAppStoreApi>;
  t: ReturnType<typeof useTranslation>["t"];
};

function hasUnsupportedPayload(payload: SubmitPayload): boolean {
  return (
    (payload.attachments?.length ?? 0) > 0 ||
    (payload.inlineMentions?.length ?? 0) > 0 ||
    (payload.entityReferences?.length ?? 0) > 0
  );
}

/**
 * Office Advanced mode submits follow-ups through the Office comment pipeline
 * (which owns wakeups and pause/permission gates) instead of the generic
 * session prompt path. Draft retention is the composer's: returning false
 * keeps the submitted text.
 */
export function useOfficeAdvancedSend({
  taskId,
  sessionId,
  assigneeAgentProfileId,
  appStore,
  t,
}: Args) {
  const pendingSubmissionRef = useRef<Map<string, string>>(new Map());

  return useCallback(
    async (payload: SubmitPayload) => {
      const body = payload.message.trim();
      if (!body) return false;
      if (hasUnsupportedPayload(payload)) {
        toast.error(t("office:advancedUnsupportedPayload"));
        return false;
      }
      if (!assigneeAgentProfileId) {
        toast.error(t("office:advancedNoEligibleAssignee"));
        return false;
      }
      const session = sessionId ? appStore.getState().taskSessions.items[sessionId] : undefined;
      if (session?.agent_profile_id && session.agent_profile_id !== assigneeAgentProfileId) {
        toast.error(t("office:advancedRecipientMismatch"));
        return false;
      }
      const submissionKey = `${assigneeAgentProfileId}:${sessionId ?? ""}:${body}`;
      const submissionID =
        payload.clientMessageId ??
        pendingSubmissionRef.current.get(submissionKey) ??
        generateUUID();
      pendingSubmissionRef.current.set(submissionKey, submissionID);
      try {
        await createComment(taskId, {
          body,
          author_type: "user",
          client_submission_id: submissionID,
          expected_assignee_agent_profile_id: assigneeAgentProfileId,
          ...(sessionId ? { session_id: sessionId } : {}),
        });
        pendingSubmissionRef.current.delete(submissionKey);
        return true;
      } catch (error) {
        toast.error(error instanceof Error ? error.message : t("office:advancedSendFailed"));
        return false;
      }
    },
    [appStore, assigneeAgentProfileId, sessionId, t, taskId],
  );
}
