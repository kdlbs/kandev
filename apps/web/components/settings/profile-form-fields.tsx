"use client";

import { useCallback, useMemo } from "react";
import { Trans, useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import type { SelectConfigOption } from "@/components/model-config-selector";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import type { PermissionKey } from "@/lib/agent-permissions";
import { PermissionToggles } from "@/components/settings/profile-permission-toggles";
import { CLIFlagsField } from "@/components/settings/cli-flags-field";
import { CursorPluginsMCPPreference } from "@/components/settings/cursor-plugins-mcp-preference";
import type { MCPSelectionMode } from "@/lib/types/agent-profile";
import { CursorMCPAuthPreference } from "@/components/settings/cursor-mcp-auth-preference";
import { ProfileAdvancedOptions } from "@/components/settings/profile-advanced-options";
import { CopilotPluginProfileSelection } from "@/components/settings/copilot-plugin-profile-selection";
import { DevinSandboxPreferenceField } from "@/components/settings/devin-sandbox-preference";
import { useProfileFormCapabilities } from "@/components/settings/profile-capability-helpers";
import { useCandidateModelOptions } from "@/hooks/domains/settings/use-candidate-model-options";
import { ProfileSettingsGroups } from "@/components/settings/profile-settings-groups";
import { ProfileCapabilitiesSection } from "@/components/settings/profile-capabilities-row";
import { ModelFallbackSection } from "@/components/settings/profile-model-fields";
import { SettingsFieldLabel } from "@/components/settings/settings-typography";
import type {
  CLIFlag,
  ModelConfig,
  ModelEntry,
  PermissionSetting,
  PassthroughConfig,
  ProfileLaunchSettingsRequest,
} from "@/lib/types/http";

// i18n-exempt: OpenCode environment variable identifiers stay literal.
const OPENCODE_API_KEY_NAME = "OPENCODE_API_KEY";
// i18n-exempt: OpenCode environment variable identifiers stay literal.
const XDG_DATA_HOME_NAME = "XDG_DATA_HOME";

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
  env_vars?: { key: string; value?: string; secret_id?: string }[];
  command_prefix?: string;
  provider_kind?: string;
  cursor_mcp_auth_enabled?: boolean;
  cursor_plugins_mcp_enabled?: boolean;
  /** Request-only explicit inheritance for a new Devin sandbox profile. */
  devin_sandbox_inherited?: boolean;
  mcp_selection_mode?: MCPSelectionMode;
  mcp_selected_servers?: string[];
  copilot_selected_plugins?: string[];
} & Record<PermissionKey, boolean>;

function useProfileCompositionDraft({
  agentName,
  profileId,
  profile,
  onChange,
}: {
  agentName: string;
  profileId?: string;
  profile: ProfileFormData;
  onChange: (patch: Partial<ProfileFormData>) => void;
}) {
  const draftLaunchSettings = useMemo<ProfileLaunchSettingsRequest>(
    () => ({
      mode: profile.mode,
      env_vars: profile.env_vars ?? [],
      cli_flags: profile.cli_flags ?? [],
      command_prefix: profile.command_prefix ?? "",
      ...(profile.copilot_selected_plugins !== undefined
        ? { copilot_selected_plugins: [...profile.copilot_selected_plugins] }
        : {}),
    }),
    [
      profile.mode,
      profile.env_vars,
      profile.cli_flags,
      profile.command_prefix,
      profile.copilot_selected_plugins,
    ],
  );
  const resolveConfigurationOptions = useCandidateModelOptions({
    agentName,
    profileId,
    mode: profile.mode,
    launchSettings: draftLaunchSettings,
  });
  const applyConfiguration = useCallback(
    (selection: { model: string; configOptions: Record<string, string> }) => {
      onChange({
        model: selection.model,
        ...(agentName === "pi-acp" && selection.configOptions.thought_level ? { mode: "" } : {}),
        config_options: { ...profile.config_options, ...selection.configOptions },
      });
    },
    [onChange, profile.config_options, agentName],
  );
  return { resolveConfigurationOptions, applyConfiguration };
}

export type ProfileFormFieldsProps = {
  profile: ProfileFormData;
  baselineProfile?: ProfileFormData;
  onChange: (patch: Partial<ProfileFormData>) => void;
  modelConfig: ModelConfig;
  permissionSettings: Record<string, PermissionSetting>;
  passthroughConfig: PassthroughConfig | null;
  agentName: string;
  agentId?: string;
  copilotDiscoveryDisabled?: boolean;
  cursorMcpAuthSupported?: boolean;
  onRemove?: () => void;
  canRemove?: boolean;
  variant?: "default" | "compact";
  hideNameField?: boolean;
  lockPassthrough?: boolean;
  onModelConfigResolutionPendingChange?: (pending: boolean) => void;
  /** Reports the account's model list once it is verified, otherwise null. */
  onCatalogChange?: (models: ModelEntry[] | null) => void;
  /** Requests a fresh provider catalog before applying a migration carry-over. */
  forceInitialProbe?: boolean;
  /** Keeps the model picker empty until the draft names a model. */
  requireModelChoice?: boolean;
  capabilityProfileId?: string;
  /**
   * When true, the custom-flag list + Add form on CLIFlagsField is
   * hidden. Curated predefined toggles still render. Used by the
   * onboarding flow to keep the first-run UI narrow.
   */
  hideCustomCLIFlags?: boolean;
  /** A row shown below the name, such as Enabled on phones. */
  nameExtra?: React.ReactNode;
  /** Page-owned launch rows: CLI flags, provider, variables and MCP servers. */
  launchRows?: React.ReactNode;
  /** The command preview row, which closes the Launch options group. */
  previewRow?: React.ReactNode;
  /** Reports "Use another model" with no model picked. */
  onFallbackMissingChange?: (missing: boolean) => void;
  /** Shows that error after a save attempt. */
  showFallbackError?: boolean;
};

function NameField({
  profile,
  onChange,
  canRemove,
  onRemove,
  baselineName,
  visible = true,
}: {
  profile: ProfileFormData;
  onChange: (patch: Partial<ProfileFormData>) => void;
  canRemove?: boolean;
  onRemove?: () => void;
  baselineName?: string;
  visible?: boolean;
}) {
  const { t } = useTranslation();
  if (!visible) return null;
  return (
    <div className="flex items-center justify-between gap-4">
      <ProfileNameField
        value={profile.name}
        onChange={(value) => onChange({ name: value })}
        dirty={baselineName !== undefined && profile.name !== baselineName}
      />
      {canRemove && onRemove && (
        <Button size="sm" variant="ghost" className="cursor-pointer" onClick={onRemove}>
          {t("agents:remove")}
        </Button>
      )}
    </div>
  );
}

function CursorProfilePreferences({
  supported,
  profile,
  baselineProfile,
  onChange,
}: {
  supported: boolean;
  profile: ProfileFormData;
  baselineProfile?: ProfileFormData;
  onChange: (patch: Partial<ProfileFormData>) => void;
}) {
  if (!supported) return null;
  return (
    <>
      <CursorMCPAuthPreference
        enabled={profile.cursor_mcp_auth_enabled ?? true}
        savedEnabled={
          baselineProfile === undefined
            ? undefined
            : (baselineProfile.cursor_mcp_auth_enabled ?? true)
        }
        onChange={(enabled) => onChange({ cursor_mcp_auth_enabled: enabled })}
      />
      <CursorPluginsMCPPreference
        enabled={profile.cursor_plugins_mcp_enabled ?? true}
        savedEnabled={
          baselineProfile === undefined
            ? undefined
            : (baselineProfile.cursor_plugins_mcp_enabled ?? true)
        }
        onChange={(enabled) => onChange({ cursor_plugins_mcp_enabled: enabled })}
      />
    </>
  );
}

function savedProfileLaunchSettings(
  baselineProfile?: ProfileFormData,
): ProfileLaunchSettingsRequest | undefined {
  if (!baselineProfile) return undefined;
  return {
    mode: baselineProfile.mode ?? "",
    env_vars: baselineProfile.env_vars ?? [],
    cli_flags: baselineProfile.cli_flags ?? [],
    command_prefix: baselineProfile.command_prefix ?? "",
    ...(baselineProfile.copilot_selected_plugins !== undefined
      ? { copilot_selected_plugins: [...baselineProfile.copilot_selected_plugins] }
      : {}),
  };
}

export type ProfileNameFieldProps = {
  value: string;
  onChange: (value: string) => void;
  dirty?: boolean;
  id?: string;
  testId?: string;
};

export function ProfileNameField({
  value,
  onChange,
  dirty = false,
  id,
  testId = "profile-name-input",
}: ProfileNameFieldProps) {
  const { t } = useTranslation();
  return (
    <div className="flex-1 space-y-2">
      <SettingsFieldLabel htmlFor={id}>{t("agents:profileName")}</SettingsFieldLabel>
      <Input
        id={id}
        data-testid={testId}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={t("agents:defaultProfile")}
        data-settings-dirty={dirty}
      />
    </div>
  );
}

export function useProfileFormModel({
  agentName,
  profile,
  baselineProfile,
  onChange,
  modelConfig,
  capabilityProfileId,
  onModelConfigResolutionPendingChange,
  onCatalogChange,
  forceInitialProbe,
}: Pick<
  ProfileFormFieldsProps,
  | "agentName"
  | "profile"
  | "baselineProfile"
  | "onChange"
  | "modelConfig"
  | "capabilityProfileId"
  | "onModelConfigResolutionPendingChange"
  | "onCatalogChange"
  | "forceInitialProbe"
>) {
  const capabilityResult = useProfileFormCapabilities(agentName, profile, modelConfig, onChange, {
    profileId: capabilityProfileId,
    onPendingChange: onModelConfigResolutionPendingChange,
    onCatalogChange,
    forceInitialProbe,
    savedLaunchSettings: savedProfileLaunchSettings(baselineProfile),
  });
  const composition = useProfileCompositionDraft({
    agentName,
    profileId: capabilityProfileId,
    profile,
    onChange,
  });
  return { capabilityResult, ...composition };
}

export function ProfileFormFields(props: ProfileFormFieldsProps) {
  const {
    profile,
    baselineProfile,
    onChange,
    modelConfig,
    permissionSettings,
    passthroughConfig,
    agentName,
    agentId,
    copilotDiscoveryDisabled = false,
    cursorMcpAuthSupported = false,
    onRemove,
    canRemove = false,
    variant = "default",
    hideNameField = false,
    lockPassthrough = false,
    hideCustomCLIFlags = false,
    requireModelChoice,
    capabilityProfileId,
  } = props;
  const model = useProfileFormModel(props);
  // Everything below is the compact editor used outside the settings pages.
  if (variant !== "compact") return <ProfileSettingsGroups {...props} model={model} />;
  const { capabilityResult, resolveConfigurationOptions, applyConfiguration } = model;

  return (
    <div className="space-y-3">
      <NameField
        profile={profile}
        onChange={onChange}
        canRemove={canRemove}
        onRemove={onRemove}
        baselineName={baselineProfile?.name}
        visible={!hideNameField}
      />

      <ProfileCapabilitiesSection
        profile={profile}
        baselineProfile={baselineProfile}
        onChange={onChange}
        modelConfig={modelConfig}
        agentName={agentName}
        isCompact
        requireModelChoice={requireModelChoice}
        result={capabilityResult}
        resolveConfigurationOptions={resolveConfigurationOptions}
        onConfigurationApply={applyConfiguration}
      />

      <OpenCodeSavedLoginWarning
        visible={
          agentName === "opencode-acp" && capabilityResult.overriddenEnvKey === "OPENCODE_API_KEY"
        }
      />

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
        passthroughConfig={passthroughConfig}
        variant="compact"
        lockPassthrough={lockPassthrough}
        baselineProfile={baselineProfile}
      />

      <CursorProfilePreferences
        supported={cursorMcpAuthSupported}
        profile={profile}
        baselineProfile={baselineProfile}
        onChange={onChange}
      />

      <CopilotProfilePlugins
        agentName={agentName}
        agentId={agentId}
        profile={profile}
        baselineProfile={baselineProfile}
        capabilityProfileId={capabilityProfileId}
        discoveryDisabled={copilotDiscoveryDisabled}
        onChange={onChange}
      />

      <ProfileFormFooter
        profile={profile}
        baselineProfile={baselineProfile}
        onChange={onChange}
        permissionSettings={permissionSettings}
        hideCustomCLIFlags={hideCustomCLIFlags}
        models={capabilityResult.capabilities.models}
        configOptions={capabilityResult.configOptions}
        disableUnverifiedModels={capabilityResult.discoveryState !== "ready"}
      />
    </div>
  );
}

function OpenCodeSavedLoginWarning({ visible }: { visible: boolean }) {
  const { t } = useTranslation();
  if (!visible) return null;

  return (
    <aside
      role="status"
      data-testid="opencode-saved-login-warning"
      className="flex min-w-0 items-start gap-2 rounded-md border border-amber-500/40 bg-amber-500/5 p-3"
    >
      <IconAlertTriangle
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 text-amber-700 dark:text-amber-300"
      />
      <div className="min-w-0 space-y-0.5">
        <p className="text-sm font-medium">{t("agents:opencodeSavedLoginWarningTitle")}</p>
        <p className="break-words text-sm text-muted-foreground">
          <Trans
            i18nKey="agents:opencodeSavedLoginWarningDescription"
            values={{ apiKey: OPENCODE_API_KEY_NAME, dataHome: XDG_DATA_HOME_NAME }}
          >
            <code className="text-xs" />
            <code className="text-xs" />
          </Trans>
        </p>
      </div>
    </aside>
  );
}

function CopilotProfilePlugins({
  agentName,
  agentId,
  profile,
  baselineProfile,
  capabilityProfileId,
  discoveryDisabled,
  onChange,
}: {
  agentName: string;
  agentId?: string;
  profile: ProfileFormData;
  baselineProfile?: ProfileFormData;
  capabilityProfileId?: string;
  discoveryDisabled: boolean;
  onChange: (patch: Partial<ProfileFormData>) => void;
}) {
  if (discoveryDisabled || agentName !== "copilot-acp" || !agentId) return null;
  return (
    <CopilotPluginProfileSelection
      agentId={agentId}
      profileId={capabilityProfileId ?? ""}
      launchSettings={{
        env_vars: profile.env_vars ?? [],
        cli_flags: profile.cli_flags ?? [],
        command_prefix: profile.command_prefix ?? "",
      }}
      selectedPluginIds={profile.copilot_selected_plugins ?? []}
      savedSelectedPluginIds={baselineProfile?.copilot_selected_plugins}
      onSelectedPluginsChange={(copilot_selected_plugins) => onChange({ copilot_selected_plugins })}
    />
  );
}

function ProfileFormFooter({
  profile,
  baselineProfile,
  onChange,
  permissionSettings,
  hideCustomCLIFlags,
  models,
  configOptions,
  disableUnverifiedModels,
}: {
  profile: ProfileFormData;
  baselineProfile?: ProfileFormData;
  onChange: (patch: Partial<ProfileFormData>) => void;
  permissionSettings: Record<string, PermissionSetting>;
  hideCustomCLIFlags: boolean;
  models: ModelEntry[];
  configOptions: SelectConfigOption[];
  disableUnverifiedModels: boolean;
}) {
  return (
    <>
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
          variant="compact"
          hideCustomFlags={hideCustomCLIFlags}
        />
      </div>

      <div className="space-y-1" data-testid="profile-disclosure-stack">
        <ModelFallbackSection
          profile={profile}
          models={models}
          configOptions={configOptions}
          baselineProfile={baselineProfile}
          disabled={disableUnverifiedModels}
          labelCls="text-xs"
          gapCls="space-y-1.5"
          onChange={onChange}
        />

        {!profile.cli_passthrough && (
          <ProfileAdvancedOptions
            profile={profile}
            baselineProfile={baselineProfile}
            onChange={onChange}
          />
        )}
      </div>
    </>
  );
}
