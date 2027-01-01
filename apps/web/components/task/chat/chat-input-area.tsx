"use client";

import { isEditableKeydownTarget } from "@/lib/keyboard/utils";
import { managedConversationBlocksQueueDelivery } from "@/lib/plugins/retained-managed-conversation";
import { sanitizeSessionErrorDetails } from "@/lib/session-error-details";
import { useCallback, useLayoutEffect, useRef, useState } from "react";
import { getWebSocketClient } from "@/lib/ws/connection";
import { useKeyboardShortcut } from "@/hooks/use-keyboard-shortcut";
import { useMessageHandler, buildTaskMentionsContext } from "@/hooks/use-message-handler";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { readProviderWait } from "@/lib/provider-wait";
import { hasReplaceableTurn } from "@/hooks/domains/session/session-input-mode";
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
import { commentAttachmentsForDelivery } from "@/lib/state/slices/comments/format";
import { usePlanActions } from "@/hooks/domains/kanban/use-plan-actions";
import { useExecutorEnvironmentAvailability } from "@/hooks/domains/session/use-executor-environment-availability";
import { environmentLiveResource } from "@/hooks/domains/session/environment-live-resource";
import { useToast } from "@/components/toast-provider";
import { isMessageSendError, MessageSendError } from "@/lib/chat/message-send-error";
import { QueueAdmissionError, QueueFullError } from "@/lib/api/domains/queue-api";
import type { ChatPanelState } from "./use-chat-panel-state";
import type { ChatInputToolbarVariant } from "./chat-input-toolbar";
import { useComposerProps } from "./use-composer-props";
import { cn } from "@/lib/utils";
import { useComposerWorkspace } from "@/hooks/domains/task/use-composer-workspace";
import { useMobileKeyboardDockStyle } from "@/hooks/use-mobile-keyboard-dock";
import { t } from "@/lib/i18n";
import { ChatStatusBar, ComposerCIStatus, resolveStatusRowTaskId } from "./chat-status-bar";
import { toTaskPlanCommentRefs } from "@/lib/plan-comment-refs";
import { toTaskPreviewFeedbackRefs } from "@/lib/preview-feedback-refs";
import { PreviewFeedbackFallbackSurface } from "./preview-feedback-fallback-surface";
import { isSessionSubmissionBlocked, recoveryRefusalMessageKey } from "@/lib/session-recovery-flow";
import { summaryForSession } from "@/lib/session-recovery-summary";
import { useRecoveryProgressClock } from "@/hooks/domains/session/use-recovery-progress-clock";
export { shouldShowPreviewFeedbackFallback } from "./preview-feedback-fallback-surface";
import {
  ComposerCollapseButton,
  ComposerDisclosureRegion,
  useComposerActivity,
  useComposerDisclosureContext,
} from "./composer-disclosure";
import { buildSubmitMessage, pickInputPlaceholder } from "./chat-input-area-text";
import { resolveDockedChatInputLayout } from "./chat-input-area-docked-layout";
export { buildSubmitMessage, resolveInputPlaceholder } from "./chat-input-area-text";

const PLAN_CONTEXT_PATH = "plan:context";

function useMeasuredHeight<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  const [height, setHeight] = useState(0);
  useLayoutEffect(() => {
    const element = ref.current;
    if (!element) return;
    const updateHeight = () => setHeight(element.getBoundingClientRect().height);
    updateHeight();
    const observer = new ResizeObserver(updateHeight);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);
  return [ref, height] as const;
}

function showNotSentToast(description: string, toast: ReturnType<typeof useToast>["toast"]) {
  toast({ title: t("task:messageNotSent"), description, variant: "error" });
}

/** Shows an error toast for a failed message send, distinguishing a known
 *  send error from an ambiguous connection drop/timeout. */
function showMessageSendToast(error: unknown, toast: ReturnType<typeof useToast>["toast"]) {
  console.error("Failed to send message:", sanitizeSessionErrorDetails(error));
  if (error instanceof QueueFullError) {
    showNotSentToast(t("task:queueAdmissionFull"), toast);
    return;
  }
  if (error instanceof QueueAdmissionError) {
    const copy = {
      validation: t("task:queueAdmissionValidation"),
      "identity-conflict": t("task:queueAdmissionIdentityConflict"),
      "session-unavailable": t("task:queueAdmissionSessionUnavailable"),
      unavailable: t("task:queueAdmissionUnavailable"),
    }[error.code];
    showNotSentToast(copy, toast);
    return;
  }
  if (isMessageSendError(error)) {
    showNotSentToast(sanitizeSessionErrorDetails(error, 240), toast);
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

/** Explains a send the composer refuses because recovery is blocked. */
function useRefusedSendHandler(session: ChatPanelState["session"]) {
  const { toast } = useToast();
  const summary = session ? summaryForSession(session) : null;
  const { now, anchorMs } = useRecoveryProgressClock(session, summary);
  const messageKey = recoveryRefusalMessageKey(session, { now, progressStartedAt: anchorMs });
  const explain = useCallback(() => {
    if (messageKey) showNotSentToast(t(messageKey), toast);
  }, [messageKey, toast]);
  return messageKey ? explain : undefined;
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
      const liveState = storeApi.getState();
      const liveSession = panelState.resolvedSessionId
        ? liveState.taskSessions.items[panelState.resolvedSessionId]
        : undefined;
      if (isSessionSubmissionBlocked(liveSession)) {
        const refusalKey = recoveryRefusalMessageKey(liveSession);
        if (refusalKey) showNotSentToast(t(refusalKey), toast);
        return false;
      }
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
      if (panelState.taskId && panelState.resolvedSessionId) {
        void environmentLiveResource
          .refresh(storeApi, panelState.taskId, panelState.resolvedSessionId)
          .catch(() => undefined);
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
  /** `handleSubmit` hands messages to the host's own pipeline, which cannot
   *  replace a running turn. */
  hostOwnsDelivery?: boolean;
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
  keyboardDockedMaxHeight?: number;
  keyboardBottomReservation?: number;
};

/** Resolves whether this session's executor environment is unavailable, and why. */
function useExecutorUnavailable(taskId: string | null, sessionId: string | null) {
  const availability = useExecutorEnvironmentAvailability(
    taskId,
    Boolean(sessionId && taskId),
    sessionId,
  );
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
  const onRefusedSubmit = useRefusedSendHandler(panelState.session);
  return { planActions, executor, composerProps: { ...composerProps, onRefusedSubmit } };
}

function blocksQueueAutoDelivery(
  panelState: ChatPanelState,
  { planActions, executor, composerProps }: ReturnType<typeof useChatInputDerived>,
): boolean {
  return (
    panelState.hasPendingClarification ||
    managedConversationBlocksQueueDelivery(panelState.task) ||
    Boolean(panelState.task?.queuedForStepId) ||
    panelState.session?.route_state === "action_required" ||
    readProviderWait(panelState.session?.metadata) !== null ||
    composerProps.needsRecovery ||
    composerProps.uncertainDelivery ||
    executor.unavailable ||
    planActions.isMoving ||
    composerProps.isRestarting
  );
}

/** Offers Send now under the rule of the queue rows: not while delivery is blocked. */
function withSendNow(
  props: ChatInputAreaProps,
  derived: ReturnType<typeof useChatInputDerived>,
  activeTurnId: string | null,
) {
  const canSendNow =
    Boolean(activeTurnId) &&
    !props.hostOwnsDelivery &&
    !blocksQueueAutoDelivery(props.panelState, derived) &&
    hasReplaceableTurn(props.panelState.session);
  return { ...derived, composerProps: { ...derived.composerProps, canSendNow } };
}

function ChatInputAreaContents({
  props,
  derived,
  keyboardDocked,
}: {
  props: ChatInputAreaProps;
  derived: ReturnType<typeof withSendNow>;
  keyboardDocked: boolean;
}) {
  const {
    chatInputRef,
    clarificationKey,
    panelState,
    showScrollToLastPrompt,
    onScrollToLastPrompt,
    showJumpToLatest,
    onJumpToLatest,
    lastPromptScrollDirection,
    showScrollToStart,
    onScrollToStart,
    statusTaskId = null,
    showAgentStartHint = false,
  } = props;
  const { resolvedSessionId, taskId, isAgentBusy } = panelState;
  const resolvedStatusTaskId = resolveStatusRowTaskId(taskId, statusTaskId);
  const disclosure = useComposerDisclosureContext();
  const { planActions, executor, composerProps } = derived;
  const { proceedStepName, proceed, isMoving } = planActions;
  const disclosureRegionClassName = getDisclosureRegionClassName(
    Boolean(disclosure?.enabled),
    keyboardDocked,
  );
  return (
    <>
      {disclosure?.enabled && (
        <ComposerCIStatus taskId={resolvedStatusTaskId} sessionId={resolvedSessionId} standalone />
      )}
      <ComposerDisclosureRegion className={disclosureRegionClassName}>
        <ComposerStatusNotices
          panelState={panelState}
          showAgentStartHint={showAgentStartHint}
          executorUnavailable={executor.unavailable}
          isRestarting={composerProps.isRestarting}
          onSubmit={props.handleSubmit}
        />
        <QueueAffordance
          sessionId={resolvedSessionId}
          detailActive={panelState.detailActive}
          excludedQueueIds={props.excludedQueueIds}
          autoDeliveryBlocked={blocksQueueAutoDelivery(panelState, derived)}
          renderStatusBar={(queueChip) => (
            <ChatStatusBar
              todoItems={panelState.todoItems}
              taskId={resolvedStatusTaskId}
              sessionId={resolvedSessionId}
              detailActive={panelState.detailActive}
              sessionState={panelState.session?.state ?? null}
              previewTarget={planActions.proceedPreviewTarget}
              nextStepName={proceedStepName}
              onProceed={proceed}
              isAgentBusy={isAgentBusy}
              hasPendingClarification={panelState.hasPendingClarification}
              isMoving={isMoving}
              queueChip={queueChip}
              showScrollToLastPrompt={showScrollToLastPrompt}
              onScrollToLastPrompt={onScrollToLastPrompt}
              showJumpToLatest={showJumpToLatest}
              onJumpToLatest={onJumpToLatest}
              lastPromptScrollDirection={lastPromptScrollDirection}
              showScrollToStart={showScrollToStart}
              onScrollToStart={onScrollToStart}
              onFocusComposer={() => chatInputRef.current?.focusInput()}
              compactKeyboardDocked={keyboardDocked}
            />
          )}
        >
          <ChatInputContainer
            ref={chatInputRef}
            key={clarificationKey}
            keyboardDocked={keyboardDocked}
            {...composerProps}
            submitDisabled={props.submitDisabled}
            submitDisabledReason={props.submitDisabledReason}
            showComposerForStoppedSession={props.showComposerForStoppedSession}
            onComposerMounted={props.onComposerMounted}
          />
        </QueueAffordance>
        {!keyboardDocked && <ComposerCollapseButton />}
      </ComposerDisclosureRegion>
      <PreviewFeedbackFallbackSurface
        panelState={panelState}
        taskId={taskId}
        executorUnavailable={executor.unavailable}
        launchErrorOwned={props.launchErrorOwned}
      />
    </>
  );
}

function getDisclosureRegionClassName(enabled: boolean, keyboardDocked: boolean): string {
  return cn(enabled && "px-2", enabled && !keyboardDocked && "pb-2 pt-1");
}

export function ChatInputArea(props: ChatInputAreaProps) {
  const { panelState, surfaceClassName, keyboardDockedMaxHeight, keyboardBottomReservation } =
    props;
  const keyboardDockStyle = useMobileKeyboardDockStyle();
  const [inputAreaRef, inputAreaHeight] = useMeasuredHeight<HTMLDivElement>();
  const disclosure = useComposerDisclosureContext();
  const activeTurnId = useAppStore((state) =>
    props.panelState.session
      ? (state.turns.activeBySession[props.panelState.session.id] ?? null)
      : null,
  );
  const derived = withSendNow(props, useChatInputDerived(props), activeTurnId);
  const dockedLayout = resolveDockedChatInputLayout({
    dockStyle: keyboardDockStyle,
    taskId: panelState.taskId,
    maxHeight: keyboardDockedMaxHeight,
    bottomReservation: keyboardBottomReservation,
    areaHeight: inputAreaHeight,
  });
  return (
    <>
      <div
        ref={inputAreaRef}
        data-testid="chat-input-area"
        data-input-mode={panelState.inputMode}
        data-keyboard-docked-task-chat={dockedLayout.dataAttribute}
        style={dockedLayout.style}
        className={cn(
          "bg-card flex-shrink-0",
          dockedLayout.className,
          !disclosure?.enabled && (dockedLayout.taskChatDocked ? "px-2" : "px-2 pb-2 pt-1"),
          surfaceClassName,
        )}
      >
        <ChatInputAreaContents
          props={props}
          derived={derived}
          keyboardDocked={dockedLayout.taskChatDocked}
        />
      </div>
      {keyboardDockStyle && inputAreaHeight > 0 && (
        <div
          aria-hidden="true"
          className="shrink-0"
          style={{ height: dockedLayout.spacerHeight }}
        />
      )}
    </>
  );
}
