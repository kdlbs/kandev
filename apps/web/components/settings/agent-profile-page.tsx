"use client";

import { SecretOptionsStatus } from "@/components/settings/secret-options-status";

import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { useParams } from "@/lib/routing/client-router";
import { IconCopy, IconAlertTriangle } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { Alert, AlertDescription, AlertTitle } from "@kandev/ui/alert";
import { Switch } from "@kandev/ui/switch";
import { useToast } from "@/components/toast-provider";
import { useSettingsSaveContributor } from "@/components/settings/settings-save-provider";
import { SettingsCard } from "@/components/settings/settings-card";
import { ProfileFormFields, type ProfileFormData } from "@/components/settings/profile-form-fields";
import { CursorMcpProfileSelection } from "@/components/settings/cursor-mcp-profile-selection";
import { profilePermissionValues } from "@/lib/agent-permissions";
import { toAgentProfilePatch } from "@/app/settings/agents/[agentId]/agent-save-helpers";
import {
  AgentProfileDeleteConflictDialog,
  AgentProfileDisableConflictDialog,
} from "@/components/settings/agent-profile-delete-dialog";
import { DeleteProfileCard } from "@/components/settings/agent-profile-delete-card";
import {
  ProfileEnvVarsSection,
  areEnvVarsEqual,
} from "@/components/settings/profile-edit/profile-env-vars-section";
import {
  errorMessage,
  useProfileEditorState,
  useProfileSave,
  useSyncAgentsToStore,
} from "@/components/settings/agent-profile-page-state";
import { useAgentProfileDelete } from "@/hooks/domains/settings/use-agent-profile-delete";
import {
  profileSaveInvalidReason,
  resolveProfileEditorInvalidReason,
  useProfileDuplicateAction,
} from "@/components/settings/agent-profile-duplicate-action";
import { CustomCLIFlagsCard } from "@/components/settings/cli-flags-field";
import { ProfileEnabledHelp } from "@/components/settings/profile-enabled-help";
import { ProviderSection } from "@/components/settings/profile-edit/provider-section";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { providerConfigInvalidReasonKey } from "@/lib/settings/provider-config-validation";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import type {
  Agent,
  AgentProfile,
  AgentProfileMcpConfig,
  ModelConfig,
  PermissionSetting,
  PassthroughConfig,
} from "@/lib/types/http";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { ProfileConflictReferences } from "@/components/settings/agent-profile-page-state";
import { useAppStore } from "@/components/state-provider";
import { AgentLogo } from "@/components/agent-logo";
import { ProfileMcpConfigCard } from "@/app/settings/agents/[agentId]/profile-mcp-config-card";
import { CommandPreviewCard } from "@/app/settings/agents/[agentId]/profiles/[profileId]/command-preview-card";
import { useAgentProfileSettings } from "@/app/settings/agents/[agentId]/profiles/[profileId]/use-agent-profile-settings";
import { agentProfileDiscoveryTarget } from "@/lib/settings-discovery/dynamic-targets";
import { isHandledApiError } from "@/lib/api/client";
import { DynamicAgentProfileEditor } from "@/components/settings/dynamic-agent-profile-editor";

export {
  ProfileEnvVarsEditor,
  ProfileEnvVarsSection,
} from "@/components/settings/profile-edit/profile-env-vars-section";
export { preserveNewerProfileDraft } from "@/components/settings/agent-profile-page-state";

function toProfileFormData(
  profile: AgentProfile & { devinSandboxInherited?: boolean },
  permissionSettings: Record<string, PermissionSetting>,
): ProfileFormData {
  const pv = profilePermissionValues(profile, permissionSettings);
  return {
    name: profile.name,
    model: profile.model,
    fallback_model: profile.fallbackModel ?? "",
    auto_fallback: profile.autoFallback ?? false,
    require_exact_model: profile.requireExactModel ?? false,
    mode: profile.mode ?? "",
    config_options: profile.configOptions ?? {},
    auto_approve: pv.auto_approve,
    allow_indexing: pv.allow_indexing,
    cli_passthrough: profile.cliPassthrough,
    cursor_mcp_auth_enabled: profile.cursorMcpAuthEnabled ?? true,
    cursor_plugins_mcp_enabled: profile.cursorPluginsMcpEnabled ?? true,
    mcp_selection_mode: profile.mcpSelectionMode ?? "inherit",
    mcp_selected_servers: profile.mcpSelectedServers ?? [],
    copilot_selected_plugins: profile.copilotSelectedPlugins ?? [],
    cli_flags: profile.cliFlags ?? [],
    env_vars: profile.envVars ?? [],
    devin_sandbox_inherited: profile.devinSandboxInherited,
    command_prefix: profile.commandPrefix ?? "",
    provider_kind: profile.providerKind ?? "",
  };
}

type ProfileEditorHeaderProps = {
  agentName: string;
  agentDisplayName: string;
  savedProfileName: string;
  enabled: boolean;
  onEnabledChange: (enabled: boolean) => void;
  onDuplicate: () => void;
  duplicating: boolean;
  unavailable?: boolean;
};

function ProfileEditorHeader({
  agentName,
  agentDisplayName,
  savedProfileName,
  enabled,
  onEnabledChange,
  onDuplicate,
  duplicating,
  unavailable = false,
}: ProfileEditorHeaderProps) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col items-stretch justify-between gap-4 md:flex-row md:items-start">
      <div className="min-w-0">
        <h2 className="text-2xl font-bold flex min-w-0 items-center gap-2 wrap-break-word">
          <AgentLogo agentName={agentName} size={28} className="shrink-0" />
          {agentDisplayName} • {savedProfileName}
        </h2>
        <p className="text-sm text-muted-foreground mt-1">
          {t("agents:agentProfileSettings", { name: agentDisplayName })}
        </p>
      </div>
      <div className="flex w-full flex-wrap items-center justify-between gap-3 md:w-auto md:shrink-0">
        <Button
          variant="outline"
          onClick={onDuplicate}
          data-testid="duplicate-profile-header"
          className={settingsActionClassName("shrink-0")}
          disabled={duplicating || unavailable}
          aria-busy={duplicating}
          title={t("agents:duplicateProfileNamed", { name: savedProfileName })}
        >
          <IconCopy className="h-4 w-4 mr-2" />
          {t("agents:duplicate")}
        </Button>
        <div className="flex shrink-0 items-center gap-2">
          <p className="text-sm font-medium">{t("agents:enabled")}</p>
          <ProfileEnabledHelp />
          <Switch
            checked={enabled}
            onCheckedChange={onEnabledChange}
            data-testid="profile-enabled-toggle"
            aria-label={enabled ? t("agents:disableProfile") : t("agents:enableProfile")}
            disabled={unavailable}
          />
        </div>
      </div>
    </div>
  );
}

type ProfileSettingsCardProps = {
  agent: Agent;
  draft: AgentProfile;
  savedProfile: AgentProfile;
  isDirty: boolean;
  onDraftChange: (patch: Partial<AgentProfile>) => void;
  modelConfig: ModelConfig;
  permissionSettings: Record<string, PermissionSetting>;
  passthroughConfig: PassthroughConfig | null;
  onModelConfigResolutionPendingChange: (pending: boolean) => void;
};

function ProfileSettingsCard({
  agent,
  draft,
  savedProfile,
  isDirty,
  onDraftChange,
  modelConfig,
  permissionSettings,
  passthroughConfig,
  onModelConfigResolutionPendingChange,
}: ProfileSettingsCardProps) {
  const { t } = useTranslation();
  const handleFormChange = (patch: Partial<ProfileFormData>) => {
    onDraftChange(toAgentProfilePatch(patch));
  };
  const supportsCursorMcp =
    agent.name === "cursor-acp" || agent.tui_config?.mcp_strategy === "cursor";

  return (
    <SettingsCard
      isDirty={isDirty}
      discoveryTargetId={agentProfileDiscoveryTarget(draft.id, "profile-settings")}
    >
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <span>{t("agents:profileSettings")}</span>
          {agent.supports_mcp && <Badge variant="secondary">MCP</Badge>}
        </CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        <ProfileFormFields
          profile={toProfileFormData(draft, permissionSettings)}
          baselineProfile={toProfileFormData(savedProfile, permissionSettings)}
          onChange={handleFormChange}
          modelConfig={modelConfig}
          permissionSettings={permissionSettings}
          passthroughConfig={passthroughConfig}
          agentName={agent.name}
          agentId={agent.id}
          capabilityProfileId={savedProfile?.id}
          cursorMcpAuthSupported={
            agent.name === "cursor-acp" || agent.tui_config?.mcp_strategy === "cursor"
          }
          onModelConfigResolutionPendingChange={onModelConfigResolutionPendingChange}
          lockPassthrough={Boolean(agent.tui_config)}
          hideCustomCLIFlags
        />
        {supportsCursorMcp ? (
          <CursorMcpProfileSelection
            agentId={agent.id}
            profileId={draft.id}
            mode={draft.mcpSelectionMode ?? "inherit"}
            selectedServerIds={draft.mcpSelectedServers ?? []}
            savedMode={savedProfile.mcpSelectionMode ?? "inherit"}
            savedSelectedServerIds={savedProfile.mcpSelectedServers ?? []}
            onModeChange={(mcpSelectionMode) => onDraftChange({ mcpSelectionMode })}
            onSelectedServersChange={(mcpSelectedServers) => onDraftChange({ mcpSelectedServers })}
          />
        ) : null}
      </CardContent>
    </SettingsCard>
  );
}

function ProfileEditorBody({
  agent,
  draft,
  savedProfile,
  isDirty,
  updateDraft,
  modelConfig,
  permissionSettings,
  passthroughConfig,
  secrets,
  initialMcpConfig,
  onToastError,
  onModelConfigResolutionPendingChange,
}: {
  agent: Agent;
  draft: AgentProfile;
  savedProfile: AgentProfile;
  isDirty: boolean;
  updateDraft: (patch: Partial<AgentProfile>) => void;
  modelConfig: ModelConfig;
  permissionSettings: Record<string, PermissionSetting>;
  passthroughConfig: PassthroughConfig | null;
  secrets: SecretListItem[];
  initialMcpConfig?: AgentProfileMcpConfig | null;
  onToastError: (error: unknown) => void;
  onModelConfigResolutionPendingChange: (pending: boolean) => void;
}) {
  return (
    <>
      <ProfileSettingsCard
        agent={agent}
        draft={draft}
        savedProfile={savedProfile}
        isDirty={isDirty}
        onDraftChange={updateDraft}
        modelConfig={modelConfig}
        permissionSettings={permissionSettings}
        passthroughConfig={passthroughConfig}
        onModelConfigResolutionPendingChange={onModelConfigResolutionPendingChange}
      />

      <CustomCLIFlagsCard
        hideFusionPreset={agent.name === "copilot-acp" && !draft.cliPassthrough}
        flags={draft.cliFlags ?? []}
        baselineFlags={savedProfile.cliFlags ?? []}
        onChange={(next) => updateDraft({ cliFlags: next })}
        permissionSettings={permissionSettings}
        discoveryTargetId={agentProfileDiscoveryTarget(draft.id, "cli-flags")}
      />

      <ProviderSection
        draft={draft}
        savedProfile={savedProfile}
        secrets={secrets}
        onChange={updateDraft}
      />

      <ProfileEnvVarsSection
        envVars={draft.envVars}
        baselineEnvVars={savedProfile.envVars}
        onChange={updateDraft}
        discoveryTargetId={agentProfileDiscoveryTarget(draft.id, "environment-variables")}
      />

      <CommandPreviewCard
        agentName={agent.name}
        model={draft.model}
        permissionSettings={{ allow_indexing: draft.allowIndexing }}
        cliPassthrough={draft.cliPassthrough}
        cliFlags={draft.cliFlags ?? []}
        commandPrefix={draft.commandPrefix}
        copilotSelectedPlugins={draft.copilotSelectedPlugins}
        envVars={draft.envVars}
        secrets={secrets}
        discoveryTargetId={agentProfileDiscoveryTarget(draft.id, "command-preview")}
      />

      <ProfileMcpConfigCard
        profileId={draft.id}
        workspaceId={agent.workspace_id}
        supportsMcp={agent.supports_mcp}
        cliPassthrough={draft.cliPassthrough}
        mcpInjection={passthroughConfig?.mcp_injection}
        initialConfig={initialMcpConfig}
        onToastError={onToastError}
      />
    </>
  );
}

// eslint-disable-next-line max-lines-per-function
function ProfileEditor({
  agent,
  profile,
  modelConfig,
  permissionSettings,
  passthroughConfig,
  initialMcpConfig,
}: {
  agent: Agent;
  profile: AgentProfile;
  modelConfig: ModelConfig;
  permissionSettings: Record<string, PermissionSetting>;
  passthroughConfig: PassthroughConfig | null;
  initialMcpConfig?: AgentProfileMcpConfig | null;
}) {
  const { t } = useTranslation();
  const { toast } = useToast();
  const [modelConfigResolutionPending, setModelConfigResolutionPending] = useState(false);
  const settingsAgents = useAppStore((state) => state.settingsAgents.items);
  const nativeCodexAvailable = useAppStore((state) => state.features?.codexAppServer ?? false);
  const nativeCodexUnavailable = agent.name === "codex-app-server" && !nativeCodexAvailable;
  const syncAgentsToStore = useSyncAgentsToStore();
  const {
    items: secrets,
    loading: secretsLoading,
    failed: secretsFailed,
  } = useSecrets("global", undefined, undefined, true);
  const {
    draft,
    setDraft,
    savedProfile,
    setSaveStatus,
    isDirty,
    hasExternalConflict,
    markProfileSubmitted,
    acceptProfileSaveResponse,
    discardProfileDraft,
  } = useProfileEditorState(profile, permissionSettings);
  const [profileConflict, setProfileConflict] = useState<ProfileConflictReferences>({
    utilityAgents: [],
    dynamicProfiles: [],
  });
  const updateDraft = useCallback(
    (patch: Partial<AgentProfile>) => {
      setDraft((current) => {
        if (patch.envVars !== undefined && areEnvVarsEqual(patch.envVars, current.envVars)) {
          // envVars unchanged — apply the rest of the patch (if any) but skip envVars.
          const { envVars: _ignored, ...rest } = patch;
          if (Object.keys(rest).length === 0) return current;
          return { ...current, ...rest };
        }
        return { ...current, ...patch };
      });
    },
    [setDraft],
  );
  const handleSave = useProfileSave({
    agent,
    draft,
    savedProfile,
    setSaveStatus,
    markProfileSubmitted,
    acceptProfileSaveResponse,
    toast,
    onProfileConflict: setProfileConflict,
  });
  const providerInvalidKey = providerConfigInvalidReasonKey({
    providerKind: draft.providerKind,
    providerBaseUrl: draft.providerBaseUrl,
    providerApiKeySecretId: draft.providerApiKeySecretId,
    providerApiKeyWorkspaceSlotId: draft.providerApiKeyWorkspaceSlotId,
    providerApiKeyWorkspaceProvided: draft.providerApiKeyWorkspaceProvided,
    model: draft.model,
    cliPassthrough: draft.cliPassthrough,
  });
  useSettingsSaveContributor({
    id: `agent-profile:${draft.id}`,
    revision: JSON.stringify(draft),
    isDirty,
    canSave:
      !nativeCodexUnavailable &&
      Boolean(draft.name.trim()) &&
      !modelConfigResolutionPending &&
      !hasExternalConflict &&
      !providerInvalidKey,
    invalidReason: resolveProfileEditorInvalidReason(
      {
        nativeCodexUnavailable,
        hasExternalConflict,
        profileInvalidReason: profileSaveInvalidReason(draft.name, modelConfigResolutionPending, t),
        providerInvalidReason: providerInvalidKey ? t(providerInvalidKey) : undefined,
      },
      t,
    ),
    save: () => handleSave(),
    discard: discardProfileDraft,
  });
  const deleteState = useAgentProfileDelete({
    profileId: draft.id,
    onDeleted: () => {
      const nextAgents = settingsAgents.map((agentItem) =>
        agentItem.id === agent.id
          ? {
              ...agentItem,
              profiles: agentItem.profiles.filter((saved) => saved.id !== draft.id),
            }
          : agentItem,
      );
      syncAgentsToStore(nextAgents);
      window.location.assign("/settings/agents");
    },
    toast,
  });
  const { handleDuplicate: handleDuplicateProfile, duplicating } = useProfileDuplicateAction({
    agent,
    draft,
    modelConfigResolutionPending,
    translate: t,
  });

  return (
    <div className="space-y-4">
      {nativeCodexUnavailable && (
        <Alert data-testid="native-codex-profile-unavailable">
          <IconAlertTriangle className="h-4 w-4" />
          <AlertTitle>{t("agents:nativeCodexUnavailableTitle")}</AlertTitle>
          <AlertDescription>{t("agents:nativeCodexUnavailable")}</AlertDescription>
        </Alert>
      )}
      {hasExternalConflict ? (
        <Alert variant="destructive" data-testid="profile-external-change-alert">
          <IconAlertTriangle className="h-4 w-4" />
          <AlertTitle>{t("agents:profileExternalChangeTitle")}</AlertTitle>
          <AlertDescription className="flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between">
            <span>{t("agents:profileExternalChangeDescription")}</span>
            <Button
              type="button"
              variant="outline"
              className="min-h-11 shrink-0"
              onClick={discardProfileDraft}
              data-testid="profile-external-change-discard"
            >
              {t("agents:profileExternalChangeDiscard")}
            </Button>
          </AlertDescription>
        </Alert>
      ) : null}
      <ProfileEditorHeader
        agentName={agent.name}
        agentDisplayName={profile.agentDisplayName ?? ""}
        savedProfileName={savedProfile.name}
        enabled={draft.enabled ?? true}
        onEnabledChange={(next) => updateDraft({ enabled: next })}
        onDuplicate={() => void handleDuplicateProfile()}
        duplicating={duplicating}
        unavailable={nativeCodexUnavailable}
      />

      <SecretOptionsStatus loading={secretsLoading} failed={secretsFailed} />
      <fieldset disabled={nativeCodexUnavailable} className="min-w-0 space-y-8">
        <ProfileEditorBody
          agent={agent}
          draft={draft}
          savedProfile={savedProfile}
          isDirty={isDirty}
          updateDraft={updateDraft}
          modelConfig={modelConfig}
          permissionSettings={permissionSettings}
          passthroughConfig={passthroughConfig}
          secrets={secrets}
          initialMcpConfig={initialMcpConfig}
          onToastError={(error) => {
            if (isHandledApiError(error)) return;
            toast({
              title: t("agents:failedToSaveMcpConfig"),
              description: errorMessage(error),
              variant: "error",
            });
          }}
          onModelConfigResolutionPendingChange={setModelConfigResolutionPending}
        />
      </fieldset>

      <DeleteProfileCard
        profile={savedProfile}
        onDelete={deleteState.requestDelete}
        open={deleteState.showDeleteConfirm}
        onOpenChange={deleteState.setShowDeleteConfirm}
        onConfirm={() => void deleteState.handleDeleteProfile()}
      />
      <AgentProfileDisableConflictDialog
        agents={profileConflict.utilityAgents}
        dynamicProfiles={profileConflict.dynamicProfiles}
        onCancel={() => setProfileConflict({ utilityAgents: [], dynamicProfiles: [] })}
        onConfirm={async () => {
          setProfileConflict({ utilityAgents: [], dynamicProfiles: [] });
          await handleSave(true);
        }}
      />
      <AgentProfileDeleteConflictDialog
        conflict={deleteState.conflict}
        profileName={savedProfile.name}
        onOpenChange={(open) => {
          if (!open && !deleteState.isBusy) deleteState.clearConflict();
        }}
        onConfirm={deleteState.handleConflictConfirm}
        isBusy={deleteState.isBusy}
        archiveProgress={deleteState.archiveProgress}
        failedTaskIds={deleteState.failedTaskIds}
      />
    </div>
  );
}

export function AgentProfilePage({
  initialMcpConfig,
}: {
  initialMcpConfig?: AgentProfileMcpConfig | null;
}) {
  const { t } = useTranslation();
  const params = useParams();
  const agentParam = Array.isArray(params.agentId) ? params.agentId[0] : params.agentId;
  const profileParam = Array.isArray(params.profileId) ? params.profileId[0] : params.profileId;
  const agentKey = decodeURIComponent(agentParam ?? "");
  const profileId = profileParam ?? "";
  const { agent, profile, modelConfig, permissionSettings, passthroughConfig } =
    useAgentProfileSettings(agentKey, profileId);

  if (!agent || !profile) {
    return (
      <Card>
        <CardContent className="py-12 text-center">
          <p className="text-sm text-muted-foreground">{t("agents:profileNotFound")}</p>
          <Button className="mt-4" asChild>
            <Link href="/settings/agents">{t("agents:backToAgents")}</Link>
          </Button>
        </CardContent>
      </Card>
    );
  }

  if (profile.kind === "dynamic" || agent.name === "dynamic") {
    return <DynamicAgentProfileEditor agent={agent} profile={profile} />;
  }

  return (
    <ProfileEditor
      key={profile.id}
      agent={agent}
      profile={profile}
      modelConfig={modelConfig}
      permissionSettings={permissionSettings}
      passthroughConfig={passthroughConfig}
      initialMcpConfig={initialMcpConfig}
    />
  );
}
