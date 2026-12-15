"use client";

import { useId, useState, type ReactNode } from "react";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kandev/ui/collapsible";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import { useAppStore } from "@/components/state-provider";
import { SessionConfigSetRuleSettings } from "@/components/settings/workflow-session-config-rule-card";
import { useAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import type {
  WorkflowMovePreviewDefaults,
  WorkflowMovePreviewToggle,
} from "@/lib/api/domains/kanban-api";
import type { AgentProfileOption } from "@/lib/state/slices";
import type { AvailableAgent } from "@/lib/types/http";
import type { ConfigureSessionRule } from "@/lib/types/workflow-actions";
import { cn } from "@/lib/utils";
import { useHandoffProfiles } from "./handoff-profile-menu-items";
import {
  stepSettingsChangesModel,
  stepSettingsOverrideCount,
  stepSettingsProfilePatch,
  stepSettingsToggleValue,
  type WorkflowMoveStepSettingsDraft,
} from "./workflow-move-step-settings-model";

// Select needs a non-empty value for "keep the step's own setting".
const STEP_DEFAULT_VALUE = "__step_default__"; // i18n-exempt: select sentinel value
const TOGGLE_ON = "on"; // i18n-exempt: toggle value
const TOGGLE_OFF = "off"; // i18n-exempt: toggle value
const noopPendingChange = () => undefined;

type StepSettingsProps = {
  taskId: string;
  settings: WorkflowMoveStepSettingsDraft;
  onChange: (patch: Partial<WorkflowMoveStepSettingsDraft>) => void;
  /** What each control shows before an override, as the preview predicts it. */
  defaults?: WorkflowMovePreviewDefaults;
  /** The preview reports that the entry lands on the task's original session. */
  recipientIsOriginal?: boolean;
  /** The preview is loading or failed, so defaults are not current. */
  pending?: boolean;
  isTouchSurface: boolean;
};

/**
 * One-off destination step settings for a single move. Every control opens on
 * the value the entry would use without it, and only changes are sent.
 */
export function WorkflowMoveStepSettings(props: StepSettingsProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const isOffice = useAppStore((s) => s.taskOverview.byId[props.taskId]?.isFromOffice === true);
  const defaults = useSettledDefaults(props.defaults, Boolean(props.pending));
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
        <StepSettingsFields {...props} defaults={defaults} />
      </CollapsibleContent>
    </Collapsible>
  );
}

/** Keeps the last settled defaults while the preview reloads or fails. */
function useSettledDefaults(defaults: WorkflowMovePreviewDefaults | undefined, pending: boolean) {
  const [settled, setSettled] = useState(defaults);
  if (!pending && defaults !== settled) {
    setSettled(defaults);
  }
  return pending ? settled : defaults;
}

function StepSettingsFields({
  taskId,
  settings,
  onChange,
  defaults,
  recipientIsOriginal,
  isTouchSurface,
}: StepSettingsProps) {
  const { t } = useTranslation();
  const profiles = useAppStore((s) => s.agentProfiles.items);
  const { items: availableAgents } = useAvailableAgents();
  const defaultProfileId = defaults?.profile_id;
  const recipient = profiles.find(
    (profile) => profile.id === (settings.agentProfileId || defaultProfileId),
  );
  const agent = availableAgents.find((candidate) => candidate.name === recipient?.agent_name);
  const configurable = Boolean(recipient && !recipient.cli_passthrough);
  const changeProfile = (agentProfileId: string) =>
    onChange(stepSettingsProfilePatch(profiles, settings, agentProfileId, defaultProfileId));
  return (
    <div className={cn("grid min-w-0 gap-3 pt-2", isTouchSurface && "gap-4")}>
      <ProfileField
        taskId={taskId}
        value={settings.agentProfileId}
        defaultValue={defaultProfileId}
        onChange={changeProfile}
      />
      {configurable && recipient && (
        <>
          <ModelField
            recipient={recipient}
            isTouchSurface={isTouchSurface}
            availableAgents={availableAgents}
            settings={settings}
            defaults={defaults}
            onChange={onChange}
          />
          {recipientIsOriginal && stepSettingsChangesModel(settings) && (
            <SetAsOriginalField checked={settings.setAsOriginal} onChange={onChange} />
          )}
          <ModeField
            agent={agent}
            value={settings.sessionMode}
            defaultValue={defaults?.model.mode}
            onChange={onChange}
          />
        </>
      )}
      <ToggleField
        label={t("task:workflowMovePlanMode")}
        testId="workflow-move-plan-mode"
        value={settings.planMode}
        fallback={defaults?.plan_mode}
        isTouchSurface={isTouchSurface}
        onChange={(planMode) => onChange({ planMode })}
      />
      <ToggleField
        label={t("task:workflowMoveStartAgent")}
        testId="workflow-move-start-agent"
        value={settings.autoStart}
        fallback={defaults?.auto_start}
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

/**
 * Select value for a field that opens on its default: the user's change, else
 * the default when the list offers it, else the step-default sentinel.
 */
function selectValue(value: string, defaultValue: string | undefined, offered: string[]) {
  if (value) return value;
  return defaultValue && offered.includes(defaultValue) ? defaultValue : STEP_DEFAULT_VALUE;
}

/** Choosing the default, or the step-default sentinel, clears the change. */
function selectChange(next: string, defaultValue: string | undefined) {
  return next === STEP_DEFAULT_VALUE || next === defaultValue ? "" : next;
}

function ProfileField({
  taskId,
  value,
  defaultValue,
  onChange,
}: {
  taskId: string;
  value: string;
  defaultValue?: string;
  onChange: (agentProfileId: string) => void;
}) {
  const { t } = useTranslation();
  const profiles = useHandoffProfiles(taskId);
  const current = selectValue(
    value,
    defaultValue,
    profiles.map((profile) => profile.id),
  );
  return (
    <Field label={t("task:workflowMoveAgentProfile")}>
      {(labelId) => (
        <Select
          value={current}
          onValueChange={(next) => onChange(selectChange(next, defaultValue))}
        >
          <SelectTrigger
            aria-labelledby={labelId}
            className="w-full cursor-pointer"
            data-testid="workflow-move-agent-profile"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {current === STEP_DEFAULT_VALUE && (
              <SelectItem value={STEP_DEFAULT_VALUE}>
                {t("task:workflowMoveStepDefault")}
              </SelectItem>
            )}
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
  defaults,
  onChange,
}: {
  recipient: AgentProfileOption;
  isTouchSurface: boolean;
  availableAgents: AvailableAgent[];
  settings: WorkflowMoveStepSettingsDraft;
  defaults?: WorkflowMovePreviewDefaults;
  onChange: (patch: Partial<WorkflowMoveStepSettingsDraft>) => void;
}) {
  const { t } = useTranslation();
  const fallback = defaults?.model.known ? defaults.model : undefined;
  const model = settings.model || fallback?.id;
  const rule: Extract<ConfigureSessionRule, { operation: "set" }> = {
    agent_name: recipient.agent_name,
    operation: "set",
    ...(model ? { model } : {}),
    ...(Object.keys(settings.configOptions).length > 0
      ? { config_options: settings.configOptions }
      : {}),
  };
  const reset = stepSettingsChangesModel(settings) && (
    <UseDefaultButton
      isTouchSurface={isTouchSurface}
      testId="workflow-move-model-reset"
      onClick={() =>
        onChange({ model: "", configOptions: {}, setAsOriginal: false, modelBaseline: undefined })
      }
    />
  );
  return (
    <Field label={t("task:workflowMoveModel")} action={reset}>
      {(labelId) => (
        <div role="group" aria-labelledby={labelId} data-testid="workflow-move-model">
          <SessionConfigSetRuleSettings
            key={fallback?.id ?? ""}
            rule={rule}
            index={0}
            availableAgents={availableAgents}
            readOnly={false}
            inheritUnsetModel
            className="space-y-2"
            onResolutionPendingChange={noopPendingChange}
            onChange={(next) =>
              next.operation === "set" &&
              onChange({
                model: next.model ?? "",
                configOptions: next.config_options ?? {},
                modelBaseline: fallback,
              })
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
  defaultValue,
  onChange,
}: {
  agent: AvailableAgent | undefined;
  value: string;
  defaultValue?: string;
  onChange: (patch: Partial<WorkflowMoveStepSettingsDraft>) => void;
}) {
  const { t } = useTranslation();
  const modes = agent?.model_config?.available_modes ?? [];
  if (modes.length === 0) return null;
  const current = selectValue(
    value,
    defaultValue,
    modes.map((mode) => mode.id),
  );
  return (
    <Field label={t("task:workflowMoveSessionMode")}>
      {(labelId) => (
        <Select
          value={current}
          onValueChange={(next) => onChange({ sessionMode: selectChange(next, defaultValue) })}
        >
          <SelectTrigger
            aria-labelledby={labelId}
            className="w-full cursor-pointer"
            data-testid="workflow-move-session-mode"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {current === STEP_DEFAULT_VALUE && (
              <SelectItem value={STEP_DEFAULT_VALUE}>
                {t("task:workflowMoveStepDefault")}
              </SelectItem>
            )}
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

function UseDefaultButton({
  isTouchSurface,
  testId,
  onClick,
}: {
  isTouchSurface: boolean;
  testId: string;
  onClick: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="link"
      size="sm"
      className={cn("h-auto cursor-pointer p-0 text-xs", isTouchSurface && "min-h-11")}
      onClick={onClick}
      data-testid={testId}
    >
      {t("task:workflowMoveUseStepDefault")}
    </Button>
  );
}

function SetAsOriginalField({
  checked,
  onChange,
}: {
  checked: boolean;
  onChange: (patch: Partial<WorkflowMoveStepSettingsDraft>) => void;
}) {
  const { t } = useTranslation();
  const checkboxId = useId();
  const hintId = useId();
  return (
    <div className="flex min-w-0 items-start gap-2">
      <Checkbox
        id={checkboxId}
        checked={checked}
        aria-describedby={hintId}
        className="mt-0.5 cursor-pointer"
        data-testid="workflow-move-set-as-original"
        onCheckedChange={(next) => onChange({ setAsOriginal: next === true })}
      />
      <div className="grid min-w-0 gap-0.5">
        <label htmlFor={checkboxId} className="cursor-pointer font-medium">
          {t("task:workflowMoveSetAsOriginal")}
        </label>
        <span id={hintId} className="text-muted-foreground">
          {t("task:workflowMoveSetAsOriginalHint")}
        </span>
      </div>
    </div>
  );
}

function toggleState(value: boolean | undefined, fallback: WorkflowMovePreviewToggle | undefined) {
  const effective = value ?? (fallback?.known ? fallback.enabled : undefined);
  if (effective === undefined) return "";
  return effective ? TOGGLE_ON : TOGGLE_OFF;
}

/**
 * An On/Off choice that opens on the predicted default. Choosing the default
 * clears the change; an unknown default reads as the step default.
 */
function ToggleField({
  label,
  testId,
  value,
  fallback,
  isTouchSurface,
  onChange,
}: {
  label: string;
  testId: string;
  value: boolean | undefined;
  fallback: WorkflowMovePreviewToggle | undefined;
  isTouchSurface: boolean;
  onChange: (value: boolean | undefined) => void;
}) {
  const { t } = useTranslation();
  let action: ReactNode;
  if (value !== undefined) {
    action = (
      <UseDefaultButton
        isTouchSurface={isTouchSurface}
        testId={`${testId}-reset`}
        onClick={() => onChange(undefined)}
      />
    );
  } else if (!fallback?.known) {
    action = (
      <span className="text-muted-foreground text-xs">{t("task:workflowMoveStepDefault")}</span>
    );
  }
  return (
    <Field label={label} action={action}>
      {(labelId) => (
        <ToggleGroup
          type="single"
          variant="outline"
          size="sm"
          value={toggleState(value, fallback)}
          className="w-full"
          aria-labelledby={labelId}
          data-testid={testId}
          onValueChange={(next) =>
            next && onChange(stepSettingsToggleValue(next === TOGGLE_ON, fallback))
          }
        >
          {[TOGGLE_ON, TOGGLE_OFF].map((state) => (
            <ToggleGroupItem
              key={state}
              value={state}
              data-testid={`${testId}-${state}`}
              className={cn("flex-1 cursor-pointer", isTouchSurface && "min-h-11")}
            >
              {state === TOGGLE_ON ? t("task:workflowMoveTriOn") : t("task:workflowMoveTriOff")}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
      )}
    </Field>
  );
}
