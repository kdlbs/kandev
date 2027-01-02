"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { SettingsRow } from "@/components/settings/settings-group";
import { settingsControlClassName } from "@/components/settings/settings-control";
import {
  unavailableModelChoice,
  unavailableModelPatch,
  type UnavailableModelChoice,
} from "@/components/settings/unavailable-model-choice";
import { isModelConfigOption, type SelectConfigOption } from "@/components/model-config-selector";
import {
  profileAutoFallbackIsDirty,
  profileFallbackModelIsDirty,
  profileRequireExactModelIsDirty,
} from "@/components/settings/profile-capability-helpers";
import { ModelPicker, type ProfileFormData } from "@/components/settings/profile-model-fields";
import type { ModelEntry } from "@/lib/types/http";

/**
 * One choice for an unavailable start model. "Use another model" is kept locally
 * until a model is picked, because the stored fields cannot express it empty.
 */
export function UnavailableModelField({
  profile,
  models,
  configOptions,
  baselineProfile,
  disabled = false,
  showMissingError,
  onMissingChange,
  onChange,
}: {
  profile: ProfileFormData;
  models: ModelEntry[];
  configOptions: SelectConfigOption[];
  baselineProfile?: ProfileFormData;
  disabled?: boolean;
  showMissingError?: boolean;
  onMissingChange?: (missing: boolean) => void;
  onChange: (patch: Partial<ProfileFormData>) => void;
}) {
  const { t } = useTranslation();
  const [pickingAnother, setPickingAnother] = useState(false);
  const stored = unavailableModelChoice(profile);
  const choice = stored === "default" && pickingAnother ? "another" : stored;
  const missing = choice === "another" && !profile.fallback_model;
  useEffect(() => onMissingChange?.(missing), [missing, onMissingChange]);
  const helpers: Record<UnavailableModelChoice, string | undefined> = {
    default: undefined,
    another: t("settings:agentFallbackHelper"),
    auto: t("settings:autoFallbackHelper"),
    stop: t("settings:requireExactModelHelper"),
  };
  return (
    <>
      <SettingsRow
        label={t("agents:ifModelUnavailable")}
        description={helpers[choice]}
        controlId="profile-unavailable-model"
        isDirty={
          profileAutoFallbackIsDirty(profile, baselineProfile) ||
          profileFallbackModelIsDirty(profile, baselineProfile) ||
          profileRequireExactModelIsDirty(profile, baselineProfile)
        }
        control={
          <Select
            value={choice}
            onValueChange={(next) => {
              const value = next as UnavailableModelChoice;
              setPickingAnother(value === "another");
              onChange(unavailableModelPatch(value));
            }}
          >
            <SelectTrigger
              id="profile-unavailable-model"
              className={settingsControlClassName("w-full cursor-pointer")}
              data-testid="profile-unavailable-choice"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="default">{t("agents:unavailableDefault")}</SelectItem>
              <SelectItem value="another">{t("agents:unavailableAnother")}</SelectItem>
              <SelectItem value="auto">{t("agents:unavailableAuto")}</SelectItem>
              <SelectItem value="stop">{t("agents:unavailableStop")}</SelectItem>
            </SelectContent>
          </Select>
        }
      />
      {choice === "another" && (
        <AnotherModelRow
          profile={profile}
          models={models}
          configOptions={configOptions}
          disabled={disabled}
          showError={missing && showMissingError}
          onChange={onChange}
        />
      )}
    </>
  );
}

function AnotherModelRow({
  profile,
  models,
  configOptions,
  disabled,
  showError,
  onChange,
}: {
  profile: ProfileFormData;
  models: ModelEntry[];
  configOptions: SelectConfigOption[];
  disabled: boolean;
  showError?: boolean;
  onChange: (patch: Partial<ProfileFormData>) => void;
}) {
  const { t } = useTranslation();
  const fallbackConfigOptions = configOptions.map((option) => ({
    ...option,
    currentValue: isModelConfigOption(option)
      ? (profile.fallback_model ?? "")
      : option.currentValue,
  }));
  const fallbackModelOptionId = configOptions.find(isModelConfigOption)?.id;
  return (
    <SettingsRow
      data-testid="profile-fallback-model-field"
      label={t("settings:agentFallback")}
      error={showError ? t("agents:unavailableModelRequired") : undefined}
      control={
        <div id="profile-fallback-model" tabIndex={-1} className="w-full min-w-0">
          <ModelPicker
            profile={{ ...profile, model: profile.fallback_model ?? "" }}
            models={models}
            currentModelId={profile.fallback_model || undefined}
            configOptions={fallbackConfigOptions}
            onChange={(patch) => {
              const selected =
                patch.model ??
                (fallbackModelOptionId ? patch.config_options?.[fallbackModelOptionId] : undefined);
              if (selected !== undefined) onChange({ fallback_model: selected });
            }}
            ariaLabel={t("settings:agentFallbackAria")}
            placeholder={t("settings:agentFallbackPlaceholder")}
            goneModelLabel={t("settings:fallbackModelUnavailable")}
            disabled={disabled}
          />
        </div>
      }
    />
  );
}
