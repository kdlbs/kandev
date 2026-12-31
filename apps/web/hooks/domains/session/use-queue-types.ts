import type { QueueMessageParams } from "@/lib/api/domains/queue-api";
import type { EntityReference } from "@/lib/types/entity-reference";
import type { TaskPlanCommentRef, TaskPreviewFeedbackRef } from "@/lib/types/http";

export type MessageAttachment = {
  type: string;
  data?: string;
  attachment_id?: string;
  mime_type: string;
  name?: string;
  size_bytes?: number;
  delivery_mode?: "prompt" | "path";
  comment_id?: string;
};

export type QueueMessageInput = {
  taskId: string;
  content: string;
  model?: string;
  planMode?: boolean;
  attachments?: MessageAttachment[];
  entityReferences?: EntityReference[];
  contextFilesMeta?: QueueMessageParams["context_files"];
  clientQueueId?: string;
  planCommentRefs?: TaskPlanCommentRef[];
  previewFeedbackRefs?: TaskPreviewFeedbackRef[];
  requirePrimarySession?: boolean;
  /** Replace the running turn with this message as soon as the queue holds it. */
  sendNow?: boolean;
  /** Turn the user saw when they requested Send now. */
  expectedTurnId?: string;
  /** Client-observed task turn-error stamp for this exact session. */
  observedTurnErrorStamp?: string;
};
