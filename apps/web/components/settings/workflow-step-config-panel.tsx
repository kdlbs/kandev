"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { WorkflowStep } from "@/lib/types/http";
import { cn } from "@/lib/utils";
import { SessionConfigEditor, SessionConfigToggle } from "./workflow-session-config-editor";
import { StepPromptSection } from "./workflow-step-prompt-section";
import { isWorkflowStepDirty } from "./workflow-dirty-state";
import { useStepActions } from "./workflow-pipeline-editor-step-actions";
import {
  StepBehaviorSection,
  StepConfigHeader,
  StepTransitionsSection,
} from "./workflow-pipeline-editor-panels";

type StepConfigPanelProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  steps: WorkflowStep[];
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  onRemove: () => void;
  onRestoreSourceStep?: (sourceStepId: string) => void;
  readOnly?: boolean;
  surface?: "card" | "mobile";
  onSessionConfigResolutionPendingChange?: (pending: boolean) => void;
};

export function StepConfigPanel({
  step,
  savedStep,
  steps,
  onUpdate,
  onRemove,
  onRestoreSourceStep,
  readOnly = false,
  surface = "card",
  onSessionConfigResolutionPendingChange,
}: StepConfigPanelProps) {
  const { t } = useTranslation();
  const [localName, setLocalName] = useState(step.name);
  const [localPrompt, setLocalPrompt] = useState(step.prompt ?? "");
  const actions = useStepActions({ step, onUpdate });
  const sourceTarget = step.session_target?.kind === "step" ? step.session_target : undefined;
  const isFinalStep = steps[steps.length - 1]?.id === step.id;

  return (
    <div
      className={cn(
        "animate-in fade-in-0 slide-in-from-top-2 duration-200",
        surface === "mobile" ? "border-0 bg-transparent" : "rounded-lg border bg-card",
      )}
      data-settings-dirty={isWorkflowStepDirty(step, savedStep)}
      data-settings-dirty-level="container"
      data-testid={`workflow-step-panel-${step.id}`}
    >
      <StepConfigHeader
        step={step}
        savedStep={savedStep}
        steps={steps}
        onRestoreSource={
          sourceTarget && onRestoreSourceStep
            ? () => onRestoreSourceStep(sourceTarget.step_id)
            : undefined
        }
        localName={localName}
        onLocalNameChange={setLocalName}
        onUpdate={onUpdate}
        onRemove={onRemove}
        readOnly={readOnly}
        onUpdateName={(name) => onUpdate({ name })}
      />
      <div className="space-y-5 p-4">
        <StepPromptSection
          step={step}
          savedStep={savedStep}
          localPrompt={localPrompt}
          onLocalPromptChange={setLocalPrompt}
          onUpdatePrompt={(prompt) => onUpdate({ prompt })}
          readOnly={readOnly}
        />
        <StepTransitionsSection
          step={step}
          savedStep={savedStep}
          steps={steps}
          onUpdate={onUpdate}
          setTransition={actions.setTransition}
          setOnTurnStartTransition={actions.setOnTurnStartTransition}
          setEventTransition={actions.setEventTransition}
          toggleDisablePlanMode={actions.toggleDisablePlanMode}
          toggleOnExitAction={actions.toggleOnExitAction}
          readOnly={readOnly}
        />
        <section
          className="space-y-4 border-t border-border pt-4"
          data-testid="workflow-step-advanced-settings"
        >
          <h3 className="text-xs font-medium uppercase tracking-wider text-muted-foreground">
            {t("workflows:advancedSettings")}
          </h3>
          <SessionConfigToggle
            step={step}
            savedStep={savedStep}
            onUpdate={onUpdate}
            readOnly={readOnly}
          />
          <SessionConfigEditor
            {...{ step, savedStep, steps, onUpdate, readOnly }}
            onResolutionPendingChange={onSessionConfigResolutionPendingChange}
          />
          <StepBehaviorSection
            step={step}
            savedStep={savedStep}
            steps={steps}
            onUpdate={onUpdate}
            toggleOnEnterAction={actions.toggleOnEnterAction}
            isFinalStep={isFinalStep}
            readOnly={readOnly}
          />
        </section>
      </div>
    </div>
  );
}
