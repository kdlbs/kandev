"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Checkbox } from "@kandev/ui/checkbox";
import { Label } from "@kandev/ui/label";
import type { WorkflowStep } from "@/lib/types/http";
import { useDebouncedCallback } from "@/hooks/use-debounce";
import { HelpTip, hasOnEnterAction, hasOnExitAction } from "./workflow-pipeline-editor-helpers";
import { useStepActions, CancelCompletionToggle } from "./workflow-pipeline-editor-step-actions";
import { SessionConfigEditor, SessionConfigToggle } from "./workflow-session-config-editor";
import { StepPromptSection } from "./workflow-step-prompt-section";
import { isWorkflowStepDirty, isWorkflowStepValueDirty } from "./workflow-dirty-state";
import { WorkflowStepAgentProfileSelector } from "./workflow-step-agent-profile-selector";
import { hasCompletionMove } from "./workflow-step-rules";
import { WorkflowStepRulesEditor } from "./workflow-step-rules-editor";
import { StepBehaviorSection } from "./workflow-step-settings-sections";
import {
  StepSettingsAccordion,
  type StepSettingsItem,
  type StepSettingsOpenState,
} from "./workflow-step-settings-accordion";
import { customizedSettings, SessionOverrideSummary } from "./workflow-step-summary";
import { StepConfigHeader } from "./workflow-step-panel-header";

type StepExitSettingsProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  toggleOnExitAction: (type: string) => void;
  readOnly: boolean;
};

function StepExitSettings({
  step,
  savedStep,
  onUpdate,
  toggleOnExitAction,
  readOnly,
}: StepExitSettingsProps) {
  const { t } = useTranslation();

  const planModeEnabled = hasOnEnterAction(step, "enable_plan_mode");

  return (
    <div className="space-y-3">
      <CancelCompletionToggle
        step={step}
        savedStep={savedStep}
        onUpdate={onUpdate}
        readOnly={readOnly}
      />
      {planModeEnabled && (
        <div className="space-y-2">
          <div className="flex items-center gap-1.5">
            <Label className="text-xs font-medium">{t("workflows:onExit")}</Label>
            <HelpTip text={t("workflows:onExitHelp")} />
          </div>
          <div className="flex items-center gap-2">
            <Checkbox
              id={`${step.id}-exit-disable-plan`}
              checked={hasOnExitAction(step, "disable_plan_mode")}
              onCheckedChange={() => {
                if (readOnly) return;
                toggleOnExitAction("disable_plan_mode");
              }}
              disabled={readOnly}
              data-settings-dirty={isWorkflowStepValueDirty(step, savedStep, (item) =>
                hasOnExitAction(item, "disable_plan_mode"),
              )}
            />
            <Label htmlFor={`${step.id}-exit-disable-plan`} className="text-sm">
              {t("workflows:disablePlanMode")}
            </Label>
            <HelpTip text={t("workflows:disablePlanModeOnExitHelp")} />
          </div>
        </div>
      )}
    </div>
  );
}

type StepSettingsGroupsProps = Omit<StepConfigPanelProps, "onRemove" | "onRestoreSourceStep"> & {
  open: StepSettingsOpenState;
  onOpenChange: (next: StepSettingsOpenState) => void;
};

function StepSettingsGroups({
  step,
  savedStep,
  steps,
  onUpdate,
  readOnly = false,
  onSessionConfigResolutionPendingChange,
  open,
  onOpenChange,
}: StepSettingsGroupsProps) {
  const { t } = useTranslation();
  const actions = useStepActions({ step, onUpdate });
  const behaviorProps = {
    step,
    savedStep,
    steps,
    onUpdate,
    toggleOnEnterAction: actions.toggleOnEnterAction,
    isFinalStep: steps[steps.length - 1]?.id === step.id,
    readOnly,
  };
  const items: StepSettingsItem[] = [
    {
      id: "agent-conversation",
      title: t("workflows:stepSettingsAgentConversation"),
      content: (
        <div className="space-y-4">
          <StepBehaviorSection {...behaviorProps} group="agent" />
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
        </div>
      ),
    },
    {
      id: "completion-cancellation",
      title: t("workflows:stepSettingsCompletionCancellation"),

      content: (
        <div className="space-y-4">
          <StepBehaviorSection {...behaviorProps} group="completion" />
          <StepExitSettings
            step={step}
            savedStep={savedStep}
            onUpdate={onUpdate}
            toggleOnExitAction={actions.toggleOnExitAction}
            readOnly={readOnly}
          />
        </div>
      ),
    },
    {
      id: "capacity-queue",
      title: t("workflows:stepSettingsCapacityQueue"),
      content: <StepBehaviorSection {...behaviorProps} group="capacity" />,
    },
    {
      id: "board-access",
      title: t("workflows:stepSettingsBoardAccess"),
      content: <StepBehaviorSection {...behaviorProps} group="board" />,
    },
    {
      id: "hold-archive",
      title: t("workflows:stepSettingsHoldArchive"),
      content: <StepBehaviorSection {...behaviorProps} group="lifecycle" />,
    },
  ];
  return (
    <StepSettingsAccordion
      items={items.filter(
        (item) =>
          item.id !== "completion-cancellation" ||
          behaviorProps.isFinalStep ||
          hasCompletionMove(step) ||
          hasOnEnterAction(step, "enable_plan_mode"),
      )}
      customized={customizedSettings(step, steps, t)}
      open={open}
      onOpenChange={onOpenChange}
    />
  );
}

type StepConfigPanelProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  steps: WorkflowStep[];
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  onRemove: () => void;
  onRestoreSourceStep?: (sourceStepId: string) => void;
  readOnly?: boolean;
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
  onSessionConfigResolutionPendingChange,
}: StepConfigPanelProps) {
  const [openSettings, setOpenSettings] = useState<StepSettingsOpenState>({
    expanded: false,
    group: null,
  });
  const [localName, setLocalName] = useState(step.name);
  const [localPrompt, setLocalPrompt] = useState(step.prompt ?? "");

  const debouncedUpdateName = useDebouncedCallback((name: string) => {
    onUpdate({ name });
  }, 500);
  const debouncedUpdatePrompt = useDebouncedCallback((prompt: string) => {
    onUpdate({ prompt });
  }, 500);

  const sourceTarget = step.session_target?.kind === "step" ? step.session_target : undefined;
  const isFinalStep = steps[steps.length - 1]?.id === step.id;

  return (
    <div
      key={step.id}
      className="rounded-[10px] border bg-card animate-in fade-in-0 slide-in-from-top-2 duration-200"
      data-settings-dirty={isWorkflowStepDirty(step, savedStep)}
      data-settings-dirty-level="container"
      data-testid={`workflow-step-panel-${step.id}`}
    >
      <StepConfigHeader
        step={step}
        savedStep={savedStep}
        localName={localName}
        onLocalNameChange={setLocalName}
        onUpdate={onUpdate}
        onRemove={onRemove}
        readOnly={readOnly}
        debouncedUpdateName={debouncedUpdateName}
      />
      <div className="space-y-4 px-3.5 py-3.5 sm:space-y-[18px] sm:px-5 sm:py-[18px]">
        <WorkflowStepRulesEditor
          step={step}
          steps={steps}
          onUpdate={onUpdate}
          readOnly={readOnly}
          isFinalStep={isFinalStep}
          agentSelector={
            <WorkflowStepAgentProfileSelector
              step={step}
              savedStep={savedStep}
              steps={steps}
              onUpdate={onUpdate}
              onRestoreSource={
                sourceTarget && onRestoreSourceStep
                  ? () => onRestoreSourceStep(sourceTarget.step_id)
                  : undefined
              }
              readOnly={readOnly}
            />
          }
          agentOverrides={
            <SessionOverrideSummary
              step={step}
              onOpen={() =>
                setOpenSettings({ expanded: true, group: "agent-conversation", reveal: true })
              }
            />
          }
          instructions={
            <StepPromptSection
              step={step}
              savedStep={savedStep}
              localPrompt={localPrompt}
              onLocalPromptChange={setLocalPrompt}
              debouncedUpdatePrompt={debouncedUpdatePrompt}
              readOnly={readOnly}
            />
          }
        />
      </div>
      <StepSettingsGroups
        open={openSettings}
        onOpenChange={setOpenSettings}
        step={step}
        savedStep={savedStep}
        steps={steps}
        onUpdate={onUpdate}
        readOnly={readOnly}
        onSessionConfigResolutionPendingChange={onSessionConfigResolutionPendingChange}
      />
    </div>
  );
}
