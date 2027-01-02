"use client";

import { useTaskSessionMCPSelection } from "@/hooks/domains/session/use-task-session-mcp-selection";

import { forwardRef, useCallback, type ReactNode } from "react";
import { useAppStore } from "@/components/state-provider";
import type { ContextFile } from "@/lib/state/context-files-store";
import type { Message } from "@/lib/types/http";
import type { ReviewComment } from "@/lib/state/slices/comments";
import type { TaskMentionData } from "@/hooks/use-inline-mention";
import type {
  MCPAttachmentHistory,
  PrepareStepInfo,
} from "@/lib/state/slices/session-runtime/types";
import type { EntityReference } from "@/lib/types/entity-reference";
import type { TaskPlanCommentRef, TaskPreviewFeedbackRef } from "@/lib/types/http";
import { useChatInputContainer } from "./use-chat-input-container";
import { SessionRecoveryCard } from "./session-recovery-card";
import { useSessionComposerRecovery } from "./session-recovery-context";
import { NewSessionDialog } from "@/components/task/new-session-dialog";
import {
  StartupRecoveryBar,
  useStartupRecoveryBar,
  useStopOutsideStartupRetry,
} from "./startup-recovery-bar";
import { SessionStoppedBanner } from "./session-stopped-banner";
import { isStoppedPreparationFailure } from "./stopped-preparation-failure";
import { McpProgressSlot } from "./mcp-explorer/mcp-progress-slot";
import { DeliveryHistoryNotice } from "./delivery-history-notice";
import { useSessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import {
  ChatInputBody,
  type ChatInputContextAreaProps,
  type ChatInputEditorAreaProps,
} from "./chat-input-body";
import type { ChatInputToolbarVariant } from "./chat-input-toolbar";
import type { ContextItem } from "@/lib/types/context";
import { useUtilityAgentGenerator } from "@/hooks/use-utility-agent-generator";
import { useIsUtilityConfigured } from "@/hooks/use-is-utility-configured";
import { usePromptResultDelivery } from "@/hooks/use-prompt-result-delivery";
import { PromptResultRecovery } from "@/components/prompt-result-recovery";
import { t } from "@/lib/i18n";
import {
  shouldHideChatInputForLaunchError,
  shouldRenderStoppedSessionBanner,
  shouldShowCancelAgent,
} from "./types";

const EMPTY_PREPARE_STEPS: PrepareStepInfo[] = [];

// Re-export ImageAttachment type for consumers
export type { ImageAttachment } from "./image-attachment-preview";

// Type for message attachments sent to backend
export type MessageAttachment = {
  type: "image" | "audio" | "resource";
  data?: string;
  attachment_id?: string;
  mime_type: string;
  name?: string;
  size_bytes?: number;
  delivery_mode?: "prompt" | "path";
  comment_id?: string;
};

export type ChatInputContainerHandle = {
  focusInput: () => void;
  getTextareaElement: () => HTMLElement | null;
  getValue: () => string;
  getSelectionStart: () => number;
  insertText: (text: string, from: number, to: number) => void;
  clearAcceptedPayload?: (payload: Pick<ChatSubmitPayload, "message" | "attachments">) => boolean;
  restoreStagedAttachments?: (attachments: MessageAttachment[]) => void;
  clear: () => void;
  getAttachments: () => MessageAttachment[];
};

export type ChatSubmitResult = void | boolean | "fallback" | Promise<void | boolean | "fallback">;

export type ChatSubmitPayload = {
  message: string;
  /** Reused by recovery-aware adapters when an admission survives remounting. */
  clientMessageId?: string;
  reviewComments?: ReviewComment[];
  attachments?: MessageAttachment[];
  inlineMentions?: ContextFile[];
  inlineTaskMentions?: TaskMentionData[];
  entityReferences?: EntityReference[];
  planCommentRefs?: TaskPlanCommentRef[];
  previewFeedbackRefs?: TaskPreviewFeedbackRef[];
  /** Replace the running turn with this message. Without one it is an ordinary send. */
  sendNow?: boolean;
};

type ChatInputContainerProps = {
  onSubmit: (payload: ChatSubmitPayload) => ChatSubmitResult;
  sessionId: string | null;
  detailActive?: boolean;
  taskId: string | null;
  workspaceId?: string | null;
  workspaceResolutionFailed?: boolean;
  onRetryWorkspaceResolution?: () => void;
  entityReferencesEnabled?: boolean;
  taskTitle?: string;
  taskDescription: string;
  planModeEnabled: boolean;
  planModeAvailable?: boolean;
  mcpServers?: string[];
  mcpAttachmentHistory?: MCPAttachmentHistory;
  onPlanModeChange: (enabled: boolean) => void;
  isAgentBusy: boolean;
  isWorking: boolean;
  /** False for surfaces whose cancel callback only dismisses the composer. */
  showCancelAgent?: boolean;
  /** True while a turn is running that Send now can replace. Defaults to false. */
  canSendNow?: boolean;
  isStarting: boolean;
  isRestarting?: boolean;
  /** True when startup submission can be persisted to this session's queue. */
  canQueueWhileStarting?: boolean;
  /** True only while a containerized executor is bootstrapping (Docker
   * prepare, Sprites sandbox spin-up). Distinct from the brief STARTING
   * state every session — including local quick-chat — passes through;
   * see useSessionState. */
  isPreparingEnvironment?: boolean;
  isMoving?: boolean;
  isSending: boolean;
  /** Additional surface-owned submission gate; the editor remains available. */
  submitDisabled?: boolean;
  submitDisabledReason?: string;
  /** Explains a send refused by blocked recovery. */
  onRefusedSubmit?: () => void;
  onCancel: () => void;
  placeholder?: string;
  pendingClarification?: Message | null;
  onClarificationResolved?: () => void;
  showRequestChangesTooltip?: boolean;
  onRequestChangesTooltipDismiss?: () => void;
  pendingCommentsByFile?: Record<string, ReviewComment[]>;
  hasContextComments?: boolean;
  submitKey?: "enter" | "cmd_enter";
  hasAgentCommands?: boolean;
  isFailed?: boolean;
  isCompleted?: boolean;
  /** Show the draft editor beside stopped-session recovery controls after an explicit Edit action. */
  showComposerForStoppedSession?: boolean;
  /** Called after the editor has mounted beside stopped-session recovery controls. */
  onComposerMounted?: () => void;
  sessionErrorMessage?: string;
  uncertainDelivery?: boolean;
  deliveryRecoveryPhase?: "reconnecting" | "uncertain";
  needsRecovery?: boolean;
  /** The task-owned launch card renders the failed-start recovery. */
  launchErrorOwned?: boolean;
  /** Active foreground recovery keeps the draft editable while dispatch stays blocked. */
  recoveryDraftEditable?: boolean;
  executorUnavailable?: boolean;
  executorUnavailableReason?: string;
  contextItems?: ContextItem[];
  planContextEnabled?: boolean;
  contextFiles?: ContextFile[];
  onToggleContextFile?: (file: ContextFile) => void;
  onAddContextFile?: (file: ContextFile) => void;
  onImplementPlan?: (fresh: boolean) => void;
  hideSessionsDropdown?: boolean;
  toolbarVariant?: ChatInputToolbarVariant;
  hideAgentControls?: boolean;
  /** Hide the plan mode toggle button (for ephemeral/quick chat sessions) */
  hidePlanMode?: boolean;
  /** Next-prompt suggestion for the current turn, rendered as ghost text. */
  promptSuggestion?: string | null;
  onPromptSuggestionDismiss?: () => void;
  keyboardDocked?: boolean;
};

type ContainerState = ReturnType<typeof useChatInputContainer>;
type NormalizedChatInputProps = ChatInputContainerProps & {
  isFailed: boolean;
  isCompleted: boolean;
  hasAgentCommands: boolean;
  submitKey: "enter" | "cmd_enter";
  planContextEnabled: boolean;
  contextFiles: ContextFile[];
  contextItems: ContextItem[];
  showRequestChangesTooltip: boolean;
  entityReferencesEnabled: boolean;
};

function normalizeChatInputProps(p: ChatInputContainerProps): NormalizedChatInputProps {
  return {
    ...p,
    isFailed: p.isFailed ?? false,
    isCompleted: p.isCompleted ?? false,
    hasAgentCommands: p.hasAgentCommands ?? false,
    submitKey: p.submitKey ?? "cmd_enter",
    planContextEnabled: p.planContextEnabled ?? false,
    contextFiles: p.contextFiles ?? [],
    contextItems: p.contextItems ?? [],
    showRequestChangesTooltip: p.showRequestChangesTooltip ?? false,
    entityReferencesEnabled: p.entityReferencesEnabled ?? false,
  };
}

function buildContextAreaProps(
  s: ContainerState,
  p: ChatInputContainerProps,
): ChatInputContextAreaProps {
  const hasPendingFileAttachment = s.allItems.some(
    (item) =>
      (item.kind === "image" || item.kind === "file-attachment") &&
      Boolean(item.attachment.file && !item.attachment.attachmentId),
  );
  return {
    hasContextZone: s.hasContextZone,
    allItems: s.allItems,
    sessionId: p.sessionId,
    scopeError: Boolean(p.workspaceResolutionFailed) && hasPendingFileAttachment,
    onRetryScope: p.onRetryWorkspaceResolution,
  };
}

type EnhancePromptExtras = {
  mcpSelection?: ChatInputEditorAreaProps["mcpSelection"];
  onEnhancePrompt?: () => void;
  isEnhancingPrompt?: boolean;
  isUtilityConfigured?: boolean;
};

function buildEditorAreaProps(
  s: ContainerState,
  p: NormalizedChatInputProps,
  extras: EnhancePromptExtras = {},
): ChatInputEditorAreaProps {
  return {
    inputRef: s.inputRef,
    onComposerMounted: p.onComposerMounted,
    value: s.value,
    handleChange: s.handleChange,
    handleSubmitWithReset: s.handleSubmitWithReset,
    handleSendNowWithReset: s.handleSendNowWithReset,
    canSendNow: p.canSendNow ?? false,
    inputPlaceholder: s.inputPlaceholder,
    isDisabled: s.isDisabled,
    submitDisabled: s.submitDisabled || p.submitDisabled === true,
    submitDisabledReason: p.submitDisabledReason ?? s.submitDisabledReason,
    hasPendingAttachmentUploads: s.hasPendingAttachmentUploads,
    hasSubmitComments: s.hasPendingComments || p.hasContextComments,
    planModeEnabled: p.planModeEnabled,
    planModeAvailable: p.planModeAvailable ?? true,
    mcpServers: p.mcpServers ?? [],
    mcpAttachmentHistory: p.mcpAttachmentHistory,
    mcpSelection: extras.mcpSelection,
    submitKey: p.submitKey,
    setIsInputFocused: s.setIsInputFocused,
    sessionId: p.sessionId,
    taskId: p.taskId,
    workspaceId: p.workspaceId ?? null,
    entityReferencesEnabled: p.entityReferencesEnabled,
    onAddContextFile: p.onAddContextFile,
    onToggleContextFile: p.onToggleContextFile,
    planContextEnabled: p.planContextEnabled,
    detailActive: p.detailActive ?? true,
    addFiles: s.addFiles,
    fileInputRef: s.fileInputRef,
    showRequestChangesTooltip: p.showRequestChangesTooltip,
    isStarting: p.isStarting,
    isAgentBusy: p.isAgentBusy || !!(p.pendingClarification && p.onClarificationResolved),
    canCancelAgent:
      p.showCancelAgent !== false &&
      shouldShowCancelAgent(p.isWorking, p.pendingClarification, p.sessionId),
    hasPendingClarification: Boolean(p.pendingClarification),
    onPlanModeChange: p.onPlanModeChange,
    taskTitle: p.taskTitle,
    taskDescription: p.taskDescription,
    isSending: p.isSending,
    onCancel: p.onCancel,
    contextCount: s.allItems.length,
    contextPopoverOpen: s.contextPopoverOpen,
    setContextPopoverOpen: s.setContextPopoverOpen,
    contextFiles: p.contextFiles,
    onImplementPlan: p.onImplementPlan,
    onEnhancePrompt: extras.onEnhancePrompt,
    isEnhancingPrompt: extras.isEnhancingPrompt,
    isUtilityConfigured: extras.isUtilityConfigured,
    hideSessionsDropdown: p.hideSessionsDropdown,
    toolbarVariant: p.toolbarVariant,
    hideAgentControls: p.hideAgentControls,
    promptSuggestion: p.promptSuggestion ?? null,
    onPromptSuggestionDismiss: p.onPromptSuggestionDismiss,
    hidePlanMode: p.hidePlanMode,
  };
}

type StoppedBannerSource = Pick<
  ChatInputContainerProps,
  "executorUnavailable" | "executorUnavailableReason" | "sessionErrorMessage"
>;

export function buildStoppedBannerProps(p: StoppedBannerSource) {
  if (!p.executorUnavailable) {
    return p.sessionErrorMessage ? { message: p.sessionErrorMessage } : {};
  }
  return {
    message: p.sessionErrorMessage ?? t("task:executorEnvironmentIsUnavailable"),
    detail: p.executorUnavailableReason,
    resumeLabel: t("task:restart"),
    resumingLabel: t("task:restarting"),
  };
}

function applyEnhancedPromptToEditor(inputRef: ContainerState["inputRef"], value: string): boolean {
  const input = inputRef.current;
  if (!input) {
    return false;
  }

  input.setValue(value);
  return input.getValue() === value;
}

function useChatPromptEnhancement({
  inputRef,
  taskId,
  sessionId,
  detailActive,
  taskTitle,
  taskDescription,
}: {
  inputRef: ContainerState["inputRef"];
  taskId: string | null;
  sessionId: string | null;
  detailActive: boolean;
  taskTitle?: string;
  taskDescription: string;
}) {
  const isUtilityConfigured = useIsUtilityConfigured();
  const { enhancePrompt, isEnhancingPrompt } = useUtilityAgentGenerator({
    sessionId,
    detailActive,
    taskTitle,
    taskDescription,
  });
  const getCurrentEditorValue = useCallback(() => inputRef.current?.getValue() ?? null, [inputRef]);
  const applyEnhancedPrompt = useCallback(
    (nextValue: string) => applyEnhancedPromptToEditor(inputRef, nextValue),
    [inputRef],
  );
  const promptDelivery = usePromptResultDelivery({
    scopeKey: `chat:${taskId ?? ""}:${sessionId ?? ""}`,
    getCurrent: getCurrentEditorValue,
    apply: applyEnhancedPrompt,
  });
  const handleEnhancePrompt = useCallback(() => {
    const currentValue = getCurrentEditorValue();
    if (currentValue === null) return;
    if (!currentValue.trim()) return;
    const generation = promptDelivery.captureScope();
    void enhancePrompt(currentValue, (result) =>
      promptDelivery.deliver(currentValue, result, generation),
    );
  }, [getCurrentEditorValue, enhancePrompt, promptDelivery]);

  return { handleEnhancePrompt, isEnhancingPrompt, isUtilityConfigured, promptDelivery };
}

function useChatInputRecoveryActions(
  taskId: string | null,
  sessionId: string | null,
  errorStamp?: string,
  onDeliveryReconciled?: () => void,
) {
  return useSessionRecoveryActions({
    taskId: taskId ?? "",
    sessionId: sessionId ?? "",
    errorStamp,
    onDeliveryReconciled,
  });
}

/** Explains a refusal only when recovery is what disables sending; other
 *  blockers keep their own disabled presentation. */
function recoveryRefusalHandler(
  props: ChatInputContainerProps,
  blockers: {
    startupRecovery: boolean;
    executorUnavailable: boolean;
    hasPendingUploads: boolean;
  },
) {
  const otherBlocker =
    blockers.startupRecovery ||
    blockers.executorUnavailable ||
    blockers.hasPendingUploads ||
    props.isRestarting ||
    props.isMoving ||
    props.isSending ||
    props.submitDisabled;
  return otherBlocker ? undefined : props.onRefusedSubmit;
}

export const ChatInputContainer = forwardRef<ChatInputContainerHandle, ChatInputContainerProps>(
  /** Keeps the draft editor mounted during restart before normal recovery presentation resumes. */
  // eslint-disable-next-line complexity, max-lines-per-function -- top-level component chooses the stopped or editor surface after shared hook setup.
  function ChatInputContainer(props, ref) {
    const { sessionId, taskId, taskTitle, taskDescription, isAgentBusy, isStarting, isSending } =
      props;
    const p = normalizeChatInputProps(props);
    const escapeCancelsAgent = useAppStore((state) => state.userSettings.escapeCancelsAgent);
    const mcpSelection = useTaskSessionMCPSelection({
      taskId,
      sessionId,
      workspaceId: props.workspaceId,
    });
    const isMoving = props.isMoving ?? false;
    const executorUnavailable = props.executorUnavailable ?? false;
    const isBusyVisual = isStarting || isMoving;
    const useUncertainDeliveryControls = props.uncertainDelivery && !p.isCompleted;
    const prepareSteps = useAppStore((state) =>
      sessionId
        ? (state.prepareProgress.bySessionId[sessionId]?.steps ?? EMPTY_PREPARE_STEPS)
        : EMPTY_PREPARE_STEPS,
    );
    const stoppedPreparationFailure = isStoppedPreparationFailure(
      props.sessionErrorMessage,
      prepareSteps,
    );
    const startupRecovery = useStartupRecoveryBar(sessionId) && !useUncertainDeliveryControls;
    const showCancelAgent = useStopOutsideStartupRetry(sessionId, p.showCancelAgent);
    const recoveryEditing = startupRecovery || (props.recoveryDraftEditable ?? false);

    const s = useChatInputContainer({
      ref,
      sessionId,
      taskId,
      workspaceId: props.workspaceId,
      isSending,
      isStarting,
      isRestarting: props.isRestarting,
      isPreparingEnvironment: props.isPreparingEnvironment ?? false,
      canQueueWhileStarting: props.canQueueWhileStarting ?? false,
      isMoving,
      isFailed:
        p.isFailed &&
        !props.isRestarting &&
        !props.showComposerForStoppedSession &&
        !recoveryEditing,
      needsRecovery: startupRecovery || (props.needsRecovery ?? false),
      recoveryDraftEditable: recoveryEditing,
      executorUnavailable: executorUnavailable && !startupRecovery,
      isAgentBusy,
      canSendNow: props.canSendNow ?? false,
      hasAgentCommands: p.hasAgentCommands,
      placeholder: startupRecovery ? t("task:startupRecoveryDraftPlaceholder") : props.placeholder,
      contextItems: p.contextItems,
      pendingClarification: props.pendingClarification,
      onClarificationResolved: props.onClarificationResolved,
      pendingCommentsByFile: props.pendingCommentsByFile,
      hasContextComments: props.hasContextComments ?? false,
      showRequestChangesTooltip: p.showRequestChangesTooltip,
      onRequestChangesTooltipDismiss: props.onRequestChangesTooltipDismiss,
      keyboardDocked: props.keyboardDocked,
      onSubmit: props.onSubmit,
    });

    const composerRecovery = useSessionComposerRecovery(sessionId);
    const recoveryActions = useChatInputRecoveryActions(
      taskId,
      sessionId,
      composerRecovery?.model?.stamp,
      composerRecovery?.onDeliveryReconciled,
    );

    const promptEnhancement = useChatPromptEnhancement({
      inputRef: s.inputRef,
      taskId,
      sessionId,
      detailActive: p.detailActive ?? true,
      taskTitle,
      taskDescription,
    });

    if (
      !startupRecovery &&
      !props.isRestarting &&
      !stoppedPreparationFailure &&
      shouldHideChatInputForLaunchError({
        isFailed: p.isFailed,
        launchErrorOwned: p.launchErrorOwned,
        uncertainDelivery: useUncertainDeliveryControls,
      })
    ) {
      return null;
    }

    let stoppedRecoverySurface: ReactNode = null;
    if (
      !stoppedPreparationFailure &&
      !props.isRestarting &&
      composerRecovery?.model &&
      taskId &&
      !useUncertainDeliveryControls
    ) {
      stoppedRecoverySurface = (
        <>
          <SessionRecoveryCard
            model={composerRecovery.model}
            actions={{
              ...recoveryActions,
              busyAction: recoveryActions.busyAction ?? composerRecovery.pending,
            }}
            onNewSession={() => s.setShowNewSessionDialog(true)}
          />
          <NewSessionDialog
            open={s.showNewSessionDialog}
            onOpenChange={s.setShowNewSessionDialog}
            taskId={taskId}
            workspaceId={props.workspaceId}
          />
        </>
      );
    } else if (
      !props.isRestarting &&
      !stoppedPreparationFailure &&
      !composerRecovery?.bootstrapSetupError &&
      shouldRenderStoppedSessionBanner({
        isFailed: p.isFailed,
        isCompleted: p.isCompleted,
        executorUnavailable,
        launchErrorOwned: p.launchErrorOwned,
        uncertainDelivery: useUncertainDeliveryControls,
      })
    ) {
      stoppedRecoverySurface = (
        <SessionStoppedBanner
          mode={p.isCompleted ? "completed" : "recoverable"}
          showDialog={s.showNewSessionDialog}
          onShowDialog={s.setShowNewSessionDialog}
          taskId={taskId}
          sessionId={sessionId}
          workspaceId={props.workspaceId}
          uncertainDelivery={props.uncertainDelivery}
          deliveryRecoveryPhase={props.deliveryRecoveryPhase}
          workspaceRestorable={composerRecovery?.model?.metadata?.workspace_restorable}
          recoveryActions={recoveryActions}
          {...buildStoppedBannerProps(props)}
        />
      );
    }

    if (
      stoppedRecoverySurface &&
      !stoppedPreparationFailure &&
      !props.showComposerForStoppedSession &&
      !recoveryEditing
    ) {
      return stoppedRecoverySurface;
    }

    return (
      <McpProgressSlot>
        {!startupRecovery && stoppedRecoverySurface}
        <DeliveryHistoryNotice sessionId={sessionId} />
        <ChatInputBody
          startupRecovery={
            startupRecovery && sessionId && taskId ? (
              <StartupRecoveryBar
                taskId={taskId}
                sessionId={sessionId}
                canResume={!recoveryActions.busyAction}
                onResume={() => void recoveryActions.handleRecover("resume")}
                onFresh={() => void recoveryActions.handleRecover("fresh_start")}
                onRestore={() => void recoveryActions.handleRestore()}
                focusEditor={() => s.inputRef.current?.focus()}
              />
            ) : null
          }
          keyboardDocked={p.keyboardDocked ?? false}
          containerRef={s.containerRef}
          height={s.height}
          resizeHandleProps={s.resizeHandleProps}
          isStarting={isBusyVisual}
          isAgentBusy={isAgentBusy}
          hasClarification={s.hasClarification}
          showRequestChangesTooltip={p.showRequestChangesTooltip}
          hasPendingComments={s.hasPendingComments}
          planModeEnabled={props.planModeEnabled}
          showFocusHint={s.showFocusHint && !(p.promptSuggestion && !s.value.trim())}
          needsRecovery={
            ((props.needsRecovery ?? false) || executorUnavailable) && !recoveryEditing
          }
          addFiles={s.addFiles}
          contextAreaProps={buildContextAreaProps(s, p)}
          promptResultRecovery={
            promptEnhancement.promptDelivery.pendingResult ? (
              <PromptResultRecovery
                pendingResult={promptEnhancement.promptDelivery.pendingResult}
                onApply={promptEnhancement.promptDelivery.applyPending}
                onCopy={promptEnhancement.promptDelivery.copyPending}
              />
            ) : null
          }
          editorAreaProps={{
            ...buildEditorAreaProps(
              s,
              { ...p, showCancelAgent },
              {
                mcpSelection,
                onEnhancePrompt: promptEnhancement.handleEnhancePrompt,
                isEnhancingPrompt: promptEnhancement.isEnhancingPrompt,
                isUtilityConfigured: promptEnhancement.isUtilityConfigured,
              },
            ),
            escapeCancelsAgent,
            onRefusedSubmit: recoveryRefusalHandler(props, {
              startupRecovery,
              executorUnavailable,
              hasPendingUploads: s.hasPendingAttachmentUploads,
            }),
            submitDisabled: startupRecovery || s.submitDisabled || (p.submitDisabled ?? false),
          }}
        />
      </McpProgressSlot>
    );
  },
);
