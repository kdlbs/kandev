"use client";

import type {
  ChatSubmitPayload,
  ChatSubmitResult,
} from "@/components/task/chat/chat-input-container";
import type { ChatPanelState } from "./use-chat-panel-state";
import type { ChatInputToolbarVariant } from "./chat-input-toolbar";
import { isDynamicRouteRecoveryPending } from "@/lib/dynamic-route-recovery";
import { readAgentDeliveryRecovery } from "@/lib/session-agent-delivery-recovery";
import { hasRemoteRecovery, summaryForSession } from "@/lib/session-recovery-summary";
import { summarizeRecoveryView } from "./remote-continuity-view";
import { useSessionComposerRecovery } from "./session-recovery-context";
import { useComposerPromptSuggestion } from "./use-composer-prompt-suggestion";

// i18n-exempt: stable backend failure code, not user-facing copy.
const DURABLE_DELIVERY_UNCERTAIN = "DURABLE_DELIVERY_UNCERTAIN";

type ComposerPropsArgs = {
  panelState: ChatPanelState;
  composerWorkspaceId: string | null;
  workspaceResolutionFailed: boolean;
  onRetryWorkspaceResolution: () => void;
  isMoving: boolean;
  isRestarting?: boolean;
  implementPlanHandler: ((fresh: boolean) => Promise<void> | Promise<boolean>) | undefined;
  executor: { unavailable: boolean; reason?: string };
  placeholder: string;
  handleSubmit: (payload: ChatSubmitPayload) => ChatSubmitResult;
  handleCancelTurn: () => Promise<void>;
  isSending: boolean;
  launchErrorOwned?: boolean;
  showRequestChangesTooltip: boolean;
  onRequestChangesTooltipDismiss?: () => void;
  onClarificationResolved: () => void;
  hideSessionsDropdown?: boolean;
  toolbarVariant?: ChatInputToolbarVariant;
  hideAgentControls?: boolean;
  hidePlanMode?: boolean;
};

type DeliveryRecoveryPresentation = {
  uncertainDelivery: boolean;
  deliveryRecoveryPhase: "reconnecting" | "uncertain" | undefined;
};

function deliveryRecoveryPresentation(
  phase: NonNullable<ReturnType<typeof readAgentDeliveryRecovery>>["phase"] | undefined,
  legacyUncertainDelivery: boolean,
  hasDeliveryRecoveryBlock: boolean,
): DeliveryRecoveryPresentation {
  if (phase === "reconnecting" || phase === "uncertain") {
    return { uncertainDelivery: true, deliveryRecoveryPhase: phase };
  }
  if (hasDeliveryRecoveryBlock)
    return { uncertainDelivery: true, deliveryRecoveryPhase: "uncertain" };
  if (phase) return { uncertainDelivery: false, deliveryRecoveryPhase: undefined };
  return {
    uncertainDelivery: legacyUncertainDelivery,
    deliveryRecoveryPhase: legacyUncertainDelivery ? "uncertain" : undefined,
  };
}

function deliveryRecoveryBlockPresentation(
  session: ChatPanelState["session"],
  hasRecoveryCard: boolean,
) {
  const blocks = session?.session_recovery_blocks?.filter(
    (block) => block.consumer_reference === "agent_delivery",
  );
  return {
    requiresRecovery: Boolean(blocks?.length),
    hasDeliveryRecoveryBlock:
      blocks?.some(
        (block) =>
          !hasRecoveryCard ||
          block.reason !== "unknown_prompt_outcome" ||
          !block.delivery_submission_id,
      ) ?? false,
  };
}

function hasContextComments(panelState: ChatPanelState): boolean {
  return (
    panelState.planComments.length > 0 ||
    (panelState.previewFeedback?.length ?? 0) > 0 ||
    panelState.pendingPRFeedback.length > 0 ||
    panelState.walkthroughComments.length > 0 ||
    panelState.messageComments.length > 0
  );
}

type ComposerDerivedState = {
  resolvedSessionId: ChatPanelState["resolvedSessionId"];
  taskId: ChatPanelState["taskId"];
  planModeEnabled: boolean;
  needsRecovery: boolean;
  recoveryDraftEditable: boolean;
  recoveryPresentation: DeliveryRecoveryPresentation;
  canQueueWhileStarting: boolean;
  hasPendingContextComments: boolean;
};

function composerIdentityProps(
  args: ComposerPropsArgs,
  panelState: ChatPanelState,
  derived: ComposerDerivedState,
) {
  return {
    sessionId: derived.resolvedSessionId,
    detailActive: panelState.detailActive,
    taskId: derived.taskId,
    workspaceId: args.composerWorkspaceId,
    workspaceResolutionFailed: args.workspaceResolutionFailed,
    onRetryWorkspaceResolution: args.onRetryWorkspaceResolution,
    entityReferencesEnabled: true as const,
    taskTitle: panelState.task?.title,
    taskDescription: panelState.taskDescription ?? "",
    planModeEnabled: derived.planModeEnabled,
    planModeAvailable: panelState.planModeAvailable,
    mcpServers: panelState.mcpServers,
    mcpAttachmentHistory: panelState.mcpAttachmentHistory,
    onPlanModeChange: panelState.handlePlanModeChange,
    isAgentBusy: panelState.isAgentBusy,
    isWorking: panelState.isWorking,
    isStarting: panelState.isStarting,
    canQueueWhileStarting: derived.canQueueWhileStarting,
    isPreparingEnvironment: panelState.isPreparingEnvironment,
  };
}

function composerLifecycleProps(
  args: ComposerPropsArgs,
  panelState: ChatPanelState,
  derived: ComposerDerivedState,
) {
  return {
    onSubmit: args.handleSubmit,
    isMoving: args.isMoving,
    isRestarting: args.isRestarting ?? false,
    isSending: args.isSending,
    launchErrorOwned: args.launchErrorOwned,
    onCancel: args.handleCancelTurn,
    placeholder: args.placeholder,
    pendingClarification: panelState.pendingClarification,
    onClarificationResolved: args.onClarificationResolved,
    showRequestChangesTooltip: args.showRequestChangesTooltip,
    onRequestChangesTooltipDismiss: args.onRequestChangesTooltipDismiss,
    pendingCommentsByFile: panelState.pendingCommentsByFile,
    hasContextComments: derived.hasPendingContextComments,
    submitKey: panelState.chatSubmitKey,
    hasAgentCommands: (panelState.agentCommands?.length ?? 0) > 0,
    isFailed: panelState.isFailed,
    isCompleted: panelState.isCompleted,
    sessionErrorMessage: panelState.session?.error_message,
    ...derived.recoveryPresentation,
    needsRecovery: derived.needsRecovery,
    recoveryDraftEditable: derived.recoveryDraftEditable,
    executorUnavailable: args.executor.unavailable,
    executorUnavailableReason: args.executor.reason,
  };
}

function composerContextProps(args: ComposerPropsArgs, panelState: ChatPanelState) {
  return {
    contextItems: panelState.contextItems,
    planContextEnabled: panelState.planContextEnabled,
    contextFiles: panelState.contextFiles,
    onToggleContextFile: panelState.handleToggleContextFile,
    onAddContextFile: panelState.handleAddContextFile,
    onImplementPlan: args.implementPlanHandler,
    hideSessionsDropdown: args.hideSessionsDropdown,
    toolbarVariant: args.toolbarVariant,
    hideAgentControls: args.hideAgentControls,
    hidePlanMode: args.hidePlanMode,
  };
}

function composerPromptBlocked(
  args: ComposerPropsArgs,
  requiresRecovery: boolean,
  recoveryPresentation: DeliveryRecoveryPresentation,
): boolean {
  return args.isMoving || requiresRecovery || recoveryPresentation.uncertainDelivery;
}

function recoveryComposerPresentation(panelState: ChatPanelState) {
  const session = panelState.session;
  if (!session) return { sendBlocked: false, canEditDraft: false };
  const summary = summaryForSession(session);
  const view = summarizeRecoveryView(session, summary, true);
  const dynamicRoutePending = isDynamicRouteRecoveryPending(session);
  return {
    sendBlocked: view.sendBlocked || dynamicRoutePending,
    canEditDraft: (hasRemoteRecovery(session) && view.canEditDraft) || dynamicRoutePending,
  };
}

function composerNeedsRecovery(
  panelState: ChatPanelState,
  requiresRecovery: boolean,
  recovery: { sendBlocked: boolean },
): boolean {
  const sendBlocked = panelState.session?.recovery_summary?.send_blocked === true;
  return panelState.needsRecovery || requiresRecovery || sendBlocked || recovery.sendBlocked;
}

/**
 * Builds the (large) prop object for `ChatInputContainer` from panel state
 * and derived values. Kept separate so `ChatInputArea`'s render body stays
 * short — behavior is identical to inlining every prop.
 */
export function useComposerProps(args: ComposerPropsArgs) {
  const { panelState } = args;
  const deliveryRecovery = readAgentDeliveryRecovery(panelState.session?.metadata);
  const composerRecovery = useSessionComposerRecovery(panelState.resolvedSessionId);
  const model = composerRecovery?.model;
  const { hasDeliveryRecoveryBlock, requiresRecovery } = deliveryRecoveryBlockPresentation(
    panelState.session,
    Boolean(model && !model.requestLocal),
  );
  const legacyUncertainDelivery = panelState.lastAgentError?.code === DURABLE_DELIVERY_UNCERTAIN;
  const recoveryPresentation = deliveryRecoveryPresentation(
    deliveryRecovery?.phase,
    legacyUncertainDelivery,
    hasDeliveryRecoveryBlock,
  );
  const recovery = recoveryComposerPresentation(panelState);
  const promptSuggestion = useComposerPromptSuggestion(
    panelState,
    composerPromptBlocked(args, requiresRecovery, recoveryPresentation),
  );
  const derived: ComposerDerivedState = {
    resolvedSessionId: panelState.resolvedSessionId,
    taskId: panelState.taskId,
    planModeEnabled: panelState.planModeEnabled,
    needsRecovery: composerNeedsRecovery(panelState, requiresRecovery, recovery),
    recoveryDraftEditable: recovery.canEditDraft,
    recoveryPresentation,
    canQueueWhileStarting: panelState.inputMode === "queue" && panelState.isQueueReady,
    hasPendingContextComments: hasContextComments(panelState),
  };
  return {
    ...promptSuggestion,
    ...composerIdentityProps(args, panelState, derived),
    ...composerLifecycleProps(args, panelState, derived),
    ...composerContextProps(args, panelState),
  };
}
