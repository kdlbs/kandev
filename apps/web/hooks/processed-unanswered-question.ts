import type { ClarificationRequestMetadata, Message } from "@/lib/types/http";
import { canAnswerAsNewMessage } from "@/lib/utils/pending-clarification";

/** Closed and replaced bundles keep their pending status and gain one of these. */
type QuestionMetadata = ClarificationRequestMetadata & {
  closed_reason?: string;
  merged_into?: string;
};

function clarificationMetadata(message: Message): QuestionMetadata | undefined {
  return message.type === "clarification_request"
    ? (message.metadata as QuestionMetadata | undefined)
    : undefined;
}

/** The plain empty-reply row; filter warnings and configuration results use other variants. */
function isEmptyReplyNotice(message: Message): boolean {
  const metadata = message.metadata as { empty_turn?: boolean; variant?: string } | undefined;
  return metadata?.empty_turn === true && metadata.variant === "neutral";
}

/** Bundles that were closed, merged or already answered by a late message. */
function settledBundleIds(messages: Message[]): Set<string> {
  const settled = new Set<string>();
  for (const message of messages) {
    const metadata = clarificationMetadata(message);
    if (metadata?.closed_reason || metadata?.merged_into) settled.add(metadata.pending_id);
    // `useLateClarificationMessage` assigns `late:<pending_id>:<uuid>`.
    if (message.author_type === "user" && message.id.startsWith("late:")) {
      settled.add(message.id.split(":")[1]);
    }
  }
  return settled;
}

/** First question of the newest unanswered bundle asked before the prompt. */
function findUnansweredQuestion(messages: Message[], prompt: Message): Message | undefined {
  const settled = settledBundleIds(messages);
  let question: Message | undefined;
  let bundleId: string | undefined;
  for (let index = messages.indexOf(prompt) - 1; index >= 0; index--) {
    const metadata = clarificationMetadata(messages[index]);
    if (!metadata || messages[index].turn_id === prompt.turn_id) continue;
    if (settled.has(metadata.pending_id) || !canAnswerAsNewMessage(metadata, false)) continue;
    bundleId ??= metadata.pending_id;
    if (metadata.pending_id === bundleId) question = messages[index];
  }
  return question;
}

/**
 * Adds `unanswered_question_message_id` to the empty-reply row of the latest
 * prompt when an earlier question is still unanswered. Looks at loaded messages
 * only and returns the same array when nothing changes.
 */
export function linkUnansweredQuestion(messages: Message[]): Message[] {
  const prompt = messages.findLast((message) => message.author_type === "user");
  if (!prompt?.turn_id) return messages;
  const notice = messages.findLast(
    (message) => message.turn_id === prompt.turn_id && isEmptyReplyNotice(message),
  );
  if (!notice) return messages;
  const question = findUnansweredQuestion(messages, prompt);
  if (!question) return messages;
  return messages.map((message) =>
    message === notice
      ? {
          ...message,
          metadata: { ...message.metadata, unanswered_question_message_id: question.id },
        }
      : message,
  );
}
