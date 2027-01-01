import {
  QueueAdmissionError,
  QueueEditConflictError,
  QueueEntryNotFoundError,
  QueueSendNowError,
  type QueueSendNowErrorCode,
} from "./api/domains/queue-api";

const SEND_NOW_ERROR_KEYS: Readonly<Record<QueueSendNowErrorCode, string>> = {
  queue_empty: "chat:sendNowQueueEmpty",
  queue_changed: "chat:sendNowQueueChanged",
  send_now_conflict: "chat:sendNowConflict",
  turn_changed: "chat:sendNowTurnChanged",
  send_now_attachment_overflow: "chat:sendNowAttachmentOverflow",
  send_now_reference_overflow: "chat:sendNowReferenceOverflow",
};

export function queueMutationErrorKey(error: unknown, fallback: string): string {
  return error instanceof QueueAdmissionError && error.code === "unavailable"
    ? "task:queueAdmissionUnavailable"
    : fallback;
}

/** Locale key that explains why Send Now left an entry where it was. */
export function sendNowErrorKey(error: unknown): string {
  if (error instanceof QueueEntryNotFoundError) return "chat:sendNowEntryAlreadySent";
  if (error instanceof QueueEditConflictError) return "chat:queueEditSaveFailed";
  if (error instanceof QueueSendNowError) return SEND_NOW_ERROR_KEYS[error.code];
  return queueMutationErrorKey(error, "chat:failedToSendQueuedMessageNow");
}
