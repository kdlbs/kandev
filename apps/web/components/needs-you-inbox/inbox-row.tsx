"use client";

import { useCallback, useMemo, useRef, useState, type RefObject } from "react";
import {
  IconAlertTriangle,
  IconChevronDown,
  IconChevronRight,
  IconGitPullRequest,
  IconLock,
  IconMessageQuestion,
} from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { useLateClarificationMessage } from "@/hooks/use-late-clarification-message";
import {
  useClarificationGroup,
  type ClarificationOutcome,
} from "@/hooks/domains/session/use-clarification-group";
import { formatRelativeTime } from "@/lib/i18n/formats";
import { rowPrimaryText, rowSecondaryText } from "@/lib/needs-you-inbox/row-presentation";
import type { ClarificationInboxBundle } from "@/lib/types/clarification-inbox";
import type { ClarificationRequestMetadata, Message } from "@/lib/types/http";
import type { InboxItem, InboxItemKind } from "@/lib/types/inbox";
import { ClarificationPanelSection } from "@/components/task/chat/clarification-panel-section";
import { ItemActions } from "./inbox-row-actions";
import { PermissionAnswer } from "@/components/permissions/permission-answer";
import type { PermissionOption } from "@/lib/permissions/respond";
import type { PermissionActionType } from "@/lib/types/permission";
import { UnansweredRow } from "./unanswered-row";
import { PRDetails, PullRequestAskAction } from "./inbox-pr-row-details";
import type { InboxDisplayItem, InboxRowNavigation } from "./inbox-row-types";

export type { InboxDisplayItem, InboxPRTask, InboxRowNavigation } from "./inbox-row-types";

function navigationAttributes(navigation?: InboxRowNavigation) {
  return navigation
    ? {
        "data-inbox-row": "",
        "data-inbox-row-key": navigation.key,
        tabIndex: navigation.tabIndex,
      }
    : {};
}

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

function inboxMessages(item: InboxItem): Message[] {
  if ((item.kind !== "question" && item.kind !== "unanswered") || !Array.isArray(item.detail)) {
    return [];
  }
  return item.detail as Message[];
}

function clarificationBundle(item: InboxItem, messages: Message[]): ClarificationInboxBundle {
  const first = messages[0];
  const metadata = first?.metadata as ClarificationRequestMetadata | undefined;
  return {
    pending_id: item.key,
    task_id: item.task_id,
    session_id: item.session_id,
    session_state: metadata?.agent_disconnected ? "IDLE" : "WAITING_FOR_INPUT",
    task_title: item.task_title,
    created_at: item.since,
    context: metadata?.context ?? "",
    messages,
  };
}

function questionPrompt(item: InboxItem, t: (key: string) => string): string {
  const messages = inboxMessages(item);
  const metadata = messages[0]?.metadata as ClarificationRequestMetadata | undefined;
  return (
    metadata?.question?.prompt ||
    detailText(item.detail, "prompt", "Prompt") ||
    t("needsYouInbox:questionFromAgent")
  );
}

function questionShape(messages: Message[]) {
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

function rowKindLabel(kind: InboxItemKind | "pull_request", t: (key: string) => string) {
  return t(`needsYouInbox:kind.${kind}`);
}

const recoveryReasonKeys: Readonly<Record<string, string>> = {
  native_state_missing: "recovery.reason.nativeStateMissing",
  native_resume_unsupported: "recovery.reason.nativeResumeUnsupported",
  workspace_incompatible: "recovery.reason.workspaceIncompatible",
  unresolved_durable_work: "recovery.reason.unresolvedWork",
  unknown_prompt_outcome: "recovery.reason.unknownPromptOutcome",
};

function recoveryReasonText(item: InboxItem, t: (key: string) => string): string {
  const reason = detailText(item.detail, "reason", "Reason");
  const key = Object.hasOwn(recoveryReasonKeys, reason)
    ? recoveryReasonKeys[reason]
    : "recovery.reason.other";
  return t(`needsYouInbox:${key}`);
}

const permissionOptionKinds = new Set([
  "allow_once",
  "allow_always",
  "reject_once",
  "reject_always",
]);

function permissionMessage(item: InboxItem): Message | null {
  const detail = detailRecord(item.detail);
  const requestId = detail.request_id;
  const pendingId = detail.id;
  if (typeof requestId !== "string" || !requestId || typeof pendingId !== "string" || !pendingId) {
    return null;
  }
  const options = Array.isArray(detail.options)
    ? detail.options.flatMap((raw): PermissionOption[] => {
        const option = detailRecord(raw);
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
          },
        ];
      })
    : [];
  const title = detailText(item.detail, "title", "Title", "context", "Context");
  if (options.length === 0) return null;
  return {
    id: pendingId,
    task_id: item.task_id as Message["task_id"],
    session_id: item.session_id as Message["session_id"],
    author_type: "agent",
    content: title,
    type: "permission_request",
    created_at: item.since,
    metadata: {
      pending_id: pendingId,
      request_id: requestId,
      tool_call_id: detailText(item.detail, "tool_call_id", "ToolCallID"),
      action_type: detailText(item.detail, "action_type", "ActionType") as PermissionActionType,
      action_details: { description: detailText(item.detail, "context", "Context") },
      options,
    },
  };
}

function PermissionInboxRow({
  item,
  onChanged,
  navigation,
}: {
  item: InboxItem;
  onChanged: () => void;
  navigation?: InboxRowNavigation;
}) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const message = useMemo(() => permissionMessage(item), [item]);
  const typeLabel = rowKindLabel(item.kind, t);
  return (
    <article
      {...navigationAttributes(navigation)}
      className="min-w-0 px-3 py-2.5 focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring focus-visible:outline-offset-[-2px] sm:px-4"
      data-testid="inbox-item-row"
      data-kind="permission"
    >
      <div className="flex min-w-0 items-start gap-3 sm:items-center">
        <span
          className="mt-1 flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-muted sm:mt-0"
          role="img"
          aria-label={typeLabel}
        >
          <ItemIcon kind="permission" />
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
            <span className="min-w-0 truncate text-sm font-medium">{item.task_title}</span>
            <Badge variant="outline" className="shrink-0">
              {typeLabel}
            </Badge>
            {item.since && (
              <span className="text-xs text-muted-foreground" data-testid="inbox-row-age">
                {formatRelativeTime(item.since)}
              </span>
            )}
          </div>
          <p className="mt-1 min-w-0 break-words text-xs text-muted-foreground">
            {itemPrimaryText(item, t)}
          </p>
        </div>
        {message && (
          <Button
            type="button"
            variant="outline"
            className="min-h-11 cursor-pointer"
            aria-expanded={expanded}
            onClick={() => setExpanded((current) => !current)}
            data-inbox-main-action=""
          >
            {t("needsYouInbox:reviewPermission")}
          </Button>
        )}
        <ItemActions item={item} hidden={false} onChanged={onChanged} />
      </div>
      {expanded && message && (
        <div className="mt-3 pl-11 sm:pl-11" data-testid="inbox-permission-answer-region">
          <PermissionAnswer
            permission={{ message }}
            showAllOptions
            onEngaged={() => undefined}
            onDone={onChanged}
          />
        </div>
      )}
    </article>
  );
}

function itemPrimaryText(item: InboxDisplayItem, t: (key: string) => string) {
  if (item.kind === "pull_request") {
    return item.prs
      .flatMap((pr) => pr.reasons)
      .map((reason) => t(`needsYouInbox:pr.reasons.${reason.kind}`))
      .join(" · ");
  }
  if (item.kind === "question" || item.kind === "unanswered") {
    return rowPrimaryText(
      clarificationBundle(item, inboxMessages(item)),
      t("needsYouInbox:questionFromAgent"),
    );
  }
  if (item.kind === "failed") {
    return detailText(item.detail, "reason", "Reason") || t("needsYouInbox:kind.failed");
  }
  if (item.kind === "recovery") {
    return recoveryReasonText(item, t);
  }
  return (
    detailText(item.detail, "title", "Title", "context", "Context") ||
    t("needsYouInbox:kind.permission")
  );
}

function ItemIcon({ kind }: { kind: InboxDisplayItem["kind"] }) {
  const className = "h-4 w-4";
  if (kind === "question" || kind === "unanswered")
    return <IconMessageQuestion className={`${className} text-yellow-500`} />;
  if (kind === "permission") return <IconLock className={`${className} text-blue-500`} />;
  if (kind === "pull_request")
    return <IconGitPullRequest className={`${className} text-purple-500`} />;
  return <IconAlertTriangle className={`${className} text-amber-500`} />;
}

type SimpleQuestion = NonNullable<ReturnType<typeof questionShape>>;

function submitQuestionOption(
  question: SimpleQuestion | null,
  disabled: boolean,
  group: ReturnType<typeof useClarificationGroup>,
  optionId: string,
) {
  if (!question || disabled) return;
  const answer = { question_id: question.questionId, selected_options: [optionId] };
  group.recordAnswer(question.questionId, answer);
  void group.submitCollected({ [question.questionId]: answer });
}

function QuestionQuickAnswers({
  question,
  disabled,
  onChoose,
  onWrite,
}: {
  question: SimpleQuestion;
  disabled: boolean;
  onChoose: (optionId: string) => void;
  onWrite: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap gap-2 px-4 pb-3 pl-14">
      {question.question.options.map((option) => (
        <Button
          key={option.option_id}
          type="button"
          variant="outline"
          className="cursor-pointer whitespace-normal"
          disabled={disabled}
          onClick={() => onChoose(option.option_id)}
          data-testid="inbox-quick-answer"
          {...(option === question.question.options[0] ? { "data-inbox-enter-focus": "" } : {})}
        >
          {option.label}
        </Button>
      ))}
      {question.allowCustomText && (
        <Button type="button" variant="ghost" className="cursor-pointer" onClick={onWrite}>
          {t("needsYouInbox:writeAnswer")}
        </Button>
      )}
    </div>
  );
}

function QuestionSubmissionError({ error, onRetry }: { error: boolean; onRetry: () => void }) {
  const { t } = useTranslation();
  if (!error) return null;
  return (
    <p className="px-4 pb-2 pl-14 text-xs text-destructive" role="alert">
      {t("needsYouInbox:answerFailed")}{" "}
      <button type="button" className="underline" onClick={onRetry}>
        {t("needsYouInbox:retry")}
      </button>
    </p>
  );
}

function ExpandedQuestionPanel({
  messages,
  handleOutcome,
  lateAnswer,
  group,
  rowRef,
  allocationRef,
  reservedSiblingRefs,
}: {
  messages: Message[];
  handleOutcome: (outcome: ClarificationOutcome) => void;
  lateAnswer: ReturnType<typeof useLateClarificationMessage>;
  group: ReturnType<typeof useClarificationGroup>;
  rowRef: RefObject<HTMLElement | null>;
  allocationRef?: RefObject<HTMLElement | null>;
  reservedSiblingRefs: readonly RefObject<HTMLElement | null>[];
}) {
  return (
    <ClarificationPanelSection
      pending
      messages={messages}
      onResolved={() => undefined}
      onOutcome={handleOutcome}
      onLateAnswer={lateAnswer.send}
      lateAnswerState={lateAnswer.state}
      clarificationGroup={group}
      shortcutScopeRef={rowRef}
      initialMaxHeightVh={50}
      allocationRef={allocationRef}
      anchorRef={rowRef}
      reservedSiblingRefs={reservedSiblingRefs}
    />
  );
}

function QuestionRowHeader({
  item,
  bundle,
  primaryText,
  expanded,
  rowHeaderRef,
  onToggle,
  onRowChanged,
}: {
  item: InboxItem;
  bundle: ClarificationInboxBundle;
  primaryText: string;
  expanded: boolean;
  rowHeaderRef: RefObject<HTMLDivElement | null>;
  onToggle: () => void;
  onRowChanged: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      ref={rowHeaderRef}
      className="flex min-w-0 items-center gap-2 px-3 py-2.5 sm:gap-3 sm:px-4"
    >
      <button
        type="button"
        className="flex min-h-11 min-w-0 flex-1 items-center gap-3 text-left"
        onClick={onToggle}
        aria-expanded={expanded}
        data-testid="needs-you-inbox-row-toggle"
        data-inbox-main-action=""
      >
        <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-muted">
          <IconMessageQuestion className="h-4 w-4 text-yellow-500" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-medium">{primaryText}</span>
          <span className="block truncate text-xs text-muted-foreground">
            {rowSecondaryText(bundle)} · {rowKindLabel(item.kind, t)}
          </span>
        </span>
        {item.since && (
          <span
            className="hidden shrink-0 text-xs text-muted-foreground sm:inline"
            data-testid="inbox-row-age"
          >
            {formatRelativeTime(item.since)}
          </span>
        )}
        {expanded ? (
          <IconChevronDown className="h-4 w-4 shrink-0 text-muted-foreground" />
        ) : (
          <IconChevronRight className="h-4 w-4 shrink-0 text-muted-foreground" />
        )}
      </button>
      <ItemActions item={item} hidden={false} onChanged={onRowChanged} />
    </div>
  );
}

function QuestionAnswerRow({
  item,
  messages,
  onRowChanged,
  allocationRef,
  navigation,
}: {
  item: InboxItem;
  messages: Message[];
  onRowChanged: () => void;
  allocationRef?: RefObject<HTMLElement | null>;
  navigation?: InboxRowNavigation;
}) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const rowRef = useRef<HTMLDivElement>(null);
  const rowHeaderRef = useRef<HTMLDivElement>(null);
  const reservedSiblingRefs = useMemo(() => [rowHeaderRef], []);
  const bundle = useMemo(() => clarificationBundle(item, messages), [item, messages]);
  const primaryText = questionPrompt(item, t);
  const handleOutcome = useCallback(
    (outcome: ClarificationOutcome) => {
      if (outcome.kind !== "submission_failed") onRowChanged();
    },
    [onRowChanged],
  );
  const lateAnswer = useLateClarificationMessage(messages[0]);
  const group = useClarificationGroup(messages, handleOutcome, lateAnswer.send);
  const simple = questionShape(messages);
  const disabled = group.submitState === "submitting" || group.lateAnswerState === "sending";

  return (
    <div
      ref={rowRef}
      {...navigationAttributes(navigation)}
      className="focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring focus-visible:outline-offset-[-2px]"
      data-testid="needs-you-inbox-row"
      data-pending-id={item.key}
      data-kind={item.kind}
    >
      <QuestionRowHeader
        item={item}
        bundle={bundle}
        primaryText={primaryText}
        expanded={expanded}
        rowHeaderRef={rowHeaderRef}
        onToggle={() => setExpanded((current) => !current)}
        onRowChanged={onRowChanged}
      />
      {simple && !expanded && (
        <QuestionQuickAnswers
          question={simple}
          disabled={disabled}
          onChoose={(optionId) => submitQuestionOption(simple, disabled, group, optionId)}
          onWrite={() => setExpanded(true)}
        />
      )}
      <QuestionSubmissionError
        error={group.submitState === "error"}
        onRetry={() => void group.retry()}
      />
      {expanded && (
        <ExpandedQuestionPanel
          messages={messages}
          handleOutcome={handleOutcome}
          lateAnswer={lateAnswer}
          group={group}
          rowRef={rowRef}
          allocationRef={allocationRef}
          reservedSiblingRefs={reservedSiblingRefs}
        />
      )}
    </div>
  );
}

function rowTestId(item: InboxDisplayItem): string {
  if (item.kind === "pull_request") return "pr-attention-row";
  if (item.kind === "failed") return "failed-inbox-row";
  return "inbox-item-row";
}

function StandardInboxRow({
  item,
  hidden,
  onChanged,
  navigation,
}: {
  item: InboxDisplayItem;
  hidden: boolean;
  onChanged: () => void;
  navigation?: InboxRowNavigation;
}) {
  const { t } = useTranslation();
  const primaryText = itemPrimaryText(item, t);
  const isPR = item.kind === "pull_request";
  const typeLabel = rowKindLabel(item.kind, t);
  return (
    <article
      {...navigationAttributes(navigation)}
      className="flex min-w-0 items-start gap-3 px-3 py-2.5 focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring focus-visible:outline-offset-[-2px] sm:items-center sm:px-4"
      data-testid={rowTestId(item)}
      data-kind={item.kind}
    >
      <span
        className="mt-1 flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-muted sm:mt-0"
        role="img"
        aria-label={typeLabel}
      >
        <ItemIcon kind={item.kind} />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          <span className="min-w-0 truncate text-sm font-medium">{item.task_title}</span>
          <Badge variant="outline" className="shrink-0">
            {typeLabel}
          </Badge>
          {!isPR && item.since && (
            <span className="text-xs text-muted-foreground" data-testid="inbox-row-age">
              {formatRelativeTime(item.since)}
            </span>
          )}
        </div>
        <p className="mt-1 min-w-0 break-words text-xs text-muted-foreground">{primaryText}</p>
        {isPR && <PRDetails item={item} />}
        {hidden && item.hidden?.state === "snoozed" && item.hidden.snooze_until && (
          <p className="mt-1 text-xs text-muted-foreground">
            {t("needsYouInbox:snoozedUntil", {
              time: formatRelativeTime(item.hidden.snooze_until),
            })}
          </p>
        )}
        {hidden && item.hidden?.state === "dismissed" && (
          <p className="mt-1 text-xs text-muted-foreground">{t("needsYouInbox:dismissed")}</p>
        )}
      </div>
      {isPR && !hidden && <PullRequestAskAction item={item} onChanged={onChanged} />}
      <ItemActions item={item} hidden={hidden} onChanged={onChanged} />
    </article>
  );
}

export function InboxRow({
  item,
  hidden = false,
  allocationRef,
  onChanged,
  navigation,
}: {
  item: InboxDisplayItem;
  hidden?: boolean;
  allocationRef?: RefObject<HTMLElement | null>;
  onChanged: () => void;
  navigation?: InboxRowNavigation;
}) {
  if (item.kind === "unanswered" && !hidden) {
    return (
      <UnansweredRow
        item={item}
        onChanged={onChanged}
        allocationRef={allocationRef}
        navigation={navigation}
      />
    );
  }
  if (item.kind === "question" && !hidden) {
    return (
      <QuestionAnswerRow
        item={item}
        messages={inboxMessages(item)}
        onRowChanged={onChanged}
        allocationRef={allocationRef}
        navigation={navigation}
      />
    );
  }
  if (item.kind === "permission" && !hidden) {
    return <PermissionInboxRow item={item} onChanged={onChanged} navigation={navigation} />;
  }
  return (
    <StandardInboxRow item={item} hidden={hidden} onChanged={onChanged} navigation={navigation} />
  );
}
