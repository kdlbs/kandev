"use client";

import { useCallback, useMemo, useRef, useState, type RefObject } from "react";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { useLateClarificationMessage } from "@/hooks/use-late-clarification-message";
import {
  useClarificationGroup,
  type ClarificationOutcome,
} from "@/hooks/domains/session/use-clarification-group";
import {
  inboxMessages,
  itemContext,
  itemTitle,
  permissionMessage,
  questionShape,
} from "@/lib/needs-you-inbox/item-presentation";
import type { Message } from "@/lib/types/http";
import type { InboxItem } from "@/lib/types/inbox";
import { ClarificationPanelSection } from "@/components/task/chat/clarification-panel-section";
import { PermissionAnswer } from "@/components/permissions/permission-answer";
import { DisclosureAction, InboxItemFrame, ItemDetails } from "./inbox-item-frame";
import type { InboxItemRowProps } from "./inbox-item-frame";
import { PullRequestInboxRow } from "./inbox-pr-row";
import { UnansweredRow } from "./unanswered-row";
import type { InboxDisplayItem } from "./inbox-row-types";
import { clarificationResponseErrorTranslationKey } from "@/lib/clarification/response-error";

export type { InboxDisplayItem, InboxPRTask, InboxRowNavigation } from "./inbox-row-types";

function PermissionInboxRow({ item, onChanged, navigation }: InboxItemRowProps<InboxItem>) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const message = useMemo(() => permissionMessage(item), [item]);
  return (
    <InboxItemFrame
      item={item}
      onChanged={onChanged}
      navigation={navigation}
      title={itemTitle(item, t)}
      details={<ItemDetails parts={itemContext(item, t)} since={item.since} />}
      mainAction={
        message ? (
          <DisclosureAction
            label={t("needsYouInbox:reviewPermission")}
            expanded={expanded}
            onToggle={() => setExpanded((current) => !current)}
          />
        ) : undefined
      }
    >
      {expanded && message && (
        <div
          className="mt-2 rounded-md border border-border bg-background p-3 md:ml-6.5"
          data-testid="inbox-permission-answer-region"
        >
          <PermissionAnswer
            permission={{ message }}
            showAllOptions
            onEngaged={() => undefined}
            onDone={onChanged}
          />
        </div>
      )}
    </InboxItemFrame>
  );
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
    <>
      {question.question.options.map((option, index) => (
        <Button
          key={option.option_id}
          type="button"
          variant="outline"
          className="h-auto min-h-7 max-w-full cursor-pointer whitespace-normal py-1 text-left [overflow-wrap:anywhere] max-md:h-auto [@media(pointer:coarse)]:h-auto"
          disabled={disabled}
          onClick={() => onChoose(option.option_id)}
          data-testid="inbox-quick-answer"
          {...(index === 0 ? { "data-inbox-enter-focus": "" } : {})}
        >
          {option.label}
        </Button>
      ))}
      {question.allowCustomText && (
        <Button
          type="button"
          variant="ghost"
          className="cursor-pointer text-muted-foreground"
          onClick={onWrite}
        >
          {t("needsYouInbox:writeAnswer")}
        </Button>
      )}
    </>
  );
}

function QuestionSubmissionError({
  onRetry,
  errorCode,
}: {
  onRetry: () => void;
  errorCode?: string;
}) {
  const { t } = useTranslation();
  return (
    <p className="mt-0.5 mb-2.5 text-xs text-destructive [@media(pointer:fine)]:mb-0" role="alert">
      {t(clarificationResponseErrorTranslationKey(errorCode, "needsYouInbox:answerFailed"))}{" "}
      {/* Negative margins keep the touch target from moving the text around it. The
          bottom margin keeps the target clear of the answer buttons. */}
      <button
        type="button"
        className="-mx-2 -my-3.5 inline-flex min-h-11 min-w-11 cursor-pointer items-center justify-center px-2 underline [@media(pointer:fine)]:m-0 [@media(pointer:fine)]:min-h-0 [@media(pointer:fine)]:min-w-0 [@media(pointer:fine)]:p-0"
        onClick={onRetry}
      >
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

function QuestionAnswerRow({
  item,
  onChanged,
  allocationRef,
  navigation,
}: InboxItemRowProps<InboxItem> & { allocationRef?: RefObject<HTMLElement | null> }) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const rowRef = useRef<HTMLDivElement>(null);
  const headerRef = useRef<HTMLDivElement>(null);
  const reservedSiblingRefs = useMemo(() => [headerRef], []);
  const messages = useMemo(() => inboxMessages(item), [item]);
  const handleOutcome = useCallback(
    (outcome: ClarificationOutcome) => {
      if (outcome.kind !== "submission_failed") onChanged();
    },
    [onChanged],
  );
  const lateAnswer = useLateClarificationMessage(messages[0]);
  const group = useClarificationGroup(messages, handleOutcome, lateAnswer.send);
  const simple = questionShape(messages);
  const disabled = group.submitState === "submitting" || group.lateAnswerState === "sending";
  const toggle = { expanded, onToggle: () => setExpanded((current) => !current) };

  return (
    <InboxItemFrame
      item={item}
      onChanged={onChanged}
      navigation={navigation}
      rootRef={rowRef}
      headerRef={headerRef}
      title={itemTitle(item, t)}
      details={<ItemDetails parts={itemContext(item, t)} since={item.since} />}
      toggle={toggle}
      mainAction={
        !simple || expanded ? (
          <DisclosureAction label={t("needsYouInbox:answerQuestion")} {...toggle} />
        ) : undefined
      }
      error={
        !expanded && group.submitState === "error" ? (
          <QuestionSubmissionError
            errorCode={group.lastResult?.errorCode}
            onRetry={() => void group.retry()}
          />
        ) : undefined
      }
      answers={
        simple && !expanded ? (
          <QuestionQuickAnswers
            question={simple}
            disabled={disabled}
            onChoose={(optionId) => submitQuestionOption(simple, disabled, group, optionId)}
            onWrite={() => setExpanded(true)}
          />
        ) : undefined
      }
    >
      {expanded && (
        <div className="mt-2 md:pl-6.5">
          <ExpandedQuestionPanel
            messages={messages}
            handleOutcome={handleOutcome}
            lateAnswer={lateAnswer}
            group={group}
            rowRef={rowRef}
            allocationRef={allocationRef}
            reservedSiblingRefs={reservedSiblingRefs}
          />
        </div>
      )}
    </InboxItemFrame>
  );
}

function PlainInboxRow({ item, hidden, onChanged, navigation }: InboxItemRowProps<InboxItem>) {
  const { t } = useTranslation();
  return (
    <InboxItemFrame
      item={item}
      hidden={hidden}
      onChanged={onChanged}
      navigation={navigation}
      title={itemTitle(item, t)}
      details={<ItemDetails parts={itemContext(item, t)} since={item.since} />}
    />
  );
}

export function InboxRow({
  item,
  hidden = false,
  allocationRef,
  onChanged,
  navigation,
}: InboxItemRowProps<InboxDisplayItem> & { allocationRef?: RefObject<HTMLElement | null> }) {
  const shared = { onChanged, navigation };
  if (item.kind === "pull_request")
    return <PullRequestInboxRow item={item} hidden={hidden} {...shared} />;
  if (hidden) return <PlainInboxRow item={item} hidden {...shared} />;
  if (item.kind === "unanswered")
    return <UnansweredRow item={item} allocationRef={allocationRef} {...shared} />;
  if (item.kind === "question")
    return <QuestionAnswerRow item={item} allocationRef={allocationRef} {...shared} />;
  if (item.kind === "permission") return <PermissionInboxRow item={item} {...shared} />;
  return <PlainInboxRow item={item} {...shared} />;
}
