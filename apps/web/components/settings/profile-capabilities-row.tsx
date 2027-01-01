import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { settingsControlClassName } from "./settings-control";
import { SettingsRow } from "./settings-group";
import { thinkingProfileValue } from "./profile-thinking";
import { useCopilotFusionPicker } from "./copilot-fusion-field";
import type { SelectConfigOption } from "@/components/model-config-selector";
import { ModelConfigResolutionStatus } from "@/components/settings/model-config-resolution-status";
import {
  CapabilityStatusMessage,
  ProfileFieldPreview,
  type ProfileFieldState,
  RefreshCapabilitiesButton,
} from "@/components/settings/profile-capability-status";
import { NoAuthPanel } from "@/components/settings/profile-status-panels";
import {
  CommandsButton,
  findActiveMode,
  profileModeIsDirty,
  profileModelIsDirty,
} from "@/components/settings/profile-capability-helpers";
import { ModelPicker, ModePicker } from "@/components/settings/profile-model-fields";
import { ProfileThinkingPicker } from "./profile-thinking-picker";
import { ModelDiscoveryNote } from "@/components/settings/model-discovery-note";
import { AntigravityRuntimeLabel } from "@/components/settings/antigravity-runtime-label";
import type { ProfileDiscoveryStatus } from "@/hooks/domains/settings/use-profile-model-capabilities";
import type {
  CommandEntry,
  ModelConfig,
  ModeEntry,
  ModelEntry,
  ModelDiscovery,
} from "@/lib/types/http";
import {
  SettingsField,
  SettingsFieldDescription,
  SettingsFieldLabel,
} from "@/components/settings/settings-typography";
import type { ProfileFormData } from "./profile-form-fields";
import type { useProfileFormCapabilities } from "./profile-capability-helpers";

const THOUGHT_LEVEL = "thought_level";
const THINKING_LEVEL_KEY = "agents:thinkingLevel";
const START_MODE_KEY = "agents:startMode";

type CapabilitiesRowProps = {
  fusionTiers?: string[];
  discovery?: ModelDiscovery;
  profile: ProfileFormData;
  models: ModelEntry[];
  modes: ModeEntry[];
  commands: CommandEntry[];
  currentModelId: string | undefined;
  currentModeId: string | undefined;
  status: ModelConfig["status"];
  reasonCode?: string;
  discoveryState: ProfileDiscoveryStatus;
  disableUnverifiedModels: boolean;
  onChange: (patch: Partial<ProfileFormData>) => void;
  isCompact: boolean;
  isLoading: boolean;
  onRefresh: () => Promise<void>;
  error: string | null;
  runtimeVariant?: ModelConfig["runtime_variant"];
  modelConfig: ModelConfig;
  configOptions: SelectConfigOption[];
  configStatus: ModelConfig["status"];
  configReasonCode?: string;
  configError: string | null;
  configIsLoading: boolean;
  onRetryConfig: () => Promise<void>;
  agentName: string;
  requireModelChoice?: boolean;
  baselineProfile?: ProfileFormData;
  resolveConfigurationOptions?: ModelConfigResolver;
  onConfigurationApply?: ModelConfigApply;
  /** Labels above the controls, for dialogs. */
  stacked?: boolean;
};

type ModelConfigResolver = NonNullable<
  import("@/components/model-config-selector").ModelConfigSelectorProps["resolveConfigurationOptions"]
>;
type ModelConfigApply = NonNullable<
  import("@/components/model-config-selector").ModelConfigSelectorProps["onConfigurationApply"]
>;

function CapabilitiesRow(props: CapabilitiesRowProps) {
  if (props.profile.provider_kind === "openai_compatible") {
    return <CapabilitiesRowContent {...props} discoveryState="ready" isLoading={false} />;
  }
  return <CapabilitiesRowContent {...props} />;
}

function StatusOrAuthMessage({
  isCompact,
  agentName,
  status,
  isLoading,
  onRefresh,
  error,
  reasonCode,
  discoveryState,
  runtimeVariant,
}: {
  isCompact: boolean;
  agentName: string;
  status: ModelConfig["status"];
  isLoading: boolean;
  onRefresh: () => Promise<void>;
  error: string | null;
  reasonCode?: string;
  discoveryState: ProfileDiscoveryStatus;
  runtimeVariant?: ModelConfig["runtime_variant"];
}) {
  const { t } = useTranslation();
  if (status === "auth_required" || status === "not_installed") {
    return (
      <NoAuthPanel
        agentName={agentName}
        status={status}
        isLoading={isLoading}
        onRefresh={onRefresh}
        error={error}
        rawError={null}
        runtimeVariant={runtimeVariant}
      />
    );
  }
  if (!isCompact && (discoveryState === "loading" || discoveryState === "ready")) {
    return (
      <span
        role="status"
        className="sr-only"
        data-testid="profile-capability-status"
        data-status={discoveryState}
      >
        {discoveryState === "loading" && t("agents:capabilityProbing")}
      </span>
    );
  }
  const message = <CapabilityStatusMessage status={discoveryState} reasonCode={reasonCode} />;
  if (isCompact || discoveryState !== "failed") return message;
  return (
    <div className="flex items-center gap-2" role="status">
      {message}
      <Button type="button" variant="outline" disabled={isLoading} onClick={() => void onRefresh()}>
        {t("agents:retry")}
      </Button>
    </div>
  );
}

type FieldProps = CapabilitiesRowProps & {
  fieldState?: ProfileFieldState;
};

function ProfileModeControl({
  fieldState,
  agentName,
  profile,
  configOptions,
  modes,
  currentModeId,
  onChange,
  disableUnverifiedModels,
  configIsLoading,
}: FieldProps) {
  const { t } = useTranslation();
  if (fieldState) {
    const thinking = configOptions.find((option) => option.category === THOUGHT_LEVEL);
    const value =
      agentName === "pi-acp"
        ? thinkingProfileValue(profile, thinking?.id ?? THOUGHT_LEVEL)
        : findActiveMode(modes, profile.mode, currentModeId)?.name || profile.mode || currentModeId;
    return (
      <Button
        type="button"
        variant="outline"
        disabled
        aria-busy={fieldState === "loading"}
        role="combobox"
        aria-expanded={false}
        aria-label={t(agentName === "pi-acp" ? THINKING_LEVEL_KEY : START_MODE_KEY)}
        className={settingsControlClassName(
          "w-full justify-between font-normal disabled:opacity-100 aria-busy:border-primary/50",
        )}
      >
        <ProfileFieldPreview state={fieldState} value={value} />
      </Button>
    );
  }
  return agentName === "pi-acp" ? (
    <ProfileThinkingPicker
      profile={profile}
      options={configOptions}
      modes={modes}
      onChange={onChange}
      disabled={disableUnverifiedModels || configIsLoading}
    />
  ) : (
    <ModePicker
      profile={profile}
      modes={modes}
      currentModeId={currentModeId}
      onChange={onChange}
      disabled={disableUnverifiedModels}
    />
  );
}

function showModeField({
  agentName,
  profile,
  modes,
  currentModeId,
  disableUnverifiedModels,
  fieldState,
}: FieldProps) {
  return (
    agentName === "pi-acp" ||
    modes.length > 0 ||
    Boolean(profile.mode || currentModeId) ||
    !disableUnverifiedModels ||
    fieldState !== undefined
  );
}

function ProfileRefresh({
  status,
  fieldState,
  error,
  onRefresh,
  isLoading,
  showMode,
}: FieldProps & { showMode: boolean }) {
  if (status === "auth_required" || status === "not_installed") return null;
  return (
    <div className={`col-start-2 row-start-1 shrink-0 ${showMode ? "md:col-start-3" : ""}`}>
      <RefreshCapabilitiesButton
        onRefresh={onRefresh}
        isLoading={isLoading}
        error={fieldState === "failed" ? null : error}
      />
    </div>
  );
}

function ModelAndModePickers(props: FieldProps) {
  const { t } = useTranslation();
  const {
    agentName,
    profile,
    baselineProfile,
    modes,
    currentModeId,
    disableUnverifiedModels,
    configOptions,
    isCompact,
    isLoading,
    onRefresh,
    discovery,
  } = props;
  const labelCls = isCompact ? "text-xs" : undefined;
  const gapCls = isCompact ? "space-y-1.5" : "space-y-2";
  const isPi = agentName === "pi-acp";
  const activeMode = findActiveMode(modes, profile.mode, currentModeId);
  const showModePicker = showModeField(props);
  const fusion = useCopilotFusionPicker(profile, props.fusionTiers, props.onChange, onRefresh);

  return (
    <div
      className={
        showModePicker
          ? "grid grid-cols-[minmax(0,1fr)_auto] items-end gap-2 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]"
          : "grid grid-cols-[minmax(0,1fr)_auto] items-end gap-2 md:max-w-xl"
      }
      data-testid="profile-capabilities-model-row"
    >
      <div className="min-w-0">
        <div
          className="flex-1 min-w-0 space-y-1.5 sm:space-y-2"
          data-settings-dirty={profileModelIsDirty(profile, baselineProfile)}
          data-settings-dirty-level="container"
        >
          <SettingsFieldLabel className={labelCls}>{t("agents:startModel")}</SettingsFieldLabel>
          <ModelPicker
            fieldState={props.fieldState}
            fusion={fusion}
            requireModelChoice={props.requireModelChoice}
            discovery={discovery}
            profile={profile}
            models={props.models}
            currentModelId={props.currentModelId}
            configOptions={
              isPi
                ? configOptions.filter((option) => option.category !== THOUGHT_LEVEL)
                : configOptions
            }
            onChange={props.onChange}
            ariaLabel={t("settings:startModelAria")}
            goneModelLabel={t("settings:startModelUnavailable")}
            disabled={disableUnverifiedModels}
            configOptionsLoading={props.configIsLoading}
            keepOpenOnModelChange={props.modelConfig.supports_dynamic_models}
            resolveConfigurationOptions={props.resolveConfigurationOptions}
            onConfigurationApply={props.onConfigurationApply}
          />
        </div>
      </div>
      <ModelDiscoveryNote
        discovery={discovery}
        className="col-span-2 min-w-0 self-start break-words md:col-span-1 md:col-start-1 md:row-start-2"
      />
      {showModePicker && (
        <div
          data-testid="profile-mode-field"
          className={`col-span-2 min-w-0 md:col-span-1 md:col-start-2 md:row-start-1 ${gapCls}`}
          data-settings-dirty={profileModeIsDirty(profile, baselineProfile)}
          data-settings-dirty-level="container"
        >
          <SettingsFieldLabel className={labelCls}>
            {t(isPi ? THINKING_LEVEL_KEY : START_MODE_KEY)}
          </SettingsFieldLabel>
          <ProfileModeControl {...props} />
        </div>
      )}
      <ProfileRefresh {...props} showMode={showModePicker} />
      {!isPi && activeMode?.description && (
        <SettingsFieldDescription className="col-span-2 min-w-0 self-start break-words md:col-span-1 md:col-start-2 md:row-start-2">
          {activeMode.description}
        </SettingsFieldDescription>
      )}
      {!isLoading && fusion.recovery}
    </div>
  );
}

function StartModelControl({
  fusion,
  ...props
}: FieldProps & { fusion: ReturnType<typeof useCopilotFusionPicker> }) {
  const { t } = useTranslation();
  const { configOptions, status, isLoading, onRefresh, error } = props;
  const canRefresh = status !== "auth_required" && status !== "not_installed";
  return (
    <div className="flex w-full min-w-0 items-center gap-2">
      <div className="min-w-0 flex-1">
        <ModelPicker
          fieldState={props.fieldState}
          fusion={fusion}
          requireModelChoice={props.requireModelChoice}
          discovery={props.discovery}
          profile={props.profile}
          models={props.models}
          currentModelId={props.currentModelId}
          configOptions={
            props.agentName === "pi-acp"
              ? configOptions.filter((option) => option.category !== THOUGHT_LEVEL)
              : configOptions
          }
          onChange={props.onChange}
          ariaLabel={t("settings:startModelAria")}
          goneModelLabel={t("settings:startModelUnavailable")}
          disabled={props.disableUnverifiedModels}
          configOptionsLoading={props.configIsLoading}
          keepOpenOnModelChange={props.modelConfig.supports_dynamic_models}
          resolveConfigurationOptions={props.resolveConfigurationOptions}
          onConfigurationApply={props.onConfigurationApply}
        />
      </div>
      {canRefresh && (
        <RefreshCapabilitiesButton
          onRefresh={onRefresh}
          isLoading={isLoading}
          error={props.fieldState === "failed" ? null : error}
        />
      )}
    </div>
  );
}

function StackedStartFields(props: FieldProps) {
  const { t } = useTranslation();
  const fusion = useCopilotFusionPicker(
    props.profile,
    props.fusionTiers,
    props.onChange,
    props.onRefresh,
  );
  return (
    <div className="space-y-4" data-testid="profile-capabilities-model-row">
      <SettingsField
        label={t("agents:startModel")}
        helper={props.discovery && <ModelDiscoveryNote discovery={props.discovery} />}
      >
        <StartModelControl {...props} fusion={fusion} />
      </SettingsField>
      {showModeField(props) && (
        <div data-testid="profile-mode-field">
          <SettingsField
            label={t(props.agentName === "pi-acp" ? THINKING_LEVEL_KEY : START_MODE_KEY)}
          >
            <ProfileModeControl {...props} />
          </SettingsField>
        </div>
      )}
      {!props.isLoading && fusion.recovery}
    </div>
  );
}

function StartSelection(props: FieldProps) {
  return props.stacked ? <StackedStartFields {...props} /> : <ModelAndModeRows {...props} />;
}

function ModelAndModeRows(props: FieldProps) {
  const { t } = useTranslation();
  const {
    agentName,
    profile,
    baselineProfile,
    modes,
    currentModeId,
    isLoading,
    onRefresh,
    discovery,
  } = props;
  const isPi = agentName === "pi-acp";
  const activeMode = findActiveMode(modes, profile.mode, currentModeId);
  const fusion = useCopilotFusionPicker(profile, props.fusionTiers, props.onChange, onRefresh);
  return (
    <div className="divide-y divide-border/70" data-testid="profile-capabilities-model-row">
      <SettingsRow
        label={t("agents:startModel")}
        description={
          discovery ? <ModelDiscoveryNote discovery={discovery} className="break-words" /> : null
        }
        isDirty={profileModelIsDirty(profile, baselineProfile)}
        control={<StartModelControl {...props} fusion={fusion} />}
      />
      {showModeField(props) && (
        <SettingsRow
          data-testid="profile-mode-field"
          label={t(isPi ? THINKING_LEVEL_KEY : START_MODE_KEY)}
          description={isPi ? undefined : activeMode?.description}
          isDirty={profileModeIsDirty(profile, baselineProfile)}
          control={
            <div className="w-full min-w-0">
              <ProfileModeControl {...props} />
            </div>
          }
        />
      )}
      {!isLoading && fusion.recovery}
    </div>
  );
}

function fieldState({
  isCompact,
  discoveryState,
  status,
}: CapabilitiesRowProps): ProfileFieldState | undefined {
  if (isCompact || status === "auth_required" || status === "not_installed") return undefined;
  return discoveryState === "loading" || discoveryState === "failed" ? discoveryState : undefined;
}

function CapabilitiesRowContent(props: CapabilitiesRowProps) {
  const {
    commands,
    status,
    reasonCode,
    discoveryState,
    isCompact,
    isLoading,
    onRefresh,
    error,
    runtimeVariant,
    configStatus,
    configReasonCode,
    configError,
    configIsLoading,
    onRetryConfig,
    agentName,
  } = props;
  const gapCls = isCompact ? "space-y-1.5" : "space-y-2";

  return (
    <div className={gapCls}>
      {agentName === "antigravity-acp" && <AntigravityRuntimeLabel variant={runtimeVariant} />}
      {isCompact ? (
        <ModelAndModePickers {...props} fieldState={fieldState(props)} />
      ) : (
        <StartSelection {...props} fieldState={fieldState(props)} />
      )}
      <ModelConfigResolutionStatus
        status={configStatus}
        reasonCode={configReasonCode}
        error={configError}
        isLoading={configIsLoading}
        onRetry={onRetryConfig}
      />
      {isCompact && <CommandsButton commands={commands} />}
      <StatusOrAuthMessage
        isCompact={isCompact}
        agentName={agentName}
        status={status}
        isLoading={isLoading}
        onRefresh={onRefresh}
        error={error}
        reasonCode={reasonCode}
        discoveryState={discoveryState}
        runtimeVariant={runtimeVariant}
      />
    </div>
  );
}

type ProfileCapabilitiesSectionProps = {
  profile: ProfileFormData;
  baselineProfile?: ProfileFormData;
  onChange: (patch: Partial<ProfileFormData>) => void;
  modelConfig: ModelConfig;
  agentName: string;
  isCompact: boolean;
  requireModelChoice?: boolean;
  result: ReturnType<typeof useProfileFormCapabilities>;
  resolveConfigurationOptions?: ModelConfigResolver;
  onConfigurationApply?: ModelConfigApply;
  stacked?: boolean;
};

export function ProfileCapabilitiesSection({
  profile,
  baselineProfile,
  onChange,
  modelConfig,
  agentName,
  isCompact,
  requireModelChoice,
  result,
  resolveConfigurationOptions,
  onConfigurationApply,
  stacked,
}: ProfileCapabilitiesSectionProps) {
  const {
    capabilities,
    configOptions,
    configStatus,
    configError,
    configIsLoading,
    refreshModelConfig,
    refresh,
    discoveryState,
  } = result;
  return (
    <CapabilitiesRow
      fusionTiers={
        agentName === "copilot-acp" && !isCompact && !profile.cli_passthrough
          ? (result.copilotFusionTiers ?? [])
          : undefined
      }
      profile={profile}
      models={capabilities.models}
      discovery={capabilities.discovery}
      modes={capabilities.modes}
      commands={capabilities.commands}
      currentModelId={capabilities.currentModelId}
      currentModeId={capabilities.currentModeId}
      status={capabilities.status}
      reasonCode={capabilities.reasonCode}
      discoveryState={discoveryState}
      disableUnverifiedModels={discoveryState !== "ready"}
      agentName={agentName}
      requireModelChoice={requireModelChoice}
      onChange={onChange}
      isCompact={isCompact}
      isLoading={capabilities.isLoading}
      onRefresh={refresh}
      error={capabilities.error}
      runtimeVariant={capabilities.runtimeVariant}
      modelConfig={modelConfig}
      configOptions={configOptions}
      configStatus={configStatus}
      configReasonCode={result.configReasonCode}
      configError={configError}
      configIsLoading={configIsLoading}
      onRetryConfig={refreshModelConfig}
      baselineProfile={baselineProfile}
      resolveConfigurationOptions={resolveConfigurationOptions}
      onConfigurationApply={onConfigurationApply}
      stacked={stacked}
    />
  );
}
