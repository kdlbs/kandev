"use client";

import { useEffect, useState } from "react";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kandev/ui/collapsible";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useAppStore } from "@/components/state-provider";
import { SessionConfigSetRuleSettings } from "@/components/settings/workflow-session-config-rule-card";
import { useAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import type { WorkflowMovePreviewDefaults } from "@/lib/api/domains/kanban-api";
import type { AgentProfileOption } from "@/lib/state/slices";
import type { AvailableAgent } from "@/lib/types/http";
import type { ConfigureSessionRule } from "@/lib/types/workflow-actions";
import { cn } from "@/lib/utils";
import { HandoffProfileLabel, useHandoffProfiles } from "./handoff-profile-menu-items";
import {
  CHANGED_TEXT_CLASS,
  Field,
  selectChange,
  selectValue,
  STEP_DEFAULT_VALUE,
  ToggleField,
} from "./workflow-move-step-settings-fields";
import {
  STEP_SETTINGS_RESET,
  stepSettingsChangesModel,
  stepSettingsOverrideCount,
  stepSettingsProfilePatch,
  stepSettingsRebased,
  stepSettingsTogglesAtDefault,
  type WorkflowMoveStepSettingsDraft,
} from "./workflow-move-step-settings-model";

const SESSION_SWITCH_REASON = "session_switch"; // i18n-exempt: preview reason token
const menuItemClass = (isTouchSurface: boolean) =>
  cn("cursor-pointer", isTouchSurface && "min-h-11");
const noopPendingChange = () => undefined;

type OnChange = (patch: Partial<WorkflowMoveStepSettingsDraft>) => void;

type StepSettingsProps = {
  taskId: string;
  settings: WorkflowMoveStepSettingsDraft;
  onChange: OnChange;
  /** What each control shows before an override, as the preview predicts it. */
  defaults?: WorkflowMovePreviewDefaults;
  /** The preview is loading or failed, so defaults are not current. */
  pending?: boolean;
  /** A first start applies no session mode, so Mode is hidden. */
  sessionless?: boolean;
  isTouchSurface: boolean;
};

/**
 * One-off destination step settings for a single move. Every control opens on
 * the value the entry would use without it, and only changes are sent.
 */
export function WorkflowMoveStepSettings(props: StepSettingsProps) {
  const [open, setOpen] = useState(false);
  const isOffice = useAppStore((s) => s.taskOverview.byId[props.taskId]?.isFromOffice === true);
  const defaults = useSettledDefaults(props.defaults, Boolean(props.pending));
  useReconcileWithDefaults(props.settings, defaults, Boolean(props.sessionless), props.onChange);
  if (isOffice) return null;
  return (
    <Collapsible open={open} onOpenChange={setOpen} data-testid="workflow-move-step-settings">
      <StepSettingsHeader
        open={open}
        changed={stepSettingsOverrideCount(props.settings)}
        isTouchSurface={props.isTouchSurface}
        onResetAll={() => props.onChange(STEP_SETTINGS_RESET)}
      />
      <CollapsibleContent className="min-w-0">
        <StepSettingsFields {...props} defaults={defaults} />
      </CollapsibleContent>
    </Collapsible>
  );
}

/** The collapsible trigger with the change count, and Reset all beside it. */
function StepSettingsHeader({
  open,
  changed,
  isTouchSurface,
  onResetAll,
}: {
  open: boolean;
  changed: number;
  isTouchSurface: boolean;
  onResetAll: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex min-w-0 items-center gap-1">
      <CollapsibleTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className={cn(
            "min-w-0 flex-1 cursor-pointer justify-between px-1",
            isTouchSurface && "min-h-11",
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
          {changed > 0 && (
            <span className={CHANGED_TEXT_CLASS}>
              {t("task:workflowMoveStepSettingsOverridden", { count: changed })}
            </span>
          )}
        </Button>
      </CollapsibleTrigger>
      {changed > 0 && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className={cn("shrink-0 cursor-pointer", isTouchSurface && "min-h-11")}
          onClick={onResetAll}
          data-testid="workflow-move-step-settings-reset-all"
        >
          {t("task:workflowMoveResetAll")}
        </Button>
      )}
    </div>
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

/**
 * Keeps choices relative to the current defaults: clears On/Off choices a
 * default change made equal to the default, rebases model, options, and mode
 * on new defaults, and drops a mode a first start cannot apply. Defaults never
 * depend on their own control, so this settles.
 */
function useReconcileWithDefaults(
  settings: WorkflowMoveStepSettingsDraft,
  defaults: WorkflowMovePreviewDefaults | undefined,
  sessionless: boolean,
  onChange: OnChange,
) {
  useEffect(() => {
    const patch = {
      ...stepSettingsTogglesAtDefault(settings, defaults),
      ...stepSettingsRebased(settings, defaults),
      ...(sessionless && settings.sessionMode ? { sessionMode: "" } : {}),
    };
    if (Object.keys(patch).length > 0) onChange(patch);
  }, [settings, defaults, sessionless, onChange]);
}

function StepSettingsFields({
  taskId,
  settings,
  onChange,
  defaults,
  sessionless,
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
  const switchStarts =
    settings.autoStart === undefined && defaults?.auto_start.reason === SESSION_SWITCH_REASON;
  return (
    <div className={cn("grid min-w-0 gap-3 pt-2", isTouchSurface && "gap-4")}>
      <ProfileField
        taskId={taskId}
        value={settings.agentProfileId}
        defaultValue={defaultProfileId}
        isTouchSurface={isTouchSurface}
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
          {!sessionless && (
            <ModeField
              agent={agent}
              value={settings.sessionMode}
              defaultValue={defaults?.model.mode}
              isTouchSurface={isTouchSurface}
              onChange={onChange}
            />
          )}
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
        hint={switchStarts ? t("task:workflowMoveStartAgentSwitchHint") : undefined}
        isTouchSurface={isTouchSurface}
        onChange={(autoStart) => onChange({ autoStart })}
      />
      {configurable && (
        <p className="text-muted-foreground">{t("task:workflowMoveModelPersistsHint")}</p>
      )}
    </div>
  );
}

function ProfileField({
  taskId,
  value,
  defaultValue,
  isTouchSurface,
  onChange,
}: {
  taskId: string;
  value: string;
  defaultValue?: string;
  isTouchSurface: boolean;
  onChange: (agentProfileId: string) => void;
}) {
  const { t } = useTranslation();
  const profiles = useHandoffProfiles(taskId);
  const current = selectValue(
    value,
    defaultValue,
    profiles.map((profile) => profile.id),
  );
  const change = {
    changed: Boolean(value),
    onReset: () => onChange(""),
    resetTestId: "workflow-move-agent-profile-reset",
    isTouchSurface,
  };
  return (
    <Field label={t("task:workflowMoveAgentProfile")} change={change}>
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
              <SelectItem value={STEP_DEFAULT_VALUE} className={menuItemClass(isTouchSurface)}>
                {t("task:workflowMoveStepDefault")}
              </SelectItem>
            )}
            {profiles.map((profile) => (
              <SelectItem
                key={profile.id}
                value={profile.id}
                disabled={profile.disabled}
                className={menuItemClass(isTouchSurface)}
              >
                <HandoffProfileLabel profile={profile} />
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
  onChange: OnChange;
}) {
  const { t } = useTranslation();
  const fallback = defaults?.model.known ? defaults.model : undefined;
  const model = settings.model || fallback?.id;
  // The default options only fit the default model. Merging them into another
  // model's options would undo the picker's reconciliation on every render.
  const configOptions =
    model === fallback?.id
      ? { ...fallback?.config_options, ...settings.configOptions }
      : settings.configOptions;
  const rule: Extract<ConfigureSessionRule, { operation: "set" }> = {
    agent_name: recipient.agent_name,
    operation: "set",
    ...(model ? { model } : {}),
    ...(Object.keys(configOptions).length > 0 ? { config_options: configOptions } : {}),
  };
  const change = {
    changed: stepSettingsChangesModel(settings),
    onReset: () => onChange({ model: "", configOptions: {}, modelBaseline: undefined }),
    resetTestId: "workflow-move-model-reset",
    isTouchSurface,
  };
  return (
    <Field label={t("task:workflowMoveModel")} change={change}>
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
  isTouchSurface,
  onChange,
}: {
  agent: AvailableAgent | undefined;
  value: string;
  defaultValue?: string;
  isTouchSurface: boolean;
  onChange: OnChange;
}) {
  const { t } = useTranslation();
  const modes = agent?.model_config?.available_modes ?? [];
  if (modes.length === 0) return null;
  const current = selectValue(
    value,
    defaultValue,
    modes.map((mode) => mode.id),
  );
  const change = {
    changed: Boolean(value),
    onReset: () => onChange({ sessionMode: "" }),
    resetTestId: "workflow-move-session-mode-reset",
    isTouchSurface,
  };
  return (
    <Field label={t("task:workflowMoveSessionMode")} change={change}>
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
              <SelectItem value={STEP_DEFAULT_VALUE} className={menuItemClass(isTouchSurface)}>
                {t("task:workflowMoveStepDefault")}
              </SelectItem>
            )}
            {modes.map((mode) => (
              <SelectItem key={mode.id} value={mode.id} className={menuItemClass(isTouchSurface)}>
                {mode.name || mode.id}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </Field>
  );
}
