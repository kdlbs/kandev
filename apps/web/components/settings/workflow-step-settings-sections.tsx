"use client";

import { useTranslation } from "react-i18next";
import { Checkbox } from "@kandev/ui/checkbox";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import type { WorkflowStep } from "@/lib/types/http";
import {
  HelpTip,
  hasOnEnterAction,
  stageTypeOnHoldToggle,
} from "./workflow-pipeline-editor-helpers";
import { CompleteTaskOnEnterToggle } from "./workflow-pipeline-editor-step-actions";
import { StepWipControls } from "./workflow-pipeline-editor-wip-controls";
import { isWorkflowStepValueDirty } from "./workflow-dirty-state";
import { settingsControlClassName } from "./settings-control";

type StepAutoArchiveRowProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  readOnly: boolean;
};

function StepAutoArchiveRow({ step, savedStep, onUpdate, readOnly }: StepAutoArchiveRowProps) {
  const { t } = useTranslation();
  const isDirty = isWorkflowStepValueDirty(
    step,
    savedStep,
    (item) => item.auto_archive_after_hours ?? 0,
  );
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Checkbox
        id={`${step.id}-auto-archive`}
        checked={(step.auto_archive_after_hours ?? 0) > 0}
        onCheckedChange={(checked) => {
          if (readOnly) return;
          onUpdate({ auto_archive_after_hours: checked ? 24 : 0 });
        }}
        disabled={readOnly}
        data-settings-dirty={isDirty}
      />
      <Label htmlFor={`${step.id}-auto-archive`} className="text-sm">
        {t("workflows:autoArchive")}
      </Label>
      <HelpTip text={t("workflows:autoArchiveHelp")} />
      {(step.auto_archive_after_hours ?? 0) > 0 && (
        <>
          <span className="text-sm text-muted-foreground">{t("workflows:autoArchiveAfter")}</span>
          <Input
            id={`${step.id}-auto-archive-hours`}
            type="number"
            min={1}
            className={settingsControlClassName("w-20 text-sm")}
            value={step.auto_archive_after_hours ?? 24}
            onChange={(e) => {
              if (readOnly) return;
              const val = parseInt(e.target.value, 10);
              onUpdate({ auto_archive_after_hours: isNaN(val) || val < 1 ? 1 : val });
            }}
            disabled={readOnly}
            data-settings-dirty={isDirty}
          />
          <span className="text-sm text-muted-foreground">{t("workflows:autoArchiveHours")}</span>
        </>
      )}
    </div>
  );
}

type StepCheckboxRowProps = {
  id: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled: boolean;
  label: string;
  helpText: string;
  isDirty: boolean;
};

function StepCheckboxRow({
  id,
  checked,
  onCheckedChange,
  disabled,
  label,
  helpText,
  isDirty,
}: StepCheckboxRowProps) {
  return (
    <div className="flex items-center gap-2">
      <Checkbox
        id={id}
        checked={checked}
        onCheckedChange={(v) => onCheckedChange(v === true)}
        disabled={disabled}
        data-settings-dirty={isDirty}
      />
      <Label htmlFor={id} className="text-sm">
        {label}
      </Label>
      <HelpTip text={helpText} />
    </div>
  );
}

// --- StepBehaviorSection ---

type StepBehaviorSectionProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  steps: WorkflowStep[];
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  toggleOnEnterAction: (type: string) => void;
  isFinalStep: boolean;
  readOnly: boolean;
  group: "agent" | "completion" | "capacity" | "board" | "lifecycle";
};

type StepToggleRowsProps = Omit<StepBehaviorSectionProps, "steps" | "isFinalStep" | "group"> & {
  group: "agent" | "board" | "lifecycle";
};

// The six on-enter / board-behavior toggles. Split out of StepBehaviorSection
// so that component stays under the 100-line function cap.
function StepToggleRows({
  step,
  savedStep,
  onUpdate,
  toggleOnEnterAction,
  readOnly,
  group,
}: StepToggleRowsProps) {
  const { t } = useTranslation();
  if (group === "agent") {
    return (
      <>
        <StepCheckboxRow
          id={`${step.id}-plan-mode`}
          checked={hasOnEnterAction(step, "enable_plan_mode")}
          onCheckedChange={() => !readOnly && toggleOnEnterAction("enable_plan_mode")}
          disabled={readOnly}
          label={t("workflows:planMode")}
          helpText={t("workflows:planModeHelp")}
          isDirty={isWorkflowStepValueDirty(step, savedStep, (item) =>
            hasOnEnterAction(item, "enable_plan_mode"),
          )}
        />
        <StepCheckboxRow
          id={`${step.id}-reset-context`}
          checked={hasOnEnterAction(step, "reset_agent_context")}
          onCheckedChange={() => !readOnly && toggleOnEnterAction("reset_agent_context")}
          disabled={readOnly || !!step.agent_profile_id}
          label={t("workflows:resetAgentContext")}
          helpText={
            step.agent_profile_id
              ? t("workflows:resetAgentContextHelpWithProfile")
              : t("workflows:resetAgentContextHelp")
          }
          isDirty={isWorkflowStepValueDirty(step, savedStep, (item) =>
            hasOnEnterAction(item, "reset_agent_context"),
          )}
        />
      </>
    );
  }
  if (group === "board") {
    return (
      <>
        <StepCheckboxRow
          id={`${step.id}-start-step`}
          checked={step.is_start_step === true}
          onCheckedChange={(checked) => !readOnly && onUpdate({ is_start_step: checked })}
          disabled={readOnly}
          label={t("workflows:startStep")}
          helpText={t("workflows:startStepHelp")}
          isDirty={isWorkflowStepValueDirty(step, savedStep, (item) => item.is_start_step ?? false)}
        />
        <StepCheckboxRow
          id={`${step.id}-manual-move`}
          checked={step.allow_manual_move !== false}
          onCheckedChange={(checked) => !readOnly && onUpdate({ allow_manual_move: checked })}
          disabled={readOnly}
          label={t("workflows:allowManualMove")}
          helpText={t("workflows:allowManualMoveHelp")}
          isDirty={isWorkflowStepValueDirty(
            step,
            savedStep,
            (item) => item.allow_manual_move ?? true,
          )}
        />
        <StepCheckboxRow
          id={`${step.id}-command-panel`}
          checked={step.show_in_command_panel !== false}
          onCheckedChange={(checked) => !readOnly && onUpdate({ show_in_command_panel: checked })}
          disabled={readOnly}
          label={t("workflows:showInCommandPanel")}
          helpText={t("workflows:showInCommandPanelHelp")}
          isDirty={isWorkflowStepValueDirty(
            step,
            savedStep,
            (item) => item.show_in_command_panel ?? false,
          )}
        />
      </>
    );
  }
  return (
    <>
      <StepAutoArchiveRow
        step={step}
        savedStep={savedStep}
        onUpdate={onUpdate}
        readOnly={readOnly}
      />
      <StepHoldRow step={step} savedStep={savedStep} onUpdate={onUpdate} readOnly={readOnly} />
    </>
  );
}

type StepHoldRowProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  readOnly: boolean;
};

// The step's hold nature, stored as stage_type. Consumers read the stored value
// instead of the step's name, so renaming a hold step keeps it a hold and naming
// a step "hold" does not make it one.
function StepHoldRow({ step, savedStep, onUpdate, readOnly }: StepHoldRowProps) {
  const { t } = useTranslation();
  const stageType = step.stage_type ?? "custom";
  return (
    <StepCheckboxRow
      id={`${step.id}-hold-step`}
      checked={stageType === "hold"}
      onCheckedChange={(checked) =>
        !readOnly && onUpdate({ stage_type: stageTypeOnHoldToggle(checked, savedStep?.stage_type) })
      }
      disabled={readOnly}
      label={t("workflows:holdStep")}
      helpText={t("workflows:holdStepHelp")}
      isDirty={isWorkflowStepValueDirty(step, savedStep, (item) => item.stage_type ?? "custom")}
    />
  );
}

export function StepBehaviorSection({
  step,
  savedStep,
  steps,
  onUpdate,
  toggleOnEnterAction,
  isFinalStep,
  readOnly,
  group,
}: StepBehaviorSectionProps) {
  return (
    <div className="space-y-3">
      {(group === "agent" || group === "board" || group === "lifecycle") && (
        <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
          <StepToggleRows
            step={step}
            savedStep={savedStep}
            onUpdate={onUpdate}
            toggleOnEnterAction={toggleOnEnterAction}
            readOnly={readOnly}
            group={group}
          />
        </div>
      )}
      {group === "completion" && (
        <CompleteTaskOnEnterToggle
          step={step}
          savedStep={savedStep}
          onUpdate={onUpdate}
          readOnly={readOnly}
          isFinalStep={isFinalStep}
        />
      )}
      {group === "capacity" && (
        <StepWipControls
          step={step}
          savedStep={savedStep}
          steps={steps}
          onUpdate={onUpdate}
          readOnly={readOnly}
        />
      )}
    </div>
  );
}
