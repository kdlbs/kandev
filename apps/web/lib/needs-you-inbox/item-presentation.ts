import type { TFunction } from "i18next";
import type { PermissionOption } from "@/lib/permissions/respond";
import type { ClarificationRequestMetadata, Message } from "@/lib/types/http";
import type { InboxItem } from "@/lib/types/inbox";
import type { PermissionActionType } from "@/lib/types/permission";

function detailRecord(detail: unknown): Record<string, unknown> {
  return typeof detail === "object" && detail !== null && !Array.isArray(detail)
    ? (detail as Record<string, unknown>)
    : {};
}

function detailText(detail: unknown, ...keys: string[]): string {
  const record = detailRecord(detail);
  for (const key of keys) {
    const value = record[key];
    if (typeof value === "string" && value.trim()) return value;
  }
  return "";
}

function messageQuestion(message: Message | undefined) {
  return (message?.metadata as ClarificationRequestMetadata | undefined)?.question;
}

export function inboxMessages(item: InboxItem): Message[] {
  if ((item.kind !== "question" && item.kind !== "unanswered") || !Array.isArray(item.detail)) {
    return [];
  }
  return item.detail as Message[];
}

function questionText(item: InboxItem, t: TFunction): string {
  const messages = inboxMessages(item);
  const question = messageQuestion(messages[0]);
  const metadata = messages[0]?.metadata as ClarificationRequestMetadata | undefined;
  return (
    question?.prompt?.trim() ||
    question?.title?.trim() ||
    metadata?.context?.trim() ||
    detailText(item.detail, "prompt", "Prompt") ||
    t("needsYouInbox:questionFromAgent")
  );
}

export function questionShape(messages: Message[]) {
  if (messages.length !== 1) return null;
  const metadata = messages[0].metadata as ClarificationRequestMetadata | undefined;
  const question = metadata?.question;
  const questionId = metadata?.question_id ?? question?.id;
  if (!question || !questionId || question.images?.length) return null;
  if (question.options.length < 1 || question.options.length > 4) return null;
  if (question.options.some((option) => !option.label.trim() || Boolean(option.images?.length)))
    return null;
  return { question, questionId, allowCustomText: question.allow_custom_text !== false };
}

const recoveryReasonKeys: Readonly<Record<string, string>> = {
  native_state_missing: "recovery.reason.nativeStateMissing",
  native_resume_unsupported: "recovery.reason.nativeResumeUnsupported",
  workspace_incompatible: "recovery.reason.workspaceIncompatible",
  unresolved_durable_work: "recovery.reason.unresolvedWork",
  unknown_prompt_outcome: "recovery.reason.unknownPromptOutcome",
};

function recoveryReasonText(item: InboxItem, t: TFunction): string {
  const reason = detailText(item.detail, "reason", "Reason");
  const key = Object.hasOwn(recoveryReasonKeys, reason)
    ? recoveryReasonKeys[reason]
    : "recovery.reason.other";
  return t(`needsYouInbox:${key}`);
}

/** The first line of a row: what the operator has to deal with. */
export function itemTitle(item: InboxItem, t: TFunction): string {
  if (item.kind === "question" || item.kind === "unanswered") return questionText(item, t);
  if (item.kind === "recovery") return recoveryReasonText(item, t);
  if (item.kind === "permission") {
    return (
      detailText(item.detail, "title", "Title", "context", "Context") ||
      t("needsYouInbox:kind.permission")
    );
  }
  return item.task_title || item.task_id;
}

/** The second line of a row without its age: the task, then the item type. */
export function itemContext(item: InboxItem, t: TFunction): string[] {
  if (item.kind === "failed") {
    const reason = detailText(item.detail, "reason", "Reason");
    return [reason ? t("needsYouInbox:failedReason", { reason }) : t("needsYouInbox:kind.failed")];
  }
  const task = item.task_title || item.task_id;
  if (item.kind === "unanswered") return [task, t("needsYouInbox:continuedWithoutAnswer")];
  const questions = inboxMessages(item).filter((message) => Boolean(messageQuestion(message)));
  if (questions.length > 1)
    return [task, t("needsYouInbox:questionCount", { count: questions.length })];
  return [task, t(`needsYouInbox:kind.${item.kind}`)];
}

const permissionOptionKinds = new Set([
  "allow_once",
  "allow_always",
  "reject_once",
  "reject_always",
]);

function permissionOptions(raw: unknown): PermissionOption[] {
  if (!Array.isArray(raw)) return [];
  return raw.flatMap((entry): PermissionOption[] => {
    const option = detailRecord(entry);
    if (
      typeof option.option_id !== "string" ||
      typeof option.label !== "string" ||
      typeof option.kind !== "string" ||
      !permissionOptionKinds.has(option.kind)
    ) {
      return [];
    }
    return [
      {
        option_id: option.option_id,
        name: option.label,
        kind: option.kind as PermissionOption["kind"],
        ...(Object.keys(detailRecord(option.metadata)).length > 0
          ? { metadata: detailRecord(option.metadata) }
          : {}),
      },
    ];
  });
}

export function permissionMessage(item: InboxItem): Message | null {
  const detail = detailRecord(item.detail);
  const requestId = detail.request_id;
  const pendingId = detail.id;
  if (typeof requestId !== "string" || !requestId || typeof pendingId !== "string" || !pendingId) {
    return null;
  }
  const options = permissionOptions(detail.options);
  if (options.length === 0) return null;
  const actionDetails = detailRecord(detail.action_details);
  const context = detailText(item.detail, "context", "Context");
  const projectedActionDetails = { ...actionDetails };
  if (
    (typeof projectedActionDetails.description !== "string" ||
      !projectedActionDetails.description) &&
    context
  ) {
    projectedActionDetails.description = context;
  }
  return {
    id: pendingId,
    task_id: item.task_id as Message["task_id"],
    session_id: item.session_id as Message["session_id"],
    author_type: "agent",
    content: detailText(item.detail, "title", "Title", "context", "Context"),
    type: "permission_request",
    created_at: item.since,
    metadata: {
      pending_id: pendingId,
      request_id: requestId,
      tool_call_id: detailText(item.detail, "tool_call_id", "ToolCallID"),
      action_type: detailText(item.detail, "action_type", "ActionType") as PermissionActionType,
      action_details: projectedActionDetails,
      options,
    },
  };
}
