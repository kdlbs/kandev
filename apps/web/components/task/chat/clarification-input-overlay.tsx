"use client";

/* eslint-disable max-lines -- the overlay keeps active and late-answer lifecycle states together. */

import {
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { IconInfoCircle } from "@tabler/icons-react";
import type {
  Message,
  ClarificationRequestMetadata,
  ClarificationAnswer,
  ClarificationOption,
  ClarificationQuestion,
} from "@/lib/types/http";
import { withAnswerExtras } from "@/lib/clarification/answer-extras";
import {
  useClarificationGroup,
  type ClarificationOutcome,
} from "@/hooks/domains/session/use-clarification-group";
import type {
  LateClarificationSnapshot,
  LateClarificationState,
} from "@/hooks/use-late-clarification-message";
import type { MessageAdmissionOutcome } from "@/hooks/use-message-handler";
import type { ClarificationGroupApi } from "@/hooks/domains/session/use-clarification-group";
import { useClarificationEscapeGuard } from "@/hooks/use-clarification-escape-guard";
import {
  CLARIFICATION_CUSTOM_TEXT_MAX_RUNES,
  ClarificationCarouselNav,
  ClarificationCustomInput,
  ClarificationOptions,
  countRunes,
} from "./clarification-overlay-parts";
import { ClarificationOverlayTopBar } from "./clarification-overlay-header";
import { ClarificationStatusBanner } from "./clarification-status-banner";
import { ClarificationAnswerAttachments } from "./clarification-answer-attachments";
import { useClarificationAnswerAttachments } from "./use-clarification-answer-attachments";
import { QuestionImages } from "./question-images";
import { QuestionImageGallery } from "./question-image-gallery";
import { buildReviewSegments } from "@/lib/question-review/segments";
import { regionCommentsReady } from "@/lib/question-review/regions";
import {
  ChoiceStageImageHint,
  choiceStageImageId,
  QuestionReviewButton,
  QuestionReviewPlaceholder,
} from "./question-review/question-review-controls";
import { QuestionReviewDialog } from "./question-review/question-review-dialog";
import { ShowImageContext } from "./question-review/review-image-request";
import {
  isQuestionReviewAvailable,
  useQuestionReview,
} from "./question-review/use-question-review";
import {
  clarificationDraftBundleKey,
  useClarificationDraft,
  useRegisterRetainedClarificationPanel,
} from "./clarification-draft-context";
import { useClarificationAuthorityReset } from "./use-clarification-authority-reset";
import { sameAttachmentIDs } from "./use-clarification-answer-attachments";
import { ClarificationMarkdown } from "./clarification-markdown";
import { useTranslation } from "react-i18next";

type ClarificationInputOverlayProps = {
  messages: readonly Message[] | null | undefined;
  onResolved: () => void;
  shortcutScopeRef: RefObject<HTMLElement | null>;
  keyboardShortcutsEnabled?: boolean;
  previewsEnabled?: boolean;
  /** True when the session no longer has a live clarification waiter. */
  agentDisconnected?: boolean;
  // Called when the user presses Escape. Unlike Skip, this must not answer or
  // reject the bundle — it only dismisses the UI (e.g. collapses the panel).
  // The question stays pending and the agent stays blocked.
  onDismiss: () => void;
  // Called by the expanded header's collapse control.
  onCollapse?: () => void;
  onToggleSize?: () => void;
  sizeExpanded?: boolean;
  canExpandPanel?: boolean;
  collapseContentId?: string;
  // Additive: reports every settled submission outcome, distinct from
  // onResolved's narrower "this caller's own answer landed" signal. The
  // task session and Quick Chat hosts leave this unset and keep their
  // existing behavior identical; the Needs-you Inbox is the first host that
  // needs to tell "this caller won" apart from "another caller won" /
  // "no longer active" / "submission failed" to decide whether to remove its
  // row (design-02#Failure-and-recovery).
  onOutcome?: (outcome: ClarificationOutcome) => void;
  mode?: "active" | "late";
  onLateAnswer?: (snapshot: LateClarificationSnapshot) => Promise<MessageAdmissionOutcome>;
  /** Restores a late-message draft after its inline form was removed. */
  initialAnswers?: readonly ClarificationAnswer[];
  /** Shares late-message admission state across transcript and active hosts. */
  lateAnswerState?: LateClarificationState;
  clarificationGroup?: ClarificationGroupApi;
  retainLateDraft?: boolean;
  retainedInPanel?: boolean;
  waitingQuestion?: boolean;
};

type SingleQuestionMeta = {
  message: Message;
  metadata: ClarificationRequestMetadata;
  question: ClarificationQuestion;
  questionId: string;
};

function readSingleQuestionMeta(message: Message | null | undefined): SingleQuestionMeta | null {
  if (!message) return null;
  const metadata = message.metadata as ClarificationRequestMetadata | undefined;
  if (!metadata?.question) return null;
  const questionId = metadata.question_id ?? metadata.question.id;
  if (!questionId) return null;
  return { message, metadata, question: metadata.question, questionId };
}

function resolveQuestionMessages(messages: readonly Message[] | null | undefined): Message[] {
  if (messages && messages.length > 0) return [...messages];
  return [];
}

function sortMessagesByQuestionIndex(messages: Message[]): Message[] {
  return messages.slice().sort((a, b) => {
    const ai = (a.metadata as ClarificationRequestMetadata | undefined)?.question_index ?? 0;
    const bi = (b.metadata as ClarificationRequestMetadata | undefined)?.question_index ?? 0;
    return ai - bi;
  });
}

function readQuestionTotal(message: Message | undefined): number | undefined {
  return (message?.metadata as ClarificationRequestMetadata | undefined)?.question_total;
}

function readSharedContext(message: Message | undefined): string | null {
  const context = (message?.metadata as ClarificationRequestMetadata | undefined)?.context;
  return context?.trim() ? context : null;
}

function isQuestionAnsweredAt(
  messages: readonly Message[],
  answers: Record<string, ClarificationAnswer>,
  index: number,
): boolean {
  const message = messages[index];
  if (!message) return false;
  const questionId = readSingleQuestionMeta(message)?.questionId;
  return questionId ? Boolean(answers[questionId]) : false;
}

function firstOpenQuestionIndex(
  messages: readonly Message[],
  answers: Record<string, ClarificationAnswer>,
): number {
  return messages.findIndex((_, index) => !isQuestionAnsweredAt(messages, answers, index));
}

function computeAllAnswered(
  sortedMessages: Message[],
  answers: Record<string, ClarificationAnswer>,
): boolean {
  return (
    sortedMessages.length > 0 &&
    sortedMessages.every((m) => {
      const id = readSingleQuestionMeta(m)?.questionId;
      return id ? Boolean(answers[id]) : false;
    })
  );
}

type CardProps = {
  previewsEnabled: boolean;
  /** The review stage shows this question's images, so the card omits thumbnails. */
  stageOwnsImages?: boolean;
  onInspectionChange: (open: boolean) => void;
  meta: SingleQuestionMeta;
  index: number;
  total: number;
  selectedOption: string | null;
  customCommittedText: string | null;
  customDraft: string;
  customActive: boolean;
  isSubmitting: boolean;
  showAgentDisconnected: boolean;
  showWaitingQuestion: boolean;
  onSelectOption: (optionId: string) => void;
  onCustomDraftChange: (text: string) => void;
  onSubmitCustom: (text: string, toOpenQuestion?: boolean) => void;
  onRequestFinalSubmit: () => void;
  attachmentActions?: ReactNode;
  onPasteFiles?: (files: File[], issue?: "unreadable-image") => void;
  showFinalSubmit?: boolean;
  finalSubmitDisabled?: boolean;
  onFinalSubmit?: () => void;
};

function clarificationAttachmentInputProps(props: CardProps) {
  return {
    attachmentActions: props.attachmentActions,
    onPasteFiles: props.onPasteFiles,
    showFinalSubmit: props.showFinalSubmit,
    finalSubmitDisabled: props.finalSubmitDisabled,
    onFinalSubmit: props.onFinalSubmit,
  };
}

function renderCardOptionPreview(props: CardProps, option: ClarificationOption): ReactNode {
  const { metadata } = props.meta;
  if (props.stageOwnsImages || !option.images?.length) return null;
  return (
    <QuestionImages
      pendingId={metadata.pending_id}
      questionId={props.meta.questionId}
      sessionId={props.meta.message.session_id}
      images={option.images}
      enabled={props.previewsEnabled}
      onInspectionChange={props.onInspectionChange}
    />
  );
}

function ClarificationCardIntro({
  meta,
  index,
  total,
  showAgentDisconnected,
  showWaitingQuestion,
}: Pick<CardProps, "meta" | "index" | "total" | "showAgentDisconnected" | "showWaitingQuestion">) {
  const { t } = useTranslation();
  const { question, metadata } = meta;
  return (
    <>
      {showAgentDisconnected && (
        <div
          data-testid="clarification-deferred-notice"
          className="mb-2 flex items-center gap-1.5 text-xs text-slate-600 dark:text-slate-400"
        >
          <IconInfoCircle className="h-3.5 w-3.5 flex-shrink-0" />
          {t("task:theAgentHasMovedOn")}
        </div>
      )}
      {showWaitingQuestion && (
        <div
          data-testid="clarification-waiting-notice"
          className="mb-2 flex items-center gap-1.5 text-xs text-sky-600 dark:text-sky-400"
        >
          <IconInfoCircle className="h-3.5 w-3.5 flex-shrink-0" />
          {t("task:anotherQuestionWaiting")}
        </div>
      )}
      {(total > 1 || metadata.question.title) && (
        <div className="flex items-center gap-2 mb-2 text-xs text-muted-foreground">
          {total > 1 && (
            <span data-testid="clarification-progress-chip">
              {t("task:questionOfTotal", { index: index + 1, total })}
            </span>
          )}
          {metadata.question.title && (
            <span data-testid="clarification-question-title" className="text-muted-foreground/70">
              {total > 1 ? "· " : ""}
              <ClarificationMarkdown variant="inline">
                {metadata.question.title}
              </ClarificationMarkdown>
            </span>
          )}
        </div>
      )}
      <ClarificationMarkdown
        variant="block"
        className="mb-3 max-w-none text-sm font-medium [&>*:first-child]:mt-0 [&>*:last-child]:mb-0"
      >
        {question.prompt}
      </ClarificationMarkdown>
    </>
  );
}

function ClarificationCard(props: CardProps) {
  const {
    meta,
    index,
    total,
    selectedOption,
    customCommittedText,
    customDraft,
    customActive,
    isSubmitting,
    showAgentDisconnected,
    showWaitingQuestion,
    onSelectOption,
    onCustomDraftChange,
    onSubmitCustom,
    onRequestFinalSubmit,
  } = props;
  const { question, metadata } = meta;
  return (
    <QuestionImageGallery question={question}>
      <div
        data-testid="clarification-question-card"
        data-question-id={meta.questionId}
        data-question-index={String(index)}
        className="px-4 pt-1 pb-4"
      >
        <ClarificationCardIntro
          meta={meta}
          index={index}
          total={total}
          showAgentDisconnected={showAgentDisconnected}
          showWaitingQuestion={showWaitingQuestion}
        />
        {!props.stageOwnsImages && (
          <QuestionImages
            pendingId={metadata.pending_id}
            questionId={meta.questionId}
            sessionId={meta.message.session_id}
            images={question.images}
            enabled={props.previewsEnabled}
            onInspectionChange={props.onInspectionChange}
          />
        )}
        <ClarificationOptions
          options={question.options}
          selectedOption={selectedOption}
          isSubmitting={isSubmitting}
          customActive={customActive}
          onSelectOption={onSelectOption}
          renderOptionPreview={(option) => renderCardOptionPreview(props, option)}
          renderOptionBadge={
            props.stageOwnsImages
              ? (option) => <ChoiceStageImageHint question={question} option={option} />
              : undefined
          }
        />
        {question.allow_custom_text !== false && (
          <ClarificationCustomInput
            draft={customDraft}
            isSubmitting={isSubmitting}
            committedText={customCommittedText}
            active={customActive}
            onChange={onCustomDraftChange}
            onSubmit={onSubmitCustom}
            onRequestFinalSubmit={onRequestFinalSubmit}
            {...clarificationAttachmentInputProps(props)}
          />
        )}
      </div>
    </QuestionImageGallery>
  );
}

function useResolveCallback(
  submitState: ReturnType<typeof useClarificationGroup>["submitState"],
  onResolved: () => void,
) {
  const last = useRef(submitState);
  useEffect(() => {
    if (last.current !== submitState && submitState === "ok") {
      onResolved();
    }
    last.current = submitState;
  }, [submitState, onResolved]);
}

// Tells an ancestor dialog (Quick Chat) whether this widget will actually act
// on a given Escape keydown, so the dialog never swallows an Escape that
// nothing here is going to handle. Mirrors CarouselKeyboardShortcuts's own
// gate exactly (enabled, in-scope target, no modifier, not already claimed)
// instead of a separately-derived approximation that could drift out of sync
// with it.
//
// Also records which exact event object this predicate armed. Radix's
// DismissableLayer intercepts Escape on `document` in the capture phase --
// before CarouselKeyboardShortcuts's own bubble-phase `window` listener runs
// -- and the dialog calls event.preventDefault() itself right after this
// predicate returns true. By the time the window listener sees the event,
// e.defaultPrevented is therefore already true for every Escape this
// predicate armed, indistinguishable by flag alone from an unrelated in-scope
// consumer (cancelling a queued-message edit, closing an @-mention popup)
// having already claimed it first. The recorded event reference lets the
// window listener tell those two cases apart: the same object means it was
// this predicate's own doing.
function useEscapeGuardRegistration(
  handledHere: boolean,
  shortcutScopeRef: RefObject<HTMLElement | null>,
) {
  const armedEventRef = useRef<KeyboardEvent | null>(null);
  const testEscapeGuard = useCallback(
    (event: KeyboardEvent) => {
      const armed =
        handledHere &&
        isWithinScope(event.target, shortcutScopeRef) &&
        !shouldIgnoreEscape(event) &&
        !event.defaultPrevented;
      if (armed) armedEventRef.current = event;
      return armed;
    },
    [handledHere, shortcutScopeRef],
  );
  useClarificationEscapeGuard(testEscapeGuard);
  return armedEventRef;
}

type CarouselShortcutArgs = {
  enabled: boolean;
  scopeRef: RefObject<HTMLElement | null>;
  armedEventRef: RefObject<KeyboardEvent | null>;
  meta: SingleQuestionMeta;
  activeIndex: number;
  total: number;
  canSubmit: boolean;
  onPick: (index: number) => void;
  onPrev: () => void;
  onNext: () => void;
  onDismiss: () => void;
  onSubmit: () => void;
};

function isEditableTarget(target: EventTarget | null): target is HTMLElement {
  return (
    target instanceof HTMLElement &&
    (target.isContentEditable || target.tagName === "INPUT" || target.tagName === "TEXTAREA")
  );
}

// shouldIgnoreShortcut filters out events that the overlay must not handle:
// keystrokes inside an editable control (the user is typing) and any modifier
// combo (so we don't hijack browser shortcuts like Cmd/Ctrl+1..9 for tab
// switching or Alt+ArrowLeft for back-navigation).
function shouldIgnoreShortcut(e: KeyboardEvent): boolean {
  if (isEditableTarget(e.target)) return true;
  return e.metaKey || e.ctrlKey || e.altKey || e.shiftKey;
}

// Escape does not insert a character, so unlike the other shortcuts it must
// still collapse the panel while focus is in the composer or another
// editable control -- the ordinary state right after sending the message
// that triggered the clarification. Only an actual modifier combo blocks it.
function shouldIgnoreEscape(e: KeyboardEvent): boolean {
  return e.metaKey || e.ctrlKey || e.altKey || e.shiftKey;
}

function isWithinScope(
  target: EventTarget | null,
  scopeRef: RefObject<HTMLElement | null>,
): boolean {
  return target instanceof Node && Boolean(scopeRef.current?.contains(target));
}

// tryHandleMetaEnter returns true when the event was Cmd/Ctrl+Enter, so the
// caller can short-circuit. When focus is inside the custom-text input it
// returns true *without* invoking onSubmit — the input's own keydown handler
// owns that path and is responsible for committing the draft + final submit.
function tryHandleMetaEnter(e: KeyboardEvent, canSubmit: boolean, onSubmit: () => void): boolean {
  if (e.key !== "Enter" || e.shiftKey || e.altKey) return false;
  if (!e.metaKey && !e.ctrlKey) return false;
  if (isEditableTarget(e.target)) return true;
  e.preventDefault();
  if (canSubmit) onSubmit();
  return true;
}

function CarouselKeyboardShortcuts(args: CarouselShortcutArgs) {
  const { enabled, scopeRef, armedEventRef } = args;
  const optionsCount = args.meta.question.options.length;
  const isLast = args.activeIndex === args.total - 1;
  const { canSubmit, onPick, onPrev, onNext, onDismiss, onSubmit } = args;
  useEffect(() => {
    if (!enabled) return;
    const onKey = (e: KeyboardEvent) => {
      if (!isWithinScope(e.target, scopeRef)) return;
      if (tryHandleMetaEnter(e, canSubmit, onSubmit)) return;
      if (e.key === "Escape") {
        if (shouldIgnoreEscape(e)) return;
        // Bail if some other in-scope consumer (cancelling a queued-message
        // edit, closing an @-mention/slash-command popup) already claimed
        // this Escape -- but not if the only thing that claimed it was our
        // own paired guard predicate (see useEscapeGuardRegistration), which
        // always runs first and always sets e.defaultPrevented for events it
        // arms.
        if (e.defaultPrevented && armedEventRef.current !== e) return;
        e.preventDefault();
        onDismiss();
        return;
      }
      if (shouldIgnoreShortcut(e)) return;
      if (e.key === "ArrowLeft") {
        e.preventDefault();
        onPrev();
        return;
      }
      if (e.key === "ArrowRight") {
        e.preventDefault();
        if (isLast && canSubmit) onSubmit();
        else onNext();
        return;
      }
      const num = Number.parseInt(e.key, 10);
      if (Number.isFinite(num) && num >= 1 && num <= optionsCount) {
        e.preventDefault();
        onPick(num - 1);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [
    enabled,
    scopeRef,
    armedEventRef,
    optionsCount,
    isLast,
    canSubmit,
    onPick,
    onPrev,
    onNext,
    onDismiss,
    onSubmit,
  ]);
  return null;
}

type CarouselBodyProps = {
  previewsEnabled: boolean;
  stageOwnsImages?: boolean;
  onInspectionChange: (open: boolean) => void;
  sortedMessages: Message[];
  meta: SingleQuestionMeta | null;
  group: ReturnType<typeof useClarificationGroup>;
  activeIndex: number;
  setActiveIndex: (idx: number) => void;
  customDrafts: Record<string, string>;
  setCustomDrafts: React.Dispatch<React.SetStateAction<Record<string, string>>>;
  allAnswered: boolean;
  isSubmitting: boolean;
  agentDisconnected: boolean;
  lateMode: boolean;
  waitingQuestion: boolean;
  shortcutScopeRef: RefObject<HTMLElement | null>;
  armedEventRef: RefObject<KeyboardEvent | null>;
  keyboardShortcutsEnabled: boolean;
  onSubmit: () => void;
  attachmentActions?: ReactNode;
  onPasteFiles?: (files: File[], issue?: "unreadable-image") => void;
  showFinalSubmit?: boolean;
  finalSubmitDisabled?: boolean;
  onFinalSubmit?: () => void;
  onDismiss: () => void;
};

type QuestionHandlerCtx = {
  meta: SingleQuestionMeta;
  group: ReturnType<typeof useClarificationGroup>;
  /** True when answering should not move to the next question. */
  stayOnAnswer: boolean;
  activeIndex: number;
  total: number;
  setActiveIndex: (idx: number) => void;
  /** Index of the first question without an answer, or -1. */
  firstOpenIndex: number;
  setCustomDrafts: React.Dispatch<React.SetStateAction<Record<string, string>>>;
};

type ClarificationCarouselControlsProps = {
  meta: SingleQuestionMeta;
  total: number;
  activeIndex: number;
  setActiveIndex: (index: number) => void;
  isSubmitting: boolean;
  emphasizeNext: boolean;
  keyboardShortcutsEnabled: boolean;
  shortcutScopeRef: RefObject<HTMLElement | null>;
  armedEventRef: RefObject<KeyboardEvent | null>;
  canSubmit: boolean;
  onSelectOption: (optionId: string) => void;
  onDismiss: () => void;
  onSubmit: () => void;
};

function ClarificationCarouselControls({
  meta,
  total,
  activeIndex,
  setActiveIndex,
  isSubmitting,
  emphasizeNext,
  keyboardShortcutsEnabled,
  shortcutScopeRef,
  armedEventRef,
  canSubmit,
  onSelectOption,
  onDismiss,
  onSubmit,
}: ClarificationCarouselControlsProps) {
  return (
    <>
      {total > 1 && (
        <ClarificationCarouselNav
          activeIndex={activeIndex}
          total={total}
          isSubmitting={isSubmitting}
          emphasizeNext={emphasizeNext}
          onPrev={() => setActiveIndex(Math.max(0, activeIndex - 1))}
          onNext={() => setActiveIndex(Math.min(total - 1, activeIndex + 1))}
        />
      )}
      <CarouselKeyboardShortcuts
        enabled={keyboardShortcutsEnabled && !isSubmitting}
        scopeRef={shortcutScopeRef}
        armedEventRef={armedEventRef}
        meta={meta}
        activeIndex={activeIndex}
        total={total}
        canSubmit={canSubmit}
        onPick={(idx) => onSelectOption(meta.question.options[idx].option_id)}
        onPrev={() => setActiveIndex(Math.max(0, activeIndex - 1))}
        onNext={() => setActiveIndex(Math.min(total - 1, activeIndex + 1))}
        onDismiss={onDismiss}
        onSubmit={onSubmit}
      />
    </>
  );
}

type AnswerSubmitter = (override?: Record<string, ClarificationAnswer>) => void | Promise<void>;

function chooseSubmitter(
  lateMode: boolean,
  lateInteraction: boolean,
  lateSubmitter: AnswerSubmitter,
  lateRetry: AnswerSubmitter,
  activeSubmitter: AnswerSubmitter,
): AnswerSubmitter {
  if (lateMode) return lateSubmitter;
  if (lateInteraction) return lateRetry;
  return activeSubmitter;
}

type QuestionHandlers = {
  onSelectOption: (optionId: string) => void;
  onCustomDraftChange: (value: string) => void;
  onSubmitCustom: (text: string, toOpenQuestion?: boolean) => void;
};

type SelectionState = {
  selectedOption: string | null;
  customCommittedText: string | null;
  draft: string;
  customActive: boolean;
};

function deriveSelectionState(
  meta: SingleQuestionMeta,
  answers: Record<string, ClarificationAnswer>,
  customDrafts: Record<string, string>,
): SelectionState {
  const stored = answers[meta.questionId];
  const selected = stored?.selected_options ?? [];
  const selectedOption = selected.length > 0 ? selected[0] : null;
  const customCommittedText = stored?.custom_text ?? null;
  const draft = customDrafts[meta.questionId] ?? "";
  const hasCustomText = draft.trim().length > 0 || (customCommittedText?.length ?? 0) > 0;
  const customActive = !selectedOption && hasCustomText;
  return { selectedOption, customCommittedText, draft, customActive };
}

function buildQuestionHandlers(ctx: QuestionHandlerCtx): QuestionHandlers {
  const { meta, group, stayOnAnswer, activeIndex, total, firstOpenIndex } = ctx;
  const { setActiveIndex, setCustomDrafts } = ctx;

  // Every answer now records a draft. Single-question bundles submit only
  // through the explicit trailing Send action, so files can be attached after
  // a choice is made.
  const commitAnswer = (answer: ClarificationAnswer, toOpenQuestion = false) => {
    group.recordAnswer(meta.questionId, answer);
    if (stayOnAnswer) return;
    if (activeIndex < total - 1) setActiveIndex(activeIndex + 1);
    else if (toOpenQuestion && firstOpenIndex >= 0) setActiveIndex(firstOpenIndex);
  };

  return {
    onSelectOption(optionId) {
      // Picking an option wipes any in-flight draft so the answer state and
      // the visible input agree (custom_text and selected_options are mutually
      // exclusive at commit time).
      setCustomDrafts((prev) => {
        if (!prev[meta.questionId]) return prev;
        return { ...prev, [meta.questionId]: "" };
      });
      commitAnswer({ question_id: meta.questionId, selected_options: [optionId] });
    },
    // Live-record the draft so the stepper updates and the custom input lights
    // up the moment the user types. Emptying the draft clears the answer so
    // allAnswered reverts to false. Enter/Cmd+Enter still drives advance/submit.
    // An over-limit draft is also treated as unanswered (W4): otherwise it
    // could sit recorded from live-typing and reach the header Submit button,
    // which has no per-question rune check of its own, and fail the request
    // with an opaque 400 the user never saw coming from this input.
    onCustomDraftChange(value) {
      setCustomDrafts((prev) => ({ ...prev, [meta.questionId]: value }));
      const trimmed = value.trim();
      if (trimmed.length === 0 || countRunes(trimmed) > CLARIFICATION_CUSTOM_TEXT_MAX_RUNES) {
        group.clearAnswer(meta.questionId);
        return;
      }
      group.recordAnswer(meta.questionId, {
        question_id: meta.questionId,
        selected_options: [],
        custom_text: trimmed,
      });
    },
    onSubmitCustom(text, toOpenQuestion) {
      const trimmed = text.trim();
      if (!trimmed) return;
      commitAnswer(
        { question_id: meta.questionId, selected_options: [], custom_text: trimmed },
        toOpenQuestion,
      );
    },
  };
}
function anyAgentDisconnected(messages: Message[]): boolean {
  return messages.some(
    (m) => (m.metadata as ClarificationRequestMetadata | undefined)?.agent_disconnected === true,
  );
}

/** Selecting a choice in the review view also brings its image onto the stage. */
function useSelectAndShowImage(meta: SingleQuestionMeta | null, stageOwnsImages?: boolean) {
  const showStageImage = useContext(ShowImageContext);
  return (optionId: string, select: (optionId: string) => void) => {
    select(optionId);
    if (!stageOwnsImages || !meta) return;
    const option = meta.question.options.find((candidate) => candidate.option_id === optionId);
    const imageId = choiceStageImageId(option);
    if (imageId) showStageImage?.(imageId);
  };
}

function ClarificationCarouselBody({
  previewsEnabled,
  stageOwnsImages,
  onInspectionChange,
  sortedMessages,
  meta,
  group,
  activeIndex,
  setActiveIndex,
  customDrafts,
  setCustomDrafts,
  allAnswered,
  isSubmitting,
  agentDisconnected,
  lateMode,
  waitingQuestion,
  shortcutScopeRef,
  armedEventRef,
  keyboardShortcutsEnabled,
  onSubmit,
  attachmentActions,
  onPasteFiles,
  showFinalSubmit,
  finalSubmitDisabled,
  onFinalSubmit,
  onDismiss,
}: CarouselBodyProps) {
  const selectAndShow = useSelectAndShowImage(meta, stageOwnsImages);
  const total = sortedMessages.length;
  const showAgentDisconnectedAtTop = agentDisconnected || anyAgentDisconnected(sortedMessages);
  const isSingleQuestion = total === 1;

  if (!meta) return null;

  const { selectedOption, customCommittedText, draft, customActive } = deriveSelectionState(
    meta,
    group.answers,
    customDrafts,
  );

  const handlers = buildQuestionHandlers({
    meta,
    group,
    // The review view keeps the images of the answered question on screen.
    stayOnAnswer: isSingleQuestion || Boolean(stageOwnsImages),
    activeIndex,
    total,
    firstOpenIndex: firstOpenQuestionIndex(sortedMessages, group.answers),
    setActiveIndex,
    setCustomDrafts,
  });
  const { onCustomDraftChange, onSubmitCustom } = handlers;
  const onSelectOption = (optionId: string) => selectAndShow(optionId, handlers.onSelectOption);

  return (
    <>
      <ClarificationCard
        previewsEnabled={previewsEnabled}
        stageOwnsImages={stageOwnsImages}
        onInspectionChange={onInspectionChange}
        meta={meta}
        index={activeIndex}
        total={total}
        selectedOption={selectedOption}
        customCommittedText={customCommittedText}
        customDraft={draft}
        customActive={customActive}
        isSubmitting={isSubmitting}
        showAgentDisconnected={lateMode || (activeIndex === 0 && showAgentDisconnectedAtTop)}
        showWaitingQuestion={waitingQuestion}
        onSelectOption={onSelectOption}
        onCustomDraftChange={onCustomDraftChange}
        onSubmitCustom={onSubmitCustom}
        onRequestFinalSubmit={onSubmit}
        attachmentActions={attachmentActions}
        onPasteFiles={onPasteFiles}
        showFinalSubmit={showFinalSubmit}
        finalSubmitDisabled={finalSubmitDisabled}
        onFinalSubmit={onFinalSubmit}
      />
      <ClarificationCarouselControls
        meta={meta}
        total={total}
        activeIndex={activeIndex}
        setActiveIndex={setActiveIndex}
        isSubmitting={isSubmitting}
        emphasizeNext={Boolean(stageOwnsImages) && Boolean(group.answers[meta.questionId])}
        keyboardShortcutsEnabled={keyboardShortcutsEnabled}
        shortcutScopeRef={shortcutScopeRef}
        armedEventRef={armedEventRef}
        canSubmit={allAnswered}
        onSelectOption={onSelectOption}
        onDismiss={onDismiss}
        onSubmit={onSubmit}
      />
    </>
  );
}

// eslint-disable-next-line max-lines-per-function, complexity, sonarjs/cognitive-complexity -- coordinates the complete clarification overlay lifecycle.
export function ClarificationInputOverlay({
  messages,
  onResolved,
  onOutcome,
  mode = "active",
  onLateAnswer,
  initialAnswers,
  shortcutScopeRef,
  keyboardShortcutsEnabled = true,
  previewsEnabled = true,
  agentDisconnected = false,
  onDismiss,
  onCollapse,
  onToggleSize,
  sizeExpanded,
  canExpandPanel,
  collapseContentId,
  lateAnswerState,
  clarificationGroup,
  retainLateDraft = false,
  retainedInPanel = false,
  waitingQuestion = false,
}: ClarificationInputOverlayProps) {
  const { t } = useTranslation();
  const [inspectingImage, setInspectingImage] = useState(false);
  const lateMode = mode === "late";
  const sortedMessages = useMemo(
    () => sortMessagesByQuestionIndex(resolveQuestionMessages(messages)),
    [messages],
  );
  const localGroup = useClarificationGroup(sortedMessages, onOutcome, onLateAnswer);
  const group = clarificationGroup ?? localGroup;
  const questionIds = useMemo(
    () =>
      sortedMessages
        .map((message) => readSingleQuestionMeta(message)?.questionId)
        .filter((questionId): questionId is string => Boolean(questionId)),
    [sortedMessages],
  );
  const attachments = useClarificationAnswerAttachments({
    messages: sortedMessages,
    questionIds,
    pendingId: group.pendingId,
  });
  const { readyAttachments } = attachments;
  const [lateStatus, setLateStatus] = useState<"idle" | "sending" | "sent" | "queued" | "error">(
    "idle",
  );
  const [lateSnapshot, setLateSnapshot] = useState<LateClarificationSnapshot | null>(null);
  const sharedLateStatus = lateMode ? (lateAnswerState?.status ?? "idle") : "idle";
  const effectiveLateStatus = sharedLateStatus === "idle" ? lateStatus : sharedLateStatus;
  const effectiveLateSnapshot = lateMode
    ? (lateAnswerState?.snapshot ?? lateSnapshot)
    : lateSnapshot;
  const isSubmitting =
    group.submitState === "submitting" ||
    group.lateAnswerState === "sending" ||
    effectiveLateStatus === "sending";
  const lateInteraction = lateMode || group.lateAnswerState !== "idle";
  const draftKey = group.pendingId
    ? clarificationDraftBundleKey(sortedMessages[0]?.session_id ?? null, group.pendingId)
    : null;
  useRegisterRetainedClarificationPanel(draftKey, retainedInPanel);
  const draftQuestions = useMemo(
    () =>
      sortedMessages.flatMap((message) => {
        const meta = readSingleQuestionMeta(message);
        if (!meta) return [];
        return [{ id: meta.questionId, optionIds: meta.question.options.map((o) => o.option_id) }];
      }),
    [sortedMessages],
  );
  const reviewSegments = useMemo(
    () =>
      buildReviewSegments(
        sortedMessages.flatMap((message) => {
          const questionMeta = readSingleQuestionMeta(message);
          return questionMeta
            ? [{ questionId: questionMeta.questionId, question: questionMeta.question }]
            : [];
        }),
      ),
    [sortedMessages],
  );
  const review = useQuestionReview({
    pendingId: group.pendingId,
    available: isQuestionReviewAvailable({
      hasImages: reviewSegments.some((segment) => segment.images.length > 0),
      lateStatus: lateMode ? effectiveLateStatus : group.lateAnswerState,
      submitState: lateMode ? "idle" : group.submitState,
    }),
  });
  const {
    customDrafts,
    setCustomDrafts,
    annotations,
    setAnnotations,
    rawActiveIndex,
    setActiveIndex,
    savedAnswers,
    generation,
    dismissPanel,
  } = useClarificationDraft(
    draftKey,
    group.answers,
    group.submitState === "ok" ||
      group.submitState === "expired" ||
      effectiveLateStatus === "sent" ||
      effectiveLateStatus === "queued",
    {
      questions: draftQuestions,
      questionTotal: readQuestionTotal(sortedMessages[0]),
      mode,
      retainLateDraft,
      retainedInPanel,
    },
  );
  useClarificationAuthorityReset(generation, group.answers, group.clearAnswer);
  const dismissLateDraft = useCallback(() => {
    if (retainLateDraft) dismissPanel();
    onDismiss();
  }, [dismissPanel, onDismiss, retainLateDraft]);
  const attachmentsReady = attachments.allReady && regionCommentsReady(annotations);
  const sentAnswers = lateMode
    ? (lateAnswerState?.snapshot?.answers ?? initialAnswers)
    : initialAnswers;
  // A retained draft is at least as recent as the last submitted snapshot.
  const restoredAnswers =
    (lateMode && retainLateDraft ? savedAnswers : undefined) ??
    sentAnswers ??
    (lateMode ? undefined : savedAnswers);
  const overwriteDrafts = lateMode && restoredAnswers !== savedAnswers;
  const initialAnswersKey = JSON.stringify(restoredAnswers ?? []);
  useEffect(() => {
    if (!restoredAnswers || restoredAnswers.length === 0) return;
    for (const answer of restoredAnswers) {
      group.recordAnswer(answer.question_id, answer);
    }
    setCustomDrafts((current) => {
      const next = { ...current };
      let changed = false;
      for (const answer of restoredAnswers) {
        if (answer.custom_text === undefined) continue;
        // The retained raw draft is the user's exact unfinished text. An
        // answer payload is trimmed before recording, so it only fills a
        // question that has no raw draft of its own (including an explicitly
        // empty one). Late-answer snapshots keep their existing overwrite.
        if (!overwriteDrafts && Object.hasOwn(current, answer.question_id)) continue;
        if (next[answer.question_id] === answer.custom_text) continue;
        next[answer.question_id] = answer.custom_text;
        changed = true;
      }
      return changed ? next : current;
    });
    setAnnotations((current) => {
      const next = { ...current };
      let changed = false;
      for (const answer of restoredAnswers) {
        if (!answer.annotations?.length) continue;
        if (!overwriteDrafts && Object.hasOwn(current, answer.question_id)) continue;
        next[answer.question_id] = answer.annotations;
        changed = true;
      }
      return changed ? next : current;
    });
  }, [group.recordAnswer, initialAnswersKey, overwriteDrafts, restoredAnswers, setAnnotations]);
  // Clamp the active index to the current bundle size so late-arriving
  // messages or shrunk bundles never put us out of range.
  const total = sortedMessages.length;
  const activeIndex = total === 0 ? 0 : Math.min(rawActiveIndex, total - 1);
  const activeMessage = sortedMessages[activeIndex] ?? null;
  const meta = activeMessage ? readSingleQuestionMeta(activeMessage) : null;
  const sharedContext = readSharedContext(sortedMessages[0]);
  const allowCustomText = meta?.question.allow_custom_text !== false;
  const attachmentActions = meta ? (
    <ClarificationAnswerAttachments
      questionId={meta.questionId}
      controller={attachments}
      disabled={isSubmitting}
      variant={allowCustomText ? "input" : "header"}
    />
  ) : null;
  const enrichAnswers = useCallback(
    (answers: Record<string, ClarificationAnswer>) => {
      const enriched: Record<string, ClarificationAnswer> = {};
      for (const [questionId, answer] of Object.entries(answers)) {
        enriched[questionId] = withAnswerExtras(
          answer,
          readyAttachments(questionId),
          annotations[questionId],
        );
      }
      return enriched;
    },
    [annotations, readyAttachments],
  );
  useEffect(() => {
    for (const questionId of questionIds) {
      const answer = group.answers[questionId];
      if (!answer) continue;
      const ready = readyAttachments(questionId);
      if (sameAttachmentIDs(answer.attachments, ready)) continue;
      group.recordAnswer(questionId, {
        ...answer,
        attachments: ready.length > 0 ? ready : undefined,
      });
    }
  }, [group.answers, group.recordAnswer, questionIds, readyAttachments]);
  useEffect(() => {
    if (attachments.totalCount === 0) return;
    if (
      group.submitState === "ok" ||
      group.lateAnswerState === "sent" ||
      group.lateAnswerState === "queued" ||
      effectiveLateStatus === "sent" ||
      effectiveLateStatus === "queued"
    ) {
      attachments.clearAll();
    }
  }, [
    attachments.clearAll,
    attachments.totalCount,
    effectiveLateStatus,
    group.lateAnswerState,
    group.submitState,
  ]);

  useResolveCallback(lateMode ? "idle" : group.submitState, onResolved);

  // group is a fresh object every render, but its submitCollected callback is
  // memoised by the hook — depend on the function only so this useCallback
  // doesn't churn on every keystroke (via the live-record path).
  const allAnswered = computeAllAnswered(sortedMessages, group.answers);
  const submitLateAnswer = useCallback(
    async (override?: Record<string, ClarificationAnswer>) => {
      const answers = { ...group.answers, ...(override ?? {}) };
      if (!computeAllAnswered(sortedMessages, answers) || !onLateAnswer) return;
      const snapshot: LateClarificationSnapshot = {
        messages: sortedMessages.slice(),
        answers: Object.values(answers),
      };
      setLateSnapshot(snapshot);
      setLateStatus("sending");
      try {
        const outcome = await onLateAnswer(snapshot);
        setLateStatus(outcome);
      } catch {
        setLateStatus("error");
      }
    },
    [group.answers, onLateAnswer, sortedMessages],
  );
  const baseSubmitter = chooseSubmitter(
    lateMode,
    lateInteraction,
    submitLateAnswer,
    group.retryLateAnswer,
    group.submitCollected,
  );
  const submitAnswers = useCallback(
    async (override?: Record<string, ClarificationAnswer>) => {
      if (!attachmentsReady) return;
      await baseSubmitter(enrichAnswers({ ...group.answers, ...(override ?? {}) }));
    },
    [attachmentsReady, baseSubmitter, enrichAnswers, group.answers],
  );
  const handleSubmit = useCallback(() => {
    if (allAnswered && attachmentsReady) void submitAnswers();
  }, [allAnswered, attachmentsReady, submitAnswers]);
  const retryLateAnswerForm = useCallback(() => {
    if (effectiveLateSnapshot) void submitAnswers();
  }, [effectiveLateSnapshot, submitAnswers]);
  const retryLateAnswer = lateMode ? retryLateAnswerForm : group.retryLateAnswer;

  // Gated on the same resolved `meta` that decides whether
  // ClarificationCarouselBody (and CarouselKeyboardShortcuts within it) mount
  // at all, not a looser proxy like sortedMessages.length > 0 -- otherwise the
  // guard could tell the dialog "handledHere" for a state where the widget
  // that would actually handle Escape never mounted in the first place.
  const armedEventRef = useEscapeGuardRegistration(
    keyboardShortcutsEnabled &&
      !inspectingImage &&
      !isSubmitting &&
      group.submitState !== "expired" &&
      group.lateAnswerState !== "sent" &&
      group.lateAnswerState !== "queued" &&
      (!lateInteraction || (effectiveLateStatus !== "sent" && effectiveLateStatus !== "queued")) &&
      meta !== null,
    shortcutScopeRef,
  );

  if (sortedMessages.length === 0) return null;

  if (!lateMode && group.submitState === "expired") {
    return (
      <div className="relative" data-testid="clarification-overlay">
        <ClarificationStatusBanner state="expired" onRetry={() => void group.retry()} />
      </div>
    );
  }

  if (
    (lateMode && (effectiveLateStatus === "sent" || effectiveLateStatus === "queued")) ||
    (!lateMode && (group.lateAnswerState === "sent" || group.lateAnswerState === "queued"))
  ) {
    return (
      <div className="relative" data-testid="clarification-overlay">
        <div
          data-testid="clarification-late-success"
          className="flex min-h-11 items-center justify-between gap-3 px-4 py-2 text-sm text-muted-foreground"
        >
          <span>
            {(lateMode ? effectiveLateStatus : group.lateAnswerState) === "sent"
              ? t("task:lateAnswerSent")
              : t("task:lateAnswerQueued")}
          </span>
          <button
            type="button"
            className="min-h-11 cursor-pointer underline underline-offset-2 md:min-h-0"
            onClick={dismissLateDraft}
            data-testid="clarification-late-success-close"
          >
            {t("task:close")}
          </button>
        </div>
      </div>
    );
  }

  const form = (
    <>
      {group.submitState === "error" && (
        <ClarificationStatusBanner
          state={group.submitState}
          errorCode={group.lastResult?.errorCode}
          onRetry={() => {
            if (attachmentsReady) void group.retry(enrichAnswers(group.answers));
          }}
        />
      )}
      {lateInteraction &&
        ((lateMode && effectiveLateStatus === "error") ||
          (!lateMode && group.lateAnswerState === "error")) && (
          <ClarificationStatusBanner
            state="error"
            onRetry={() => {
              if (attachmentsReady) void retryLateAnswer(enrichAnswers(group.answers));
            }}
          />
        )}
      {sharedContext && (
        <div data-testid="clarification-context" className="mx-4 mt-3 mb-2 text-[13px]">
          <ClarificationMarkdown variant="context">{sharedContext}</ClarificationMarkdown>
        </div>
      )}
      <ClarificationCarouselBody
        previewsEnabled={previewsEnabled}
        stageOwnsImages={review.open}
        onInspectionChange={setInspectingImage}
        sortedMessages={sortedMessages}
        meta={meta}
        group={group}
        activeIndex={activeIndex}
        setActiveIndex={setActiveIndex}
        customDrafts={customDrafts}
        setCustomDrafts={setCustomDrafts}
        allAnswered={allAnswered}
        isSubmitting={isSubmitting}
        agentDisconnected={agentDisconnected}
        lateMode={lateMode}
        waitingQuestion={waitingQuestion}
        shortcutScopeRef={review.open ? review.scopeRef : shortcutScopeRef}
        armedEventRef={armedEventRef}
        keyboardShortcutsEnabled={keyboardShortcutsEnabled && !inspectingImage}
        onSubmit={handleSubmit}
        attachmentActions={allowCustomText ? attachmentActions : undefined}
        onPasteFiles={(files, issue) => {
          if (meta) attachments.addFiles(meta.questionId, files, issue);
        }}
        showFinalSubmit={!lateInteraction && total === 1 && allowCustomText}
        finalSubmitDisabled={!allAnswered || !attachmentsReady}
        onFinalSubmit={handleSubmit}
        onDismiss={review.open ? review.closeReview : dismissLateDraft}
      />
    </>
  );

  return (
    <div className="relative" data-testid="clarification-overlay">
      <ClarificationOverlayTopBar
        total={total}
        activeIndex={activeIndex}
        isAnswered={(index) => isQuestionAnsweredAt(sortedMessages, group.answers, index)}
        onJump={setActiveIndex}
        isSubmitting={isSubmitting}
        answeredCount={group.answeredCount}
        answerableTotal={group.total}
        allAnswered={allAnswered && attachmentsReady}
        onSubmit={handleSubmit}
        onSkip={() => void group.skipAll("User skipped")}
        attachmentActions={meta && !allowCustomText && !review.open ? attachmentActions : undefined}
        reviewAction={
          review.available ? (
            <QuestionReviewButton
              triggerRef={review.triggerRef}
              onOpen={review.openReview}
              disabled={isSubmitting}
            />
          ) : undefined
        }
        showSingleQuestionSubmit={!lateInteraction && total === 1 && !allowCustomText}
        lateMode={lateInteraction}
        onLateClose={dismissLateDraft}
        onCollapse={onCollapse}
        onToggleSize={onToggleSize}
        sizeExpanded={sizeExpanded}
        canExpandPanel={canExpandPanel}
        collapseContentId={collapseContentId}
      />
      {review.open ? <QuestionReviewPlaceholder /> : form}
      {review.open && group.pendingId && (
        <QuestionReviewDialog
          review={review}
          segments={reviewSegments}
          activeIndex={activeIndex}
          onSelectSegment={setActiveIndex}
          isAnswered={(index) => isQuestionAnsweredAt(sortedMessages, group.answers, index)}
          pendingId={group.pendingId}
          sessionId={sortedMessages[0]?.session_id ?? ""}
          form={form}
          submit={{
            show: lateInteraction || total > 1 || !allowCustomText,
            label: lateInteraction ? "late" : "submit",
            enabled: allAnswered && attachmentsReady,
            submitting: isSubmitting,
            onSubmit: handleSubmit,
          }}
          headerActions={meta && !allowCustomText ? attachmentActions : undefined}
          annotations={annotations}
          setAnnotations={setAnnotations}
        />
      )}
    </div>
  );
}

export type { ClarificationAnswer };
