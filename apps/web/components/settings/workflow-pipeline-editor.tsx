"use client";

import { useMemo, useSyncExternalStore, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { DndContext, closestCenter, PointerSensor, useSensor, useSensors } from "@dnd-kit/core";
import {
  SortableContext,
  horizontalListSortingStrategy,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import {
  IconGripVertical,
  IconPlus,
  IconTrash,
  IconChevronRight,
  IconCheck,
  IconRosetteNumber1,
  IconAlertTriangle,
} from "@tabler/icons-react";
import { StepCapabilityIcons } from "@/components/step-capability-icons";
import { ScrollArea, ScrollBar } from "@kandev/ui/scroll-area";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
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

// --- Helpers ---

function getTransitionType(step: WorkflowStep): string {
  const action = step.events?.on_turn_complete?.find((a) =>
    ["move_to_next", "move_to_previous", "move_to_step"].includes(a.type),
  );
  return action?.type ?? "none";
}

// The transition `type`s are wire values; only the connector caption is copy,
// so the mapping yields a catalog key that the caller resolves at render.
function transitionLabelKey(step: WorkflowStep): string {
  const type = getTransitionType(step);
  if (type === "move_to_next") return "workflows:transitionAuto";
  if (type === "move_to_previous") return "workflows:transitionBack";
  if (type === "move_to_step") return "workflows:transitionGoto";
  return "workflows:transitionManual";
}

// --- Pipeline Node ---

type PipelineNodeProps = {
  step: WorkflowStep;
  isDirty: boolean;
  isReplayCycleAffected: boolean;
  isInvalidSessionTarget: boolean;
  isSelected: boolean;
  vertical: boolean;
  setSelectionButtonRef: (node: HTMLButtonElement | null) => void;
  onSelect: () => void;
  onRemove: () => void;
  readOnly?: boolean;
};

function InvalidSessionTargetIndicator() {
  const { t } = useTranslation();
  return (
    <IconAlertTriangle
      className="h-3.5 w-3.5 shrink-0 text-destructive"
      aria-label={t("workflows:sessionTargetRepairTitle")}
    />
  );
}

type PipelineNodeSelectionButtonProps = Pick<
  PipelineNodeProps,
  | "step"
  | "isReplayCycleAffected"
  | "isInvalidSessionTarget"
  | "isSelected"
  | "vertical"
  | "setSelectionButtonRef"
  | "onSelect"
  | "readOnly"
>;

function PipelineNodeSelectionButton({
  step,
  isReplayCycleAffected,
  isInvalidSessionTarget,
  isSelected,
  vertical,
  setSelectionButtonRef,
  onSelect,
  readOnly = false,
}: PipelineNodeSelectionButtonProps) {
  const { t } = useTranslation();
  return (
    <button
      ref={setSelectionButtonRef}
      type="button"
      onClick={onSelect}
      aria-label={`${t("workflows:selectStep")}: ${step.name}`}
      aria-pressed={isSelected}
      data-testid="workflow-step-select"
      className={cn(
        "flex items-center gap-2 rounded-lg border-2 px-3 py-2 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        vertical ? "min-h-12 w-full max-w-none" : "min-h-12 min-w-[120px] max-w-[160px]",
        !readOnly && "pl-9 pr-10",
        readOnly && "min-w-0",
        isSelected
          ? "border-primary bg-primary/5"
          : "border-border bg-card hover:border-primary/50",
        isReplayCycleAffected && "border-dashed border-amber-500 ring-1 ring-amber-500/30",
      )}
    >
      {step.is_start_step && (
        <TooltipProvider>
          <Tooltip>
            <TooltipTrigger asChild>
              <span className="flex shrink-0 items-center justify-center rounded-full bg-amber-500 p-0.5 text-white">
                <IconRosetteNumber1 className="h-3.5 w-3.5" aria-hidden="true" />
              </span>
            </TooltipTrigger>
            <TooltipContent>{t("workflows:startStep")}</TooltipContent>
          </Tooltip>
        </TooltipProvider>
      )}
      {isInvalidSessionTarget && <InvalidSessionTargetIndicator />}
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex min-w-0 items-center gap-1.5">
          <span className={cn("h-3 w-3 shrink-0 rounded-full", step.color)} aria-hidden="true" />
          <span className="truncate text-sm font-medium">{step.name}</span>
        </span>
        <StepCapabilityIcons
          events={step.events}
          agentProfileId={step.agent_profile_id}
          fallback={
            <span className="text-xs text-muted-foreground/50">
              {t("workflows:transitionManual")}
            </span>
          }
        />
        {isReplayCycleAffected && (
          <span
            className="flex items-center gap-1 text-xs font-medium text-amber-700 dark:text-amber-300"
            aria-label={t("workflows:stepIsPartOfReplayCycle", { stepName: step.name })}
          >
            <IconAlertTriangle className="size-3 shrink-0" aria-hidden="true" />
            {t("workflows:cycle")}
          </span>
        )}
      </span>
      {isSelected && (
        <IconCheck
          className="h-4 w-4 shrink-0 text-primary"
          aria-hidden="true"
          data-testid="workflow-step-selected-indicator"
        />
      )}
    </button>
  );
}

function PipelineNode({
  step,
  isDirty,
  isReplayCycleAffected,
  isInvalidSessionTarget,
  isSelected,
  vertical,
  setSelectionButtonRef,
  onSelect,
  onRemove,
  readOnly = false,
}: PipelineNodeProps) {
  const { t } = useTranslation();
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: step.id,
    disabled: readOnly,
  });

  const style = { transform: CSS.Transform.toString(transform), transition };

  return (
    <div
      ref={setNodeRef}
      style={style}
      className={cn("group relative min-w-0", isDragging && "z-50 opacity-50")}
      data-settings-dirty={isDirty}
      data-workflow-replay-cycle={isReplayCycleAffected}
      data-workflow-invalid-session-target={isInvalidSessionTarget}
      data-settings-dirty-level="container"
      data-testid={`workflow-step-node-${step.id}`}
      data-step-id={step.id}
    >
      <PipelineNodeSelectionButton
        step={step}
        isReplayCycleAffected={isReplayCycleAffected}
        isInvalidSessionTarget={isInvalidSessionTarget}
        isSelected={isSelected}
        vertical={vertical}
        setSelectionButtonRef={setSelectionButtonRef}
        onSelect={onSelect}
        readOnly={readOnly}
      />
      {!readOnly && (
        <button
          type="button"
          className="absolute left-0 top-1/2 flex h-7 w-7 -translate-y-1/2 cursor-grab items-center justify-center rounded text-muted-foreground/60 hover:bg-muted hover:text-foreground active:cursor-grabbing max-md:h-11 max-md:w-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
          aria-label={t("workflows:reorderWorkflow", { name: step.name })}
          data-testid="workflow-step-drag-handle"
          {...attributes}
          {...listeners}
        >
          <IconGripVertical className="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      )}
      {!readOnly && (
        <button
          type="button"
          className="absolute right-0 top-1/2 hidden h-7 w-7 -translate-y-1/2 items-center justify-center rounded-full bg-destructive text-destructive-foreground hover:bg-destructive/90 focus-visible:flex group-hover:flex [@media(pointer:coarse)]:flex max-md:h-11 max-md:w-11"
          aria-label={t("workflows:deleteStep")}
          data-testid="workflow-step-delete"
          onClick={onRemove}
        >
          <IconTrash className="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      )}
    </div>
  );
}

// --- Connector ---

function PipelineConnector({
  labelKey,
  vertical = false,
}: {
  labelKey: string;
  vertical?: boolean;
}) {
  const { t } = useTranslation();
  if (vertical) {
    return (
      <div
        className="flex items-center gap-2 py-1 pl-4"
        data-testid="workflow-step-transition-connector"
      >
        <IconChevronRight
          className="h-3 w-3 rotate-90 text-muted-foreground/60"
          aria-hidden="true"
        />
        <span className="text-[10px] leading-none text-muted-foreground">{t(labelKey)}</span>
      </div>
    );
  }
  return (
    <div className="flex flex-col items-center justify-center shrink-0 px-1">
      <div className="flex items-center gap-0.5 text-muted-foreground/60">
        <div className="w-4 h-px bg-border" />
        <IconChevronRight className="h-3 w-3" />
      </div>
      <span className="text-[10px] text-muted-foreground/50 leading-none mt-0.5">
        {t(labelKey)}
      </span>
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
    <div className={cn("px-1 py-2", vertical ? "w-full min-w-0" : "w-max max-w-none")}>
      <div
        className={cn(
          "min-w-0",
          vertical ? "grid gap-1" : "flex w-max min-w-full items-center gap-0",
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
            {index > 0 && (
              <PipelineConnector
                labelKey={transitionLabelKey(steps[index - 1])}
                vertical={vertical}
              />
            )}
            <PipelineNode
              step={step}
              isDirty={isWorkflowStepDirty(step, savedStepsById.get(step.id))}
              isReplayCycleAffected={affectedStepIds.has(step.id)}
              isInvalidSessionTarget={getWorkflowSessionTargetIssue(step, steps) !== undefined}
              isSelected={selectedStepId === step.id}
              vertical={vertical}
              setSelectionButtonRef={(node) => setSelectionButtonRef(step.id, node)}
              onSelect={() => onSelectStep(step.id)}
              onRemove={() => onRemoveStep(step.id)}
              readOnly={readOnly}
            />
          </div>
        ))}
      </div>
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
    <div className="min-w-0" data-testid="workflow-step-overview">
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
          className="grid min-w-0 items-start gap-4 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]"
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
