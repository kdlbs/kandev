"use client";

import { useCallback, useRef } from "react";
import { useTranslation } from "react-i18next";
import { useAppStoreApi } from "@/components/state-provider";
import { findPendingClarification } from "@/lib/utils/pending-clarification";
import type { Message } from "@/lib/types/http";
import { closeAnsweredUnansweredClarification } from "@/lib/api/domains/inbox-api";
import {
  formatLateClarificationMessage,
  orderedLateClarificationAnswers,
  type LateClarificationSnapshot,
} from "@/lib/clarification/late-clarification-message";
import { useMessageHandler } from "./use-message-handler";
import { useSessionMessageAdmission } from "./use-session-message-admission";
import type { SessionMessageAdmissionState } from "./use-session-message-admission";

export type { LateClarificationSnapshot } from "@/lib/clarification/late-clarification-message";

export type LateClarificationState =
  | { status: "idle"; snapshot: null }
  | { status: "sending"; snapshot: LateClarificationSnapshot }
  | { status: "sent"; snapshot: LateClarificationSnapshot }
  | { status: "queued"; snapshot: LateClarificationSnapshot }
  | { status: "error"; error: unknown; snapshot: LateClarificationSnapshot };

export type LateClarificationSendOptions = {
  closeUnansweredPendingId?: string;
};

const LATE_ANSWER_FAILED_KEY = "task:lateAnswerFailed";
const LATE_ANSWER_ADMISSION_ERROR_CODE = "late-answer-admission-failed";

function pendingIdFromMessage(message: Message | undefined): string | null {
  const metadata = message?.metadata as { pending_id?: string } | undefined;
  return metadata?.pending_id ?? null;
}

function messageIdentity(messages: readonly Message[]): string {
  return JSON.stringify(messages.map((message) => message.id).sort());
}

function lateAdmissionKey(
  taskId: string | null,
  sessionId: string | null,
  messages: readonly Message[],
): string {
  const pendingId = pendingIdFromMessage(messages[0]);
  return JSON.stringify([taskId, sessionId, pendingId ?? messageIdentity(messages)]);
}

function sourceIds(message: Message | undefined): {
  taskId: string | null;
  sessionId: string | null;
} {
  if (!message) return { taskId: null, sessionId: null };
  return { taskId: message.task_id ?? null, sessionId: message.session_id ?? null };
}

function sourceAdmissionKey(message: Message | undefined): string | null {
  const { taskId, sessionId } = sourceIds(message);
  if (!message || !taskId || !sessionId) return null;
  return lateAdmissionKey(taskId, sessionId, [message]);
}

function snapshotAttachments(snapshot: LateClarificationSnapshot) {
  return orderedLateClarificationAnswers(snapshot.messages, snapshot.answers).flatMap((answer) =>
    (answer.attachments ?? []).map((attachment) => ({
      type: attachment.type,
      attachment_id: attachment.attachment_id,
      mime_type: attachment.mime_type,
      name: attachment.name,
      size_bytes: attachment.size_bytes,
      delivery_mode: attachment.delivery_mode,
    })),
  );
}

function snapshotForAdmission(snapshot: LateClarificationSnapshot): LateClarificationSnapshot {
  return { messages: snapshot.messages.slice(), answers: snapshot.answers.slice() };
}

function lateStateFromAdmission(
  state: SessionMessageAdmissionState<LateClarificationSnapshot>,
): LateClarificationState {
  if (state.status === "idle") return { status: "idle", snapshot: null };
  const snapshot = state.context as LateClarificationSnapshot;
  if (state.status === "error") return { status: "error", error: state.error, snapshot };
  return { status: state.status, snapshot };
}

export function useLateClarificationMessage(
  sourceMessage: Message | undefined,
  targetSessionId?: string,
) {
  const { t } = useTranslation();
  const storeApi = useAppStoreApi();
  const { taskId, sessionId: sourceSessionId } = sourceIds(sourceMessage);
  const sessionId = targetSessionId ?? sourceSessionId;
  const sourceKey = sourceAdmissionKey(sourceMessage);
  const excludedPendingIdRef = useRef<string | null>(null);

  const getHasPendingClarification = useCallback(() => {
    if (!sessionId) return false;
    const source = storeApi.getState().messages;
    const messages =
      source?.timelineBySession?.[sessionId]?.readerMessages ??
      source?.bySession?.[sessionId] ??
      [];
    const pending = findPendingClarification(messages);
    if (!pending) return false;
    const pendingId = pendingIdFromMessage(pending);
    return pendingId !== excludedPendingIdRef.current;
  }, [sessionId, storeApi]);

  const { handleSendMessageWithOutcome } = useMessageHandler({
    resolvedSessionId: sessionId,
    taskId,
    sessionModel: null,
    activeModel: null,
    getHasPendingClarification,
  });
  const pendingId = pendingIdFromMessage(sourceMessage);
  const admission = useSessionMessageAdmission<LateClarificationSnapshot>({
    key: sourceKey,
    taskId,
    sessionId,
    handler: handleSendMessageWithOutcome,
    unavailableMessage: t("task:sessionNotAvailableForInput"),
    failureMessage: t(LATE_ANSWER_FAILED_KEY),
    failureCode: LATE_ANSWER_ADMISSION_ERROR_CODE,
    messageIdPrefix: pendingId ? `late:${pendingId}:` : "",
  });

  const send = useCallback(
    async (snapshot: LateClarificationSnapshot, options?: LateClarificationSendOptions) => {
      excludedPendingIdRef.current = pendingIdFromMessage(snapshot.messages[0]);
      const message = formatLateClarificationMessage(snapshot.messages, snapshot.answers, {
        questionLabel: t("task:lateAnswerQuestionLabel"),
        answerLabel: t("task:lateAnswerAnswerLabel"),
        contextLabel: t("task:lateAnswerContextLabel"),
      });
      const closePendingId = options?.closeUnansweredPendingId;
      const result = await admission.send({
        message,
        attachments: snapshotAttachments(snapshot),
        context: snapshotForAdmission(snapshot),
        restartAfterAccepted: admission.state.status !== "error",
        ...(closePendingId
          ? {
              afterAcceptedId: closePendingId,
              afterAccepted: async (accepted: { clientMessageId: string }) => {
                await closeAnsweredUnansweredClarification(
                  closePendingId,
                  accepted.clientMessageId,
                  sessionId ?? "",
                );
              },
            }
          : {}),
      });
      return result.outcome;
    },
    [admission, sessionId, t],
  );

  const reset = useCallback(() => admission.reset(), [admission]);

  return {
    state: lateStateFromAdmission(admission.state),
    send,
    reset,
    taskId,
    sessionId,
  };
}
