"use client";

import { Fragment, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import {
  IconAlertTriangle,
  IconArrowBackUp,
  IconArrowDown,
  IconGripVertical,
  IconPlus,
  IconTrash,
} from "@tabler/icons-react";
import { useHealthyAgentProfiles } from "@/hooks/domains/settings/use-healthy-agent-profiles";
import type { WorkflowStep } from "@/lib/types/http";
import { cn } from "@/lib/utils";
import { isWorkflowStepDirty } from "./workflow-dirty-state";
import { getWorkflowSessionTargetIssue } from "./workflow-session-target-validation";
import { agentCardLabel } from "./workflow-step-agent-label";
import { stepCardLines } from "./workflow-step-card-details";
import { flowLanes, flowMoves, isForwardMove, type FlowMove } from "./workflow-step-flow";
import { StepFlowLanes, STEP_CARD_WIDTH, STEP_GAP_WIDTH } from "./workflow-step-flow-lanes";

type WorkflowStepCardsProps = {
  steps: WorkflowStep[];
  savedStepsById: ReadonlyMap<string, WorkflowStep>;
  affectedStepIds: Set<string>;
  selectedStepId: string | null;
  onSelectStep: (stepId: string) => void;
  onRemoveStep: (stepId: string) => void;
  onAddStep: () => void;
  readOnly: boolean;
  /** Stacks the cards for phones and describes other moves as text. */
  stacked: boolean;
};

type StepCardProps = {
  step: WorkflowStep;
  steps: WorkflowStep[];
  profiles: ReturnType<typeof useHealthyAgentProfiles>;
  /** Moves shown as text because the stacked layout has no arrows for them. */
  otherMoves: FlowMove[];
  isDirty: boolean;
  isReplayCycleAffected: boolean;
  isSelected: boolean;
  stacked: boolean;
  onSelect: () => void;
  onRemove: () => void;
  readOnly: boolean;
};

function useMoveLabel() {
  const { t } = useTranslation();
  return (move: FlowMove) => move.labelKeys.map((key) => t(key)).join(", ");
}

function StepCardTitle({ step, invalidTarget }: { step: WorkflowStep; invalidTarget: boolean }) {
  const { t } = useTranslation();
  return (
    <span className="flex min-w-0 items-center gap-1.5 pr-5 max-md:pr-11">
      <span
        className={cn("size-2.5 shrink-0 rounded-full bg-slate-500", step.color)}
        aria-hidden="true"
      />
      <span className="truncate text-sm font-medium" data-testid="workflow-step-card-name">
        {step.name}
      </span>
      {step.is_start_step && (
        <span className="shrink-0 rounded-full border border-primary/40 px-1.5 text-[11px] leading-4 text-primary">
          {t("workflows:stepCardStart")}
        </span>
      )}
      {invalidTarget && (
        <IconAlertTriangle
          className="size-3.5 shrink-0 text-destructive"
          aria-label={t("workflows:sessionTargetRepairTitle")}
        />
      )}
    </span>
  );
}

function StepCardText({
  step,
  steps,
  profiles,
  stacked,
}: Pick<StepCardProps, "step" | "steps" | "profiles" | "stacked">) {
  const { t } = useTranslation();
  const agent = agentCardLabel(step, steps, profiles, t);
  const { automatic, details } = stepCardLines(step, steps, t);
  return (
    <>
      <span className="flex min-w-0 text-xs text-foreground/80" title={agent}>
        <span className="truncate">{agent}</span>
        {automatic && <span className="shrink-0">, {t("workflows:stepCardAutomatic")}</span>}
      </span>
      {details && (
        <span
          className={cn("text-xs text-muted-foreground", !stacked && "line-clamp-2")}
          title={details}
        >
          {details}
        </span>
      )}
    </>
  );
}

function StepCardMoves({ moves, steps }: { moves: FlowMove[]; steps: WorkflowStep[] }) {
  const moveLabel = useMoveLabel();
  return moves.map((move) => (
    <span
      key={move.to}
      className="flex min-w-0 items-start gap-1.5 text-xs text-primary"
      data-testid="workflow-step-card-move"
    >
      <IconArrowBackUp
        className={cn("mt-px size-3.5 shrink-0", move.to > move.from && "-scale-x-100")}
        aria-hidden="true"
      />
      <span className="min-w-0 break-words">
        {moveLabel(move)}: {steps[move.to].name}
      </span>
    </span>
  ));
}

function StepCard({
  step,
  steps,
  profiles,
  otherMoves,
  isDirty,
  isReplayCycleAffected,
  isSelected,
  stacked,
  onSelect,
  onRemove,
  readOnly,
}: StepCardProps) {
  const { t } = useTranslation();
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: step.id,
    disabled: readOnly,
  });
  const invalidTarget = getWorkflowSessionTargetIssue(step, steps) !== undefined;
  return (
    <div
      ref={setNodeRef}
      style={{
        transform: CSS.Translate.toString(transform),
        transition,
        ...(stacked ? {} : { width: STEP_CARD_WIDTH }),
      }}
      className={cn(
        "group relative shrink-0 rounded-lg border transition-colors",
        isSelected
          ? "border-primary bg-primary/10"
          : "border-border bg-card hover:border-primary/50",
        isReplayCycleAffected && "border-dashed border-amber-500 ring-1 ring-amber-500/30",
        isDragging && "z-10 opacity-50",
      )}
      data-settings-dirty={isDirty}
      data-workflow-replay-cycle={isReplayCycleAffected}
      data-workflow-invalid-session-target={invalidTarget}
      data-settings-dirty-level="container"
      data-testid={`workflow-step-node-${step.id}`}
    >
      <button
        type="button"
        className="flex size-full min-h-[74px] cursor-pointer flex-col items-stretch justify-start gap-1 rounded-lg px-3 py-2.5 text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        aria-pressed={isSelected}
        onClick={onSelect}
        data-testid="workflow-step-card-select"
      >
        <StepCardTitle step={step} invalidTarget={invalidTarget} />
        <StepCardText step={step} steps={steps} profiles={profiles} stacked={stacked} />
        {stacked && <StepCardMoves moves={otherMoves} steps={steps} />}
        {isReplayCycleAffected && (
          <span
            className="flex items-center gap-1 text-xs font-medium text-amber-700 dark:text-amber-300"
            aria-label={t("workflows:stepIsPartOfReplayCycle", { stepName: step.name })}
          >
            <IconAlertTriangle className="size-3 shrink-0" aria-hidden="true" />
            {t("workflows:cycle")}
          </span>
        )}
      </button>
      {!readOnly && (
        <>
          <button
            type="button"
            className={cn(
              "absolute flex cursor-grab touch-none items-center justify-center rounded text-muted-foreground/60 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring [@media(pointer:coarse)]:opacity-100",
              stacked
                ? "right-0 top-0 size-11"
                : "right-1.5 top-2 size-6 opacity-0 focus-visible:opacity-100 group-hover:opacity-100",
            )}
            aria-label={t("workflows:reorderStep", { stepName: step.name })}
            data-testid="workflow-step-card-grip"
            {...attributes}
            {...listeners}
          >
            <IconGripVertical className="size-3.5" aria-hidden="true" />
          </button>
          <button
            type="button"
            className="absolute -right-2 -top-2 hidden size-5 cursor-pointer items-center justify-center rounded-full bg-destructive text-destructive-foreground hover:bg-destructive/90 md:group-hover:flex"
            aria-label={t("workflows:deleteStepNamed", { stepName: step.name })}
            onClick={onRemove}
            data-testid="workflow-step-card-delete"
          >
            <IconTrash className="size-3" aria-hidden="true" />
          </button>
        </>
      )}
    </div>
  );
}

function StepConnector({
  move,
  highlighted,
  stacked,
}: {
  move?: FlowMove;
  highlighted: boolean;
  stacked: boolean;
}) {
  const { t } = useTranslation();
  const moveLabel = useMoveLabel();
  const label = move ? moveLabel(move) : t("workflows:flowManual");
  if (stacked) {
    return (
      <div
        className="flex items-center gap-2 py-1 pl-3 text-xs text-muted-foreground"
        data-testid="workflow-step-connector"
      >
        <IconArrowDown className="size-3.5 shrink-0" aria-hidden="true" />
        {label}
      </div>
    );
  }
  return (
    <div
      className={cn(
        "flex shrink-0 flex-col px-1.5 pt-1",
        highlighted ? "text-primary" : "text-muted-foreground",
      )}
      style={{ width: STEP_GAP_WIDTH }}
      data-testid="workflow-step-connector"
    >
      <span className="flex h-7 items-end justify-center">
        <span className="line-clamp-2 text-center text-[11px] leading-[13px]" title={label}>
          {label}
        </span>
      </span>
      <span className="relative mt-1 h-2" aria-hidden="true">
        <span
          className={cn(
            "absolute inset-x-0 top-1/2 border-t border-current",
            !move && "border-dashed opacity-50",
          )}
        />
        <span className="absolute right-0 top-1/2 size-1.5 -translate-y-[calc(50%-0.5px)] rotate-45 border-r border-t border-current" />
      </span>
    </div>
  );
}

function AddStepButton({
  onAddStep,
  readOnly,
  stacked,
}: Pick<WorkflowStepCardsProps, "onAddStep" | "readOnly" | "stacked">) {
  const { t } = useTranslation();
  return (
    <button
      type="button"
      onClick={onAddStep}
      disabled={readOnly}
      aria-label={t("workflows:addStep")}
      data-testid="add-step-button"
      className={cn(
        "flex shrink-0 cursor-pointer items-center justify-center gap-2 rounded-lg border border-dashed border-border text-sm text-muted-foreground transition-colors hover:border-primary/50 hover:text-foreground disabled:cursor-not-allowed disabled:opacity-50",
        stacked ? "mt-3 min-h-11 w-full" : "ml-4 w-10 self-stretch [@media(pointer:coarse)]:w-11",
      )}
    >
      <IconPlus className="size-4" aria-hidden="true" />
      {stacked && t("workflows:addStep")}
    </button>
  );
}

/** Draws the workflow's steps as cards, with an arrow and a trigger for every move. */
export function WorkflowStepCards({
  steps,
  savedStepsById,
  affectedStepIds,
  selectedStepId,
  onSelectStep,
  onRemoveStep,
  onAddStep,
  readOnly,
  stacked,
}: WorkflowStepCardsProps) {
  const profiles = useHealthyAgentProfiles();
  const moves = useMemo(() => flowMoves(steps), [steps]);
  const lanes = useMemo(() => flowLanes(moves), [moves]);
  const selectedIndex = steps.findIndex((step) => step.id === selectedStepId);
  return (
    <div className={cn("py-2", !stacked && "w-max px-2")}>
      <div className={cn("flex", stacked ? "flex-col" : "items-stretch")}>
        {steps.map((step, index) => (
          <Fragment key={step.id}>
            {index > 0 && (
              <StepConnector
                move={moves.find((move) => move.from === index - 1 && isForwardMove(move))}
                highlighted={selectedIndex === index - 1}
                stacked={stacked}
              />
            )}
            <StepCard
              step={step}
              steps={steps}
              profiles={profiles}
              otherMoves={lanes.filter((move) => move.from === index)}
              isDirty={isWorkflowStepDirty(step, savedStepsById.get(step.id))}
              isReplayCycleAffected={affectedStepIds.has(step.id)}
              isSelected={selectedStepId === step.id}
              stacked={stacked}
              onSelect={() => onSelectStep(step.id)}
              onRemove={() => onRemoveStep(step.id)}
              readOnly={readOnly}
            />
          </Fragment>
        ))}
        <AddStepButton onAddStep={onAddStep} readOnly={readOnly} stacked={stacked} />
      </div>
      {!stacked && lanes.length > 0 && (
        <StepFlowLanes lanes={lanes} steps={steps} selectedIndex={selectedIndex} />
      )}
    </div>
  );
}
