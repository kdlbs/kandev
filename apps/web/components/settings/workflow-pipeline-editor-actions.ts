import type { DragEndEvent } from "@dnd-kit/core";
import { arrayMove } from "@dnd-kit/sortable";
import type { WorkflowStep } from "@/lib/types/http";

type RestoreWorkflowSourceStepParams = {
  steps: WorkflowStep[];
  savedSteps: WorkflowStep[];
  savedStepsById: ReadonlyMap<string, WorkflowStep>;
  sourceStepId: string;
  onReorderSteps: (steps: WorkflowStep[]) => void;
};

export function restoreWorkflowSourceStep({
  steps,
  savedSteps,
  savedStepsById,
  sourceStepId,
  onReorderSteps,
}: RestoreWorkflowSourceStepParams) {
  const savedSource = savedStepsById.get(sourceStepId);
  if (!savedSource || !steps.some((step) => step.id === sourceStepId)) return;

  const restored = steps.map((step) =>
    step.id === sourceStepId
      ? {
          ...step,
          agent_profile_id: savedSource.agent_profile_id,
          session_target: savedSource.session_target ?? null,
        }
      : step,
  );
  const currentIndex = restored.findIndex((step) => step.id === sourceStepId);
  const savedSourceIndex = [...savedSteps]
    .sort((left, right) => left.position - right.position)
    .findIndex((step) => step.id === sourceStepId);
  if (currentIndex === -1 || savedSourceIndex === -1) return;
  const [source] = restored.splice(currentIndex, 1);
  restored.splice(Math.min(savedSourceIndex, restored.length), 0, source);
  onReorderSteps(restored.map((step, position) => ({ ...step, position })));
}

export function removeWorkflowStep(
  stepId: string,
  selectedStepId: string | null,
  onRemoveStep: (stepId: string) => void,
  setSelectedStepId: (stepId: string | null) => void,
) {
  onRemoveStep(stepId);
  if (selectedStepId === stepId) setSelectedStepId(null);
}

export function reorderWorkflowSteps(
  event: DragEndEvent,
  steps: WorkflowStep[],
  readOnly: boolean,
  onReorderSteps: (steps: WorkflowStep[]) => void,
) {
  if (readOnly) return;
  const { active, over } = event;
  if (!over || active.id === over.id) return;
  const oldIndex = steps.findIndex((step) => step.id === active.id);
  const newIndex = steps.findIndex((step) => step.id === over.id);
  if (oldIndex === -1 || newIndex === -1) return;
  onReorderSteps(
    arrayMove(steps, oldIndex, newIndex).map((step, index) => ({ ...step, position: index })),
  );
}
