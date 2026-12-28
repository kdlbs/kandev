import React, { useCallback, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useToast } from "@/components/toast-provider";
import { getWebSocketClient } from "@/lib/ws/connection";
import { moveTask } from "@/lib/api/domains/kanban-api";
import { getTaskMoveErrorDetail } from "@/components/task/task-move-error-message";
import { resolveLatestTaskProjection } from "@/components/task/task-page-content-helpers";
import { useContextFilesStore } from "@/lib/state/context-files-store";
import { useLayoutStore } from "@/lib/state/layout-store";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { generateUUID } from "@/lib/utils";
import { useOrderedWorkflowSteps } from "./use-workflow-steps-by-id";
import { useImplementFresh } from "./use-implement-fresh";
import { markPlanImplementationStarted } from "@/lib/api/domains/plan-api";
import type {
  ChatInputContainerHandle,
  MessageAttachment,
} from "@/components/task/chat/chat-input-container";
import type { WorkflowMoveEntryOptions } from "@/lib/api/domains/kanban-api";

const PLAN_CONTEXT_PATH = "plan:context";

const AUTO_TRANSITION_ACTIONS = ["move_to_next", "move_to_previous", "move_to_step"];

type Step = ReturnType<typeof useOrderedWorkflowSteps>[number];

function hasEntryAction(step: Step | null, type: string) {
  return step?.events?.on_enter?.some((action) => action.type === type) ?? false;
}

function autoTransitions(step: Step | null) {
  return (
    step?.events?.on_turn_complete?.some(
      (action) =>
        AUTO_TRANSITION_ACTIONS.includes(action.type) &&
        (step.auto_advance_requires_signal !== true || action.type !== "move_to_next"),
    ) ?? false
  );
}

export function useNextWorkflowStep(taskId: string | null) {
  const { toast } = useToast();
  const { t } = useTranslation("task");
  const taskProjection = useAppStore(
    (s) =>
      (taskId ? s.taskOverview.byId[taskId] : null) ??
      resolveLatestTaskProjection(taskId, s.kanban.tasks, s.kanbanMulti.snapshots),
  );
  const workflowId = taskProjection?.workflowId ?? null;
  const taskStepId = taskProjection?.workflowStepId ?? null;
  const sortedSteps = useOrderedWorkflowSteps(workflowId);

  // Track agent switching: isMoving stays true from "proceed" click until the
  // new session is adopted (activeSessionId changes from the original).
  const [moveFromSessionId, setMoveFromSessionId] = useState<string | null>(null);
  const activeSessionId = useAppStore((s) => s.tasks.activeSessionId);
  const isMoving = moveFromSessionId != null && activeSessionId === moveFromSessionId;

  const { currentStep, nextStep } = useMemo(() => {
    const currentIndex = sortedSteps.findIndex((s) => s.id === taskStepId);
    const current = currentIndex >= 0 ? sortedSteps[currentIndex] : null;
    const next =
      currentIndex >= 0 && currentIndex < sortedSteps.length - 1
        ? sortedSteps[currentIndex + 1]
        : null;
    return { currentStep: current, nextStep: next };
  }, [sortedSteps, taskStepId]);

  const currentStepAutoTransitions = autoTransitions(currentStep);
  const nextStepIsWorkStep =
    hasEntryAction(nextStep, "auto_start_agent") && !hasEntryAction(nextStep, "enable_plan_mode");

  const proceed = useCallback(
    async (entryOptions?: WorkflowMoveEntryOptions, stepAgentProfileId?: string) => {
      if (!taskId || !workflowId || !nextStep) return false;
      const capturedSessionId = activeSessionId;
      setMoveFromSessionId(capturedSessionId);
      try {
        await moveTask(taskId, {
          workflow_id: workflowId,
          workflow_step_id: nextStep.id,
          position: 0,
          entry_options: entryOptions,
          ...(stepAgentProfileId !== undefined
            ? { step_agent_profile_id: stepAgentProfileId }
            : {}),
        });
        // Safety: if the next step reuses the same session (no agent-profile
        // override), activeSessionId never changes and isMoving would be stuck.
        // Clear after 10 s if no session handoff occurred.
        setTimeout(() => {
          setMoveFromSessionId((prev) => (prev === capturedSessionId ? null : prev));
        }, 10_000);
        return true;
      } catch (err) {
        console.error("Failed to proceed to next step:", err);
        // The backend refuses some transitions (an active session, a WIP limit)
        // and says why in the response. Reporting only the headline left the user
        // on a phone with no way to see the reason short of devtools.
        const title = t("task:failedToProceedToNextStep");
        const detail = getTaskMoveErrorDetail(err, title, t);
        toast({
          title,
          ...(detail !== null && { description: detail }),
          variant: "error",
        });
        setMoveFromSessionId(null);
        throw err;
      }
    },
    [taskId, workflowId, nextStep, activeSessionId, t, toast],
  );

  const proceedStepName = nextStep && !currentStepAutoTransitions ? nextStep.title : null;

  const proceedPreviewTarget =
    taskId && workflowId && nextStep
      ? { taskId, workflowId, workflowStepId: nextStep.id }
      : undefined;
  const placementResolved = Boolean(
    taskProjection && (currentStep || (!workflowId && !taskStepId)),
  );
  const planningStep = hasEntryAction(currentStep, "enable_plan_mode");
  return {
    proceedStepName,
    proceedPreviewTarget,
    nextStepIsWorkStep,
    proceed,
    isMoving,
    placementResolved,
    planningStep,
    workflowId,
    taskStepId,
  };
}

// i18n-exempt: system block sent verbatim to the agent.
const IMPLEMENT_PLAN_SYSTEM_BLOCK = `<kandev-system>
IMPLEMENT PLAN: The user has approved the plan and wants you to implement it now.
Read the current plan using the get_task_plan_kandev MCP tool.
Implement all changes described in the plan step by step.
After completing the implementation, provide a summary of what was done.
</kandev-system>`;

export function buildImplementPlanContent(userText: string): string {
  // i18n-exempt: becomes the message content sent to the agent and stored in the transcript.
  const visibleText = userText.trim() || "Implement the plan";
  return `${visibleText}\n\n${IMPLEMENT_PLAN_SYSTEM_BLOCK}`;
}

/** Reads context files for the session, dropping the special plan:context and prompt: paths
 *  that are only meaningful in-session and not as standalone file references. */
export function readContextFilesMeta(sessionId: string): Array<{ path: string; name: string }> {
  const files = useContextFilesStore.getState().filesBySessionId[sessionId] ?? [];
  return files
    .filter((f) => !f.path.startsWith("prompt:") && f.path !== PLAN_CONTEXT_PATH)
    .map((f) => ({ path: f.path, name: f.name }));
}

export function collectImplementPlanInput(
  chatInput: ChatInputContainerHandle | null | undefined,
  sessionId: string | null,
): {
  userText: string;
  attachments: MessageAttachment[];
  contextFilesMeta: Array<{ path: string; name: string }>;
} {
  if (!chatInput || !sessionId) {
    return { userText: "", attachments: [], contextFilesMeta: [] };
  }
  return {
    userText: chatInput.getValue(),
    attachments: chatInput.getAttachments(),
    contextFilesMeta: readContextFilesMeta(sessionId),
  };
}

export function planAttachmentsAreReady(attachments: MessageAttachment[]): boolean {
  return attachments.every((attachment) => Boolean(attachment.attachment_id));
}

export async function markPlanImplementationStartedBestEffort(
  taskId: string,
  sessionId: string,
  setTaskPlan: (
    taskId: string,
    plan: Awaited<ReturnType<typeof markPlanImplementationStarted>>,
  ) => void,
) {
  try {
    const markedPlan = await markPlanImplementationStarted(taskId, sessionId);
    setTaskPlan(taskId, markedPlan);
  } catch (err) {
    console.error("Failed to mark plan implementation started:", err);
  }
}

function useImplementPlan(
  resolvedSessionId: string | null,
  taskId: string | null,
  handlePlanModeChange: ((enabled: boolean) => void) | undefined,
  clearPlanModeAfterSend: boolean,
  chatInputRef?: React.RefObject<ChatInputContainerHandle | null>,
) {
  const setTaskPlan = useAppStore((s) => s.setTaskPlan);
  const { toast } = useToast();
  const { t } = useTranslation("task");
  return useCallback(async (): Promise<boolean> => {
    if (!resolvedSessionId || !taskId) return false;

    const client = getWebSocketClient();
    if (!client) return false;

    const chatInput = chatInputRef?.current;
    const clearAcceptedPayload = chatInput?.clearAcceptedPayload;
    const { userText, attachments, contextFilesMeta } = collectImplementPlanInput(
      chatInput,
      resolvedSessionId,
    );
    if (!planAttachmentsAreReady(attachments)) return false;

    const content = buildImplementPlanContent(userText);

    try {
      await client.request(
        "message.add",
        {
          task_id: taskId,
          session_id: resolvedSessionId,
          client_message_id: generateUUID(),
          content,
          plan_mode: false,
          ...(attachments.length > 0 && { attachments }),
          ...(contextFilesMeta.length > 0 && { context_files: contextFilesMeta }),
        },
        attachments.length > 0 ? 30000 : 10000,
      );
      await markPlanImplementationStartedBestEffort(taskId, resolvedSessionId, setTaskPlan);
      // Exit plan mode + clear composer only on success so a failed send
      // leaves the layout and input intact for retry.
      if (clearPlanModeAfterSend) {
        handlePlanModeChange?.(false);
      }
      clearAcceptedPayload?.({ message: userText, attachments });
      // Authoritatively clear plan_mode in session metadata so a refresh
      // mid-implementation cannot re-hydrate plan mode from the server.
      // Run as a separate request with its own catch so a set_plan_mode
      // failure doesn't masquerade as a message send failure.
      if (clearPlanModeAfterSend) {
        client
          .request("session.set_plan_mode", { session_id: resolvedSessionId, enabled: false }, 5000)
          .catch((err: unknown) =>
            console.error("Failed to clear plan mode after implement:", err),
          );
      }
      return true;
    } catch (err) {
      console.error("Failed to start implementation:", err);
      toast({ description: t("task:failedToStartImplementingPlan"), variant: "error" });
      return false;
    }
  }, [
    resolvedSessionId,
    taskId,
    chatInputRef,
    setTaskPlan,
    clearPlanModeAfterSend,
    handlePlanModeChange,
    toast,
    t,
  ]);
}

/** Directly disable plan mode state + layout, bypassing the MCP availability guard. */
function useDirectDisablePlanMode(resolvedSessionId: string | null) {
  const setPlanMode = useAppStore((s) => s.setPlanMode);
  const setActiveDocument = useAppStore((s) => s.setActiveDocument);
  const closeDocument = useLayoutStore((s) => s.closeDocument);
  const removeContextFile = useContextFilesStore((s) => s.removeFile);
  const applyBuiltInPreset = useDockviewStore((s) => s.applyBuiltInPreset);

  return useCallback(() => {
    if (!resolvedSessionId) return;
    applyBuiltInPreset("default");
    closeDocument(resolvedSessionId);
    setActiveDocument(resolvedSessionId, null);
    setPlanMode(resolvedSessionId, false);
    removeContextFile(resolvedSessionId, PLAN_CONTEXT_PATH);
  }, [
    resolvedSessionId,
    applyBuiltInPreset,
    closeDocument,
    setActiveDocument,
    setPlanMode,
    removeContextFile,
  ]);
}

type PlanActionOptions = {
  resolvedSessionId: string | null;
  taskId: string | null;
  planModeEnabled: boolean;
  handlePlanModeChange?: (enabled: boolean) => void;
  chatInputRef?: React.RefObject<ChatInputContainerHandle | null>;
  fromPanel?: boolean;
};

export function usePlanActions(opts: PlanActionOptions) {
  const { taskId, resolvedSessionId, planModeEnabled, fromPanel } = opts;
  const { toast } = useToast();
  const { t } = useTranslation("task");
  const setTaskPlan = useAppStore((s) => s.setTaskPlan);
  const implementPlan = useImplementPlanRunner({ ...opts, clearPlanModeAfterSend: !fromPanel });
  const {
    proceedStepName,
    proceedPreviewTarget,
    nextStepIsWorkStep,
    proceed: rawProceed,
    isMoving,
    placementResolved,
    planningStep,
    workflowId,
    taskStepId,
  } = useNextWorkflowStep(taskId);
  const disablePlanMode = useDirectDisablePlanMode(resolvedSessionId);
  // Disable plan mode only after a successful move. A failed workflow move
  // should leave the plan layout and context intact for retry.
  const proceed = useCallback(
    async (entryOptions?: WorkflowMoveEntryOptions, stepAgentProfileId?: string) => {
      const moved = await rawProceed(entryOptions, stepAgentProfileId);
      if (moved && planModeEnabled) {
        disablePlanMode();
      }
      return moved;
    },
    [planModeEnabled, disablePlanMode, rawProceed],
  );

  // The move already reported its own failure; the plan stays open for a retry.
  const proceedOrStay = () => proceed().catch(() => false);
  const shouldMove = (planModeEnabled || planningStep) && nextStepIsWorkStep;
  const implementationTarget = shouldMove ? proceedPreviewTarget?.workflowStepId : null;

  async function implement(fresh: boolean) {
    if (!taskId || !resolvedSessionId) return false;
    const attachments = opts.chatInputRef?.current?.getAttachments() ?? [];
    if (!planAttachmentsAreReady(attachments)) return false;
    if (fresh) return !fromPanel && shouldMove ? proceedOrStay() : implementPlan(true);
    if (!placementResolved) {
      toast({ description: t("task:workflowAgentsLoadError"), variant: "error" });
      return false;
    }
    if (!shouldMove) return implementPlan(false);
    const moved = await proceedOrStay();
    if (moved) {
      await markPlanImplementationStartedBestEffort(taskId, resolvedSessionId, setTaskPlan);
    }
    return moved;
  }

  return {
    implementPlanHandler: fromPanel || planModeEnabled ? implement : undefined,
    proceedStepName,
    proceedPreviewTarget,
    proceed,
    isMoving,
    workflowId,
    taskStepId,
    implementationTarget,
    placementResolved,
  };
}

export function useImplementPlanRunner(opts: {
  resolvedSessionId: string | null;
  taskId: string | null;
  handlePlanModeChange?: (enabled: boolean) => void;
  clearPlanModeAfterSend?: boolean;
  chatInputRef?: React.RefObject<ChatInputContainerHandle | null>;
}) {
  const handleImplementPlan = useImplementPlan(
    opts.resolvedSessionId,
    opts.taskId,
    opts.handlePlanModeChange,
    opts.clearPlanModeAfterSend ?? true,
    opts.chatInputRef,
  );
  const handleImplementFresh = useImplementFresh(
    opts.resolvedSessionId,
    opts.taskId,
    opts.chatInputRef,
  );
  return useCallback(
    (fresh: boolean) => (fresh ? handleImplementFresh() : handleImplementPlan()),
    [handleImplementFresh, handleImplementPlan],
  );
}
