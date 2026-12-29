"use client";

import type { TaskSessionMCPSelection } from "@/hooks/domains/session/use-task-session-mcp-selection";

import { useState, useCallback, useRef } from "react";
import { useTranslation } from "react-i18next";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { CompositorPulse } from "@kandev/ui/compositor-pulse";
import { cn } from "@/lib/utils";
import { getChatInputBodyClasses, getChatInputEditorShellStyle } from "./chat-input-body-classes";
import { useComposerCaretVisibility } from "./use-composer-caret-visibility";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { TipTapInput } from "./tiptap-input";
import { ChatInputFocusHint } from "./chat-input-focus-hint";
import { ComposerPromptSuggestionHint } from "./composer-prompt-suggestion-hint";
import { ResizeHandle } from "./resize-handle";
import { ChatInputToolbar } from "./chat-input-toolbar";
import type { ChatInputToolbarVariant } from "./chat-input-toolbar";
import { usePhoneContext } from "./phone-composer-context";
import { ContextZone } from "./context-items/context-zone";
import { Button } from "@kandev/ui/button";
import type { ContextItem } from "@/lib/types/context";
import type { ContextFile } from "@/lib/state/context-files-store";
import type { ImagePasteIssue } from "./clipboard-attachments";
import type { MCPAttachmentHistory } from "@/lib/state/slices/session-runtime/types";
import {
  composerIdentity,
  composerInsertionText,
  useStablePluginComposerCapability,
} from "@/lib/plugins/composer-capability";
import type { PluginComposerCapability } from "@/lib/plugins/types";
import { useComposerActivity, useComposerFocus } from "./composer-disclosure";
import { shouldCancelAgentWithEscape } from "./chat-escape-cancel";
import { wasEscapeClaimedByDialog } from "@/hooks/use-clarification-escape-guard";
import { useOptionalAppStoreApi } from "@/components/state-provider";
import { interruptComposerTurn } from "@/lib/plugins/composer-interrupt";

export type ChatInputEditorAreaProps = {
  inputRef: React.RefObject<import("./tiptap-input").TipTapInputHandle | null>;
  onComposerMounted?: () => void;
  promptSuggestion?: string | null;
  onPromptSuggestionDismiss?: () => void;
  value: string;
  handleChange: (val: string) => void;
  handleSubmitWithReset: () => void;
  inputPlaceholder: string;
  isDisabled: boolean;
  submitDisabled: boolean;
  submitDisabledReason?: string;
  hasPendingAttachmentUploads: boolean;
  hasSubmitComments?: boolean;
  planModeEnabled: boolean;
  planModeAvailable: boolean;
  keyboardDocked?: boolean;
  mcpServers: string[];
  mcpAttachmentHistory?: MCPAttachmentHistory;
  mcpSelection?: TaskSessionMCPSelection | null;
  submitKey: "enter" | "cmd_enter";
  setIsInputFocused: (focused: boolean) => void;
  sessionId: string | null;
  detailActive: boolean;
  taskId: string | null;
  workspaceId?: string | null;
  entityReferencesEnabled?: boolean;
  onAddContextFile?: (file: ContextFile) => void;
  onToggleContextFile?: (file: ContextFile) => void;
  planContextEnabled: boolean;
  addFiles: (files: File[], issue?: ImagePasteIssue) => Promise<void>;
  fileInputRef: React.RefObject<HTMLInputElement | null>;
  showRequestChangesTooltip: boolean;
  hideSessionsDropdown?: boolean;
  toolbarVariant?: ChatInputToolbarVariant;
  hideAgentControls?: boolean;
  hidePlanMode?: boolean;
  isAgentBusy: boolean;
  onEscape?: (event: React.KeyboardEvent<HTMLElement>) => void;
  canCancelAgent?: boolean;
  escapeCancelsAgent?: boolean;
  hasPendingClarification?: boolean;
  onPlanModeChange: (enabled: boolean) => void;
  taskTitle?: string;
  taskDescription: string;
  isSending: boolean;
  onCancel: () => void;
  contextCount: number;
  contextPopoverOpen: boolean;
  setContextPopoverOpen: (open: boolean) => void;
  contextFiles: ContextFile[];
  editorClassName?: string;
  onImplementPlan?: (fresh: boolean) => void;
  onEnhancePrompt?: () => void;
  isEnhancingPrompt?: boolean;
  isUtilityConfigured?: boolean;
};

function EditorWithTooltip({
  showTooltip,
  isEnhancingPrompt,
  keyboardDocked,
  className,
  children,
}: {
  showTooltip: boolean;
  isEnhancingPrompt?: boolean;
  keyboardDocked?: boolean;
  className?: string;
  children: React.ReactNode;
}) {
  const { t } = useTranslation();
  const fieldRef = useRef<HTMLDivElement>(null);
  useComposerCaretVisibility(fieldRef, keyboardDocked ?? false);
  return (
    <Tooltip open={showTooltip}>
      <TooltipTrigger asChild>
        <div
          ref={fieldRef}
          className={cn(
            "flex-1 min-h-0 transition-opacity composer-editor-field",
            keyboardDocked && "overflow-hidden",
            isEnhancingPrompt && "opacity-50 pointer-events-none",
            className,
          )}
        >
          {children}
        </div>
      </TooltipTrigger>
      <TooltipContent side="top" className="bg-orange-600 text-white border-orange-700">
        <p className="font-medium">{t("task:writeYourChangesHere")}</p>
      </TooltipContent>
    </Tooltip>
  );
}

function FileInput({
  fileInputRef,
  addFiles,
}: {
  fileInputRef: React.RefObject<HTMLInputElement | null>;
  addFiles: (files: File[]) => Promise<void>;
}) {
  const handleChange = useCallback(
    (e: React.ChangeEvent<HTMLInputElement>) => {
      const files = e.target.files;
      if (files && files.length > 0) {
        void addFiles(Array.from(files));
      }
      // Reset so re-selecting the same file triggers onChange
      e.target.value = "";
    },
    [addFiles],
  );

  return (
    <input
      ref={fileInputRef}
      type="file"
      multiple
      className="hidden"
      onChange={handleChange}
      tabIndex={-1}
    />
  );
}

function useChatPluginComposer(p: {
  inputRef: ChatInputEditorAreaProps["inputRef"];
  submitDisabled: boolean;
  isEnhancingPrompt: boolean;
  hasContent: boolean;
  identity: string;
  sessionId: string | null;
  onSubmit: () => void;
}): PluginComposerCapability {
  const focus = useComposerFocus(p.inputRef);
  const store = useOptionalAppStoreApi();
  const { sessionId } = p;
  return useStablePluginComposerCapability(
    {
      insertText: (text) => {
        const editor = p.inputRef.current;
        if (!editor) return false;
        const insertion = composerInsertionText(text, editor.getCharBefore());
        if (!insertion) return false;
        focus();
        editor.insertText(insertion, editor.getSelectionStart(), editor.getSelectionEnd());
        return true;
      },
      focus: () => {
        if (!p.inputRef.current) return false;
        focus();
        return true;
      },
      // Revalidated at call time against the same gate the slot advertises as
      // `submittable`, so a capability never submits an empty draft it just
      // told the plugin was not submittable.
      //
      // The draft is read from the editor, not from `hasContent`. A plugin may
      // insert a transcript and submit in one callback, and React has not
      // re-rendered by then, so the render snapshot still says "empty" while
      // the editor already holds the text. `submitDraft` reads its own
      // synchronous `valueRef` for the same reason.
      submit: async () => {
        if (p.isEnhancingPrompt || p.submitDisabled) return false;
        const liveDraft = p.inputRef.current?.getValue() ?? "";
        if (liveDraft.trim().length === 0 && !p.hasContent) return false;
        p.onSubmit();
        return true;
      },
      draft: {
        insertLineBreak: () => {
          if (!p.inputRef.current) return false;
          focus();
          return p.inputRef.current.draft.insertLineBreak();
        },
        clear: () => p.inputRef.current?.draft.clear() ?? false,
        capture: () => p.inputRef.current?.draft.capture() ?? null,
      },
      ...(store &&
        sessionId && {
          interrupt: (signal: AbortSignal) =>
            interruptComposerTurn(
              sessionId,
              store.getState().turns.activeBySession[sessionId],
              signal,
            ),
        }),
    },
    p.identity,
  );
}

function composerPluginOptions(
  p: ChatInputEditorAreaProps,
  hasContent: boolean,
): Parameters<typeof useChatPluginComposer>[0] {
  return {
    inputRef: p.inputRef,
    submitDisabled: p.submitDisabled,
    isEnhancingPrompt: Boolean(p.isEnhancingPrompt),
    hasContent,
    identity: composerIdentity(p.taskId ? "task-chat" : "quick-chat", p.taskId, p.sessionId),
    sessionId: p.sessionId,
    onSubmit: p.handleSubmitWithReset,
  };
}

/** The editable composer surface: the TipTap editor and its suggestion accept affordance. */
function ChatInputEditorField({
  p,
  shouldHandleEscape,
  onSubmit,
}: {
  p: ChatInputEditorAreaProps;
  shouldHandleEscape: (event: KeyboardEvent) => boolean;
  onSubmit: () => void;
}) {
  const { inputRef, value, isDisabled, setIsInputFocused, promptSuggestion } = p;
  return (
    <EditorWithTooltip
      showTooltip={p.showRequestChangesTooltip}
      isEnhancingPrompt={p.isEnhancingPrompt}
      keyboardDocked={p.keyboardDocked}
      className={p.editorClassName}
    >
      <TipTapInput
        ref={inputRef}
        onComposerMounted={p.onComposerMounted}
        value={value}
        onChange={p.handleChange}
        onSubmit={onSubmit}
        placeholder={p.inputPlaceholder}
        disabled={isDisabled}
        planModeEnabled={p.planModeEnabled}
        submitKey={p.submitKey}
        onFocus={() => setIsInputFocused(true)}
        onBlur={() => setIsInputFocused(false)}
        sessionId={p.sessionId}
        detailActive={p.detailActive}
        taskId={p.taskId}
        workspaceId={p.workspaceId ?? null}
        entityReferencesEnabled={p.entityReferencesEnabled ?? false}
        onAddContextFile={p.onAddContextFile}
        onToggleContextFile={p.onToggleContextFile}
        planContextEnabled={p.planContextEnabled}
        onImagePaste={p.addFiles}
        onPlanModeChange={p.onPlanModeChange}
        promptSuggestion={promptSuggestion ?? null}
        onPromptSuggestionDismiss={p.onPromptSuggestionDismiss}
        onEscape={p.onEscape}
        shouldHandleEscape={shouldHandleEscape}
      />
      {promptSuggestion && !value.trim() && !isDisabled && (
        <ComposerPromptSuggestionHint
          suggestion={promptSuggestion}
          submitKey={p.submitKey}
          onAccept={() => inputRef.current?.acceptPromptSuggestion()}
        />
      )}
    </EditorWithTooltip>
  );
}

// The send button and the submit shortcut both accept a visible suggestion.
function submitWithSuggestion({ inputRef, handleSubmitWithReset }: ChatInputEditorAreaProps) {
  const handle = inputRef.current;
  if (handle) handle.submitWithPromptSuggestion(handleSubmitWithReset);
  else handleSubmitWithReset();
}

export function ChatInputEditorArea(p: ChatInputEditorAreaProps) {
  useComposerActivity({ busy: Boolean(p.isEnhancingPrompt) });
  const { t } = useTranslation("chat");
  const { value, handleSubmitWithReset, planModeEnabled, planModeAvailable } = p;
  const { mcpServers, submitKey, sessionId, taskId, planContextEnabled } = p;
  const { onToggleContextFile, addFiles, fileInputRef } = p;
  const { isAgentBusy, onPlanModeChange, taskTitle, taskDescription } = p;
  const { isSending, onCancel, contextCount, contextPopoverOpen, setContextPopoverOpen } = p;
  const { contextFiles, onImplementPlan, onEnhancePrompt, isEnhancingPrompt } = p;
  // Exclude auto-added plan context from the count — it's always present in plan mode
  // and shouldn't by itself enable the send button.
  const userContextCount = planContextEnabled ? Math.max(0, contextCount - 1) : contextCount;
  const hasContent = value.trim().length > 0 || userContextCount > 0;
  // Block submit while enhancing prompt, but keep editor editable for programmatic updates
  const canSubmit = !isEnhancingPrompt && !p.submitDisabled;
  const wrappedSubmit = canSubmit ? handleSubmitWithReset : () => {};
  const toolbarSubmit = canSubmit ? () => submitWithSuggestion(p) : wrappedSubmit;
  const shouldHandleEscape = useCallback(
    (event: KeyboardEvent) =>
      shouldCancelAgentWithEscape(event, {
        canCancelAgent: Boolean(p.canCancelAgent),
        escapeCancelsAgent: Boolean(p.escapeCancelsAgent),
        hasPendingClarification: Boolean(p.hasPendingClarification),
      }),
    [p.canCancelAgent, p.escapeCancelsAgent, p.hasPendingClarification],
  );
  const handleEscape = useCallback(
    (event: React.KeyboardEvent<HTMLElement>) => {
      if (
        !shouldHandleEscape(event.nativeEvent) &&
        !(event.defaultPrevented && wasEscapeClaimedByDialog(event.nativeEvent))
      ) {
        return;
      }
      event.preventDefault();
      p.onCancel();
    },
    [p.onCancel, shouldHandleEscape],
  );

  const composerCapability = useChatPluginComposer(composerPluginOptions(p, hasContent));
  const submitDisabledReason = p.hasPendingAttachmentUploads
    ? t("chat:attachmentUploadPendingSubmit")
    : p.submitDisabledReason;
  const pendingPlanReason = p.hasPendingAttachmentUploads ? submitDisabledReason : undefined;
  const handleAttachFiles = useCallback(() => fileInputRef.current?.click(), [fileInputRef]);
  return (
    <div className="flex flex-col flex-1 min-h-0 overflow-hidden">
      <ChatInputEditorField
        p={{ ...p, onEscape: handleEscape }}
        shouldHandleEscape={shouldHandleEscape}
        onSubmit={wrappedSubmit}
      />
      <FileInput fileInputRef={fileInputRef} addFiles={addFiles} />
      <ChatInputToolbar
        planModeEnabled={planModeEnabled}
        planModeAvailable={planModeAvailable}
        mcpServers={mcpServers}
        mcpAttachmentHistory={p.mcpAttachmentHistory}
        mcpSelection={p.mcpSelection}
        onPlanModeChange={onPlanModeChange}
        sessionId={sessionId}
        detailActive={p.detailActive}
        taskId={taskId}
        taskTitle={taskTitle}
        taskDescription={taskDescription}
        isAgentBusy={isAgentBusy}
        canCancelAgent={p.canCancelAgent}
        hasContent={hasContent}
        canSubmitEmpty={Boolean(p.promptSuggestion || p.hasSubmitComments)}
        planActionDisabledReason={pendingPlanReason}
        isDisabled={p.submitDisabled}
        submitDisabledReason={submitDisabledReason}
        isSending={isSending}
        onCancel={onCancel}
        onSubmit={toolbarSubmit}
        composerCapability={composerCapability}
        composerSurface={taskId ? "task-chat" : "quick-chat"}
        submitKey={submitKey}
        contextCount={contextCount}
        contextPopoverOpen={contextPopoverOpen}
        onContextPopoverOpenChange={setContextPopoverOpen}
        planContextEnabled={planContextEnabled}
        contextFiles={contextFiles}
        onToggleFile={onToggleContextFile}
        onImplementPlan={onImplementPlan}
        onEnhancePrompt={onEnhancePrompt}
        isEnhancingPrompt={isEnhancingPrompt}
        isUtilityConfigured={p.isUtilityConfigured}
        onAttachFiles={handleAttachFiles}
        hideSessionsDropdown={p.hideSessionsDropdown}
        toolbarVariant={p.toolbarVariant}
        hideAgentControls={p.hideAgentControls}
        hidePlanMode={p.hidePlanMode}
        keyboardDocked={p.keyboardDocked}
      />
    </div>
  );
}

export type ChatInputContextAreaProps = {
  compact?: boolean;
  leadingContent?: React.ReactNode;
  hasContextZone: boolean;
  allItems: ContextItem[];
  sessionId: string | null;
  scopeError?: boolean;
  onRetryScope?: () => void;
};

export function ChatInputContextArea({
  compact,
  leadingContent,
  hasContextZone,
  allItems,
  sessionId,
  scopeError,
  onRetryScope,
}: ChatInputContextAreaProps) {
  const { t } = useTranslation();
  const { isFinePointer } = useResponsiveBreakpoint();
  if (!hasContextZone && !scopeError) return null;
  return (
    <>
      {hasContextZone && (
        <ContextZone
          items={allItems}
          sessionId={sessionId}
          leadingContent={leadingContent}
          rowClassName={compact ? "phone-context gap-y-0 py-0 px-1" : undefined}
        />
      )}
      {scopeError && (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-2 border-b border-border/50 px-3 py-2 text-xs text-destructive"
          data-testid="attachment-scope-error"
        >
          <span>{t("chat:attachmentWorkspaceUnavailable")}</span>
          {onRetryScope && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              className={isFinePointer ? undefined : "min-h-11"}
              onClick={onRetryScope}
              data-testid="attachment-scope-retry"
            >
              {t("task:retry")}
            </Button>
          )}
        </div>
      )}
    </>
  );
}

export type ChatInputBodyProps = {
  keyboardDocked?: boolean;
  containerRef: React.RefObject<HTMLDivElement | null>;
  height: React.CSSProperties["height"];
  resizeHandleProps: { onMouseDown: (e: React.MouseEvent) => void; onDoubleClick: () => void };
  isStarting: boolean;
  isAgentBusy: boolean;
  hasClarification: boolean;
  showRequestChangesTooltip: boolean;
  hasPendingComments: boolean;
  planModeEnabled: boolean;
  showFocusHint: boolean;
  needsRecovery: boolean;
  addFiles: (files: File[]) => Promise<void>;
  contextAreaProps: ChatInputContextAreaProps;
  editorAreaProps: ChatInputEditorAreaProps;
  promptResultRecovery?: React.ReactNode;
  startupRecovery?: React.ReactNode;
};

function PromptResultRecoveryArea({ children }: { children?: React.ReactNode }) {
  if (!children) return null;
  return <div className="mt-2">{children}</div>;
}

/** Glow class for the absolute pulse target outside the overflow-hidden box. */
function chatInputGlowClass(isAgentBusy: boolean, isStarting: boolean): string {
  if (isAgentBusy) return "chat-input-glow-running";
  if (isStarting) return "chat-input-glow-starting";
  return "";
}

function ChatInputGlow({ className }: { className: string }) {
  if (!className) return null;
  return (
    <CompositorPulse
      aria-hidden
      data-testid="chat-input-glow"
      className={className}
      minimumOpacity={0.4}
      minimumAtEndpoints
    />
  );
}

function useChatInputDrop(addFiles: (files: File[]) => Promise<void>) {
  const [isDragging, setIsDragging] = useState(false);
  const handleDragOver = useCallback((event: React.DragEvent) => {
    event.preventDefault();
    event.stopPropagation();
  }, []);
  const handleDragEnter = useCallback((event: React.DragEvent) => {
    event.preventDefault();
    event.stopPropagation();
    if (event.dataTransfer.types.includes("Files")) setIsDragging(true);
  }, []);
  const handleDragLeave = useCallback((event: React.DragEvent) => {
    event.preventDefault();
    event.stopPropagation();
    const rect = event.currentTarget.getBoundingClientRect();
    const { clientX, clientY } = event;
    if (
      clientX <= rect.left ||
      clientX >= rect.right ||
      clientY <= rect.top ||
      clientY >= rect.bottom
    ) {
      setIsDragging(false);
    }
  }, []);
  const handleDrop = useCallback(
    (event: React.DragEvent) => {
      event.preventDefault();
      event.stopPropagation();
      setIsDragging(false);
      const files = Array.from(event.dataTransfer.files).filter(
        (file) => file.size > 0 || file.type !== "",
      );
      if (files.length > 0) void addFiles(files);
    },
    [addFiles],
  );
  return { handleDragEnter, handleDragLeave, handleDragOver, handleDrop, isDragging };
}

function useChatFocusHintVisibility(showFocusHint: boolean): boolean {
  const { isMobile } = useResponsiveBreakpoint();
  return showFocusHint && !isMobile;
}

export function ChatInputBody({
  containerRef,
  height,
  resizeHandleProps,
  isStarting,
  isAgentBusy,
  hasClarification,
  showRequestChangesTooltip,
  hasPendingComments,
  planModeEnabled,
  showFocusHint,
  needsRecovery,
  addFiles,
  contextAreaProps,
  editorAreaProps,
  promptResultRecovery,
  startupRecovery,
  keyboardDocked = false,
}: ChatInputBodyProps) {
  // The startup recovery row occupies the hint's corner.
  const focusHintVisible = useChatFocusHintVisibility(showFocusHint && !startupRecovery);
  const drop = useChatInputDrop(addFiles);
  const phone = usePhoneContext(contextAreaProps.allItems, editorAreaProps);
  const compact = phone.context.compact ?? false;
  const glowClass = compact ? "" : chatInputGlowClass(isAgentBusy, isStarting);
  const classes = getChatInputBodyClasses({
    compact,
    hasGlow: Boolean(glowClass),
    keyboardDocked,
    needsRecovery,
    isStarting,
    isAgentBusy,
    planModeEnabled,
    hasClarification,
    showRequestChangesTooltip,
    hasPendingComments,
    isDragging: drop.isDragging,
  });
  const editorShellStyle = getChatInputEditorShellStyle({
    height,
    compact,
    keyboardDocked,
  });

  return (
    <div className={classes.root}>
      <ChatInputGlow className={glowClass} />
      <ResizeHandle
        planModeEnabled={planModeEnabled}
        isAgentBusy={isAgentBusy}
        isStarting={isStarting}
        {...resizeHandleProps}
      />
      <div
        className={classes.surface}
        onDragOver={drop.handleDragOver}
        onDragEnter={drop.handleDragEnter}
        onDragLeave={drop.handleDragLeave}
        onDrop={drop.handleDrop}
      >
        {startupRecovery}
        <ChatInputFocusHint visible={focusHintVisible} />
        <ChatInputContextArea {...contextAreaProps} {...phone.context} />
        <div
          ref={containerRef}
          style={editorShellStyle}
          data-testid="chat-input-editor-shell"
          className="flex flex-col min-h-0 overflow-hidden"
        >
          <ChatInputEditorArea
            {...editorAreaProps}
            keyboardDocked={keyboardDocked}
            onImplementPlan={phone.toolbarImplement}
            editorClassName={cn(editorAreaProps.editorClassName, { "pr-28": focusHintVisible })}
          />
        </div>
      </div>
      <PromptResultRecoveryArea>{promptResultRecovery}</PromptResultRecoveryArea>
    </div>
  );
}
