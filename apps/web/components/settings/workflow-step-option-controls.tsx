"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Checkbox } from "@kandev/ui/checkbox";
import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import type { WorkflowStep } from "@/lib/types/http";
import { HelpTip, hasOnExitAction } from "./workflow-pipeline-editor-helpers";
import { settingsControlClassName } from "./settings-control";
import { withPlanModeExit, type StepOption } from "./workflow-step-options";

type StepOptionControlProps = {
  option: StepOption;
  step: WorkflowStep;
  steps: WorkflowStep[];
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  readOnly: boolean;
};

/** Accepts whole numbers from 1. An empty field keeps the last value until it loses focus. */
function CountInput({
  id,
  value,
  label,
  disabled,
  onChange,
}: {
  id: string;
  value: number;
  label: string;
  disabled: boolean;
  onChange: (value: number) => void;
}) {
  const [draft, setDraft] = useState<string | null>(null);
  return (
    <Input
      id={id}
      type="number"
      min={1}
      inputMode="numeric"
      aria-label={label}
      className={settingsControlClassName("w-20 text-sm")}
      value={draft ?? String(value)}
      disabled={disabled}
      onChange={(event) => {
        setDraft(event.target.value);
        const next = Number.parseInt(event.target.value, 10);
        if (next >= 1) onChange(next);
      }}
      onBlur={() => setDraft(null)}
      data-testid={`${id}-input`}
    />
  );
}

function FeederControl({ step, steps, onUpdate, readOnly }: StepOptionControlProps) {
  const { t } = useTranslation();
  const others = steps.filter((candidate) => candidate.id !== step.id);
  const feeder = others.find((candidate) => candidate.id === step.pull_from_step_id);
  return (
    <>
      <Select
        value={feeder?.id ?? ""}
        onValueChange={(value) => onUpdate({ pull_from_step_id: value })}
        disabled={readOnly}
      >
        <SelectTrigger
          aria-label={t("workflows:stepOptionPullFrom")}
          className={settingsControlClassName("w-40")}
          data-testid={`${step.id}-pull-from-step-select`}
        >
          <SelectValue placeholder={t("workflows:selectStep")} />
        </SelectTrigger>
        <SelectContent>
          {others.map((candidate) => (
            <SelectItem key={candidate.id} value={candidate.id} className="cursor-pointer">
              {candidate.name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <HelpTip
        testId={`${step.id}-pull-from-guidance-help`}
        mobileTouchTarget
        text={
          <div className="space-y-2">
            {feeder && <p>{t("workflows:pullFromGuidanceWithFeeder", { feeder: feeder.name })}</p>}
            <p>{t("workflows:wipLimitsNote")}</p>
          </div>
        }
      />
    </>
  );
}

function PlanModeExitControl({ step, onUpdate, readOnly }: StepOptionControlProps) {
  const { t } = useTranslation();
  const id = `${step.id}-exit-disable-plan`;
  return (
    <label
      htmlFor={id}
      className="flex cursor-pointer items-center gap-2 text-sm max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
    >
      <Checkbox
        id={id}
        checked={hasOnExitAction(step, "disable_plan_mode")}
        onCheckedChange={(checked) => onUpdate(withPlanModeExit(step, checked === true))}
        disabled={readOnly}
      />
      {t("workflows:stepOptionPlanModeExit")}
    </label>
  );
}

const CONTROL_ROW_CLASS = "flex min-w-0 items-center gap-2 text-sm text-muted-foreground";

/** The value editor of options that hold more than on or off. */
export function StepOptionControl(props: StepOptionControlProps) {
  const { t } = useTranslation();
  const { option, step, onUpdate, readOnly } = props;
  switch (option.id) {
    case "plan-mode":
      return <PlanModeExitControl {...props} />;
    case "task-limit":
      return (
        <CountInput
          id={`${step.id}-wip-limit`}
          value={step.wip_limit ?? 1}
          label={t("workflows:stepOptionTaskLimit")}
          disabled={readOnly}
          onChange={(wip_limit) => onUpdate({ wip_limit })}
        />
      );
    case "pull-from":
      return (
        <div className={CONTROL_ROW_CLASS}>
          <FeederControl {...props} />
        </div>
      );
    case "auto-archive":
      return (
        <div className={CONTROL_ROW_CLASS}>
          <span>{t("workflows:autoArchiveAfter")}</span>
          <CountInput
            id={`${step.id}-auto-archive-hours`}
            value={step.auto_archive_after_hours ?? 1}
            label={t("workflows:stepOptionArchiveHours")}
            disabled={readOnly}
            onChange={(auto_archive_after_hours) => onUpdate({ auto_archive_after_hours })}
          />
          <span>{t("workflows:autoArchiveHours")}</span>
        </div>
      );
    default:
      return null;
  }
}
