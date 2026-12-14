"use client";

import {
  IconGripVertical,
  IconTrash,
  IconCheck,
  IconPlayerPlay,
  IconAlertTriangle,
} from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { StepCapabilityIcons } from "@/components/step-capability-icons";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import type { WorkflowStep } from "@/lib/types/http";
import { cn } from "@/lib/utils";

export type WorkflowPipelineNodeProps = {
  step: WorkflowStep;
  isDirty: boolean;
  isReplayCycleAffected: boolean;
  isInvalidSessionTarget: boolean;
  isSelected: boolean;
  vertical: boolean;
  hasIncoming: boolean;
  hasOutgoing: boolean;
  setSelectionButtonRef: (node: HTMLButtonElement | null) => void;
  onSelect: () => void;
  onRemove: () => void;
  readOnly?: boolean;
};

function getStepPromptPreview(step: WorkflowStep): string | undefined {
  const firstLine = step.prompt
    ?.split(/\r?\n/)
    .map((line) => line.trim())
    .find(Boolean);
  return firstLine?.replace(/\s+/g, " ").slice(0, 120) || undefined;
}

function InvalidSessionTargetIndicator() {
  const { t } = useTranslation();
  return (
    <IconAlertTriangle
      className="inline-block h-3.5 w-3.5 shrink-0 text-destructive"
      aria-label={t("workflows:sessionTargetRepairTitle")}
    />
  );
}

type PipelineNodeSelectionButtonProps = Pick<
  WorkflowPipelineNodeProps,
  | "step"
  | "isReplayCycleAffected"
  | "isInvalidSessionTarget"
  | "isSelected"
  | "vertical"
  | "hasIncoming"
  | "hasOutgoing"
  | "setSelectionButtonRef"
  | "onSelect"
  | "readOnly"
>;

function PipelineNodePorts({
  vertical,
  hasIncoming,
  hasOutgoing,
}: Pick<PipelineNodeSelectionButtonProps, "vertical" | "hasIncoming" | "hasOutgoing">) {
  return (
    <>
      {!vertical && hasIncoming && (
        <span
          className="absolute -left-1 top-1/2 size-2 -translate-y-1/2 rounded-full border border-border bg-background"
          aria-hidden="true"
        />
      )}
      {!vertical && hasOutgoing && (
        <span
          className="absolute -right-1 top-1/2 size-2 -translate-y-1/2 rounded-full border border-border bg-background"
          aria-hidden="true"
        />
      )}
      {vertical && hasIncoming && (
        <span
          className="absolute left-1/2 -top-1 size-2 -translate-x-1/2 rounded-full border border-border bg-background"
          aria-hidden="true"
        />
      )}
      {vertical && hasOutgoing && (
        <span
          className="absolute bottom-[-4px] left-1/2 size-2 -translate-x-1/2 rounded-full border border-border bg-background"
          aria-hidden="true"
        />
      )}
    </>
  );
}

function PipelineNodeStateMarkers({ isInvalidSessionTarget }: { isInvalidSessionTarget: boolean }) {
  return isInvalidSessionTarget ? <InvalidSessionTargetIndicator /> : null;
}

function PipelineNodeSummary({
  step,
  isSelected,
  isInvalidSessionTarget,
  isReplayCycleAffected,
}: Pick<
  WorkflowPipelineNodeProps,
  "step" | "isSelected" | "isReplayCycleAffected" | "isInvalidSessionTarget"
>) {
  const { t } = useTranslation();
  const promptPreview = getStepPromptPreview(step);
  return (
    <>
      <span className="flex min-w-0 w-full items-center gap-1.5">
        <span className={cn("h-3 w-3 shrink-0 rounded-full", step.color)} aria-hidden="true" />
        <span
          className="line-clamp-2 [overflow-wrap:anywhere] min-w-0 flex-1 text-sm font-medium leading-4"
          title={step.name}
        >
          {step.name}
        </span>
        <PipelineNodeStateMarkers isInvalidSessionTarget={isInvalidSessionTarget} />
        {isSelected && (
          <IconCheck
            className="h-4 w-4 shrink-0"
            aria-hidden="true"
            data-testid="workflow-step-selected-indicator"
          />
        )}
      </span>
      <span className="flex min-w-0 w-full flex-col gap-1">
        <span className="flex min-w-0 flex-wrap items-center gap-1.5">
          {step.is_start_step && (
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger asChild>
                  <span className="flex items-center gap-1 text-xs text-primary">
                    <IconPlayerPlay className="size-3.5 shrink-0" aria-hidden="true" />
                    {t("workflows:startStep")}
                  </span>
                </TooltipTrigger>
                <TooltipContent>{t("workflows:startStep")}</TooltipContent>
              </Tooltip>
            </TooltipProvider>
          )}
          <StepCapabilityIcons
            showLabels
            events={step.events}
            agentProfileId={step.agent_profile_id}
            className="flex min-h-4 min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground [overflow-wrap:anywhere]"
            fallback={
              <span className="truncate text-xs text-muted-foreground/70">
                {t("workflows:transitionManual")}
              </span>
            }
          />
        </span>
        {promptPreview && (
          <span
            className="w-full truncate text-xs leading-4 text-muted-foreground [@media(pointer:coarse)]:pr-0"
            title={promptPreview}
          >
            {promptPreview}
          </span>
        )}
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
    </>
  );
}

function PipelineNodeSelectionButton({
  step,
  isReplayCycleAffected,
  isInvalidSessionTarget,
  isSelected,
  vertical,
  hasIncoming,
  hasOutgoing,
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
        "relative flex min-w-0 flex-col items-start gap-2 rounded-xl bg-card text-left shadow-sm transition-[border-color,box-shadow,background-color] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        vertical
          ? "min-h-20 w-full py-3"
          : "min-h-28 w-52 shrink-0 px-3 py-3 [@media(pointer:coarse)]:w-64",
        !readOnly &&
          (vertical
            ? "pl-9 pr-9 max-md:pl-12 max-md:pr-12 [@media(pointer:coarse)]:pl-12 [@media(pointer:coarse)]:pr-12"
            : "pl-7 pr-7 [@media(pointer:coarse)]:pl-11 [@media(pointer:coarse)]:pr-11"),
        readOnly && vertical && "px-3",
        isSelected
          ? "border border-primary bg-card ring-2 ring-primary/25"
          : "border border-border/80 hover:border-foreground/30 hover:shadow-md",
        isReplayCycleAffected && "border-dashed border-amber-500 ring-1 ring-amber-500/30",
      )}
    >
      <PipelineNodePorts vertical={vertical} hasIncoming={hasIncoming} hasOutgoing={hasOutgoing} />

      <PipelineNodeSummary
        isInvalidSessionTarget={isInvalidSessionTarget}
        step={step}
        isSelected={isSelected}
        isReplayCycleAffected={isReplayCycleAffected}
      />
    </button>
  );
}

export function WorkflowPipelineNode({
  step,
  isDirty,
  isReplayCycleAffected,
  isInvalidSessionTarget,
  isSelected,
  vertical,
  hasIncoming,
  hasOutgoing,
  setSelectionButtonRef,
  onSelect,
  onRemove,
  readOnly = false,
}: WorkflowPipelineNodeProps) {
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
        hasIncoming={hasIncoming}
        hasOutgoing={hasOutgoing}
        setSelectionButtonRef={setSelectionButtonRef}
        onSelect={onSelect}
        readOnly={readOnly}
      />
      {!readOnly && (
        <button
          type="button"
          className={cn(
            "absolute flex cursor-grab items-center justify-center rounded text-muted-foreground/60 hover:bg-muted hover:text-foreground active:cursor-grabbing",
            vertical
              ? "left-0 top-1/2 h-7 w-7 -translate-y-1/2 max-md:h-11 max-md:w-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
              : "left-0 top-1 h-7 w-7 [@media(pointer:coarse)]:top-0 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11",
          )}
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
          className={cn(
            "absolute flex cursor-pointer items-center justify-center rounded-md text-muted-foreground opacity-0 hover:bg-destructive/10 hover:text-destructive focus-visible:opacity-100 group-hover:opacity-100 [@media(pointer:coarse)]:opacity-100",
            vertical
              ? "right-0 top-1/2 h-7 w-7 -translate-y-1/2 max-md:h-11 max-md:w-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
              : "top-1 right-0 h-7 w-7 [@media(pointer:coarse)]:top-0 [@media(pointer:coarse)]:right-0 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11",
          )}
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
