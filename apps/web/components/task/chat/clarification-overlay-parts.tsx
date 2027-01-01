"use client";

import { IconCheck, IconCornerDownLeft, IconArrowLeft, IconArrowRight } from "@tabler/icons-react";
import {
  useLayoutEffect,
  useRef,
  type ClipboardEvent,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { Textarea } from "@kandev/ui/textarea";
import { Button } from "@kandev/ui/button";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { cn } from "@/lib/utils";
import type { ClarificationOption } from "@/lib/types/http";
import { KeyboardShortcutTooltip } from "@/components/keyboard-shortcut-tooltip";
import { useAppStore } from "@/components/state-provider";
import { KEYS, SHORTCUTS } from "@/lib/keyboard/constants";
import { formatShortcut } from "@/lib/keyboard/utils";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { ClarificationMarkdown } from "./clarification-markdown";
import { readClipboardAttachments } from "./clipboard-attachments";

// Grow the custom-answer box up to ~6 lines, then scroll internally so the
// clarification overlay stays compact.
const MAX_CUSTOM_INPUT_HEIGHT = 160;
const CUSTOM_INPUT_MAX_HEIGHT_CSS = `min(${MAX_CUSTOM_INPUT_HEIGHT}px, var(--answer-region-height, ${MAX_CUSTOM_INPUT_HEIGHT + 2}px) - 2px)`;

// Matches the server's N8b cap on custom_text (answerTextRuneCap,
// clarification/outcome_validation.go) so a human is stopped at the input
// instead of getting an opaque 400 on submit.
export const CLARIFICATION_CUSTOM_TEXT_MAX_RUNES = 2000;

// countRunes counts Unicode code points, not UTF-16 code units, matching the
// server's UTF-8 rune cap. The HTML maxLength attribute counts UTF-16 units
// instead, so every astral character (emoji, much CJK Extension B) would
// consume two of its budget — that mismatch is why maxLength cannot be the
// enforcement mechanism here (spec W4a).
export function countRunes(text: string): number {
  return Array.from(text).length;
}

export function stepClassName(active: boolean, answered: boolean): string {
  if (active) {
    return "bg-blue-500 text-white border-blue-500 shadow-[0_0_0_3px_rgba(59,130,246,0.18)]";
  }
  if (answered) {
    return "bg-blue-500/20 text-blue-600 border-blue-500/40 dark:text-blue-300";
  }
  return "bg-muted text-muted-foreground border-border hover:bg-muted/70";
}

type StepperProps = {
  total: number;
  activeIndex: number;
  isAnswered: (index: number) => boolean;
  onJump: (index: number) => void;
  isSubmitting: boolean;
};

export function ClarificationStepper({
  total,
  activeIndex,
  isAnswered,
  onJump,
  isSubmitting,
}: StepperProps) {
  const { t } = useTranslation();
  return (
    <div
      className="flex shrink-0 select-none items-center gap-1.5"
      role="tablist"
      data-testid="clarification-stepper"
    >
      {Array.from({ length: total }).map((_, i) => {
        const answered = isAnswered(i);
        const active = i === activeIndex;
        return (
          <div key={i} className="flex items-center">
            <button
              type="button"
              role="tab"
              aria-selected={active}
              aria-label={
                answered
                  ? t("task:questionOfTotalAnswered", { index: i + 1, total })
                  : t("task:questionOfTotal", { index: i + 1, total })
              }
              onClick={() => onJump(i)}
              disabled={isSubmitting}
              data-testid="clarification-step"
              data-step-index={String(i)}
              data-active={active ? "true" : "false"}
              data-answered={answered ? "true" : "false"}
              className={cn(
                "h-6 w-6 rounded-full text-[11px] font-semibold flex items-center justify-center transition-colors border cursor-pointer",
                stepClassName(active, answered),
                isSubmitting ? "opacity-60 cursor-not-allowed" : "",
              )}
            >
              {answered && !active ? <IconCheck className="h-3 w-3" /> : i + 1}
            </button>
            {i < total - 1 && (
              <div
                aria-hidden="true"
                className={cn("h-px w-5 mx-0.5", isAnswered(i) ? "bg-blue-500/50" : "bg-border")}
              />
            )}
          </div>
        );
      })}
    </div>
  );
}

type OptionListProps = {
  renderOptionPreview?: (option: ClarificationOption) => ReactNode;
  /** Passive marker inside the choice itself, before the selected check. */
  renderOptionBadge?: (option: ClarificationOption) => ReactNode;
  options: ClarificationOption[];
  selectedOption: string | null;
  isSubmitting: boolean;
  // When the custom-text input is the active answer (user is typing or has
  // committed a draft), options visually deselect — the two are mutually
  // exclusive at commit time, so the highlight tracks whichever is active.
  customActive: boolean;
  onSelectOption: (optionId: string) => void;
};

export function ClarificationOptions({
  renderOptionPreview,
  renderOptionBadge,
  options,
  selectedOption,
  isSubmitting,
  customActive,
  onSelectOption,
}: OptionListProps) {
  return (
    <div className="space-y-1.5">
      {options.map((option, idx) => {
        const isSelected = !customActive && selectedOption === option.option_id;
        const selection = (
          <button
            key={option.option_id}
            type="button"
            onClick={() => onSelectOption(option.option_id)}
            disabled={isSubmitting}
            data-testid="clarification-option"
            data-selected={isSelected ? "true" : "false"}
            className={cn(
              "group flex items-start gap-3 w-full text-left text-sm rounded-lg px-3 py-2 transition-colors border",
              isSelected
                ? "bg-blue-500/15 border-blue-500/50 text-foreground"
                : "border-border hover:bg-muted/40 hover:border-border/80 text-foreground/90",
              isSubmitting ? "opacity-60 cursor-not-allowed" : "cursor-pointer",
            )}
          >
            <kbd
              aria-hidden="true"
              className="select-none font-mono text-[10px] px-1.5 py-0.5 rounded border border-border bg-muted text-muted-foreground leading-none mt-0.5"
            >
              {idx + 1}
            </kbd>
            <span className="flex-1 min-w-0">
              <span
                data-testid="clarification-option-label"
                className="block leading-5 font-medium"
              >
                <ClarificationMarkdown variant="inline" linkBehavior="passive">
                  {option.label}
                </ClarificationMarkdown>
              </span>
              {option.description && (
                <span
                  data-testid="clarification-option-description"
                  className="block text-muted-foreground/80 mt-0.5 text-xs leading-snug"
                >
                  <ClarificationMarkdown variant="inline" linkBehavior="passive">
                    {option.description}
                  </ClarificationMarkdown>
                </span>
              )}
            </span>
            {renderOptionBadge?.(option)}
            {isSelected && <IconCheck className="h-3.5 w-3.5 text-blue-500 mt-1 flex-shrink-0" />}
          </button>
        );
        const preview = renderOptionPreview?.(option);
        if (!preview) return selection;
        return (
          <div key={option.option_id} role="group" aria-label={option.label} className="space-y-2">
            {selection}
            <div className="ml-3 border-l-2 border-border pl-3">{preview}</div>
          </div>
        );
      })}
    </div>
  );
}

type CustomInputProps = {
  draft: string;
  isSubmitting: boolean;
  committedText: string | null;
  // True when the custom input is the active answer (non-empty draft or a
  // committed custom_text and no option selected). Drives the blue ring +
  // check icon so it matches the visual language of a selected option.
  active: boolean;
  onChange: (text: string) => void;
  onSubmit: (text: string, toOpenQuestion?: boolean) => void;
  // Called for the final-submit key so the parent can attempt a batch submit
  // (no-op when not all questions are answered yet).
  onRequestFinalSubmit?: () => void;
  attachmentActions?: ReactNode;
  onPasteFiles?: (files: File[], issue?: "unreadable-image") => void;
  showFinalSubmit?: boolean;
  finalSubmitDisabled?: boolean;
  onFinalSubmit?: () => void;
};

// Trailing controls for the custom-answer row. Hardware keyboards get hints for
// the keys of the chat submit setting; touch devices get an inline Send button,
// because the overlay's own Submit button only renders for multi-question
// bundles and single-question custom answers would otherwise have no
// touch-reachable send path.
function CustomInputControls({
  isFinePointer,
  submitsOnEnter,
  trimmed,
  isSubmitting,
  overLimit,
  onSubmit,
  showFinalSubmit = false,
  finalSubmitDisabled = true,
  onFinalSubmit,
}: {
  isFinePointer: boolean;
  submitsOnEnter: boolean;
  trimmed: string;
  isSubmitting: boolean;
  overLimit: boolean;
  onSubmit: (text: string) => void;
  showFinalSubmit?: boolean;
  finalSubmitDisabled?: boolean;
  onFinalSubmit?: () => void;
}) {
  const { t } = useTranslation();
  if (showFinalSubmit) {
    const canSubmit = !finalSubmitDisabled && !isSubmitting;
    return (
      <Button
        type="button"
        onClick={() => onFinalSubmit?.()}
        disabled={!canSubmit}
        variant="default"
        size="default"
        data-testid="clarification-custom-submit"
        aria-label={t("task:sendAnswer")}
        className={cn(
          "phone-action h-7 flex-shrink-0 gap-1 rounded px-2 text-xs font-medium transition-colors",
          canSubmit
            ? "bg-blue-500 text-white hover:bg-blue-500/90 cursor-pointer"
            : "bg-muted text-muted-foreground cursor-not-allowed",
        )}
      >
        {t("task:send")}
        {isFinePointer && !submitsOnEnter ? (
          <span aria-hidden="true" className="font-mono text-[10px] opacity-80">
            {formatShortcut(SHORTCUTS.SUBMIT)}
          </span>
        ) : (
          <IconCornerDownLeft className="h-3 w-3" />
        )}
      </Button>
    );
  }
  if (isFinePointer) {
    return (
      <div className="flex flex-shrink-0 items-center gap-1">
        <kbd
          aria-hidden="true"
          className="select-none flex items-center gap-1 font-mono text-[10px] px-1.5 py-0.5 rounded border border-border bg-background text-muted-foreground"
        >
          <IconCornerDownLeft className="h-2.5 w-2.5" />
          {formatShortcut(submitsOnEnter ? SHORTCUTS.SUBMIT_ENTER : SHORTCUTS.SUBMIT)}
        </kbd>
        <span aria-hidden="true" className="select-none text-[10px] text-muted-foreground/60">
          {submitsOnEnter ? t("task:newline") : t("task:newlineOnEnter")}
        </span>
      </div>
    );
  }
  const canSend = trimmed.length > 0 && !isSubmitting && !overLimit;
  return (
    <Button
      type="button"
      onClick={() => onSubmit(trimmed)}
      disabled={!canSend}
      variant="default"
      size="default"
      data-testid="clarification-custom-submit"
      aria-label={t("task:sendAnswer")}
      className={cn(
        "phone-action h-7 flex-shrink-0 gap-1 rounded px-2 text-xs font-medium transition-colors",
        canSend
          ? "bg-blue-500 text-white hover:bg-blue-500/90 cursor-pointer"
          : "bg-muted text-muted-foreground cursor-not-allowed",
      )}
    >
      {t("task:send")}
      <IconCornerDownLeft className="h-3 w-3" />
    </Button>
  );
}

// Boundary indicator for the free-text answer, shown only once the draft is
// close enough to CLARIFICATION_CUSTOM_TEXT_MAX_RUNES that it matters (W4a).
function ClarificationRuneCounter({
  runeCount,
  overLimit,
}: {
  runeCount: number;
  overLimit: boolean;
}) {
  const { t } = useTranslation();
  return (
    <span
      data-testid="clarification-input-rune-counter"
      data-over-limit={overLimit ? "true" : "false"}
      className={cn(
        "select-none flex-shrink-0 text-[10px] tabular-nums",
        overLimit ? "text-destructive" : "text-muted-foreground/70",
      )}
    >
      {overLimit
        ? t("task:clarificationAnswerOverLimit", {
            count: runeCount - CLARIFICATION_CUSTOM_TEXT_MAX_RUNES,
            max: CLARIFICATION_CUSTOM_TEXT_MAX_RUNES,
          })
        : t("task:clarificationAnswerRuneCount", {
            current: runeCount,
            max: CLARIFICATION_CUSTOM_TEXT_MAX_RUNES,
          })}
    </span>
  );
}

// Single-question Send is the explicit final submit, so plain Enter on a
// hardware keyboard performs it after the live draft has already been recorded.
function handleFinalSubmitEnter(
  event: KeyboardEvent<HTMLTextAreaElement>,
  overLimit: boolean,
  onRequestFinalSubmit?: () => void,
): void {
  event.preventDefault();
  if (!event.repeat && !overLimit) onRequestFinalSubmit?.();
}

function buildPasteHandler(onPasteFiles?: (files: File[], issue?: "unreadable-image") => void) {
  return (event: ClipboardEvent<HTMLTextAreaElement>) => {
    if (!onPasteFiles) return;
    const { files, issue } = readClipboardAttachments(event.clipboardData);
    if (files.length === 0 && !issue) return;
    onPasteFiles(files, issue);
    // Mixed clipboard content keeps native text insertion. Image-only or
    // unreadable-image content is fully handled by the upload path.
    if (files.length === 0 || !event.clipboardData.getData("text/plain").trim()) {
      event.preventDefault();
    }
  };
}

function isPlainEnter(event: KeyboardEvent<HTMLTextAreaElement>): boolean {
  return (
    event.key === "Enter" && !event.shiftKey && !event.altKey && !event.nativeEvent.isComposing
  );
}

type CustomInputKeyContext = {
  isFinePointer: boolean;
  submitsOnEnter: boolean;
  trimmed: string;
  overLimit: boolean;
  finalSubmitMode: boolean;
  finalSubmitDisabled: boolean;
  onSubmit: (text: string, toOpenQuestion?: boolean) => void;
  onRequestFinalSubmit?: () => void;
};

// Cmd/Ctrl+Enter asks the parent to finalize. The draft was already
// live-recorded via onChange, so we skip the per-question commit path (which
// would also advance the carousel one step on multi-question bundles — wasted
// state churn before submit). e.repeat guards a held key against firing
// multiple finalizes. overLimit blocks it the same way it blocks the Send
// button, so Cmd+Enter can't slip an over-limit answer past the input (W4).
function handleModifiedEnter(e: KeyboardEvent<HTMLTextAreaElement>, ctx: CustomInputKeyContext) {
  e.preventDefault();
  if (e.repeat || ctx.overLimit) return;
  // When plain Enter is a newline there is no other key to save this answer and
  // move on, so the chord does that while the form cannot be sent yet. From the
  // last question it goes back to one that is still open.
  const saveOnly = !ctx.submitsOnEnter && ctx.finalSubmitDisabled && ctx.trimmed.length > 0;
  if (saveOnly) ctx.onSubmit(ctx.trimmed, true);
  else ctx.onRequestFinalSubmit?.();
}

// Builds the Textarea's onKeyDown handler. Extracted so ClarificationCustomInput
// stays under the file's function-length lint limit. The keys follow the chat
// submit setting, like the composer:
//   enter      Enter saves the answer, Cmd/Ctrl+Enter sends the whole form.
//   cmd_enter  Enter is a newline. Cmd/Ctrl+Enter saves the answer and moves on,
//              or sends the form once every question has an answer.
// Shift+Enter is always a newline and overLimit blocks every submit path.
function buildCustomInputKeyDown(ctx: CustomInputKeyContext) {
  const { isFinePointer, submitsOnEnter, trimmed, overLimit, finalSubmitMode, onSubmit } = ctx;
  return (e: KeyboardEvent<HTMLTextAreaElement>) => {
    // Shift+Enter (and Alt+Enter) fall through so the textarea inserts a
    // newline instead of submitting. isComposing ignores the Enter that
    // confirms an IME candidate (CJK keyboards).
    if (!isPlainEnter(e)) return;
    if (e.metaKey || e.ctrlKey) {
      handleModifiedEnter(e, ctx);
      return;
    }
    // On touch devices Enter inserts a newline (submit via the button).
    if (!submitsOnEnter || !isFinePointer) return;
    if (finalSubmitMode) {
      handleFinalSubmitEnter(e, overLimit, ctx.onRequestFinalSubmit);
      return;
    }
    // Plain Enter submits on desktop. preventDefault runs unconditionally
    // (including on auto-repeat) so a held key never leaks stray newlines
    // into this — or, once the carousel advances, the next — textarea, and
    // so an empty/whitespace draft can't leak one before the trim guard.
    e.preventDefault();
    if (!e.repeat && trimmed && !overLimit) {
      onSubmit(trimmed);
    }
  };
}

function customInputPlaceholder(
  t: TFunction,
  hasCommittedText: boolean,
  submitsOnEnter: boolean,
): string {
  if (!hasCommittedText) return t("task:orTypeACustomAnswer");
  if (submitsOnEnter) return t("task:pressEnterToUpdateYourAnswer");
  return t("task:pressShortcutToUpdateYourAnswer", { shortcut: formatShortcut(SHORTCUTS.SUBMIT) });
}

function usePhoneAnswerVisibility(isMobile: boolean) {
  const rowRef = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const row = rowRef.current;
    const region = row?.closest<HTMLElement>('[data-testid="clarification-scroll-region"]');
    if (!isMobile || !row || !region) return;
    // The keyboard can shrink the question panel after the browser has scrolled to focus.
    const revealFocusedAnswer = () => {
      // Keep multiline answers scrolling inside the field when the panel shrinks.
      row.style.setProperty("--answer-region-height", region.clientHeight + "px");
      const focused = document.activeElement;
      if (!row.contains(focused)) return;
      if (
        focused instanceof HTMLTextAreaElement &&
        focused.selectionStart === focused.value.length
      ) {
        focused.scrollTop = focused.scrollHeight;
      }
      const overflow = row.getBoundingClientRect().bottom - region.getBoundingClientRect().bottom;
      if (overflow > 0) region.scrollTop += Math.ceil(overflow);
    };
    const observer = new ResizeObserver(revealFocusedAnswer);
    observer.observe(region);
    observer.observe(row);
    row.addEventListener("focusin", revealFocusedAnswer);
    return () => {
      observer.disconnect();
      row.removeEventListener("focusin", revealFocusedAnswer);
      row.style.removeProperty("--answer-region-height");
    };
  }, [isMobile]);
  return rowRef;
}

export function ClarificationCustomInput({
  draft,
  isSubmitting,
  committedText,
  active,
  onChange,
  onSubmit,
  onRequestFinalSubmit,
  attachmentActions,
  onPasteFiles,
  showFinalSubmit = false,
  finalSubmitDisabled = true,
  onFinalSubmit,
}: CustomInputProps) {
  const { t } = useTranslation();
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const trimmed = draft.trim();
  // Touch keyboards have no Shift+Enter chord, so on coarse-pointer devices we
  // let Enter insert a newline and rely on the always-visible Submit button to
  // send — otherwise the multiline feature would be desktop-only.
  const { isFinePointer, isMobile } = useResponsiveBreakpoint();
  const submitsOnEnter = useAppStore((state) => state.userSettings.chatSubmitKey) === "enter";
  const rowRef = usePhoneAnswerVisibility(isMobile);
  const runeCount = countRunes(draft);
  const overLimit = runeCount > CLARIFICATION_CUSTOM_TEXT_MAX_RUNES;
  // Surface the boundary once the user is close enough that it matters,
  // rather than showing a counter from the first keystroke.
  const showCounter = runeCount > CLARIFICATION_CUSTOM_TEXT_MAX_RUNES - 200;

  // Auto-grow to fit content (WebKit lacks CSS field-sizing, so measure in JS)
  // and clamp to MAX_CUSTOM_INPUT_HEIGHT, after which the box scrolls.
  useLayoutEffect(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, MAX_CUSTOM_INPUT_HEIGHT)}px`;
  }, [draft]);

  return (
    <div
      ref={rowRef}
      data-testid="clarification-custom-input"
      data-active={active ? "true" : "false"}
      onMouseDown={(event) => {
        if (isSubmitting) return;
        const target = event.target as HTMLElement;
        if (target.closest("textarea, button")) return;
        event.preventDefault();
        event.stopPropagation();
        textareaRef.current?.focus({ preventScroll: true });
      }}
      className={cn(
        "mt-2.5 flex min-h-11 flex-nowrap items-center gap-2 px-3 py-0 rounded-lg border transition-colors",
        active
          ? "bg-blue-500/15 border-blue-500/50 text-foreground"
          : "border-dashed border-border/70 bg-muted/30",
        isSubmitting ? "cursor-not-allowed" : "cursor-text",
      )}
    >
      <Textarea
        ref={textareaRef}
        rows={1}
        placeholder={customInputPlaceholder(t, committedText !== null, submitsOnEnter)}
        value={draft}
        onChange={(e) => onChange(e.target.value)}
        onPaste={buildPasteHandler(onPasteFiles)}
        disabled={isSubmitting}
        data-testid="clarification-input"
        // A coarse backstop only — never the enforcement mechanism (W4a).
        // maxLength counts UTF-16 code units, so it must sit at double the
        // 2000-rune server cap or it could reject an astral-heavy answer the
        // server would accept.
        maxLength={CLARIFICATION_CUSTOM_TEXT_MAX_RUNES * 2}
        style={{
          maxHeight: CUSTOM_INPUT_MAX_HEIGHT_CSS,
          minHeight: 0,
        }}
        className="block min-w-0 flex-1 min-h-0 field-sizing-fixed resize-none overflow-y-auto border-0 bg-transparent px-0 py-2 text-sm shadow-none focus-visible:ring-0 dark:bg-transparent placeholder:text-muted-foreground/60 placeholder:whitespace-nowrap placeholder:text-ellipsis"
        onKeyDown={buildCustomInputKeyDown({
          isFinePointer,
          submitsOnEnter,
          trimmed,
          overLimit,
          finalSubmitMode: showFinalSubmit,
          finalSubmitDisabled,
          onSubmit,
          onRequestFinalSubmit,
        })}
      />
      {attachmentActions}
      <CustomInputControls
        isFinePointer={isFinePointer}
        submitsOnEnter={submitsOnEnter}
        trimmed={trimmed}
        isSubmitting={isSubmitting}
        overLimit={overLimit}
        onSubmit={onSubmit}
        showFinalSubmit={showFinalSubmit}
        finalSubmitDisabled={finalSubmitDisabled}
        onFinalSubmit={onFinalSubmit}
      />
      {active && <IconCheck className="h-3.5 w-3.5 text-blue-500 flex-shrink-0" />}
      {showCounter && (
        <div className="w-full">
          <ClarificationRuneCounter runeCount={runeCount} overLimit={overLimit} />
        </div>
      )}
    </div>
  );
}

type CarouselNavProps = {
  activeIndex: number;
  total: number;
  isSubmitting: boolean;
  /** Shows Next as the primary action, as after answering in the review view. */
  emphasizeNext?: boolean;
  onPrev: () => void;
  onNext: () => void;
};

// Back/Next carousel nav. The final-submit affordance lives in the overlay
// header so it stays visible even when the question card scrolls past the
// fold; this nav only handles per-question navigation.
export function ClarificationCarouselNav({
  activeIndex,
  total,
  isSubmitting,
  onPrev,
  onNext,
  emphasizeNext = false,
}: CarouselNavProps) {
  const { t } = useTranslation();
  const isFirst = activeIndex === 0;
  const isLast = activeIndex === total - 1;
  return (
    <div className="flex items-center justify-between gap-2 px-4 pb-3">
      <KeyboardShortcutTooltip
        shortcut={{ key: KEYS.ARROW_LEFT }}
        description={t("task:previousQuestion")}
        enabled={!isFirst && !isSubmitting}
      >
        <span className="inline-flex">
          <button
            type="button"
            onClick={onPrev}
            disabled={isFirst || isSubmitting}
            data-testid="clarification-prev"
            className={cn(
              "inline-flex items-center gap-1 text-xs px-2 py-1 rounded border",
              isFirst
                ? "border-transparent text-muted-foreground/40 cursor-not-allowed"
                : "border-border text-foreground/80 hover:bg-muted/50 cursor-pointer",
            )}
          >
            <IconArrowLeft className="h-3 w-3" />
            {t("task:back")}
          </button>
        </span>
      </KeyboardShortcutTooltip>
      <KeyboardShortcutTooltip
        shortcut={{ key: KEYS.ARROW_RIGHT }}
        description={t("task:nextQuestion")}
        enabled={!isLast && !isSubmitting}
      >
        <span className="inline-flex">
          <button
            type="button"
            onClick={onNext}
            disabled={isLast || isSubmitting}
            data-testid="clarification-next"
            data-emphasized={emphasizeNext && !isLast ? "true" : undefined}
            className={cn(
              "inline-flex items-center gap-1 text-xs px-2 py-1 rounded border",
              isLast && "border-transparent text-muted-foreground/40 cursor-not-allowed",
              !isLast &&
                emphasizeNext &&
                "border-primary bg-primary text-primary-foreground hover:bg-primary/90 cursor-pointer max-md:min-h-11 max-md:px-4",
              !isLast &&
                !emphasizeNext &&
                "border-border text-foreground/80 hover:bg-muted/50 cursor-pointer",
            )}
          >
            {t("task:next")}
            <IconArrowRight className="h-3 w-3" />
          </button>
        </span>
      </KeyboardShortcutTooltip>
    </div>
  );
}
