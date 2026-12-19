import type { ChatSubmitPayload } from "@/components/task/chat/chat-input-container";
import type { QueuedMessage } from "@/lib/state/slices/session/types";
import type { Message, MessageMetadata } from "@/lib/types/http";
import { generateUUID } from "@/lib/utils";

export type OpeningMessageHandoffIdentity = {
  userId: string;
  workspaceId: string;
  sessionId: string;
};

export type OpeningMessageAttachment = {
  type: "image" | "audio" | "resource";
  attachment_id?: string;
  mime_type: string;
  name?: string;
  size_bytes?: number;
  delivery_mode?: "prompt" | "path";
};

export type OpeningMessageHandoff = {
  text: string;
  attachments: OpeningMessageAttachment[];
  clientMessageId: string;
  clientQueueId: string;
  attempted: boolean;
  status: "pending" | "failed";
};

const STORAGE_PREFIX = "kandev.quickChat.openingMessage";
const unavailableStorageHandoffs = new Map<string, OpeningMessageHandoff>();

export function openingMessageHandoffKey(identity: OpeningMessageHandoffIdentity): string {
  return [STORAGE_PREFIX, identity.userId, identity.workspaceId, identity.sessionId]
    .map(encodeURIComponent)
    .join(":");
}

export function createOpeningMessageHandoff(
  payload: Pick<ChatSubmitPayload, "message" | "clientMessageId" | "attachments">,
  attempted: boolean,
): OpeningMessageHandoff {
  const clientMessageId = payload.clientMessageId || generateUUID();
  return {
    text: payload.message,
    attachments: toOpeningMessageAttachments(payload.attachments),
    clientMessageId,
    clientQueueId: clientMessageId,
    attempted,
    status: "pending",
  };
}

export function toOpeningMessageSubmitPayload(handoff: OpeningMessageHandoff): ChatSubmitPayload {
  return {
    message: handoff.text,
    clientMessageId: handoff.clientMessageId,
    ...(handoff.attachments.length
      ? { attachments: handoff.attachments.map((attachment) => ({ ...attachment })) }
      : {}),
  };
}

export function readOpeningMessageHandoff(
  identity: OpeningMessageHandoffIdentity,
): OpeningMessageHandoff | null {
  if (typeof window === "undefined") return null;
  const key = openingMessageHandoffKey(identity);
  const serialized = window.sessionStorage.getItem(key);
  if (!serialized) return unavailableStorageHandoffs.get(key) ?? null;
  try {
    const value: unknown = JSON.parse(serialized);
    if (!isOpeningMessageHandoff(value)) {
      window.sessionStorage.removeItem(key);
      return null;
    }
    return value;
  } catch {
    window.sessionStorage.removeItem(key);
    return null;
  }
}

export function writeOpeningMessageHandoff(
  identity: OpeningMessageHandoffIdentity,
  handoff: OpeningMessageHandoff,
) {
  if (typeof window === "undefined") return;
  const key = openingMessageHandoffKey(identity);
  const stored: OpeningMessageHandoff = {
    ...handoff,
    attachments: toOpeningMessageAttachments(handoff.attachments),
  };
  try {
    window.sessionStorage.setItem(key, JSON.stringify(stored));
    unavailableStorageHandoffs.delete(key);
  } catch {
    // Session storage rejected the write (quota or privacy mode). Keep the handoff in
    // memory so the opening message is still delivered and not lost with the draft.
    unavailableStorageHandoffs.set(key, stored);
  }
}

export function removeOpeningMessageHandoff(identity: OpeningMessageHandoffIdentity) {
  if (typeof window === "undefined") return;
  const key = openingMessageHandoffKey(identity);
  unavailableStorageHandoffs.delete(key);
  window.sessionStorage.removeItem(key);
}

export function matchesOpeningMessage(message: Message, handoff: OpeningMessageHandoff): boolean {
  return (
    message.id === handoff.clientMessageId ||
    message.metadata?.client_message_id === handoff.clientMessageId ||
    messageHasQueueAdmission(message.metadata, handoff.clientQueueId)
  );
}

export function matchesOpeningQueueEntry(
  entry: QueuedMessage,
  handoff: OpeningMessageHandoff,
): boolean {
  const metadata = entry.metadata as Record<string, unknown> | undefined;
  return (
    entry.id === handoff.clientQueueId ||
    metadata?.client_queue_id === handoff.clientQueueId ||
    stringArray(metadata?.queue_admission_ids).includes(handoff.clientQueueId)
  );
}

export function toOpeningMessageAttachments(
  attachments: ChatSubmitPayload["attachments"],
): OpeningMessageAttachment[] {
  return (attachments ?? []).flatMap((attachment) => {
    if (
      attachment.type !== "image" &&
      attachment.type !== "audio" &&
      attachment.type !== "resource"
    ) {
      return [];
    }
    return [
      {
        type: attachment.type,
        ...(attachment.attachment_id ? { attachment_id: attachment.attachment_id } : {}),
        mime_type: attachment.mime_type,
        ...(attachment.name ? { name: attachment.name } : {}),
        ...(typeof attachment.size_bytes === "number" ? { size_bytes: attachment.size_bytes } : {}),
        ...(attachment.delivery_mode ? { delivery_mode: attachment.delivery_mode } : {}),
      },
    ];
  });
}

function messageHasQueueAdmission(metadata: MessageMetadata | undefined, queueId: string) {
  return (
    metadata?.client_queue_id === queueId ||
    stringArray(metadata?.queue_admission_ids).includes(queueId)
  );
}

function stringArray(value: unknown): string[] {
  return Array.isArray(value)
    ? value.filter((item): item is string => typeof item === "string")
    : [];
}

function isOpeningMessageHandoff(value: unknown): value is OpeningMessageHandoff {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return false;
  const candidate = value as Partial<OpeningMessageHandoff>;
  return (
    typeof candidate.text === "string" &&
    Array.isArray(candidate.attachments) &&
    candidate.attachments.every(isOpeningMessageAttachment) &&
    typeof candidate.clientMessageId === "string" &&
    typeof candidate.clientQueueId === "string" &&
    typeof candidate.attempted === "boolean" &&
    (candidate.status === "pending" || candidate.status === "failed")
  );
}

function isOpeningMessageAttachment(value: unknown): value is OpeningMessageAttachment {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return false;
  const attachment = value as Partial<OpeningMessageAttachment>;
  return (
    (attachment.type === "image" ||
      attachment.type === "audio" ||
      attachment.type === "resource") &&
    typeof attachment.mime_type === "string"
  );
}
