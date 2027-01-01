import type { Message } from "@/lib/types/http";

/** The ACP v2 adapter's generic foreground failure text for Codex ACP v2. */
// i18n-exempt: provider evidence matched verbatim, not localized UI copy.
export const CODEX_FOREGROUND_FAILURE_TEXT = "ACP v2 agent reported a foreground error";

/**
 * The complete provider explanation paired with Codex ACP v2's generic
 * foreground failure. This is provider evidence, never localized UI copy.
 */
// i18n-exempt: provider evidence matched verbatim, not localized UI copy.
export const CODEX_CYBERSECURITY_POLICY_NOTICE =
  "This content was flagged for possible cybersecurity risk. If this seems wrong, try rephrasing your request. If you’re doing authorized security work that requires more cyber permissive safeguards, apply for Daybreak access via https://platform.openai.com/settings/organization/status-and-access before retrying.";

/** Display-only marker added to the paired status row; stored rows keep their shape. */
export const CODEX_POLICY_WARNING_KEY = "codex_policy_warning";

function isCodexPolicyNoticeMessage(message: Message): boolean {
  return (
    message.author_type === "agent" &&
    message.type === "message" &&
    message.content.trim() === CODEX_CYBERSECURITY_POLICY_NOTICE
  );
}

function isCodexForegroundFailureStatus(message: Message): boolean {
  const metadata = message.metadata as Record<string, unknown> | undefined;
  return (
    message.author_type === "agent" &&
    message.type === "status" &&
    message.content.trim() === CODEX_FOREGROUND_FAILURE_TEXT &&
    metadata?.agent_id === "codex-acp" &&
    metadata.runtime_retained === true &&
    metadata.failure_scope === "turn"
  );
}

function isCodexPolicyWarningPair(notice: Message, status: Message): boolean {
  return (
    isCodexPolicyNoticeMessage(notice) &&
    isCodexForegroundFailureStatus(status) &&
    Boolean(notice.session_id) &&
    notice.session_id === status.session_id &&
    Boolean(notice.turn_id) &&
    notice.turn_id === status.turn_id
  );
}

/**
 * Collapses one exact Codex policy notice followed by its retained generic
 * foreground failure into a single display row. Stored messages are never
 * mutated; an uncertain or partial pair stays untouched.
 */
export function pairCodexPolicyWarningMessages(messages: Message[]): Message[] {
  let paired = false;
  const output: Message[] = [];
  for (let index = 0; index < messages.length; index += 1) {
    const notice = messages[index];
    const status = messages[index + 1];
    if (status && isCodexPolicyWarningPair(notice, status)) {
      paired = true;
      output.push({
        ...status,
        metadata: {
          ...status.metadata,
          [CODEX_POLICY_WARNING_KEY]: true,
        },
      });
      index += 1;
      continue;
    }
    output.push(notice);
  }
  return paired ? output : messages;
}
