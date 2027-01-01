"use client";

import { useId, useMemo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconSelector } from "@tabler/icons-react";
import { Label } from "@kandev/ui/label";
import { Combobox, type ComboboxOption } from "@/components/combobox";
import { AgentLogo } from "@/components/agent-logo";
import { cn } from "@/lib/utils";
import type { AgentProfileOption } from "@/lib/state/slices/settings/types";
import { settingsSelectTriggerClassName } from "./settings-control";

export type AgentProfilePickerProps<TProfile extends AgentProfileOption = AgentProfileOption> = {
  profiles: TProfile[];
  value: string;
  onValueChange: (value: string) => void;
  testId: string;
  fallback?: { value: string; label: string };
  unavailableValue?: string;
  unavailableLabel?: string;
  triggerClassName?: string;
  placeholder?: string;
  searchPlaceholder?: string;
  emptyMessage?: string;
  ariaLabel?: string;
  ariaDescribedBy?: string;
  ariaInvalid?: boolean;
  "aria-invalid"?: boolean;
  "aria-describedby"?: string;
  triggerId?: string;
  profileFilter?: (profile: TProfile) => boolean;
  iconTestId?: string;
  /**
   * Marks a listed profile disabled with a reason instead of removing it
   * (e.g. a CLI-passthrough profile a coordinator cannot use). Unlike
   * `profileFilter`, the profile stays visible; return `undefined` to leave
   * it selectable.
   */
  disabledOptionReason?: (profile: TProfile) => string | undefined;
  /** Disables the whole picker (e.g. a reader viewing a coordinator's page). */
  disabled?: boolean;
  /** Groups options without changing their order or eligibility. */
  group?: (profile: TProfile) => string | undefined;
};

type AgentProfilePickerOptionParams<TProfile extends AgentProfileOption> = {
  selectableProfiles: TProfile[];
  fallback?: AgentProfilePickerProps<TProfile>["fallback"];
  hasUnavailableValue: boolean;
  unavailableId: string;
  unavailableLabel?: string;
  disabledOptionReason?: AgentProfilePickerProps<TProfile>["disabledOptionReason"];
  iconTestId: string;
  group?: AgentProfilePickerProps<TProfile>["group"];
  t: ReturnType<typeof useTranslation>["t"];
};

function useAgentProfilePickerOptions<TProfile extends AgentProfileOption>({
  selectableProfiles,
  fallback,
  hasUnavailableValue,
  unavailableId,
  unavailableLabel,
  disabledOptionReason,
  iconTestId,
  group,
  t,
}: AgentProfilePickerOptionParams<TProfile>) {
  return useMemo<ComboboxOption[]>(() => {
    const result: ComboboxOption[] = [];
    if (fallback) result.push({ value: fallback.value, label: fallback.label });
    if (hasUnavailableValue) {
      result.push({
        value: unavailableId,
        label: unavailableLabel ?? t("settings:utilityUnavailableProfile", { name: unavailableId }),
        disabled: true,
        keywords: [unavailableId],
      });
    }
    result.push(
      ...selectableProfiles.map((profile) => {
        const reason = disabledOptionReason?.(profile);
        const label = profile.label || profile.id;
        return {
          value: profile.id,
          label,
          group: group?.(profile),
          keywords: [profile.label, profile.agent_name, profile.model, profile.id].filter(
            (keyword): keyword is string => Boolean(keyword),
          ),
          disabled: Boolean(reason),
          disabledReason: reason,
          renderLabel: () => (
            <AgentProfileOptionLabel
              profile={profile}
              label={label}
              iconTestId={iconTestId}
              disabledReason={reason}
            />
          ),
          renderTriggerLabel: () => (
            <AgentProfileTriggerLabel profile={profile} label={label} iconTestId={iconTestId} />
          ),
        };
      }),
    );
    return result;
  }, [
    disabledOptionReason,
    fallback,
    hasUnavailableValue,
    iconTestId,
    group,
    selectableProfiles,
    t,
    unavailableId,
    unavailableLabel,
  ]);
}

export function agentProfilePickerDetails(profile: AgentProfileOption, label: string) {
  const normalizedLabel = label.toLowerCase();
  const agentName = profile.agent_name.trim();
  const model = profile.model?.trim() ?? "";
  return {
    agentName:
      agentName && !normalizedLabel.includes(agentName.toLowerCase()) ? agentName : undefined,
    model:
      model &&
      model.toLowerCase() !== agentName.toLowerCase() &&
      !normalizedLabel.includes(model.toLowerCase())
        ? model
        : undefined,
  };
}

export function AgentProfileOptionLabel({
  profile,
  label,
  iconTestId,
  disabledReason,
}: {
  profile: AgentProfileOption;
  label: string;
  iconTestId: string;
  disabledReason?: string;
}) {
  const details = agentProfilePickerDetails(profile, label);
  return (
    <span className="flex min-w-0 flex-1 items-center gap-2">
      <span data-testid={iconTestId} className="shrink-0">
        <AgentLogo agentName={profile.agent_name} size={16} className="shrink-0" />
      </span>
      <span className="min-w-0 flex-1 truncate">{label}</span>
      {(details.agentName || details.model || disabledReason) && (
        <span className="ml-auto flex min-w-0 shrink-0 items-center gap-2 text-xs text-muted-foreground">
          {details.agentName && <span className="max-w-28 truncate"> {details.agentName} </span>}
          {details.model && <span className="max-w-32 truncate">{details.model} </span>}
          {disabledReason && <span className="max-w-32 truncate">{disabledReason}</span>}
        </span>
      )}
    </span>
  );
}

export function AgentProfileTriggerLabel({
  profile,
  label,
  iconTestId,
}: {
  profile: AgentProfileOption;
  label: string;
  iconTestId: string;
}) {
  const details = agentProfilePickerDetails(profile, label);
  return (
    <span className="flex min-w-0 flex-1 items-center gap-2">
      <span data-testid={iconTestId} className="shrink-0">
        <AgentLogo agentName={profile.agent_name} size={16} className="shrink-0" />
      </span>
      <span className="min-w-0 flex-1 truncate">{label}</span>
      {details.agentName && (
        <span className="max-w-28 shrink-0 truncate text-xs text-muted-foreground">
          {` ${details.agentName} `}
        </span>
      )}
    </span>
  );
}

export function AgentProfilePicker<TProfile extends AgentProfileOption = AgentProfileOption>({
  profiles,
  value,
  onValueChange,
  testId,
  fallback,
  unavailableValue,
  unavailableLabel,
  triggerClassName,
  placeholder,
  searchPlaceholder,
  emptyMessage,
  ariaLabel,
  ariaDescribedBy,
  ariaInvalid,
  "aria-invalid": ariaInvalidProp,
  "aria-describedby": ariaDescribedByProp,
  triggerId,
  profileFilter,
  iconTestId = "agent-profile-picker-agent-icon",
  disabledOptionReason,
  disabled,
  group,
}: AgentProfilePickerProps<TProfile>) {
  const { t } = useTranslation();
  const selectableProfiles = useMemo(
    () => profiles.filter((profile) => profileFilter?.(profile) ?? true),
    [profileFilter, profiles],
  );
  const selectedProfile = selectableProfiles.find((profile) => profile.id === value);
  const unavailableId = unavailableValue ?? value;
  const hasUnavailableValue = Boolean(
    unavailableId && unavailableId !== fallback?.value && !selectedProfile,
  );

  const options = useAgentProfilePickerOptions({
    selectableProfiles,
    fallback,
    hasUnavailableValue,
    unavailableId,
    unavailableLabel,
    disabledOptionReason,
    iconTestId,
    group,
    t,
  });

  const resolvedValue = value || fallback?.value || "";
  return (
    <Combobox
      options={options}
      value={resolvedValue}
      onValueChange={(nextValue) => {
        if (nextValue === fallback?.value) {
          onValueChange("");
          return;
        }
        if (!nextValue && value && value !== fallback?.value) {
          onValueChange(value);
          return;
        }
        onValueChange(nextValue);
      }}
      placeholder={placeholder ?? t("settings:utilitySelectProfile")}
      searchPlaceholder={searchPlaceholder ?? t("settings:utilitySearchProfiles")}
      emptyMessage={emptyMessage ?? t("settings:utilityNoProfilesFound")}
      ariaLabel={ariaLabel ?? t("settings:utilityAgentProfile")}
      ariaDescribedBy={ariaDescribedBy ?? ariaDescribedByProp}
      ariaInvalid={ariaInvalid ?? ariaInvalidProp}
      testId={testId}
      triggerId={triggerId}
      dropdownTestId={`${testId}-dropdown`}
      triggerClassName={cn(
        settingsSelectTriggerClassName,
        "aria-expanded:bg-muted aria-expanded:text-foreground",
        triggerClassName,
      )}
      className="max-h-[min(60vh,24rem)] max-w-[min(24rem,calc(100vw-2rem))]"
      triggerIcon={<IconSelector className="size-3.5 shrink-0 text-muted-foreground" />}
      selectedOptionFirst={false}
      disabled={disabled}
    />
  );
}

export type AgentProfilePickerFieldProps<TProfile extends AgentProfileOption = AgentProfileOption> =
  AgentProfilePickerProps<TProfile> & { label: ReactNode; description?: ReactNode };

export function AgentProfilePickerField<TProfile extends AgentProfileOption = AgentProfileOption>({
  label,
  description,
  ...pickerProps
}: AgentProfilePickerFieldProps<TProfile>) {
  const triggerId = useId();
  return (
    <div className="space-y-1.5">
      <Label htmlFor={triggerId}>{label}</Label>
      {description && <p className="text-xs text-muted-foreground">{description}</p>}
      <AgentProfilePicker {...pickerProps} triggerId={triggerId} />
    </div>
  );
}
