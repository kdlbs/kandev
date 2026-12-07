"use client";

import { useMemo, useSyncExternalStore, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { DndContext, closestCenter, PointerSensor, useSensor, useSensors } from "@dnd-kit/core";
import {
  SortableContext,
  horizontalListSortingStrategy,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { IconPlus } from "@tabler/icons-react";
import { ScrollArea, ScrollBar } from "@kandev/ui/scroll-area";
import type { WorkflowStep } from "@/lib/types/http";
import type { WorkflowReplayCycleDiagnostic } from "@/lib/workflows/replay-cycle-analysis";
import { cn } from "@/lib/utils";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { StepConfigPanel } from "./workflow-step-config-panel";
import { WorkflowStepMobileEditor } from "./workflow-step-mobile-editor";
import { useWorkflowPipelineSelection } from "./workflow-pipeline-editor-selection";
import {
  reorderWorkflowSteps,
  restoreWorkflowSourceStep,
} from "./workflow-pipeline-editor-actions";
import { WorkflowPipelineNode } from "./workflow-pipeline-editor-node";
import { isWorkflowStepDirty } from "./workflow-dirty-state";
import { WorkflowCycleDiagnostic } from "./workflow-cycle-diagnostic";
import { getWorkflowSessionTargetIssue } from "./workflow-session-target-validation";

type WorkflowPipelineEditorProps = {
  steps: WorkflowStep[];
  savedSteps?: WorkflowStep[];
  diagnostics?: WorkflowReplayCycleDiagnostic[];
  onUpdateStep: (stepId: string, updates: Partial<WorkflowStep>) => void;
  onAddStep: () => void;
  onRemoveStep: (stepId: string) => void;
  onReorderSteps: (steps: WorkflowStep[]) => void;
  readOnly?: boolean;
  onSessionConfigResolutionPendingChange?: (pending: boolean) => void;
};

// --- Connector ---

function PipelineConnector({ vertical = false }: { vertical?: boolean }) {
  if (vertical) {
    return (
      <div
        className="flex h-6 items-stretch justify-center"
        data-testid="workflow-step-transition-connector"
        data-flow-kind="ordered-sequence"
        aria-hidden="true"
      >
        <span className="w-px bg-border" />
      </div>
    );
  }
  return (
    <div
      className="flex w-4 shrink-0 items-center"
      data-testid="workflow-step-transition-connector"
      data-flow-kind="ordered-sequence"
      aria-hidden="true"
    >
      <span className="h-px w-full bg-border" />
    </div>
  );
}

// --- Pipeline Area ---

type PipelineAreaProps = {
  steps: WorkflowStep[];
  savedStepsById: ReadonlyMap<string, WorkflowStep>;
  affectedStepIds: Set<string>;
  selectedStepId: string | null;
  onSelectStep: (stepId: string) => void;
  onRemoveStep: (stepId: string) => void;
  onAddStep: () => void;
  readOnly: boolean;
  vertical: boolean;
  setSelectionButtonRef: (stepId: string, node: HTMLButtonElement | null) => void;
  addStepButtonRef: (node: HTMLButtonElement | null) => void;
};

function PipelineArea({
  steps,
  savedStepsById,
  affectedStepIds,
  selectedStepId,
  onSelectStep,
  onRemoveStep,
  onAddStep,
  readOnly,
  vertical,
  setSelectionButtonRef,
  addStepButtonRef,
}: PipelineAreaProps) {
  const { t } = useTranslation();
  return (
    <div className={cn("min-w-full px-4 py-3", vertical ? "w-full" : "w-max max-w-none")}>
      <div
        className={cn(
          "min-w-0",
          vertical ? "grid gap-0" : "flex w-max min-w-full items-center gap-0",
        )}
        role="list"
        data-testid="workflow-step-list"
      >
        {steps.map((step, index) => (
          <div
            key={step.id}
            className={cn("min-w-0", !vertical && "flex shrink-0 items-center")}
            role="listitem"
          >
            {index > 0 && <PipelineConnector vertical={vertical} />}
            <WorkflowPipelineNode
              step={step}
              isDirty={isWorkflowStepDirty(step, savedStepsById.get(step.id))}
              isReplayCycleAffected={affectedStepIds.has(step.id)}
              isInvalidSessionTarget={getWorkflowSessionTargetIssue(step, steps) !== undefined}
              isSelected={selectedStepId === step.id}
              vertical={vertical}
              hasIncoming={index > 0}
              hasOutgoing={index < steps.length - 1}
              setSelectionButtonRef={(node) => setSelectionButtonRef(step.id, node)}
              onSelect={() => onSelectStep(step.id)}
              onRemove={() => onRemoveStep(step.id)}
              readOnly={readOnly}
            />
          </div>
        ))}
      </div>
      <div className={cn("mt-2 flex", vertical ? "justify-stretch" : "justify-end")}>
        <button
          ref={addStepButtonRef}
          type="button"
          onClick={readOnly ? undefined : onAddStep}
          disabled={readOnly}
          aria-label={t("workflows:addStep")}
          data-testid="add-step-button"
          className={cn(
            controlSizingClassName(vertical ? "standard" : "icon"),
            "flex shrink-0 cursor-pointer items-center justify-center rounded-lg border border-dashed border-border text-muted-foreground transition-colors hover:border-primary/50 hover:text-foreground disabled:cursor-not-allowed disabled:opacity-50",
            vertical && "w-full justify-start gap-2 px-3",
          )}
        >
          <IconPlus className="h-4 w-4" />
          {vertical && t("workflows:addStep")}
        </button>
      </div>
    </div>
  );
}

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

type WorkflowPipelineOverviewProps = {
  steps: WorkflowStep[];
  savedStepsById: ReadonlyMap<string, WorkflowStep>;
  affectedIds: Set<string>;
  selection: ReturnType<typeof useWorkflowPipelineSelection>;
  onAddStep: () => void;
  onRemoveStep: (stepId: string) => void;
  onReorderSteps: (steps: WorkflowStep[]) => void;
  readOnly: boolean;
  isNarrow: boolean;
};

function WorkflowPipelineOverview({
  steps,
  savedStepsById,
  affectedIds,
  selection,
  onAddStep,
  onRemoveStep,
  onReorderSteps,
  readOnly,
  isNarrow,
}: WorkflowPipelineOverviewProps) {
  const isMounted = useSyncExternalStore(
    () => () => {},
    () => true,
    () => false,
  );
  const stepItems = useMemo(() => steps.map((step) => step.id), [steps]);
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 8 } }));
  const handleDragEnd = (event: Parameters<typeof reorderWorkflowSteps>[0]) => {
    reorderWorkflowSteps(event, steps, readOnly, onReorderSteps);
  };
  const pipelineArea = (
    <PipelineArea
      steps={steps}
      savedStepsById={savedStepsById}
      affectedStepIds={affectedIds}
      selectedStepId={selection.selectedStepId}
      onSelectStep={selection.selectStep}
      onRemoveStep={(stepId) => selection.removeStep(stepId, onRemoveStep)}
      onAddStep={onAddStep}
      readOnly={readOnly}
      vertical={isNarrow}
      setSelectionButtonRef={selection.setSelectionButtonRef}
      addStepButtonRef={(node) => {
        selection.addStepButton.current = node;
      }}
    />
  );
  const sortedPipeline = isMounted ? (
    <DndContext collisionDetection={closestCenter} onDragEnd={handleDragEnd} sensors={sensors}>
      <SortableContext
        items={stepItems}
        strategy={isNarrow ? verticalListSortingStrategy : horizontalListSortingStrategy}
      >
        {pipelineArea}
      </SortableContext>
    </DndContext>
  ) : (
    pipelineArea
  );

  return (
    <div
      className="min-w-0 rounded-xl border border-border/70 bg-background/70"
      data-testid="workflow-step-overview"
      style={{
        backgroundImage:
          "radial-gradient(circle, color-mix(in oklab, var(--muted-foreground) 18%, transparent) 0.8px, transparent 0.8px)",
        backgroundSize: "16px 16px",
      }}
    >
      {isNarrow ? (
        sortedPipeline
      ) : (
        <ScrollArea className="w-full max-w-full pb-1">
          {sortedPipeline}
          <ScrollBar orientation="horizontal" forceMount className="mt-1" />
        </ScrollArea>
      )}
    </div>
  );
}

type WorkflowPipelineEditorLayoutProps = {
  diagnostics: WorkflowReplayCycleDiagnostic[];
  isNarrow: boolean;
  overview: ReactNode;
  configPanel: ReactNode;
  selectedStep: WorkflowStep | undefined;
  selection: ReturnType<typeof useWorkflowPipelineSelection>;
};

function WorkflowPipelineEditorLayout({
  diagnostics,
  isNarrow,
  overview,
  configPanel,
  selectedStep,
  selection,
}: WorkflowPipelineEditorLayoutProps) {
  return (
    <div className="space-y-3" data-testid="workflow-pipeline-editor">
      <WorkflowCycleAlerts diagnostics={diagnostics} />
      {isNarrow ? (
        <div className="min-w-0" data-testid="workflow-step-editor-narrow-layout">
          {overview}
        </div>
      ) : (
        <div
          className="grid min-w-0 items-start gap-3 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]"
          data-testid="workflow-step-editor-wide-layout"
        >
          {overview}
          {configPanel && (
            <div className="min-w-0" data-testid="workflow-step-inspector">
              {configPanel}
            </div>
          )}
        </div>
      )}
      {isNarrow && selectedStep && (
        <WorkflowStepMobileEditor
          stepName={selectedStep.name}
          open={selection.mobileEditorOpen}
          onOpenChange={selection.setMobileEditorOpen}
          onReturnFocus={selection.focusSelectedStep}
        >
          <div className="-mx-3" data-testid="workflow-step-inspector">
            {configPanel}
          </div>
        </WorkflowStepMobileEditor>
      )}
    </div>
  );
}

// --- Main Pipeline Editor ---

export function WorkflowPipelineEditor({
  steps,
  savedSteps = [],
  diagnostics = EMPTY_DIAGNOSTICS,
  onUpdateStep,
  onAddStep,
  onRemoveStep,
  onReorderSteps,
  readOnly = false,
  onSessionConfigResolutionPendingChange,
}: WorkflowPipelineEditorProps) {
  const { isMobile, isTablet, isCompactDesktop } = useResponsiveBreakpoint();
  const isNarrow = isMobile || isTablet || isCompactDesktop;
  const selection = useWorkflowPipelineSelection(steps, isNarrow);
  const savedStepsById = useMemo(
    () => new Map(savedSteps.map((step) => [step.id, step])),
    [savedSteps],
  );
  const affectedIds = useMemo(() => affectedStepIds(diagnostics), [diagnostics]);
  const selectedStep = steps.find((step) => step.id === selection.selectedStepId);
  const overview = (
    <WorkflowPipelineOverview
      steps={steps}
      savedStepsById={savedStepsById}
      affectedIds={affectedIds}
      selection={selection}
      onAddStep={onAddStep}
      onRemoveStep={onRemoveStep}
      onReorderSteps={onReorderSteps}
      readOnly={readOnly}
      isNarrow={isNarrow}
    />
  );
  const configPanel = selectedStep ? (
    <StepConfigPanel
      key={selectedStep.id}
      step={selectedStep}
      savedStep={savedStepsById.get(selectedStep.id)}
      steps={steps}
      onUpdate={(updates) => onUpdateStep(selectedStep.id, updates)}
      onRestoreSourceStep={(sourceStepId) =>
        restoreWorkflowSourceStep({
          steps,
          savedSteps,
          savedStepsById,
          sourceStepId,
          onReorderSteps,
        })
      }
      onRemove={() => selection.removeStep(selectedStep.id, onRemoveStep)}
      readOnly={readOnly}
      surface={isNarrow ? "mobile" : "card"}
      onSessionConfigResolutionPendingChange={onSessionConfigResolutionPendingChange}
    />
  ) : null;

  return (
    <WorkflowPipelineEditorLayout
      diagnostics={diagnostics}
      isNarrow={isNarrow}
      overview={overview}
      configPanel={configPanel}
      selectedStep={selectedStep}
      selection={selection}
    />
  );
}
