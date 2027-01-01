"use client";

import { useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  DndContext,
  closestCenter,
  type DragEndEvent,
  PointerSensor,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import {
  SortableContext,
  horizontalListSortingStrategy,
  verticalListSortingStrategy,
  arrayMove,
} from "@dnd-kit/sortable";
import { ScrollArea, ScrollBar } from "@kandev/ui/scroll-area";
import type { WorkflowStep } from "@/lib/types/http";
import type { WorkflowReplayCycleDiagnostic } from "@/lib/workflows/replay-cycle-analysis";
import { StepConfigPanel } from "./workflow-pipeline-editor-panels";
import { WorkflowCycleDiagnostic } from "./workflow-cycle-diagnostic";
import { WorkflowStepCards } from "./workflow-step-cards";

type WorkflowPipelineEditorProps = {
  steps: WorkflowStep[];
  savedSteps?: WorkflowStep[];
  diagnostics?: WorkflowReplayCycleDiagnostic[];
  /** The agent profile that the workflow gives to steps without their own. */
  defaultAgentProfileId?: string;
  onUpdateStep: (stepId: string, updates: Partial<WorkflowStep>) => void;
  onAddStep: () => void;
  onRemoveStep: (stepId: string) => void;
  onReorderSteps: (steps: WorkflowStep[]) => void;
  readOnly?: boolean;
  onSessionConfigResolutionPendingChange?: (pending: boolean) => void;
};

function affectedStepIds(diagnostics: WorkflowReplayCycleDiagnostic[]): Set<string> {
  return new Set(diagnostics.flatMap((diagnostic) => diagnostic.affectedStepIds));
}

function WorkflowCycleAlerts({ diagnostics }: { diagnostics: WorkflowReplayCycleDiagnostic[] }) {
  if (diagnostics.length === 0) return null;
  return (
    <div className="grid min-w-0 gap-3">
      {diagnostics.map((diagnostic) => (
        <WorkflowCycleDiagnostic key={diagnostic.identity} diagnostic={diagnostic} />
      ))}
    </div>
  );
}

const EMPTY_DIAGNOSTICS: WorkflowReplayCycleDiagnostic[] = [];

type RestoreWorkflowSourceStepParams = {
  steps: WorkflowStep[];
  savedSteps: WorkflowStep[];
  savedStepsById: ReadonlyMap<string, WorkflowStep>;
  sourceStepId: string;
  onReorderSteps: (steps: WorkflowStep[]) => void;
};

function restoreWorkflowSourceStep({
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
  const positioned = restored.map((step, position) => ({ ...step, position }));
  onReorderSteps(positioned);
}

function removeWorkflowStep(
  stepId: string,
  selectedStepId: string | null,
  onRemoveStep: (stepId: string) => void,
  setSelectedStepId: (stepId: string | null) => void,
) {
  onRemoveStep(stepId);
  if (selectedStepId === stepId) setSelectedStepId(null);
}

function reorderWorkflowSteps(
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

function SortableSteps({
  steps,
  stacked,
  onDragEnd,
  children,
}: {
  steps: WorkflowStep[];
  stacked: boolean;
  onDragEnd: (event: DragEndEvent) => void;
  children: ReactNode;
}) {
  const stepIds = useMemo(() => steps.map((step) => step.id), [steps]);
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 8 } }));
  const isMounted = useSyncExternalStore(
    () => () => {},
    () => true,
    () => false,
  );
  const sortable = isMounted ? (
    <DndContext collisionDetection={closestCenter} onDragEnd={onDragEnd} sensors={sensors}>
      <SortableContext
        items={stepIds}
        strategy={stacked ? verticalListSortingStrategy : horizontalListSortingStrategy}
      >
        {children}
      </SortableContext>
    </DndContext>
  ) : (
    children
  );
  if (stacked) return sortable;
  return (
    <ScrollArea className="w-full max-w-full pb-1">
      {sortable}
      <ScrollBar orientation="horizontal" forceMount className="mt-1" />
    </ScrollArea>
  );
}

// --- Main Pipeline Editor ---

export function WorkflowPipelineEditor({
  steps,
  savedSteps = [],
  diagnostics = EMPTY_DIAGNOSTICS,
  defaultAgentProfileId,
  onUpdateStep,
  onAddStep,
  onRemoveStep,
  onReorderSteps,
  readOnly = false,
  onSessionConfigResolutionPendingChange,
}: WorkflowPipelineEditorProps) {
  const [selectedStepId, setSelectedStepId] = useState<string | null>(null);
  const [prevStepCount, setPrevStepCount] = useState(steps.length);
  if (steps.length !== prevStepCount) {
    if (steps.length > prevStepCount && steps.length > 0)
      setSelectedStepId(steps[steps.length - 1].id);
    setPrevStepCount(steps.length);
  }

  const { isMobile } = useResponsiveBreakpoint();
  const panelRef = useRef<HTMLDivElement>(null);
  // The phone cards are stacked, so the panel can open below the visible area.
  useEffect(() => {
    if (isMobile && selectedStepId) panelRef.current?.scrollIntoView?.({ block: "start" });
  }, [isMobile, selectedStepId]);

  const savedStepsById = useMemo(
    () => new Map(savedSteps.map((step) => [step.id, step])),
    [savedSteps],
  );
  const affectedIds = useMemo(() => affectedStepIds(diagnostics), [diagnostics]);
  const handleSelectStep = (stepId: string) =>
    setSelectedStepId((prev) => (prev === stepId ? null : stepId));
  const handleRemoveStep = (stepId: string) =>
    removeWorkflowStep(stepId, selectedStepId, onRemoveStep, setSelectedStepId);

  const handleRestoreSourceStep = (sourceStepId: string) =>
    restoreWorkflowSourceStep({
      steps,
      savedSteps,
      savedStepsById,
      sourceStepId,
      onReorderSteps,
    });

  const selectedStep = steps.find((s) => s.id === selectedStepId);
  return (
    <div className="space-y-3">
      <WorkflowCycleAlerts diagnostics={diagnostics} />
      <SortableSteps
        steps={steps}
        stacked={isMobile}
        onDragEnd={(event) => reorderWorkflowSteps(event, steps, readOnly, onReorderSteps)}
      >
        <WorkflowStepCards
          steps={steps}
          savedStepsById={savedStepsById}
          affectedStepIds={affectedIds}
          selectedStepId={selectedStepId}
          onSelectStep={handleSelectStep}
          onRemoveStep={handleRemoveStep}
          onAddStep={onAddStep}
          readOnly={readOnly}
          stacked={isMobile}
        />
      </SortableSteps>
      {selectedStep && (
        <div ref={panelRef} className="scroll-mt-16">
          <StepConfigPanel
            key={selectedStep.id}
            defaultAgentProfileId={defaultAgentProfileId}
            step={selectedStep}
            savedStep={savedStepsById.get(selectedStep.id)}
            steps={steps}
            onUpdate={(updates) => onUpdateStep(selectedStep.id, updates)}
            onRestoreSourceStep={handleRestoreSourceStep}
            onRemove={() => handleRemoveStep(selectedStep.id)}
            readOnly={readOnly}
            onSessionConfigResolutionPendingChange={onSessionConfigResolutionPendingChange}
          />
        </div>
      )}
    </div>
  );
}
