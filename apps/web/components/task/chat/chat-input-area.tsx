"use client";

import { isEditableKeydownTarget } from "@/lib/keyboard/utils";
import { sanitizeSessionErrorDetails } from "@/lib/session-error-details";
import { useCallback, useState, type ComponentProps, type ReactNode } from "react";
import { getWebSocketClient } from "@/lib/ws/connection";
import { useKeyboardShortcut } from "@/hooks/use-keyboard-shortcut";
import { useMessageHandler, buildTaskMentionsContext } from "@/hooks/use-message-handler";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useSessionRestarting } from "@/hooks/domains/session/use-session-restart";
import { isSessionRestartPending } from "@/lib/session/session-restart-state";
import { getShortcut } from "@/lib/keyboard/shortcut-overrides";
import {
  ChatInputContainer,
  type ChatSubmitPayload,
  type ChatSubmitResult,
  type ChatInputContainerHandle,
} from "@/components/task/chat/chat-input-container";
import { QueueAffordance } from "@/components/task/chat/queued-ghost-list";
import { ComposerStatusNotices } from "./composer-status-notices";
import {
  commentAttachmentsForDelivery,
  formatReviewCommentsAsMarkdown,
  formatPRFeedbackAsMarkdown,
  formatWalkthroughCommentsAsMarkdown,
  formatAgentMessageCommentsAsMarkdown,
} from "@/lib/state/slices/comments/format";
import { usePlanActions } from "@/hooks/domains/kanban/use-plan-actions";
import { useExecutorEnvironmentAvailability } from "@/hooks/domains/session/use-executor-environment-availability";
import { useToast } from "@/components/toast-provider";
import { isMessageSendError, MessageSendError } from "@/lib/chat/message-send-error";
import { QueueAdmissionError, QueueFullError } from "@/lib/api/domains/queue-api";
import type { ReviewComment, AgentMessageComment } from "@/lib/state/slices/comments";
import type { ChatPanelState } from "./use-chat-panel-state";
import type { ChatInputToolbarVariant } from "./chat-input-toolbar";
import { useComposerProps } from "./use-composer-props";
import { cn } from "@/lib/utils";
import { useComposerWorkspace } from "@/hooks/domains/task/use-composer-workspace";
import { t } from "@/lib/i18n";
import { ChatStatusBar, ComposerCIStatus, resolveStatusRowTaskId } from "./chat-status-bar";
import { toTaskPlanCommentRefs } from "@/lib/plan-comment-refs";
import { toTaskPreviewFeedbackRefs } from "@/lib/preview-feedback-refs";
import { PreviewFeedbackCollectionSurface } from "@/components/task/inspector/preview-feedback-collection";
import {
  ComposerCollapseButton,
  ComposerDisclosureRegion,
  useComposerActivity,
  useComposerDisclosureContext,
} from "./composer-disclosure";
import { blocksQueueAutoDelivery } from "./chat-input-queue-policy";
import { shouldShowPreviewFeedbackFallback } from "./chat-input-area-preview-feedback";
export { shouldShowPreviewFeedbackFallback } from "./chat-input-area-preview-feedback";

const PLAN_CONTEXT_PATH = "plan:context";

/**
 * Prepends any pending review/walkthrough/PR-feedback/plan/message comments
 * to the composer text as Markdown, in a fixed stacking order, before send.
 */
export function buildSubmitMessage(args: {
  message: string;
  reviewComments?: ReviewComment[];
  pendingPRFeedback: import("@/lib/state/slices/comments").PRFeedbackComment[];
  planComments: import("@/lib/state/slices/comments").PlanComment[];
  walkthroughComments?: import("@/lib/state/slices/comments").WalkthroughComment[];
  messageComments?: AgentMessageComment[];
}): string {
  const {
    message,
    reviewComments,
    pendingPRFeedback,
    walkthroughComments = [],
    messageComments = [],
  } = args;
  let finalMessage = message;
  if (reviewComments && reviewComments.length > 0) {
    finalMessage = formatReviewCommentsAsMarkdown(reviewComments) + (message || "");
  }
  if (walkthroughComments.length > 0) {
    finalMessage = formatWalkthroughCommentsAsMarkdown(walkthroughComments) + finalMessage;
  }
  if (pendingPRFeedback.length > 0) {
    finalMessage = formatPRFeedbackAsMarkdown(pendingPRFeedback) + finalMessage;
  }
  if (messageComments.length > 0) {
    const messageCommentsMarkdown = formatAgentMessageCommentsAsMarkdown(messageComments);
    finalMessage = finalMessage
      ? `${messageCommentsMarkdown}${finalMessage}`
      : messageCommentsMarkdown;
  }
  return finalMessage;
}

/** Resolves the composer placeholder text for the current agent/document/plan state. */
export function resolveInputPlaceholder(
  isAgentBusy: boolean,
  activeDocumentType: string | undefined,
  planModeEnabled: boolean,
  hasClarification: boolean,
  needsRecovery: boolean,
): string {
  if (needsRecovery) return t("task:composerPlaceholderRecovery");
  if (hasClarification) return t("task:composerPlaceholderClarification");
  if (isAgentBusy) return t("task:composerPlaceholderBusy");
  if (activeDocumentType === "file") return t("task:composerPlaceholderFile");
  if (planModeEnabled) return t("task:composerPlaceholderPlan");
  return t("task:composerPlaceholderTask");
}

type PlaceholderArgs = {
  override: string | undefined;
  isMoving: boolean;
  isAgentBusy: boolean;
  activeDocumentType: string | undefined;
  planModeEnabled: boolean;
  hasClarification: boolean;
  needsRecovery: boolean;
};

/** Picks the composer placeholder: an explicit override wins, then the
 *  "switching agent" state, then {@link resolveInputPlaceholder}. */
function pickInputPlaceholder(a: PlaceholderArgs): string {
  if (a.isMoving) return t("task:composerPlaceholderSwitchingAgent");
  // Preserve the prior `??` semantics: an explicit "" override (caller wants
  // no placeholder text) must NOT fall through to the resolver default.
  if (a.override !== undefined) return a.override;
  return resolveInputPlaceholder(
    a.isAgentBusy,
    a.activeDocumentType,
    a.planModeEnabled,
    a.hasClarification,
    a.needsRecovery,
  );
}

/** Shows an error toast for a failed message send, distinguishing a known
 *  send error from an ambiguous connection drop/timeout. */
function showMessageSendToast(error: unknown, toast: ReturnType<typeof useToast>["toast"]) {
  console.error("Failed to send message:", sanitizeSessionErrorDetails(error));
  if (error instanceof QueueFullError) {
    toast({
      title: t("task:messageNotSent"),
      description: t("task:queueAdmissionFull"),
      variant: "error",
    });
    return;
  }
  if (error instanceof QueueAdmissionError) {
    const copy = {
      validation: t("task:queueAdmissionValidation"),
      "identity-conflict": t("task:queueAdmissionIdentityConflict"),
      "session-unavailable": t("task:queueAdmissionSessionUnavailable"),
      unavailable: t("task:queueAdmissionUnavailable"),
    }[error.code];
    toast({
      title: t("task:messageNotSent"),
      description: copy,
      variant: "error",
    });
    return;
  }
  if (isMessageSendError(error)) {
    toast({
      title: t("task:messageNotSent"),
      description: sanitizeSessionErrorDetails(error, 240),
      variant: "error",
    });
    return;
  }
  toast({
    title: t("task:messageSendStatusUnknown"),
    description: t("task:theConnectionDroppedOrTimedOut"),
    variant: "error",
  });
}

/** Adapts {@link useChatPanelState}'s fields into {@link useMessageHandler}'s params. */
function usePanelMessageHandler(panelState: ChatPanelState) {
  const {
    resolvedSessionId,
    sessionModel,
    activeModel,
    pendingClarification,
    activeDocument,
    planComments,
    previewFeedback,
    contextFiles,
    prompts,
  } = panelState;
  return useMessageHandler({
    resolvedSessionId,
    taskId: panelState.taskId,
    sessionModel,
    activeModel,
    planModeEnabled: panelState.planModeEnabled,
    hasPendingClarification: !!pendingClarification,
    activeDocument,
    planComments,
    previewFeedback,
    contextFiles,
    prompts,
  });
}

function completeChatSubmission(
  payload: ChatSubmitPayload,
  panelState: ChatPanelState,
  submittedContext: { sessionId: string | null; files: ChatPanelState["contextFiles"] },
) {
  const {
    pendingPRFeedback,
    walkthroughComments,
    messageComments,
    markCommentsSent,
    handleClearPRFeedback,
    consumeSubmittedEphemeral,
    addContextFile,
    planModeEnabled,
  } = panelState;
  if (payload.reviewComments?.length) markCommentsSent(payload.reviewComments.map((c) => c.id));
  if (messageComments.length > 0) markCommentsSent(messageComments.map((c) => c.id));
  if (pendingPRFeedback.length > 0) handleClearPRFeedback();
  if (walkthroughComments.length > 0) markCommentsSent(walkthroughComments.map((c) => c.id));
  if (!submittedContext.sessionId) return true;
  consumeSubmittedEphemeral(submittedContext.sessionId, submittedContext.files);
  if (planModeEnabled) {
    addContextFile(submittedContext.sessionId, { path: PLAN_CONTEXT_PATH, name: "Plan" });
  }
  return true;
}

async function submitChatPayload({
  payload,
  panelState,
  onSend,
  storeApi,
  handleSendMessage,
  transformOutgoing,
}: {
  payload: ChatSubmitPayload;
  panelState: ChatPanelState;
  onSend?: (payload: ChatSubmitPayload) => ChatSubmitResult;
  storeApi: ReturnType<typeof useAppStoreApi>;
  handleSendMessage: (payload: ChatSubmitPayload) => Promise<void | boolean>;
  transformOutgoing?: (message: string) => string;
}) {
  const submittedContext = {
    sessionId: panelState.resolvedSessionId,
    files: panelState.contextFiles.filter((file) => file.pinned !== true),
  };
  const {
    planComments,
    previewFeedback,
    pendingPRFeedback,
    walkthroughComments,
    messageComments,
    pendingClarification,
  } = panelState;
  const message = transformOutgoing ? transformOutgoing(payload.message) : payload.message;
  const finalMessage = buildSubmitMessage({
    message,
    reviewComments: payload.reviewComments,
    pendingPRFeedback,
    planComments,
    walkthroughComments,
    messageComments,
  });
  const planCommentRefs = toTaskPlanCommentRefs(planComments);
  const previewFeedbackRefs = toTaskPreviewFeedbackRefs(previewFeedback ?? []);
  const commentAttachments = commentAttachmentsForDelivery([
    ...(payload.reviewComments ?? []),
    ...walkthroughComments,
    ...messageComments,
  ]);
  const outbound = {
    ...payload,
    message: finalMessage,
    ...(commentAttachments.length > 0 && {
      attachments: [...(payload.attachments ?? []), ...commentAttachments],
    }),
    ...(planCommentRefs.length > 0 ? { planCommentRefs } : {}),
    ...(previewFeedbackRefs.length > 0 ? { previewFeedbackRefs } : {}),
  };
  let submissionResult: ChatSubmitResult;
  if (onSend && !pendingClarification) {
    const taskContext = payload.inlineTaskMentions?.length
      ? buildTaskMentionsContext(payload.inlineTaskMentions, storeApi.getState())
      : "";
    submissionResult = await onSend({ ...outbound, message: finalMessage + taskContext });
    if (submissionResult === "fallback") {
      submissionResult = await handleSendMessage(outbound);
    }
  } else {
    submissionResult = await handleSendMessage(outbound);
  }
  if (submissionResult === false) return false;
  return completeChatSubmission(payload, panelState, submittedContext);
}

export type SubmitHandlerOptions = {
  /** Applied to the composer message once per submit, before
   *  {@link buildSubmitMessage}, on both the `onSend` and direct send paths.
   *  Never changes the composer text; if it throws, the existing catch shows
   *  the send-error toast and nothing is sent. */
  transformOutgoing?: (message: string) => string;
};

/** Builds the composer's submit handler, tracking in-flight sends and
 *  routing errors to a toast. */
export function useSubmitHandler(
  panelState: ChatPanelState,
  onSend?: (payload: ChatSubmitPayload) => ChatSubmitResult,
  options: SubmitHandlerOptions = {},
) {
  const [isSending, setIsSending] = useState(false);
  const storeApi = useAppStoreApi();
  const { toast } = useToast();
  const { handleSendMessage } = usePanelMessageHandler(panelState);
  const { transformOutgoing } = options;

  const handleSubmit = useCallback(
    // eslint-disable-next-line complexity -- submission owns the shared cleanup and failure-preservation branches.
    async (payload: ChatSubmitPayload) => {
      if (isSending || isSessionRestartPending(storeApi, panelState.resolvedSessionId))
        return false;
      if (panelState.planCommentMigration?.isBlocking) {
        showMessageSendToast(
          new MessageSendError(
            "plan-comment-migration-pending",
            t("task:planCommentMigrationPending"),
          ),
          toast,
        );
        return false;
      }
      setIsSending(true);
      try {
        return await submitChatPayload({
          payload,
          panelState,
          onSend,
          storeApi,
          handleSendMessage,
          transformOutgoing,
        });
      } catch (error) {
        showMessageSendToast(error, toast);
        return false;
      } finally {
        setIsSending(false);
      }
    },
    [
      isSending,
      onSend,
      storeApi,
      handleSendMessage,
      toast,
      panelState,
      panelState.planCommentMigration,
      transformOutgoing,
    ],
  );

  return { isSending, handleSubmit };
}

/** Builds the cancel-turn handler and registers the global focus-input keyboard shortcut. */
export function useChatPanelHandlers(
  resolvedSessionId: string | null,
  chatInputRef: React.RefObject<ChatInputContainerHandle | null>,
  options: { enableFocusShortcut?: boolean } = {},
) {
  const enableFocusShortcut = options.enableFocusShortcut ?? true;
  const handleCancelTurn = useCallback(async () => {
    if (!resolvedSessionId) return;
    const client = getWebSocketClient();
    if (!client) return;
    try {
      await client.request("agent.cancel", { session_id: resolvedSessionId }, 15000);
    } catch (error) {
      console.error("Failed to cancel agent turn:", error);
    }
  }, [resolvedSessionId]);

  const keyboardShortcuts = useAppStore((s) => s.userSettings.keyboardShortcuts);
  useKeyboardShortcut(
    getShortcut("FOCUS_INPUT", keyboardShortcuts),
    useCallback(
      (event: KeyboardEvent) => {
        if (isEditableKeydownTarget(event)) return;
        const inputHandle = chatInputRef.current;
        if (inputHandle) {
          event.preventDefault();
          inputHandle.focusInput();
        }
      },
      [chatInputRef],
    ),
    { enabled: enableFocusShortcut, preventDefault: false },
  );

  return { handleCancelTurn };
}

type ChatInputAreaProps = {
  chatInputRef: React.RefObject<ChatInputContainerHandle | null>;
  clarificationKey: number;
  onClarificationResolved: () => void;
  handleSubmit: (payload: ChatSubmitPayload) => ChatSubmitResult;
  handleCancelTurn: () => Promise<void>;
  showRequestChangesTooltip: boolean;
  onRequestChangesTooltipDismiss?: () => void;
  panelState: ChatPanelState;
  isSending: boolean;
  /** The task-owned launch card renders recovery for the failed start. */
  launchErrorOwned?: boolean;
  hideSessionsDropdown?: boolean;
  toolbarVariant?: ChatInputToolbarVariant;
  /** Hide ACP/session-specific controls (model picker, mode, MCP, reset context,
   *  sessions, enhance, plugin actions) while keeping Plan, attachment and
   *  context controls. Surfaces whose agent only exists for the length of a turn
   *  — an automation run — flip this off the moment the turn ends, so a control
   *  that talks to a live ACP session is never left on screen without one. */
  hideAgentControls?: boolean;
  /** Hide the plan mode toggle button (for ephemeral/quick chat sessions) */
  hidePlanMode?: boolean;
  placeholderOverride?: string;
  /** Disable submission while a Quick Chat opening message is unresolved. */
  submitDisabled?: boolean;
  submitDisabledReason?: string;
  /** Show the editor beside recovery controls while editing a stopped session draft. */
  showComposerForStoppedSession?: boolean;
  onComposerMounted?: () => void;
  /** Queue admission IDs represented in the transcript instead of the queue panel. */
  excludedQueueIds?: string[];
  surfaceClassName?: string;
  /** Always-on affordance: scrolls the transcript to the top of the last
   * user prompt. Omitted callers (e.g. quick chat) render no button. */
  showScrollToLastPrompt?: boolean;
  onScrollToLastPrompt?: () => void;
  /** Explicitly reveals the newest transcript content without changing follow preference. */
  showJumpToLatest?: boolean;
  onJumpToLatest?: () => void;
  /** Direction the last prompt actually sits in, driving the scroll
   * button's icon. Ignored while `showScrollToLastPrompt` is falsy. */
  lastPromptScrollDirection?: "up" | "down";
  /** Shown once the first message scrolls out of view: jumps back to the
   * start of the transcript. */
  showScrollToStart?: boolean;
  onScrollToStart?: () => void;
  /**
   * Task this composer belongs to, for the status row only. Hosts that mount a
   * task's chat before any session exists pass it so the dependency / autopilot
   * chips still render; without it the row is hidden on exactly the tasks a
   * dependency chip is about.
   */
  statusTaskId?: string | null;
  /** Recovered-idle (resume-skipped) sessions render the "a message will
   * auto-start the agent" hint above the composer while the agent is
   * stopped. */
  showAgentStartHint?: boolean;
};

/** Resolves whether this session's executor environment is unavailable, and why. */
function useExecutorUnavailable(taskId: string | null, sessionId: string | null) {
  const availability = useExecutorEnvironmentAvailability(taskId, Boolean(sessionId && taskId));
  return {
    unavailable: availability.unavailable,
    reason: availability.status?.label,
  };
}

/** Derives the composer's plan actions, executor-availability state, and placeholder text. */
function useChatInputDerived(props: ChatInputAreaProps) {
  const { panelState, chatInputRef, placeholderOverride } = props;
  const { resolvedSessionId, taskId, isAgentBusy, needsRecovery, planModeEnabled, activeDocument } =
    panelState;
  const planActions = usePlanActions({
    resolvedSessionId,
    taskId,
    planModeEnabled,
    handlePlanModeChange: panelState.handlePlanModeChange,
    chatInputRef,
  });
  const isRestarting = useSessionRestarting(resolvedSessionId);
  useComposerActivity({ required: isRestarting || Boolean(panelState.session?.pending_action) });
  const composerWorkspace = useComposerWorkspace(resolvedSessionId, taskId);
  const executor = useExecutorUnavailable(taskId, resolvedSessionId);
  const placeholder = pickInputPlaceholder({
    override: placeholderOverride,
    isMoving: planActions.isMoving,
    isAgentBusy,
    activeDocumentType: activeDocument?.type,
    planModeEnabled,
    hasClarification: !!panelState.pendingClarification,
    needsRecovery,
  });
  const composerProps = useComposerProps({
    ...props,
    composerWorkspaceId: composerWorkspace.workspaceId,
    workspaceResolutionFailed: composerWorkspace.status === "failed",
    onRetryWorkspaceResolution: composerWorkspace.retry,
    isRestarting,
    isMoving: planActions.isMoving,
    implementPlanHandler: planActions.implementPlanHandler,
    executor,
    placeholder,
  });
  return { planActions, executor, composerProps };
}

function PreviewFeedbackFallbackSurface({
  panelState,
  taskId,
  executorUnavailable,
  launchErrorOwned,
}: {
  panelState: ChatPanelState;
  taskId: string | null;
  executorUnavailable: boolean;
  launchErrorOwned?: boolean;
}) {
  const [fallbackOpen, setFallbackOpen] = useState(false);
  const collection = panelState.previewFeedbackState;
  const showTrigger = shouldShowPreviewFeedbackFallback({
    taskId,
    resolvedSessionId: panelState.resolvedSessionId,
    itemCount: panelState.previewFeedback?.length ?? 0,
    isFailed: panelState.isFailed,
    isCompleted: panelState.isCompleted,
    executorUnavailable,
    launchErrorOwned,
  });
  if (!collection || !taskId || (panelState.previewFeedback?.length ?? 0) === 0) return null;
  return (
    <PreviewFeedbackCollectionSurface
      taskId={taskId}
      collection={collection}
      open={panelState.previewFeedbackOpen ?? fallbackOpen}
      onOpenChange={panelState.setPreviewFeedbackOpen ?? setFallbackOpen}
      showTrigger={showTrigger}
    />
  );
}

/**
 * The chat composer: input box, submit/cancel handling, plan-mode toggle,
 * clarification banner, and the {@link ChatStatusBar} above it.
 */
export function ChatInputArea(props: ChatInputAreaProps) {
  const {
    chatInputRef,
    clarificationKey,
    panelState,
    surfaceClassName,
    statusTaskId = null,
    showAgentStartHint = false,
  } = props;
  const { resolvedSessionId, taskId } = panelState;
  const disclosure = useComposerDisclosureContext();
  const derived = useChatInputDerived(props);
  const { planActions, executor, composerProps } = derived;
  const { isMoving } = planActions;
  return (
    <div
      data-testid="chat-input-area"
      data-input-mode={panelState.inputMode}
      className={cn(
        "bg-card flex-shrink-0",
        !disclosure?.enabled && "px-2 pb-2 pt-1",
        surfaceClassName,
      )}
    >
      {disclosure?.enabled && (
        <ComposerCIStatus
          taskId={resolveStatusRowTaskId(taskId, statusTaskId)}
          sessionId={resolvedSessionId}
          standalone
        />
      )}
      <ComposerDisclosureRegion className={disclosure?.enabled ? "px-2 pb-2 pt-1" : undefined}>
        <ComposerStatusNotices
          panelState={panelState}
          showAgentStartHint={showAgentStartHint}
          executorUnavailable={executor.unavailable}
          isRestarting={composerProps.isRestarting}
        />
        <QueueAffordance
          sessionId={resolvedSessionId}
          detailActive={panelState.detailActive}
          excludedQueueIds={props.excludedQueueIds}
          autoDeliveryBlocked={blocksQueueAutoDelivery(panelState, {
            needsRecovery: composerProps.needsRecovery,
            uncertainDelivery: composerProps.uncertainDelivery,
            executorUnavailable: executor.unavailable,
            isMoving,
            isRestarting: composerProps.isRestarting,
          })}
          renderStatusBar={(queueChip) => (
            <ChatStatusBar {...chatStatusBarProps(props, derived, queueChip)} />
          )}
        >
          <ChatInputContainer
            ref={chatInputRef}
            key={clarificationKey}
            {...composerProps}
            submitDisabled={props.submitDisabled}
            submitDisabledReason={props.submitDisabledReason}
            showComposerForStoppedSession={props.showComposerForStoppedSession}
            onComposerMounted={props.onComposerMounted}
          />
        </QueueAffordance>
        <ComposerCollapseButton />
      </ComposerDisclosureRegion>
      <PreviewFeedbackFallbackSurface
        panelState={panelState}
        taskId={taskId}
        executorUnavailable={executor.unavailable}
        launchErrorOwned={props.launchErrorOwned}
      />
    </div>
  );
}

function chatStatusBarProps(
  props: ChatInputAreaProps,
  derived: ReturnType<typeof useChatInputDerived>,
  queueChip: ReactNode,
): ComponentProps<typeof ChatStatusBar> {
  const { panelState, chatInputRef, statusTaskId = null } = props;
  const { resolvedSessionId } = panelState;
  const { planActions } = derived;
  const { proceedStepName, proceed, isMoving } = planActions;
  return {
    todoItems: panelState.todoItems,
    taskId: resolveStatusRowTaskId(panelState.taskId, statusTaskId),
    sessionId: resolvedSessionId,
    detailActive: panelState.detailActive,
    sessionState: panelState.session?.state ?? null,
    previewTarget: planActions.proceedPreviewTarget,
    nextStepName: proceedStepName,
    onProceed: proceed,
    isAgentBusy: panelState.isAgentBusy,
    hasPendingClarification: panelState.hasPendingClarification,
    isMoving,
    queueChip,
    showScrollToLastPrompt: props.showScrollToLastPrompt,
    onScrollToLastPrompt: props.onScrollToLastPrompt,
    showJumpToLatest: props.showJumpToLatest,
    onJumpToLatest: props.onJumpToLatest,
    lastPromptScrollDirection: props.lastPromptScrollDirection,
    showScrollToStart: props.showScrollToStart,
    onScrollToStart: props.onScrollToStart,
    onFocusComposer: () => chatInputRef.current?.focusInput(),
  };
}
