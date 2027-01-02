"use client";

import { areStringSetsEqual } from "@/components/settings/agent-profile-dirty";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";

import { CLIFlagsField } from "@/components/settings/cli-flags-field";
import { CommandPrefixField } from "@/components/settings/command-prefix-field";
import { CopilotPluginProfileSelection } from "@/components/settings/copilot-plugin-profile-selection";
import { CursorMCPAuthPreference } from "@/components/settings/cursor-mcp-auth-preference";
import { CursorPluginsMCPPreference } from "@/components/settings/cursor-plugins-mcp-preference";
import { DevinSandboxPreferenceField } from "@/components/settings/devin-sandbox-preference";
import { OpenCodeSavedLoginWarning } from "@/components/settings/opencode-saved-login-warning";
import { ProfileCapabilitiesSection } from "@/components/settings/profile-capabilities-row";
import { CommandsButton } from "@/components/settings/profile-capability-helpers";
import {
  PassthroughToggle,
  PermissionToggles,
} from "@/components/settings/profile-permission-toggles";
import { settingsControlClassName } from "@/components/settings/settings-control";
import { SettingsDisclosureRow } from "@/components/settings/settings-disclosure-row";
import { SettingsGroup, SettingsRow } from "@/components/settings/settings-group";
import { UnavailableModelField } from "@/components/settings/unavailable-model-field";
import type { ProfileFormData, ProfileFormFieldsProps } from "./profile-form-fields";
import type { useProfileFormModel } from "./profile-form-fields";

type Props = ProfileFormFieldsProps & { model: ReturnType<typeof useProfileFormModel> };

/** The full settings page: Name, Model, Permissions, then Launch options. */
export function ProfileSettingsGroups(props: Props) {
  const { t } = useTranslation();
  const { profile, baselineProfile, onChange, permissionSettings, agentName, model } = props;
  const { capabilityResult, resolveConfigurationOptions, applyConfiguration } = model;
  return (
    <div className="space-y-6">
      {!props.hideNameField && <NameGroup {...props} />}

      <SettingsGroup
        title={t("common:model")}
        action={<CommandsButton commands={capabilityResult.capabilities.commands} />}
        inlineAction
      >
        <ProfileCapabilitiesSection
          profile={profile}
          baselineProfile={baselineProfile}
          onChange={onChange}
          modelConfig={props.modelConfig}
          agentName={agentName}
          isCompact={false}
          requireModelChoice={props.requireModelChoice}
          result={capabilityResult}
          resolveConfigurationOptions={resolveConfigurationOptions}
          onConfigurationApply={applyConfiguration}
        />
        <OpenCodeSavedLoginWarning
          agentName={agentName}
          overriddenEnvKey={capabilityResult.overriddenEnvKey}
        />
        <UnavailableModelField
          profile={profile}
          models={capabilityResult.capabilities.models}
          configOptions={capabilityResult.configOptions}
          baselineProfile={baselineProfile}
          disabled={capabilityResult.discoveryState !== "ready"}
          showMissingError={props.showFallbackError}
          onMissingChange={props.onFallbackMissingChange}
          onChange={onChange}
        />
      </SettingsGroup>

      <SettingsGroup title={t("agents:permissionsGroup")}>
        <DevinSandboxPreferenceField
          agentName={agentName}
          profile={profile}
          smartAvailable={capabilityResult.capabilities.modes.some((mode) => mode.id === "smart")}
          onChange={onChange}
        />
        <PermissionToggles
          agentName={agentName}
          profile={profile}
          onChange={onChange}
          permissionSettings={permissionSettings}
          passthroughConfig={props.passthroughConfig}
          variant="default"
          baselineProfile={baselineProfile}
          hidePassthrough
        />
        <div
          data-settings-dirty={
            Boolean(baselineProfile) &&
            JSON.stringify(profile.cli_flags) !== JSON.stringify(baselineProfile?.cli_flags)
          }
          data-settings-dirty-level="container"
        >
          <CLIFlagsField
            flags={profile.cli_flags}
            onChange={(next) => onChange({ cli_flags: next })}
            permissionSettings={permissionSettings}
            hideCustomFlags={props.hideCustomCLIFlags}
          />
        </div>
      </SettingsGroup>

      <LaunchOptionsGroup {...props} />
    </div>
  );
}

function NameGroup({ profile, baselineProfile, onChange, onRemove, canRemove, nameExtra }: Props) {
  const { t } = useTranslation();
  return (
    <SettingsGroup title={t("agents:profileName")} showHeader={false}>
      <SettingsRow
        label={t("agents:profileName")}
        isDirty={baselineProfile !== undefined && profile.name !== baselineProfile.name}
        control={
          <Input
            id="profile-name-input"
            data-testid="profile-name-input"
            aria-label={t("agents:profileName")}
            className={settingsControlClassName("w-full")}
            value={profile.name}
            onChange={(event) => onChange({ name: event.target.value })}
            placeholder={t("agents:defaultProfile")}
          />
        }
        trailingAction={
          canRemove && onRemove ? (
            <Button size="sm" variant="ghost" className="cursor-pointer" onClick={onRemove}>
              {t("agents:remove")}
            </Button>
          ) : undefined
        }
      />
      {nameExtra}
    </SettingsGroup>
  );
}

function LaunchOptionsGroup(props: Props) {
  const { t } = useTranslation();
  const { profile, onChange, agentName } = props;
  return (
    <SettingsGroup title={t("agents:launchOptionsGroup")}>
      {props.cursorMcpAuthSupported && <CursorPreferences {...props} />}
      <CopilotPluginsRow {...props} />
      {props.launchRows}
      {!profile.cli_passthrough && <CommandPrefixRow {...props} />}
      <PassthroughToggle
        agentName={agentName}
        profile={profile}
        onChange={onChange}
        passthroughConfig={props.passthroughConfig}
        lockPassthrough={props.lockPassthrough}
      />
      {props.previewRow}
    </SettingsGroup>
  );
}

function CommandPrefixRow({ profile, baselineProfile, onChange }: Props) {
  const { t } = useTranslation();
  const prefix = profile.command_prefix ?? "";
  return (
    <SettingsDisclosureRow
      label={t("agents:commandPrefix")}
      summary={prefix || t("agents:launchNone")}
      isDirty={Boolean(baselineProfile) && prefix !== (baselineProfile?.command_prefix ?? "")}
      testId="profile-command-prefix-row"
    >
      <CommandPrefixField
        profile={profile}
        baselineProfile={baselineProfile}
        onChange={onChange}
        hideLabel
      />
    </SettingsDisclosureRow>
  );
}

function CopilotPluginsRow(props: Props) {
  const { t } = useTranslation();
  const { profile, baselineProfile, onChange, agentName, agentId } = props;
  if (props.copilotDiscoveryDisabled || agentName !== "copilot-acp" || !agentId) return null;
  const plugins = profile.copilot_selected_plugins ?? [];
  return (
    <SettingsDisclosureRow
      label={t("agents:copilotPlugins")}
      summary={
        plugins.length
          ? t("settings:mcpSelectedCount", { count: plugins.length })
          : t("agents:launchNone")
      }
      isDirty={
        baselineProfile !== undefined &&
        !areStringSetsEqual(plugins, baselineProfile.copilot_selected_plugins)
      }
      testId="profile-copilot-plugins-row"
    >
      <CopilotPluginProfileSelection
        agentId={agentId}
        profileId={props.capabilityProfileId ?? ""}
        launchSettings={{
          env_vars: profile.env_vars ?? [],
          cli_flags: profile.cli_flags ?? [],
          command_prefix: profile.command_prefix ?? "",
        }}
        selectedPluginIds={plugins}
        savedSelectedPluginIds={baselineProfile?.copilot_selected_plugins}
        onSelectedPluginsChange={(copilot_selected_plugins) =>
          onChange({ copilot_selected_plugins })
        }
      />
    </SettingsDisclosureRow>
  );
}

function CursorPreferences({
  profile,
  baselineProfile,
  onChange,
}: Pick<Props, "profile" | "baselineProfile" | "onChange">) {
  const saved = (value: keyof ProfileFormData) =>
    baselineProfile === undefined
      ? undefined
      : ((baselineProfile[value] as boolean | undefined) ?? true);
  return (
    <div className="space-y-3 py-3">
      <CursorMCPAuthPreference
        enabled={profile.cursor_mcp_auth_enabled ?? true}
        savedEnabled={saved("cursor_mcp_auth_enabled")}
        onChange={(enabled) => onChange({ cursor_mcp_auth_enabled: enabled })}
      />
      <CursorPluginsMCPPreference
        enabled={profile.cursor_plugins_mcp_enabled ?? true}
        savedEnabled={saved("cursor_plugins_mcp_enabled")}
        onChange={(enabled) => onChange({ cursor_plugins_mcp_enabled: enabled })}
      />
    </div>
  );
}
