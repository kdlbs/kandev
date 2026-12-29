"use client";

import { useState } from "react";
import { useHealthyAgentProfiles } from "@/hooks/domains/settings/use-healthy-agent-profiles";
import { useAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import { useTranslation } from "react-i18next";
import type { WorkflowStep } from "@/lib/types/http";
import { useDebouncedCallback } from "@/hooks/use-debounce";
import { SessionConfigEditor } from "./workflow-session-config-editor";
import {
  configureSessionAction,
  defaultConfigureSessionRule,
  withConfigureSessionRules,
} from "./workflow-session-config-shared";
import { StepPromptSection } from "./workflow-step-prompt-section";
import { isWorkflowStepDirty } from "./workflow-dirty-state";
import { WorkflowStepAgentProfileSelector } from "./workflow-step-agent-profile-selector";
import { agentChoiceLabel } from "./workflow-step-agent-label";
import { WorkflowStepAgentRules } from "./workflow-step-agent-rules";
import { WorkflowStepRulesEditor } from "./workflow-step-rules-editor";
import { canAddAgentOverrides, isFinalStep } from "./workflow-step-options";
import { StepOptionsSection } from "./workflow-step-options-section";
import { SessionOverrideSummary } from "./workflow-step-overrides";
import { StepConfigHeader } from "./workflow-step-panel-header";

type StepConfigPanelProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  steps: WorkflowStep[];
  defaultAgentProfileId?: string;
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  onRemove: () => void;
  onRestoreSourceStep?: (sourceStepId: string) => void;
  readOnly?: boolean;
  onSessionConfigResolutionPendingChange?: (pending: boolean) => void;
};

/** Adds the first agent override, or nothing when no agent can be overridden. */
function useAddAgentOverrides(step: WorkflowStep, onUpdate: StepConfigPanelProps["onUpdate"]) {
  const profiles = useHealthyAgentProfiles(step.agent_profile_id);
  const agents = useAvailableAgents().items;
  if (!canAddAgentOverrides(step) || profiles.length === 0) return undefined;
  return () => {
    const rule = defaultConfigureSessionRule(profiles, agents);
    if (rule) onUpdate(withConfigureSessionRules(step, [rule]));
  };
}

function AgentConfiguration({
  step,
  savedStep,
  steps,
  onUpdate,
  readOnly = false,
  onSessionConfigResolutionPendingChange,
  overridesOpen,
  onOverridesOpenChange,
}: StepConfigPanelProps & {
  overridesOpen: boolean;
  onOverridesOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  const profiles = useHealthyAgentProfiles(step.agent_profile_id);
  return (
    <>
      <WorkflowStepAgentRules
        step={step}
        onUpdate={onUpdate}
        fallbackLabel={agentChoiceLabel(step, steps, profiles, t)}
        readOnly={readOnly}
      />
      <SessionOverrideSummary
        step={step}
        open={overridesOpen}
        onOpenChange={onOverridesOpenChange}
        onUpdate={onUpdate}
        readOnly={readOnly}
        editor={
          <SessionConfigEditor
            {...{ step, savedStep, steps, readOnly }}
            onUpdate={(updates) => {
              onUpdate(updates);
              if (!configureSessionAction(step)) onOverridesOpenChange(true);
            }}
            onResolutionPendingChange={onSessionConfigResolutionPendingChange}
          />
        }
      />
    </>
  );
}

export function StepConfigPanel(props: StepConfigPanelProps) {
  const {
    step,
    savedStep,
    steps,
    defaultAgentProfileId,
    onUpdate,
    onRemove,
    onRestoreSourceStep,
    readOnly = false,
  } = props;
  const [overridesOpen, setOverridesOpen] = useState(false);
  const [localName, setLocalName] = useState(step.name);
  const [localPrompt, setLocalPrompt] = useState(step.prompt ?? "");
  const addAgentOverrides = useAddAgentOverrides(step, onUpdate);

  const debouncedUpdateName = useDebouncedCallback((name: string) => {
    onUpdate({ name });
  }, 500);
  const debouncedUpdatePrompt = useDebouncedCallback((prompt: string) => {
    onUpdate({ prompt });
  }, 500);

  const sourceTarget = step.session_target?.kind === "step" ? step.session_target : undefined;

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
      <div className="px-3.5 py-3.5 sm:px-5 sm:py-[18px]">
        <WorkflowStepRulesEditor
          step={step}
          steps={steps}
          onUpdate={onUpdate}
          readOnly={readOnly}
          isFinalStep={isFinalStep(step, steps)}
          agentSelector={
            <WorkflowStepAgentProfileSelector
              step={step}
              savedStep={savedStep}
              steps={steps}
              defaultAgentProfileId={defaultAgentProfileId}
              onUpdate={onUpdate}
              onRestoreSource={
                sourceTarget && onRestoreSourceStep
                  ? () => onRestoreSourceStep(sourceTarget.step_id)
                  : undefined
              }
              readOnly={readOnly}
            />
          }
          agentConfiguration={
            <AgentConfiguration
              {...props}
              overridesOpen={overridesOpen}
              onOverridesOpenChange={setOverridesOpen}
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
      <StepOptionsSection
        step={step}
        savedStep={savedStep}
        steps={steps}
        onUpdate={onUpdate}
        onAddAgentOverrides={
          addAgentOverrides &&
          (() => {
            addAgentOverrides();
            setOverridesOpen(true);
          })
        }
        readOnly={readOnly}
      />
    </div>
  );
}
