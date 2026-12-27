"use client";

import { useCallback } from "react";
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
  planCommentRefs?: unknown[];
  previewFeedbackRefs?: unknown[];
};

type Args = {
  taskId: string;
  sessionId: string | null;
  assigneeAgentProfileId?: string;
  appStore: ReturnType<typeof useAppStoreApi>;
  t: ReturnType<typeof useTranslation>["t"];
};

function hasUnsupportedCommentRefs(payload: SubmitPayload): boolean {
  return (
    (payload.planCommentRefs?.length ?? 0) > 0 || (payload.previewFeedbackRefs?.length ?? 0) > 0
  );
}

function needsGenericDelivery(payload: SubmitPayload): boolean {
  return (
    (payload.attachments?.length ?? 0) > 0 ||
    (payload.inlineMentions?.length ?? 0) > 0 ||
    (payload.entityReferences?.length ?? 0) > 0
  );
}

const PENDING_SUBMISSION_PREFIX = "kandev:office-advanced-submission:";

function submissionKey(
  taskId: string,
  assigneeAgentProfileId: string,
  sessionId: string | null,
  body: string,
): string {
  return (
    PENDING_SUBMISSION_PREFIX +
    [taskId, assigneeAgentProfileId, sessionId ?? "", body].join("\u0000")
  );
}

function readPendingSubmission(key: string): string | null {
  try {
    return window.sessionStorage.getItem(key);
  } catch {
    return null;
  }
}

function writePendingSubmission(key: string, submissionID: string): void {
  try {
    window.sessionStorage.setItem(key, submissionID);
  } catch {
    /* storage unavailable; the in-flight send still has its ID */
  }
}

function clearPendingSubmission(key: string): void {
  try {
    window.sessionStorage.removeItem(key);
  } catch {
    /* storage unavailable */
  }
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
  return useCallback(
    async (payload: SubmitPayload) => {
      const body = payload.message.trim();
      if (!body) return false;
      if (hasUnsupportedCommentRefs(payload)) {
        toast.error(t("office:advancedUnsupportedPayload"));
        return false;
      }
      if (needsGenericDelivery(payload)) {
        // The comment pipeline cannot carry attachments or inline references.
        // Let the generic session composer deliver them unchanged.
        return "fallback";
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
      const pendingKey = submissionKey(taskId, assigneeAgentProfileId, sessionId, body);
      const submissionID =
        payload.clientMessageId ?? readPendingSubmission(pendingKey) ?? generateUUID();
      writePendingSubmission(pendingKey, submissionID);
      try {
        await createComment(taskId, {
          body,
          author_type: "user",
          client_submission_id: submissionID,
          expected_assignee_agent_profile_id: assigneeAgentProfileId,
          ...(sessionId ? { session_id: sessionId } : {}),
        });
        clearPendingSubmission(pendingKey);
        return true;
      } catch (error) {
        toast.error(error instanceof Error ? error.message : t("office:advancedSendFailed"));
        return false;
      }
    },
    [appStore, assigneeAgentProfileId, sessionId, t, taskId],
  );
}
