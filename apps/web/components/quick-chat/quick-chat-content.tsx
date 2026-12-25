"use client";

import { SelectionActionSlotProvider } from "@/components/shared/selection-action-slot";
import { memo, useCallback, useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import { useQueue } from "@/hooks/domains/session/use-queue";
import {
  type ChatInputContainerHandle,
  type ChatSubmitPayload,
  type ChatSubmitResult,
} from "@/components/task/chat/chat-input-container";
import { MessageList } from "@/components/task/chat/message-list";
import { useVisibleItems } from "./startup-rows";
import { useCopilotActivity } from "@/app/coordinator/copilot/use-copilot-activity";
import { ActivityStatusSlot } from "@/app/coordinator/copilot/activity-status-line";
import { useChatPanelState } from "@/components/task/chat/use-chat-panel-state";
import {
  ChatInputArea,
  useSubmitHandler,
  useChatPanelHandlers,
} from "@/components/task/chat/chat-input-area";
import type { ChatInputToolbarVariant } from "@/components/task/chat/chat-input-toolbar";
import { ClarificationPanelSection } from "@/components/task/chat/clarification-panel-section";
import { getSessionWorkspacePath } from "@/lib/session-workspace-path";
import {
  routePanelClick,
  routePanelMouseDown,
} from "@/components/task/chat/route-panel-mouse-down";
import { useQuickChatInitialPrompt } from "./use-quick-chat-initial-prompt";
import { useQuickChatInitialDraft } from "./use-quick-chat-initial-draft";
import { useQuickChatInitialPromptRecovery } from "./use-quick-chat-initial-prompt-recovery";
import { useQuickChatOpeningMessage } from "./use-quick-chat-opening-message";
import { PendingOpeningMessage } from "./pending-opening-message";
import { QuickChatCancelCommands } from "./quick-chat-cancel-commands";
import { useLateClarificationMessage } from "@/hooks/use-late-clarification-message";
import type { QuickChatInitialPrompt } from "@/lib/state/slices/ui/types";

type QuickChatContentProps = {
  sessionId: string;
  workspaceId: string;
  taskId?: string | null;
  openingMessageEnabled?: boolean;
  loadSettings?: boolean;
  toolbarVariant?: ChatInputToolbarVariant;
  placeholderOverride?: string;
  initialPrompt?: QuickChatInitialPrompt;
  onInitialPromptAttempted?: () => void;
  /** The accepted Quick Chat launch owns input until its initial startup settles. */
  startupPending?: boolean;
  /** Inserted once through `chatInputRef.insertText`, not sent. See
   *  {@link useQuickChatInitialDraft}. */
  initialDraft?: string;
  /** Applied to the composer message once per submit, before
   *  `buildSubmitMessage`. See {@link useSubmitHandler}. */
  transformOutgoing?: (message: string) => string;
  /** See {@link useVisibleItems}. */
  hideStartupRows?: boolean;
  /** Coordinator copilot: one status line while a turn runs, one chip of tool
   *  calls after it. See {@link useCopilotActivity}. */
  activityDisplay?: boolean;
};

/** Bundles the composer-priming hooks: a rejected launch prompt is restored
 *  as a manual draft, and a caller-supplied draft is inserted once the
 *  prompt (if any) clears. */
function useQuickChatComposerPriming({
  sessionId,
  taskId,
  initialPrompt,
  initialDraft,
  blocked,
  handleSubmit,
  onInitialPromptAttempted,
  chatInputRef,
}: {
  sessionId: string;
  taskId: string | null;
  initialPrompt?: QuickChatInitialPrompt;
  initialDraft?: string;
  blocked: boolean;
  handleSubmit: (payload: ChatSubmitPayload) => ChatSubmitResult;
  onInitialPromptAttempted?: () => void;
  chatInputRef: React.RefObject<ChatInputContainerHandle | null>;
}) {
  const { restoreRejectedPrompt, clearAcceptedPrompt } = useQuickChatInitialPromptRecovery(
    sessionId,
    chatInputRef,
  );

  useQuickChatInitialPrompt({
    sessionId,
    taskId,
    prompt: initialPrompt,
    blocked,
    submit: handleSubmit,
    onAttempted: onInitialPromptAttempted,
    onAccepted: clearAcceptedPrompt,
    onRejected: restoreRejectedPrompt,
  });

  useQuickChatInitialDraft({ draft: initialDraft, initialPrompt, chatInputRef });
}

function useQuickChatState(
  sessionId: string,
  transformOutgoing?: (message: string) => string,
  loadSettings = true,
  needsMessageHistory = false,
) {
  const chatInputRef = useRef<ChatInputContainerHandle>(null);

  useSettingsData(loadSettings);
  const panelState = useChatPanelState({
    sessionId,
    isEphemeralSurface: true,
    needsMessageHistory,
    onOpenFile: undefined,
    onOpenFileAtLine: undefined,
  });
  const { isSending, handleSubmit } = useSubmitHandler(panelState, undefined, {
    transformOutgoing,
  });
  const { handleCancelTurn } = useChatPanelHandlers(panelState.resolvedSessionId, chatInputRef);

  return {
    chatInputRef,
    panelState,
    isSending,
    handleSubmit,
    handleCancelTurn,
  };
}

function useQuickChatComposerSubmit(
  handleSubmit: (payload: ChatSubmitPayload) => ChatSubmitResult,
  openingMessage: ReturnType<typeof useQuickChatOpeningMessage>,
) {
  return useCallback(
    (payload: ChatSubmitPayload) =>
      openingMessage.blocksSubmit || openingMessage.showComposerForStoppedSession
        ? false
        : handleSubmit(payload),
    [handleSubmit, openingMessage.blocksSubmit, openingMessage.showComposerForStoppedSession],
  );
}

function QuickChatInputArea({
  state,
  clarificationKey,
  onClarificationResolved,
  toolbarVariant,
  placeholderOverride,
  handleSubmit,
  openingMessageBlocked,
  openingMessageBlockReason,
  openingMessageQueueId,
  onComposerMounted,
  showComposerForStoppedSession,
}: {
  state: ReturnType<typeof useQuickChatState>;
  clarificationKey: number;
  onClarificationResolved: () => void;
  toolbarVariant?: ChatInputToolbarVariant;
  placeholderOverride?: string;
  handleSubmit: (payload: ChatSubmitPayload) => ChatSubmitResult;
  openingMessageBlocked: boolean;
  openingMessageBlockReason?: string;
  openingMessageQueueId?: string;
  onComposerMounted: () => void;
  showComposerForStoppedSession: boolean;
}) {
  return (
    <ChatInputArea
      chatInputRef={state.chatInputRef}
      clarificationKey={clarificationKey}
      onClarificationResolved={onClarificationResolved}
      handleSubmit={handleSubmit}
      handleCancelTurn={state.handleCancelTurn}
      showRequestChangesTooltip={false}
      onRequestChangesTooltipDismiss={undefined}
      panelState={state.panelState}
      isSending={state.isSending}
      hideSessionsDropdown={true}
      toolbarVariant={toolbarVariant}
      hidePlanMode={true}
      placeholderOverride={placeholderOverride}
      submitDisabled={openingMessageBlocked}
      submitDisabledReason={openingMessageBlockReason}
      onComposerMounted={onComposerMounted}
      showComposerForStoppedSession={showComposerForStoppedSession}
      excludedQueueIds={openingMessageQueueId ? [openingMessageQueueId] : undefined}
      surfaceClassName="bg-popover"
    />
  );
}

function useFocusComposerOnMount(chatInputRef: React.RefObject<ChatInputContainerHandle | null>) {
  useEffect(() => {
    const timer = setTimeout(() => chatInputRef.current?.focusInput(), 50);
    return () => clearTimeout(timer);
  }, [chatInputRef]);
}

function useQuickChatClarificationHost() {
  const shortcutScopeRef = useRef<HTMLDivElement>(null);
  const cancelCommandsRef = useRef<HTMLDivElement>(null);
  const activityStatusRef = useRef<HTMLDivElement>(null);
  const chatInputAreaRef = useRef<HTMLDivElement>(null);
  const clarificationReservations = [cancelCommandsRef, activityStatusRef, chatInputAreaRef];
  const handleShortcutScopeMouseDown = useCallback(
    (event: React.MouseEvent<HTMLDivElement>) => routePanelMouseDown(event, shortcutScopeRef),
    [],
  );
  return {
    shortcutScopeRef,
    cancelCommandsRef,
    activityStatusRef,
    chatInputAreaRef,
    clarificationReservations,
    handleShortcutScopeMouseDown,
  };
}

type QuickChatMessageSurfaceProps = {
  items: ReturnType<typeof useVisibleItems>;
  panelState: ReturnType<typeof useChatPanelState>;
  taskId: string | null;
  pendingOpeningMessage?: ReactNode;
};

function QuickChatMessageSurface({
  items,
  panelState,
  taskId,
  pendingOpeningMessage,
}: QuickChatMessageSurfaceProps) {
  return (
    <div className="flex-1 min-h-0 overflow-hidden bg-popover" data-testid="quick-chat-messages">
      <MessageList
        items={items}
        messages={panelState.allMessages}
        pendingOpeningMessage={pendingOpeningMessage}
        footerActionMessages={panelState.footerActionMessages}
        permissionsByToolCallId={panelState.permissionsByToolCallId}
        childrenByParentToolCallId={panelState.childrenByParentToolCallId}
        taskId={taskId ?? undefined}
        sessionId={panelState.resolvedSessionId}
        messagesLoading={panelState.messagesLoading}
        historyRefreshPending={panelState.historyRefreshPending}
        isWorking={panelState.isWorking}
        sessionState={panelState.session?.state}
        worktreePath={getSessionWorkspacePath(panelState.session)}
      />
    </div>
  );
}

function isQuickChatComposerBlocked(
  startupPending: boolean | undefined,
  panelState: ReturnType<typeof useChatPanelState>,
): boolean {
  return (
    startupPending ||
    !panelState.session ||
    panelState.inputMode === "unavailable" ||
    (panelState.inputMode === "queue" && (!panelState.isQueueReady || panelState.isLoading)) ||
    (panelState.planCommentMigration?.isBlocking ?? false)
  );
}

function useQueueOperationActive(sessionId: string) {
  const storeApi = useAppStoreApi();
  return useCallback(
    () => storeApi.getState().queue.activeOperationBySessionId[sessionId] !== undefined,
    [sessionId, storeApi],
  );
}

export const QuickChatContent = memo(function QuickChatContent({
  sessionId,
  workspaceId,
  taskId: taskIdProp,
  openingMessageEnabled = true,
  toolbarVariant,
  placeholderOverride,
  initialPrompt,
  onInitialPromptAttempted,
  startupPending,
  initialDraft,
  transformOutgoing,
  hideStartupRows,
  activityDisplay = false,
  loadSettings,
}: QuickChatContentProps) {
  const { t } = useTranslation();
  const userId = useAppStore((state) => state.auth?.user?.id ?? "local");
  const [clarificationKey, setClarificationKey] = useState(0);
  const {
    shortcutScopeRef,
    cancelCommandsRef,
    activityStatusRef,
    chatInputAreaRef,
    clarificationReservations,
    handleShortcutScopeMouseDown,
  } = useQuickChatClarificationHost();
  const state = useQuickChatState(sessionId, transformOutgoing, loadSettings, activityDisplay);
  const { chatInputRef, panelState, handleSubmit } = state;
  const taskId = taskIdProp ?? panelState.taskId;
  const { pendingClarification, pendingClarificationGroup } = panelState;
  const queue = useQueue(sessionId, { detailActive: panelState.detailActive });
  const queueOperationActive = useQueueOperationActive(sessionId);
  const openingMessage = useQuickChatOpeningMessage({
    enabled: openingMessageEnabled,
    identity: { userId, workspaceId, sessionId },
    taskId,
    sessionState: panelState.session?.state,
    inputMode: panelState.inputMode,
    queueReady: panelState.isQueueReady && queue.isQueueReady,
    queueLoading: queue.isLoading,
    queueOperationActive,
    messagesLoading: panelState.messagesLoading,
    messages: panelState.allMessages,
    queueEntries: queue.entries,
    submit: handleSubmit,
    inputRef: chatInputRef,
    removeQueueEntry: queue.removeEntry,
    onAttempted: onInitialPromptAttempted,
  });
  const handleComposerSubmit = useQuickChatComposerSubmit(handleSubmit, openingMessage);
  const lateAnswer = useLateClarificationMessage(pendingClarificationGroup?.[0]);
  const activity = useCopilotActivity(activityDisplay, panelState);
  const items = useVisibleItems(activity.items, hideStartupRows);
  useFocusComposerOnMount(chatInputRef);

  useQuickChatComposerPriming({
    sessionId,
    taskId,
    initialPrompt,
    initialDraft,
    blocked: isQuickChatComposerBlocked(startupPending, panelState),
    handleSubmit,
    onInitialPromptAttempted,
    chatInputRef,
  });

  const handleClarificationResolved = useCallback(() => setClarificationKey((k) => k + 1), []);
  return (
    <QuickChatContentBody
      sessionId={sessionId}
      taskId={taskId}
      state={state}
      clarification={{
        shortcutScopeRef,
        cancelCommandsRef,
        activityStatusRef,
        chatInputAreaRef,
        clarificationReservations,
        handleShortcutScopeMouseDown,
      }}
      openingMessage={openingMessage}
      lateAnswer={lateAnswer}
      activity={activity}
      items={items}
      pendingClarification={pendingClarification}
      pendingClarificationGroup={pendingClarificationGroup}
      clarificationKey={clarificationKey}
      handleClarificationResolved={handleClarificationResolved}
      handleComposerSubmit={handleComposerSubmit}
      toolbarVariant={toolbarVariant}
      placeholderOverride={placeholderOverride}
      t={t}
    />
  );
});

type QuickChatContentBodyProps = {
  sessionId: string;
  taskId: string | null;
  state: ReturnType<typeof useQuickChatState>;
  clarification: Pick<
    ReturnType<typeof useQuickChatClarificationHost>,
    | "shortcutScopeRef"
    | "cancelCommandsRef"
    | "activityStatusRef"
    | "chatInputAreaRef"
    | "clarificationReservations"
    | "handleShortcutScopeMouseDown"
  >;
  openingMessage: ReturnType<typeof useQuickChatOpeningMessage>;
  lateAnswer: ReturnType<typeof useLateClarificationMessage>;
  activity: ReturnType<typeof useCopilotActivity>;
  items: ReturnType<typeof useVisibleItems>;
  pendingClarification: ReturnType<typeof useQuickChatState>["panelState"]["pendingClarification"];
  pendingClarificationGroup: ReturnType<
    typeof useQuickChatState
  >["panelState"]["pendingClarificationGroup"];
  clarificationKey: number;
  handleClarificationResolved: () => void;
  handleComposerSubmit: (payload: ChatSubmitPayload) => ChatSubmitResult;
  toolbarVariant: QuickChatContentProps["toolbarVariant"];
  placeholderOverride: QuickChatContentProps["placeholderOverride"];
  t: ReturnType<typeof useTranslation>["t"];
};

function QuickChatContentBody({
  sessionId,
  taskId,
  state,
  clarification,
  openingMessage,
  lateAnswer,
  activity,
  items,
  pendingClarification,
  pendingClarificationGroup,
  clarificationKey,
  handleClarificationResolved,
  handleComposerSubmit,
  toolbarVariant,
  placeholderOverride,
  t,
}: QuickChatContentBodyProps) {
  const { panelState, handleCancelTurn } = state;
  const {
    shortcutScopeRef,
    cancelCommandsRef,
    activityStatusRef,
    chatInputAreaRef,
    clarificationReservations,
    handleShortcutScopeMouseDown,
  } = clarification;
  return (
    <SelectionActionSlotProvider>
      <div
        ref={shortcutScopeRef}
        data-testid="quick-chat-content"
        tabIndex={-1}
        onMouseDown={handleShortcutScopeMouseDown}
        onClick={(event) => routePanelClick(event, shortcutScopeRef)}
        className="flex flex-col flex-1 min-h-0 outline-none"
      >
        <div ref={cancelCommandsRef} className="shrink-0">
          <QuickChatCancelCommands
            sessionId={sessionId}
            isWorking={panelState.isWorking}
            pendingClarification={pendingClarification}
            onCancel={handleCancelTurn}
          />
        </div>
        <QuickChatMessageSurface
          items={items}
          panelState={panelState}
          taskId={taskId}
          pendingOpeningMessage={
            openingMessage.handoff ? (
              <PendingOpeningMessage
                handoff={openingMessage.handoff}
                onEdit={openingMessage.edit}
                editDisabled={openingMessage.editDisabled}
              />
            ) : undefined
          }
        />
        <ClarificationPanelSection
          key={sessionId}
          pending={Boolean(pendingClarification)}
          messages={pendingClarificationGroup}
          agentDisconnected={panelState.session?.pending_action === null}
          onResolved={handleClarificationResolved}
          onLateAnswer={lateAnswer.send}
          lateAnswerState={lateAnswer.state}
          shortcutScopeRef={shortcutScopeRef}
          initialMaxHeightVh={35}
          allocationRef={shortcutScopeRef}
          anchorRef={shortcutScopeRef}
          reservedSiblingRefs={clarificationReservations}
          reservedHeightPx={80}
        />
        <div ref={activityStatusRef} className="shrink-0">
          <ActivityStatusSlot line={activity.statusLine} />
        </div>
        <div ref={chatInputAreaRef} className="shrink-0">
          <QuickChatInputArea
            state={state}
            clarificationKey={clarificationKey}
            onClarificationResolved={handleClarificationResolved}
            toolbarVariant={toolbarVariant}
            placeholderOverride={placeholderOverride}
            handleSubmit={handleComposerSubmit}
            openingMessageBlocked={
              openingMessage.blocksSubmit || openingMessage.showComposerForStoppedSession
            }
            openingMessageBlockReason={
              openingMessage.blocksSubmit ? t("chat:quickChatOpeningMessageSendBlocked") : undefined
            }
            openingMessageQueueId={openingMessage.handoff?.clientQueueId}
            onComposerMounted={openingMessage.onComposerMounted}
            showComposerForStoppedSession={openingMessage.showComposerForStoppedSession}
          />
        </div>
      </div>
    </SelectionActionSlotProvider>
  );
}
