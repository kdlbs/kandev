"use client";

import { useWorkflowStepMetadata } from "./use-workflow-step-metadata";
import { isBootHydratedSnapshot } from "./workflow-snapshot-readiness";
import { useMemo } from "react";
import { useAppStore } from "@/components/state-provider";
import type { KanbanState } from "@/lib/state/slices";
import { sortWorkflowStepsByPosition } from "@/lib/kanban/workflow-step-order";
import type { WorkflowStepperStep } from "@/components/task/workflow-step-disclosure";

type StoreStep = KanbanState["steps"][number];

function mapStep(step: StoreStep): WorkflowStepperStep {
  return {
    id: step.id,
    name: step.title,
    color: step.color,
    position: step.position,
    events: step.events,
    allow_manual_move: step.allow_manual_move,
    prompt: step.prompt,
    is_start_step: step.is_start_step,
    agent_profile_id: step.agent_profile_id,
    complete_task_on_enter: step.complete_task_on_enter,
    completion_conditions: step.completion_conditions ?? null,
  };
}

/** Resolves loaded board steps or narrow metadata for a task's own workflow. */
export function useOrderedWorkflowSteps(workflowId: string | null | undefined) {
  const cachedSteps = useAppStore((state) => {
    if (!workflowId) return undefined;
    if (workflowId === state.kanban.workflowId && state.kanban.steps.length) {
      return state.kanban.steps;
    }
    const snapshot = state.kanbanMulti.snapshots[workflowId];
    // Individual step events can populate a placeholder with an incomplete list.
    if (snapshot?.workflowId !== workflowId || !isBootHydratedSnapshot(snapshot)) return undefined;
    return snapshot.steps;
  });
  const metadata = useWorkflowStepMetadata(cachedSteps?.length ? null : (workflowId ?? null));
  const steps = cachedSteps?.length ? cachedSteps : metadata;
  return useMemo(() => sortWorkflowStepsByPosition(steps), [steps]);
}

export function useWorkflowStepsById(workflowId: string | null | undefined): WorkflowStepperStep[] {
  const steps = useOrderedWorkflowSteps(workflowId);
  return useMemo(() => steps.map(mapStep), [steps]);
}
