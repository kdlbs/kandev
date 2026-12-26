"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Input } from "@kandev/ui/input";
import { Switch } from "@kandev/ui/switch";
import { ModeCombobox } from "@/components/settings/mode-combobox";
import type { useCopilotFusionPicker } from "./copilot-fusion-field";
import { ProfileFieldPreview, type ProfileFieldState } from "./profile-capability-status";
import {
  configOptionToModelOptions,
  isModelConfigOption,
  ModelConfigSelector,
  type ModelConfigSelectorProps,
  type ModelSelectorOption,
  type SelectConfigOption,
  usableConfigOptions,
} from "@/components/model-config-selector";
import {
  profileAutoFallbackIsDirty,
  profileFallbackModelIsDirty,
  profileRequireExactModelIsDirty,
} from "@/components/settings/profile-capability-helpers";
import {
  FallbackOptionHelp,
  ModelFallbackSettingsShell,
} from "@/components/settings/model-fallback-settings-shell";
import type { ModelConfig, ModeEntry, ModelEntry, ModelDiscovery } from "@/lib/types/http";
import type { PermissionKey } from "@/lib/agent-permissions";
import type { CLIFlag } from "@/lib/types/http";
import {
  SettingsFieldDescription,
  SettingsFieldLabel,
} from "@/components/settings/settings-typography";

export type ProfileFormData = {
  name: string;
  model: string;
  /** Optional single fallback model applied when `model` is unavailable. */
  fallback_model?: string;
  /** Legacy automatic-fallback opt-in; hides the fallback_model field. */
  auto_fallback?: boolean;
  require_exact_model?: boolean;
  mode: string;
  config_options?: Record<string, string>;
  cli_passthrough: boolean;
  cli_flags: CLIFlag[];
  command_prefix?: string;
  env_vars?: { key: string; value?: string; secret_id?: string }[];
  provider_kind?: string;
  cursor_mcp_auth_enabled?: boolean;
  cursor_plugins_mcp_enabled?: boolean;
  /** Request-only explicit inheritance for a new Devin sandbox profile. */
  devin_sandbox_inherited?: boolean;
} & Record<PermissionKey, boolean>;

// A configured model that is no longer advertised ("gone") stays visible in
// the list so the user sees what was configured instead of it silently
// vanishing. For an agent type that allows a custom model ID, it stays
// selectable with its own identifier; otherwise it is greyed out and
// unselectable, as before.
function goneModelOption(
  modelId: string,
  allowCustomModel: boolean,
  goneModelLabel: string,
): ModelSelectorOption {
  if (allowCustomModel) return { id: modelId, name: modelId };
  return { id: modelId, name: modelId, disabled: true, disabledReason: goneModelLabel };
}

function CustomProviderModelInput({
  profile,
  onChange,
  ariaLabel,
  placeholder,
  disabled,
}: {
  profile: ProfileFormData;
  onChange: (patch: Partial<ProfileFormData>) => void;
  ariaLabel: string;
  placeholder?: string;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-1.5">
      <Input
        data-testid="profile-model-input"
        value={profile.model}
        onChange={(event) => onChange({ model: event.target.value })}
        placeholder={placeholder ?? t("settings:selectAModel")}
        aria-label={ariaLabel}
        disabled={disabled}
      />
    </div>
  );
}

function withProfileConfigValues(
  configOptions: SelectConfigOption[],
  profile: ProfileFormData,
  requireModelChoice?: boolean,
) {
  return configOptions.map((option) => ({
    ...option,
    currentValue: isModelConfigOption(option)
      ? profile.model || (requireModelChoice ? "" : option.currentValue)
      : profile.config_options?.[option.id] || option.currentValue,
  }));
}

function profileModelOptions(
  models: ModelEntry[],
  modelConfig?: SelectConfigOption,
): ModelSelectorOption[] {
  // ACP config options omit usage multipliers included in the model list.
  const usageByModelId = new Map(
    models
      .filter((model) => typeof model.meta?.copilotUsage === "string")
      .map((model) => [model.id, model.meta!.copilotUsage as string]),
  );
  if (modelConfig) {
    return configOptionToModelOptions(modelConfig).map((option) => ({
      ...option,
      usageMultiplier: option.usageMultiplier ?? usageByModelId.get(option.id),
    }));
  }
  return models.map((model) => ({
    id: model.id,
    name: model.name,
    description: model.description || (model.id !== model.name ? model.id : undefined),
    source: model.source,
    usageMultiplier: usageByModelId.get(model.id),
  }));
}

function pickerChoices({
  models,
  configOptions,
  discovery,
  profile,
  currentModelId,
  disabled,
  goneModelLabel,
  requireModelChoice,
}: ModelPickerProps) {
  const modelConfig = configOptions.find(isModelConfigOption);
  const modelOptions = profileModelOptions(models, discovery ? undefined : modelConfig);
  const fallbackModel = requireModelChoice ? null : modelConfig?.currentValue || currentModelId;
  const currentModel = profile.model || fallbackModel || null;
  const allowCustomModel = Boolean(discovery?.allows_custom_model);
  const modelIsGone = Boolean(
    profile.model && !disabled && !modelOptions.some((m) => m.id === profile.model),
  );
  if (modelIsGone) {
    modelOptions.unshift(goneModelOption(profile.model, allowCustomModel, goneModelLabel));
  }
  return {
    modelOptions,
    currentModel,
    allowCustomModel,
    modelIsUnavailable: modelIsGone && !allowCustomModel,
  };
}

type ModelPickerProps = {
  fieldState?: ProfileFieldState;
  fusion?: ReturnType<typeof useCopilotFusionPicker>;
  requireModelChoice?: boolean;
  profile: ProfileFormData;
  models: ModelEntry[];
  currentModelId: string | undefined;
  configOptions: SelectConfigOption[];
  onChange: (patch: Partial<ProfileFormData>) => void;
  ariaLabel: string;
  placeholder?: string;
  goneModelLabel: string;
  disabled?: boolean;
  configOptionsLoading?: boolean;
  keepOpenOnModelChange?: boolean;
  /** Present only for host-CLI agent types; enables the custom model entry. */
  discovery?: ModelDiscovery;
  /** Resolves a candidate model's provider options without mutating the draft. */
  resolveConfigurationOptions?: ModelConfigSelectorProps["resolveConfigurationOptions"];
  /** Applies the exact model plus its chosen provider options to the draft. */
  onConfigurationApply?: ModelConfigSelectorProps["onConfigurationApply"];
};

export function ModelPicker(props: ModelPickerProps) {
  const {
    profile,
    configOptions,
    onChange,
    ariaLabel,
    placeholder,
    disabled,
    configOptionsLoading,
    keepOpenOnModelChange,
    resolveConfigurationOptions,
    onConfigurationApply,
  } = props;
  const { t } = useTranslation();
  if (profile.provider_kind === "openai_compatible") {
    return (
      <CustomProviderModelInput
        profile={profile}
        onChange={onChange}
        ariaLabel={ariaLabel}
        placeholder={placeholder}
        disabled={disabled}
      />
    );
  }
  const { modelOptions, currentModel, allowCustomModel, modelIsUnavailable } = pickerChoices(props);
  const { option, current, footer, cancel, selectModel } = props.fusion ?? {};
  const choices = option ? [option, ...modelOptions] : modelOptions;
  const selection = current ?? currentModel;
  const previewValue = choices.find((item) => item.id === selection)?.name ?? selection;

  return (
    <div className="space-y-1.5">
      <ModelConfigSelector
        fieldPreview={
          props.fieldState
            ? {
                busy: props.fieldState === "loading",
                content: (
                  <ProfileFieldPreview state={props.fieldState} value={previewValue ?? undefined} />
                ),
              }
            : undefined
        }
        modelOptions={choices}
        currentModel={selection}
        configOptions={
          current ? [] : withProfileConfigValues(configOptions, profile, props.requireModelChoice)
        }
        modelFooter={footer}
        onPickerClose={cancel}
        onModelChange={selectModel ?? ((model) => onChange({ model }))}
        onConfigChange={(configId, value) =>
          onChange({ config_options: { ...(profile.config_options ?? {}), [configId]: value } })
        }
        placeholder={placeholder ?? t("settings:selectAModel")}
        ariaLabel={ariaLabel}
        popoverAlign="start"
        disabled={disabled}
        configOptionsLoading={configOptionsLoading}
        keepOpenOnModelChange={Boolean(option) || keepOpenOnModelChange}
        triggerClassName={modelIsUnavailable ? "text-destructive" : undefined}
        allowCustomModel={allowCustomModel}
        resolveConfigurationOptions={resolveConfigurationOptions}
        onConfigurationApply={onConfigurationApply}
      />
    </div>
  );
}

export function ModePicker({
  profile,
  modes,
  currentModeId,
  onChange,
  disabled,
}: {
  profile: ProfileFormData;
  modes: ModeEntry[];
  currentModeId: string | undefined;
  onChange: (patch: Partial<ProfileFormData>) => void;
  disabled?: boolean;
}) {
  return (
    <ModeCombobox
      value={profile.mode}
      onChange={(value) => onChange({ mode: value })}
      modes={modes}
      currentModeId={currentModeId}
      disabled={disabled}
    />
  );
}

export function modelConfigOptions(modelConfig: ModelConfig): SelectConfigOption[] {
  return usableConfigOptions(
    modelConfig.config_options?.map((option) => ({
      type: option.type,
      id: option.id,
      name: option.name,
      currentValue: option.current_value,
      category: option.category,
      options: option.options,
      catalog: option.catalog,
    })),
  );
}

// ModelFallbackSection renders the no-silent-model-fallback controls inside a
// collapsed disclosure. The explicit fallback remains visible while automatic
// fallback is enabled, but its controls are disabled and its saved value is
// preserved until automatic fallback is turned off again.
// FallbackModelPicker owns the optional fallback row: its attached switch
// tracks whether the user opted in. Checking with no value yet must keep the
// selector visible (empty) until a model is picked, so a transient local flag
// extends the value-derived state.
function FallbackModelPicker({
  profile,
  models,
  configOptions,
  baselineProfile,
  labelCls,
  gapCls,
  disabled,
  onChange,
}: {
  profile: ProfileFormData;
  models: ModelEntry[];
  configOptions: SelectConfigOption[];
  baselineProfile?: ProfileFormData;
  labelCls?: string;
  gapCls: string;
  disabled?: boolean;
  onChange: (patch: Partial<ProfileFormData>) => void;
}) {
  const { t } = useTranslation();
  const [optedIn, setOptedIn] = useState(false);
  const fallbackEnabled = Boolean(profile.fallback_model) || optedIn;
  // The fallback picker must not inherit the START model's current value or
  // config options: an enabled-but-empty fallback shows its placeholder, and
  // selecting a model through the config-option path still lands in
  // fallback_model. Rebuild the options with the fallback's own current value.
  const fallbackConfigOptions = configOptions.map((option) => ({
    ...option,
    currentValue: isModelConfigOption(option)
      ? (profile.fallback_model ?? "")
      : option.currentValue,
  }));
  const fallbackModelOptionId = configOptions.find(isModelConfigOption)?.id;
  return (
    <div
      data-testid="profile-fallback-model-field"
      className={gapCls}
      data-settings-dirty={profileFallbackModelIsDirty(profile, baselineProfile)}
      data-settings-dirty-level="container"
    >
      <div className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-1">
          <SettingsFieldLabel className={labelCls}>
            {t("settings:agentFallback")}
          </SettingsFieldLabel>
          <FallbackOptionHelp kind="explicit" />
        </div>
        <Switch
          checked={fallbackEnabled}
          disabled={disabled}
          onCheckedChange={(checked) => {
            setOptedIn(checked);
            if (!checked) onChange({ fallback_model: "" });
          }}
          aria-label={t("settings:agentFallback")}
        />
      </div>
      {fallbackEnabled && (
        <div className="min-w-0">
          <ModelPicker
            profile={{ ...profile, model: profile.fallback_model ?? "" }}
            models={models}
            currentModelId={profile.fallback_model || undefined}
            configOptions={fallbackConfigOptions}
            onChange={(patch) => {
              if (patch.model !== undefined) {
                onChange({ fallback_model: patch.model });
                return;
              }
              if (patch.config_options && fallbackModelOptionId) {
                const selected = patch.config_options[fallbackModelOptionId];
                if (selected !== undefined) onChange({ fallback_model: selected });
              }
            }}
            ariaLabel={t("settings:agentFallbackAria")}
            placeholder={t("settings:agentFallbackPlaceholder")}
            goneModelLabel={t("settings:fallbackModelUnavailable")}
            disabled={disabled}
          />
        </div>
      )}
      <SettingsFieldDescription>
        {disabled ? t("settings:agentFallbackDisabledHelper") : t("settings:agentFallbackHelper")}
      </SettingsFieldDescription>
    </div>
  );
}

// Auto-fallback (legacy behavior) is mutually exclusive with a per-profile
// fallback model: the toggle switches between the two. Selecting a fallback
// model is only meaningful when auto-fallback is off, because auto-fallback
// already allows the provider to switch to any advertised model — the
// configured fallback would be redundant. Strict mode disables both fallback
// controls while preserving their saved values. Compatible mode keeps the
// legacy explicit/automatic/default order.
export function ModelFallbackSection({
  profile,
  models,
  configOptions,
  baselineProfile,
  disabled = false,
  labelCls,
  gapCls,
  onChange,
}: {
  profile: ProfileFormData;
  models: ModelEntry[];
  configOptions: SelectConfigOption[];
  baselineProfile?: ProfileFormData;
  disabled?: boolean;
  labelCls?: string;
  gapCls: string;
  onChange: (patch: Partial<ProfileFormData>) => void;
}) {
  const { t } = useTranslation();
  const autoFallback = profile.auto_fallback ?? false;
  const requireExactModel = profile.require_exact_model ?? false;
  const isDirty =
    profileAutoFallbackIsDirty(profile, baselineProfile) ||
    profileFallbackModelIsDirty(profile, baselineProfile) ||
    profileRequireExactModelIsDirty(profile, baselineProfile);

  return (
    <ModelFallbackSettingsShell
      autoFallback={autoFallback}
      requireExactModel={requireExactModel}
      strictOption={
        <div className={gapCls}>
          <div className="flex items-center justify-between gap-3">
            <div className="flex min-w-0 items-center gap-1">
              <SettingsFieldLabel className={labelCls}>
                {t("settings:requireExactModel")}
              </SettingsFieldLabel>
              <FallbackOptionHelp kind="strict" />
            </div>
            <Switch
              checked={requireExactModel}
              onCheckedChange={(checked) => onChange({ require_exact_model: checked })}
              aria-label={t("settings:requireExactModel")}
            />
          </div>
          <SettingsFieldDescription>
            {t("settings:requireExactModelHelper")}
          </SettingsFieldDescription>
        </div>
      }
      fallbackModel={profile.fallback_model ?? ""}
      isDirty={isDirty}
      automaticOption={
        <div
          data-testid="profile-auto-fallback-field"
          className={`min-w-0 ${gapCls}`}
          data-settings-dirty={profileAutoFallbackIsDirty(profile, baselineProfile)}
          data-settings-dirty-level="container"
        >
          <div className="flex items-center justify-between gap-3">
            <div className="flex min-w-0 items-center gap-1">
              <SettingsFieldLabel className={labelCls}>
                {t("settings:autoFallback")}
              </SettingsFieldLabel>
              <FallbackOptionHelp kind="automatic" />
            </div>
            <Switch
              checked={autoFallback}
              onCheckedChange={(checked) => onChange({ auto_fallback: checked })}
              disabled={requireExactModel}
              aria-label={t("settings:autoFallback")}
            />
          </div>
          <SettingsFieldDescription>{t("settings:autoFallbackHelper")}</SettingsFieldDescription>
        </div>
      }
      explicitOption={
        <FallbackModelPicker
          profile={profile}
          models={models}
          configOptions={configOptions}
          baselineProfile={baselineProfile}
          labelCls={labelCls}
          gapCls={gapCls}
          disabled={disabled || autoFallback || requireExactModel}
          onChange={onChange}
        />
      }
    />
  );
}
