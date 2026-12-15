"use client";

import { useId, useState, type ReactNode } from "react";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kandev/ui/collapsible";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import { useAppStore } from "@/components/state-provider";
import { SessionConfigSetRuleSettings } from "@/components/settings/workflow-session-config-rule-card";
import { useAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import type { AgentProfileOption } from "@/lib/state/slices";
import type { AvailableAgent } from "@/lib/types/http";
import type { ConfigureSessionRule } from "@/lib/types/workflow-actions";
import { cn } from "@/lib/utils";
import { useHandoffProfiles } from "./handoff-profile-menu-items";
import {
  stepSettingsOverrideCount,
  stepSettingsProfilePatch,
  type WorkflowMoveStepSettingsDraft,
  type WorkflowMoveTriState,
} from "./workflow-move-step-settings-model";

// Select needs a non-empty value for "keep the step's own setting".
const STEP_DEFAULT_VALUE = "__step_default__"; // i18n-exempt: select sentinel value
const TRI_STATES: WorkflowMoveTriState[] = ["default", "on", "off"];
const noopPendingChange = () => undefined;

type StepSettingsProps = {
  taskId: string;
  settings: WorkflowMoveStepSettingsDraft;
  onChange: (patch: Partial<WorkflowMoveStepSettingsDraft>) => void;
  /** Profile the preview predicts will receive the entry without an override. */
  recipientProfileId?: string;
  /** The preview is loading or failed, so recipientProfileId is not current. */
  recipientPending?: boolean;
  isTouchSurface: boolean;
};

/**
 * One-off destination step settings for a single move. Every control starts at
 * the step default, and only changed values are sent with the move.
 */
export function WorkflowMoveStepSettings(props: StepSettingsProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const isOffice = useAppStore((s) => s.taskOverview.byId[props.taskId]?.isFromOffice === true);
  const recipientProfileId = useStepDefaultRecipient(
    props.recipientProfileId,
    Boolean(props.recipientPending || props.settings.agentProfileId),
  );
  if (isOffice) return null;
  const overridden = stepSettingsOverrideCount(props.settings);
  return (
    <Collapsible open={open} onOpenChange={setOpen} data-testid="workflow-move-step-settings">
      <CollapsibleTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className={cn(
            "w-full cursor-pointer justify-between px-1",
            props.isTouchSurface && "min-h-11",
          )}
          data-testid="workflow-move-step-settings-toggle"
        >
          <span className="flex items-center gap-1 font-medium">
            {open ? (
              <IconChevronDown className="size-3.5" />
            ) : (
              <IconChevronRight className="size-3.5" />
            )}
            {t("task:workflowMoveStepSettings")}
          </span>
          {overridden > 0 && (
            <span className="text-muted-foreground">
              {t("task:workflowMoveStepSettingsOverridden", { count: overridden })}
            </span>
          )}
        </Button>
      </CollapsibleTrigger>
      <CollapsibleContent className="min-w-0">
        <StepSettingsFields {...props} recipientProfileId={recipientProfileId} />
      </CollapsibleContent>
    </Collapsible>
  );
}

/**
 * The step's own recipient is the last one a settled preview reported without
 * a profile override. A preview that is reloading or reports the overridden
 * profile keeps that last value.
 */
function useStepDefaultRecipient(previewRecipient: string | undefined, unsettled: boolean) {
  const [stepDefault, setStepDefault] = useState(previewRecipient);
  if (!unsettled && previewRecipient !== stepDefault) {
    setStepDefault(previewRecipient);
  }
  return unsettled ? stepDefault : previewRecipient;
}

function StepSettingsFields({
  taskId,
  settings,
  onChange,
  recipientProfileId,
  isTouchSurface,
}: StepSettingsProps) {
  const { t } = useTranslation();
  const profiles = useAppStore((s) => s.agentProfiles.items);
  const { items: availableAgents } = useAvailableAgents();
  const recipient = profiles.find(
    (profile) => profile.id === (settings.agentProfileId || recipientProfileId),
  );
  const agent = availableAgents.find((candidate) => candidate.name === recipient?.agent_name);
  const configurable = Boolean(recipient && !recipient.cli_passthrough);
  const changeProfile = (agentProfileId: string) =>
    onChange(stepSettingsProfilePatch(profiles, settings, agentProfileId, recipientProfileId));
  return (
    <div className={cn("grid min-w-0 gap-3 pt-2", isTouchSurface && "gap-4")}>
      <ProfileField taskId={taskId} value={settings.agentProfileId} onChange={changeProfile} />
      {configurable && recipient && (
        <>
          <ModelField
            recipient={recipient}
            isTouchSurface={isTouchSurface}
            availableAgents={availableAgents}
            settings={settings}
            onChange={onChange}
          />
          <ModeField agent={agent} value={settings.sessionMode} onChange={onChange} />
        </>
      )}
      <TriStateField
        label={t("task:workflowMovePlanMode")}
        testId="workflow-move-plan-mode"
        value={settings.planMode}
        isTouchSurface={isTouchSurface}
        onChange={(planMode) => onChange({ planMode })}
      />
      <TriStateField
        label={t("task:workflowMoveStartAgent")}
        testId="workflow-move-start-agent"
        value={settings.autoStart}
        isTouchSurface={isTouchSurface}
        onChange={(autoStart) => onChange({ autoStart })}
      />
      {configurable && (
        <p className="text-muted-foreground">{t("task:workflowMoveModelPersistsHint")}</p>
      )}
    </div>
  );
}

function FieldLabel({ id, children }: { id: string; children: string }) {
  return (
    <span id={id} className="font-medium">
      {children}
    </span>
  );
}

/** A labelled field whose control is named by the visible label. */
function Field({
  label,
  action,
  children,
}: {
  label: string;
  action?: ReactNode;
  children: (labelId: string) => ReactNode;
}) {
  const labelId = useId();
  return (
    <div className="grid min-w-0 gap-1.5">
      {action ? (
        <div className="flex items-center justify-between gap-2">
          <FieldLabel id={labelId}>{label}</FieldLabel>
          {action}
        </div>
      ) : (
        <FieldLabel id={labelId}>{label}</FieldLabel>
      )}
      {children(labelId)}
    </div>
  );
}

function ProfileField({
  taskId,
  value,
  onChange,
}: {
  taskId: string;
  value: string;
  onChange: (agentProfileId: string) => void;
}) {
  const { t } = useTranslation();
  const profiles = useHandoffProfiles(taskId);
  return (
    <Field label={t("task:workflowMoveAgentProfile")}>
      {(labelId) => (
        <Select
          value={value || STEP_DEFAULT_VALUE}
          onValueChange={(next) => onChange(next === STEP_DEFAULT_VALUE ? "" : next)}
        >
          <SelectTrigger
            aria-labelledby={labelId}
            className="w-full cursor-pointer"
            data-testid="workflow-move-agent-profile"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={STEP_DEFAULT_VALUE}>{t("task:workflowMoveStepDefault")}</SelectItem>
            {profiles.map((profile) => (
              <SelectItem key={profile.id} value={profile.id} disabled={profile.disabled}>
                {profile.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </Field>
  );
}

function ModelField({
  recipient,
  isTouchSurface,
  availableAgents,
  settings,
  onChange,
}: {
  recipient: AgentProfileOption;
  isTouchSurface: boolean;
  availableAgents: AvailableAgent[];
  settings: WorkflowMoveStepSettingsDraft;
  onChange: (patch: Partial<WorkflowMoveStepSettingsDraft>) => void;
}) {
  const { t } = useTranslation();
  const rule: Extract<ConfigureSessionRule, { operation: "set" }> = {
    agent_name: recipient.agent_name,
    operation: "set",
    ...(settings.model ? { model: settings.model } : {}),
    ...(Object.keys(settings.configOptions).length > 0
      ? { config_options: settings.configOptions }
      : {}),
  };
  const changed = Boolean(settings.model) || Object.keys(settings.configOptions).length > 0;
  const reset = changed && (
    <Button
      type="button"
      variant="link"
      size="sm"
      className={cn("h-auto cursor-pointer p-0 text-xs", isTouchSurface && "min-h-11")}
      onClick={() => onChange({ model: "", configOptions: {} })}
      data-testid="workflow-move-model-reset"
    >
      {t("task:workflowMoveUseStepDefault")}
    </Button>
  );
  return (
    <Field label={t("task:workflowMoveModel")} action={reset}>
      {(labelId) => (
        <div role="group" aria-labelledby={labelId} data-testid="workflow-move-model">
          <SessionConfigSetRuleSettings
            rule={rule}
            index={0}
            availableAgents={availableAgents}
            readOnly={false}
            inheritUnsetModel
            className="space-y-2"
            onResolutionPendingChange={noopPendingChange}
            onChange={(next) =>
              next.operation === "set" &&
              onChange({ model: next.model ?? "", configOptions: next.config_options ?? {} })
            }
          />
        </div>
      )}
    </Field>
  );
}

function ModeField({
  agent,
  value,
  onChange,
}: {
  agent: AvailableAgent | undefined;
  value: string;
  onChange: (patch: Partial<WorkflowMoveStepSettingsDraft>) => void;
}) {
  const { t } = useTranslation();
  const modes = agent?.model_config?.available_modes ?? [];
  if (modes.length === 0) return null;
  return (
    <Field label={t("task:workflowMoveSessionMode")}>
      {(labelId) => (
        <Select
          value={value || STEP_DEFAULT_VALUE}
          onValueChange={(next) =>
            onChange({ sessionMode: next === STEP_DEFAULT_VALUE ? "" : next })
          }
        >
          <SelectTrigger
            aria-labelledby={labelId}
            className="w-full cursor-pointer"
            data-testid="workflow-move-session-mode"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={STEP_DEFAULT_VALUE}>{t("task:workflowMoveStepDefault")}</SelectItem>
            {modes.map((mode) => (
              <SelectItem key={mode.id} value={mode.id}>
                {mode.name || mode.id}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </Field>
  );
}

function TriStateField({
  label,
  testId,
  value,
  isTouchSurface,
  onChange,
}: {
  label: string;
  testId: string;
  value: WorkflowMoveTriState;
  isTouchSurface: boolean;
  onChange: (value: WorkflowMoveTriState) => void;
}) {
  const { t } = useTranslation();
  const labels: Record<WorkflowMoveTriState, string> = {
    default: t("task:workflowMoveTriDefault"),
    on: t("task:workflowMoveTriOn"),
    off: t("task:workflowMoveTriOff"),
  };
  return (
    <Field label={label}>
      {(labelId) => (
        <ToggleGroup
          type="single"
          variant="outline"
          size="sm"
          value={value}
          className="w-full"
          aria-labelledby={labelId}
          data-testid={testId}
          onValueChange={(next) => next && onChange(next as WorkflowMoveTriState)}
        >
          {TRI_STATES.map((state) => (
            <ToggleGroupItem
              key={state}
              value={state}
              data-testid={`${testId}-${state}`}
              className={cn("flex-1 cursor-pointer", isTouchSurface && "min-h-11")}
            >
              {labels[state]}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
      )}
    </Field>
  );
}
