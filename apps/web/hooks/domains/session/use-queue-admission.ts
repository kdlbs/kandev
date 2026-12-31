import { useCallback } from "react";
import { t } from "@/lib/i18n";
import { sendNowErrorKey } from "@/lib/queue-mutation-error";
import { notifyTurnErrorAcknowledgementFailure } from "@/lib/task-turn-error-feedback";
import { toast } from "@/lib/toast/sonner";
import {
  getQueueStatus,
  queueMessage,
  QueueEntryNotFoundError,
  sendQueuedNow,
} from "@/lib/api/domains/queue-api";
import type { QueueMessageParams, QueueSessionIdentity } from "@/lib/api/domains/queue-api";
import type { QueueOperationToken, SessionSlice } from "@/lib/state/slices/session/types";
import type { QueueRefetch } from "./use-queue-refetch";
import type { QueueMessageInput } from "./use-queue-types";

type BeginQueueOperation = SessionSlice["beginQueueOperation"];
type FinishQueueOperation = SessionSlice["finishQueueOperation"];

type QueueAdmissionResult = { acknowledgementFailed: boolean; entryId?: string };

async function queueWithTerminalRefetch(
  params: QueueMessageParams,
  refetch: QueueRefetch,
  token: QueueOperationToken,
  tolerateCommittedRefetchFailure: boolean,
): Promise<QueueAdmissionResult> {
  let mutationError: unknown;
  const result: QueueAdmissionResult = { acknowledgementFailed: false };
  try {
    const accepted = await queueMessage(params);
    result.acknowledgementFailed = accepted.turn_error_acknowledgement_failed === true;
    // An automatic merge answers with the older entry that now holds the message.
    result.entryId = accepted.id;
  } catch (error) {
    mutationError = error;
  }
  try {
    await refetch(params.session_id, token);
  } catch (reconcileError) {
    if (mutationError) throw mutationError;
    if (tolerateCommittedRefetchFailure) return result;
    throw reconcileError;
  }
  if (mutationError) throw mutationError;
  return result;
}

/** Ordinary delivery can win the race when the turn ends on its own. Only the
 *  server can confirm that, so a queue that cannot be read counts as still queued. */
async function hasLeftQueue(
  identity: QueueSessionIdentity,
  entryId: string,
  sendError: unknown,
): Promise<boolean> {
  if (sendError instanceof QueueEntryNotFoundError) return true;
  try {
    const { entries } = await getQueueStatus(identity);
    return !entries?.some(({ id }) => id === entryId);
  } catch {
    return false;
  }
}

/**
 * Replaces the running turn with an entry the queue already holds. The draft was
 * settled by the admission, so this never blocks the composer or the queue
 * operation token while the turn is being cancelled.
 */
async function sendAdmittedEntryNow(
  identity: QueueSessionIdentity,
  entryId: string,
  expectedTurnId: string,
  refetch: QueueRefetch,
): Promise<void> {
  let sendError: unknown;
  try {
    await sendQueuedNow({
      ...identity,
      scope: "entry",
      entry_id: entryId,
      expected_turn_id: expectedTurnId,
    });
  } catch (error) {
    sendError = error;
  }
  await refetch(identity.session_id).catch((error) => {
    console.error("Failed to refresh the queue after Send Now:", error);
  });
  if (!sendError || (await hasLeftQueue(identity, entryId, sendError))) return;
  console.error("Failed to send the message now:", sendError);
  toast.error(t("chat:sendNowStillQueued"), { description: t(sendNowErrorKey(sendError)) });
}

export function useQueueAdmissionAction(
  identity: QueueSessionIdentity | null,
  beginQueueOperation: BeginQueueOperation,
  finishQueueOperation: FinishQueueOperation,
  refetch: QueueRefetch,
) {
  return useCallback(
    async ({
      taskId,
      content,
      model,
      planMode,
      attachments,
      entityReferences,
      contextFilesMeta,
      clientQueueId,
      planCommentRefs,
      previewFeedbackRefs,
      requirePrimarySession,
      sendNow,
      expectedTurnId,
      observedTurnErrorStamp,
    }: QueueMessageInput) => {
      if (!identity || identity.task_id !== taskId) return false;
      const { session_id: sessionId, session_incarnation_id: incarnationId } = identity;
      const token = beginQueueOperation(sessionId, incarnationId);
      if (!token) return false;
      try {
        const queueResult = await queueWithTerminalRefetch(
          {
            session_id: sessionId,
            session_incarnation_id: incarnationId,
            task_id: taskId,
            content,
            model,
            plan_mode: planMode,
            attachments,
            entity_references: entityReferences,
            ...(clientQueueId ? { client_queue_id: clientQueueId } : {}),
            ...(planCommentRefs?.length ? { plan_comment_refs: planCommentRefs } : {}),
            ...(previewFeedbackRefs?.length ? { preview_feedback_refs: previewFeedbackRefs } : {}),
            ...(requirePrimarySession ? { require_primary_session: true } : {}),
            ...(contextFilesMeta ? { context_files: contextFilesMeta } : {}),
            ...(observedTurnErrorStamp
              ? { observed_turn_error_stamp: observedTurnErrorStamp }
              : {}),
          },
          refetch,
          token,
          Boolean(clientQueueId),
        );
        notifyTurnErrorAcknowledgementFailure(queueResult.acknowledgementFailed);
        const { entryId } = queueResult;
        if (sendNow && entryId && expectedTurnId) {
          void sendAdmittedEntryNow(identity, entryId, expectedTurnId, refetch);
        }
        return true;
      } finally {
        finishQueueOperation(sessionId, token);
      }
    },
    [beginQueueOperation, finishQueueOperation, identity, refetch],
  );
}
