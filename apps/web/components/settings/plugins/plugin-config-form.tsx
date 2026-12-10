"use client";

import { useTranslation } from "react-i18next";
import { IconChevronRight } from "@tabler/icons-react";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Switch } from "@kandev/ui/switch";
import { useAppStore } from "@/components/state-provider";
import { utilityProfileEligibility } from "@/components/settings/utility-agent-profile-picker";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import { useUtilityAgents } from "@/hooks/domains/settings/use-utility-agents";
import type { PluginConfigField } from "@/lib/plugins/config-schema";

/** Sentinel for the "Not set" select item — an actual enum option can never
 * collide with it, and Radix rejects value="" items. */
const ENUM_UNSET_SENTINEL = "__kandev_enum_unset__";
const UTILITY_AGENT_UNSET_SENTINEL = "__kandev_utility_agent_unset__";
const AGENT_PROFILE_UNSET_SENTINEL = "__kandev_agent_profile_unset__";

type PluginConfigFormProps = {
  fields: PluginConfigField[];
  values: Record<string, string | boolean>;
  initialValues: Record<string, string | boolean>;
  disabled: boolean;
  onChange: (name: string, value: string | boolean) => void;
};

/**
 * Schema-driven settings form: one control per config_schema property.
 * Secret fields render as password inputs pre-filled with the backend's
 * mask; editing replaces the value, leaving it untouched keeps the stored
 * secret. Purely controlled — load/save/dirty state lives in PluginDetail.
 */
export function PluginConfigForm({
  fields,
  values,
  initialValues,
  disabled,
  onChange,
}: PluginConfigFormProps) {
  const { t } = useTranslation();
  const renderField = (field: PluginConfigField) => (
    <ConfigFieldRow
      key={field.name}
      field={field}
      value={values[field.name] ?? ""}
      isDirty={values[field.name] !== initialValues[field.name]}
      disabled={disabled}
      onChange={onChange}
    />
  );
  const advancedFields = fields.filter((field) => field.advanced);
  return (
    <div className="space-y-5">
      {fields.filter((field) => !field.advanced).map(renderField)}
      {advancedFields.length > 0 && (
        <details
          className="group/advanced border-t border-border/70 pt-2"
          data-testid="plugin-config-advanced"
        >
          <summary
            className={controlSizingClassName(
              "standard",
              "flex cursor-pointer list-none items-center gap-2 rounded-sm text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring [&::-webkit-details-marker]:hidden",
            )}
          >
            <IconChevronRight
              aria-hidden="true"
              className="size-4 shrink-0 transition-transform group-open/advanced:rotate-90"
            />
            {t("plugins:advanced")}
          </summary>
          <div className="space-y-5 pt-4">{advancedFields.map(renderField)}</div>
        </details>
      )}
    </div>
  );
}

type ConfigFieldRowProps = {
  field: PluginConfigField;
  value: string | boolean;
  isDirty: boolean;
  disabled: boolean;
  onChange: (name: string, value: string | boolean) => void;
};

function ConfigFieldRow({ field, value, isDirty, disabled, onChange }: ConfigFieldRowProps) {
  // `field.label` and `field.description` come from the plugin's manifest —
  // third-party data, not our copy.
  const inputId = `plugin-config-${field.name}`;
  return (
    <div className="space-y-1.5" data-testid={`plugin-config-field-${field.name}`}>
      <Label htmlFor={inputId} className="text-sm">
        {field.label}
        {field.required && <span className="text-destructive"> *</span>}
      </Label>
      <ConfigFieldControl
        field={field}
        inputId={inputId}
        value={value}
        isDirty={isDirty}
        disabled={disabled}
        onChange={onChange}
      />
      {field.description && <p className="text-xs text-muted-foreground">{field.description}</p>}
    </div>
  );
}

type ConfigFieldControlProps = ConfigFieldRowProps & { inputId: string };

function ConfigFieldControl({
  field,
  inputId,
  value,
  isDirty,
  disabled,
  onChange,
}: ConfigFieldControlProps) {
  const { t } = useTranslation();
  if (field.type === "boolean") {
    return (
      <div>
        <Switch
          id={inputId}
          checked={value === true}
          disabled={disabled}
          data-settings-dirty={isDirty}
          onCheckedChange={(checked) => onChange(field.name, checked)}
        />
      </div>
    );
  }

  if (field.type === "enum") {
    // Radix Select forbids an item with value="", so an explicit "Not set"
    // sentinel lets optional enums be cleared back to unset (serialization
    // omits empty strings).
    return (
      <Select
        value={typeof value === "string" ? value : ""}
        disabled={disabled}
        onValueChange={(next) => onChange(field.name, next === ENUM_UNSET_SENTINEL ? "" : next)}
      >
        <SelectTrigger
          id={inputId}
          className="max-w-md cursor-pointer"
          data-settings-dirty={isDirty}
        >
          <SelectValue placeholder={t("plugins:selectPlaceholder")} />
        </SelectTrigger>
        <SelectContent>
          {!field.required && (
            <SelectItem
              value={ENUM_UNSET_SENTINEL}
              className="cursor-pointer text-muted-foreground"
            >
              {t("plugins:notSet")}
            </SelectItem>
          )}
          {(field.enumValues ?? []).map((option) => (
            <SelectItem key={option} value={option} className="cursor-pointer">
              {option}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    );
  }

  if (field.type === "utility_agent") {
    return (
      <UtilityAgentSelect
        field={field}
        inputId={inputId}
        value={value}
        isDirty={isDirty}
        disabled={disabled}
        onChange={onChange}
      />
    );
  }

  if (field.type === "agent_profile") {
    return (
      <AgentProfileSelect
        field={field}
        inputId={inputId}
        value={value}
        isDirty={isDirty}
        disabled={disabled}
        onChange={onChange}
      />
    );
  }

  return (
    <Input
      id={inputId}
      type={inputType(field)}
      // step="1" on integer fields nudges the browser to flag non-integral
      // input in-place; serializeConfigValues still rejects it as a backstop.
      step={!field.secret && field.type === "integer" ? "1" : undefined}
      value={typeof value === "string" ? value : ""}
      disabled={disabled}
      data-settings-dirty={isDirty}
      autoComplete={field.secret ? "off" : undefined}
      className="max-w-md"
      onChange={(event) => onChange(field.name, event.target.value)}
    />
  );
}

function UtilityAgentSelect({
  field,
  inputId,
  value,
  isDirty,
  disabled,
  onChange,
}: ConfigFieldControlProps) {
  const { t } = useTranslation();
  const { agents, loading, error } = useUtilityAgents();
  const selectedID = typeof value === "string" ? value : "";
  const selectedAgent = agents.find((agent) => agent.id === selectedID);
  const selectedLabelKey = selectedUtilityAgentFallbackKey(selectedID, loading);
  const selectedLabel = selectedAgent?.name ?? (selectedLabelKey ? t(selectedLabelKey) : undefined);
  const placeholder = t(utilityAgentPlaceholderKey(loading, error));

  return (
    <Select
      value={selectedID}
      disabled={disabled || loading || error !== null}
      onValueChange={(next) =>
        onChange(field.name, next === UTILITY_AGENT_UNSET_SENTINEL ? "" : next)
      }
    >
      <SelectTrigger id={inputId} className="max-w-md cursor-pointer" data-settings-dirty={isDirty}>
        <SelectValue placeholder={placeholder}>{selectedLabel}</SelectValue>
      </SelectTrigger>
      <SelectContent>
        {!field.required && (
          <SelectItem
            value={UTILITY_AGENT_UNSET_SENTINEL}
            className="cursor-pointer text-muted-foreground"
          >
            {t("plugins:notSet")}
          </SelectItem>
        )}
        {agents.map((agent) => (
          <SelectItem
            key={agent.id}
            value={agent.id}
            className="cursor-pointer"
            disabled={!agent.enabled}
          >
            {agent.name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function AgentProfileSelect({
  field,
  inputId,
  value,
  isDirty,
  disabled,
  onChange,
}: ConfigFieldControlProps) {
  const { t } = useTranslation();
  // The plugin settings route does not otherwise hydrate settings state, so
  // direct visits must initiate the profile load themselves.
  useSettingsData(true);
  const profiles = useAppStore((state) => state.agentProfiles.items);
  const selectedID = typeof value === "string" ? value : "";
  const selectedProfile = profiles.find((profile) => profile.id === selectedID);
  const eligibleProfiles = profiles.filter((profile) => utilityProfileEligibility(profile));
  const isStale =
    selectedID !== "" && !eligibleProfiles.some((profile) => profile.id === selectedID);
  const selectedProfileLabel =
    selectedProfile?.label || selectedProfile?.agent_name || selectedProfile?.id || selectedID;
  const selectedLabel = isStale
    ? t("settings:utilityUnavailableProfile", { name: selectedProfileLabel })
    : selectedProfileLabel || undefined;

  return (
    <Select
      value={selectedID}
      disabled={disabled}
      onValueChange={(next) =>
        onChange(field.name, next === AGENT_PROFILE_UNSET_SENTINEL ? "" : next)
      }
    >
      <SelectTrigger id={inputId} className="max-w-md cursor-pointer" data-settings-dirty={isDirty}>
        <SelectValue placeholder={t("plugins:selectPlaceholder")}>{selectedLabel}</SelectValue>
      </SelectTrigger>
      <SelectContent>
        {!field.required && (
          <SelectItem
            value={AGENT_PROFILE_UNSET_SENTINEL}
            className="cursor-pointer text-muted-foreground"
          >
            {t("plugins:notSet")}
          </SelectItem>
        )}
        {isStale && (
          <SelectItem value={selectedID} className="cursor-pointer" disabled>
            {selectedLabel}
          </SelectItem>
        )}
        {eligibleProfiles.map((profile) => (
          <SelectItem key={profile.id} value={profile.id} className="cursor-pointer">
            {profile.label || profile.agent_name || profile.id}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

// These two return catalog keys rather than messages: a plain function that
// returns copy is invisible to the guard, and resolving at the call site keeps
// the text following a locale switch.
function selectedUtilityAgentFallbackKey(selectedID: string, loading: boolean): string | undefined {
  if (selectedID === "") return undefined;
  return loading
    ? "plugins:loadingSelectedUtilityAgent"
    : "plugins:selectedUtilityAgentUnavailable";
}

function utilityAgentPlaceholderKey(loading: boolean, error: Error | null): string {
  if (loading) return "plugins:loadingUtilityAgents";
  if (error) return "plugins:utilityAgentsUnavailable";
  return "plugins:selectAUtilityAgent";
}

function inputType(field: PluginConfigField): string {
  if (field.secret) return "password";
  if (field.type === "number" || field.type === "integer") return "number";
  return "text";
}
