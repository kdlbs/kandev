"use client";

import { SecretOptionsStatus } from "@/components/settings/secret-options-status";

import { useCallback, useState, type ComponentProps, type ReactNode } from "react";
import type { CursorMcpProfileSelection } from "@/components/settings/cursor-mcp-profile-selection";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import Link from "@/components/routing/app-link";
import { useParams } from "@/lib/routing/client-router";
import { Button } from "@kandev/ui/button";
import { Card, CardContent } from "@kandev/ui/card";
import { Alert, AlertDescription, AlertTitle } from "@kandev/ui/alert";
import { useToast } from "@/components/toast-provider";
import { useSettingsSaveContributor } from "@/components/settings/settings-save-provider";
import {
  ProfileFormFields,
  type ProfileFormData,
  type ProfileFormFieldsProps,
} from "@/components/settings/profile-form-fields";
import { ProfileLaunchRows } from "@/components/settings/profile-launch-rows";
import { ProfileEnabledRow, ProfilePageHeader } from "@/components/settings/profile-page-header";
import { SettingsDisclosureRow } from "@/components/settings/settings-disclosure-row";
import { useSettingsTargetRegistration } from "@/components/settings/settings-target-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { profilePermissionValues } from "@/lib/agent-permissions";
import { toAgentProfilePatch } from "@/app/settings/agents/[agentId]/agent-save-helpers";
import {
  AgentProfileDeleteConflictDialog,
  AgentProfileDisableConflictDialog,
} from "@/components/settings/agent-profile-delete-dialog";
import { areEnvVarsEqual } from "@/components/settings/profile-edit/profile-env-vars-section";
import {
  errorMessage,
  useProfileEditorState,
  useProfileSave,
  useProfileDeletedHandler,
} from "@/components/settings/agent-profile-page-state";
import { useAgentProfileDelete } from "@/hooks/domains/settings/use-agent-profile-delete";
import {
  profileSaveInvalidReason,
  resolveProfileEditorInvalidReason,
  useProfileDuplicateAction,
} from "@/components/settings/agent-profile-duplicate-action";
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

function ProfilePreviewRow({
  agentName,
  draft,
  secrets,
}: {
  agentName: string;
  draft: AgentProfile;
  secrets: SecretListItem[];
}) {
  const { t } = useTranslation();
  return (
    <SettingsDisclosureRow
      label={t("agents:commandPreview")}
      discoveryTargetId={agentProfileDiscoveryTarget(draft.id, "command-preview")}
      testId="profile-command-preview-row"
    >
      <CommandPreviewCard
        agentName={agentName}
        model={draft.model}
        permissionSettings={{ allow_indexing: draft.allowIndexing }}
        cliPassthrough={draft.cliPassthrough}
        cliFlags={draft.cliFlags ?? []}
        commandPrefix={draft.commandPrefix}
        copilotSelectedPlugins={draft.copilotSelectedPlugins}
        envVars={draft.envVars}
        secrets={secrets}
      />
    </SettingsDisclosureRow>
  );
}

type CursorMcpProps = ComponentProps<typeof CursorMcpProfileSelection>;

function cursorMcpSelection(
  agentId: string,
  draft: AgentProfile,
  savedProfile: AgentProfile,
  updateDraft: (patch: Partial<AgentProfile>) => void,
): CursorMcpProps {
  return {
    agentId,
    profileId: draft.id,
    mode: draft.mcpSelectionMode ?? "inherit",
    selectedServerIds: draft.mcpSelectedServers ?? [],
    savedMode: savedProfile.mcpSelectionMode ?? "inherit",
    savedSelectedServerIds: savedProfile.mcpSelectedServers ?? [],
    onModeChange: (mcpSelectionMode: CursorMcpProps["mode"]) => updateDraft({ mcpSelectionMode }),
    onSelectedServersChange: (mcpSelectedServers: string[]) => updateDraft({ mcpSelectedServers }),
  };
}

function ProfileEditorBody({
  agent,
  draft,
  savedProfile,
  updateDraft,
  modelConfig,
  permissionSettings,
  passthroughConfig,
  secrets,
  initialMcpConfig,
  onToastError,
  onModelConfigResolutionPendingChange,
  enabledRow,
  fallback,
  providerReveal,
  providerInvalid,
}: {
  agent: Agent;
  draft: AgentProfile;
  savedProfile: AgentProfile;
  updateDraft: (patch: Partial<AgentProfile>) => void;
  modelConfig: ModelConfig;
  permissionSettings: Record<string, PermissionSetting>;
  passthroughConfig: PassthroughConfig | null;
  secrets: SecretListItem[];
  initialMcpConfig?: AgentProfileMcpConfig | null;
  onToastError: (error: unknown) => void;
  onModelConfigResolutionPendingChange: (pending: boolean) => void;
  enabledRow?: ReactNode;
  fallback: Pick<ProfileFormFieldsProps, "onFallbackMissingChange" | "showFallbackError">;
  providerReveal: number;
  providerInvalid: boolean;
}) {
  const supportsCursorMcp =
    agent.name === "cursor-acp" || agent.tui_config?.mcp_strategy === "cursor";
  const registerSettings = useSettingsTargetRegistration(
    agentProfileDiscoveryTarget(draft.id, "profile-settings"),
  );
  return (
    <div ref={registerSettings} data-testid="profile-settings">
      <ProfileFormFields
        profile={toProfileFormData(draft, permissionSettings)}
        baselineProfile={toProfileFormData(savedProfile, permissionSettings)}
        onChange={(patch) => updateDraft(toAgentProfilePatch(patch))}
        modelConfig={modelConfig}
        permissionSettings={permissionSettings}
        passthroughConfig={passthroughConfig}
        agentName={agent.name}
        agentId={agent.id}
        capabilityProfileId={savedProfile.id}
        cursorMcpAuthSupported={supportsCursorMcp}
        onModelConfigResolutionPendingChange={onModelConfigResolutionPendingChange}
        lockPassthrough={Boolean(agent.tui_config)}
        hideCustomCLIFlags
        nameExtra={enabledRow}
        {...fallback}
        launchRows={
          <ProfileLaunchRows
            mcp={{
              profileId: draft.id,
              workspaceId: agent.workspace_id,
              supportsMcp: agent.supports_mcp,
              cliPassthrough: draft.cliPassthrough,
              mcpInjection: passthroughConfig?.mcp_injection,
              initialConfig: initialMcpConfig,
              onToastError,
            }}
            cursorMcp={
              supportsCursorMcp
                ? cursorMcpSelection(agent.id, draft, savedProfile, updateDraft)
                : undefined
            }
            flags={{
              hideFusionPreset: agent.name === "copilot-acp" && !draft.cliPassthrough,
              flags: draft.cliFlags ?? [],
              baselineFlags: savedProfile.cliFlags ?? [],
              onChange: (next) => updateDraft({ cliFlags: next }),
              permissionSettings,
              discoveryTargetId: agentProfileDiscoveryTarget(draft.id, "cli-flags"),
            }}
            provider={{ draft, savedProfile, secrets, onChange: updateDraft }}
            envVars={{
              envVars: draft.envVars,
              baselineEnvVars: savedProfile.envVars,
              onChange: updateDraft,
              discoveryTargetId: agentProfileDiscoveryTarget(draft.id, "environment-variables"),
            }}
            providerReveal={providerReveal}
            providerInvalid={providerInvalid}
          />
        }
        previewRow={<ProfilePreviewRow agentName={agent.name} draft={draft} secrets={secrets} />}
      />
    </div>
  );
}

function profileInvalidFields({
  name,
  fallbackMissing,
  providerInvalidKey,
  t,
}: {
  name: string;
  fallbackMissing: boolean;
  providerInvalidKey: string | undefined;
  t: (key: string) => string;
}) {
  const fields = [];
  if (!name.trim()) {
    fields.push({ elementId: "profile-name-input", message: t("agents:profileNameRequired") });
  }
  if (fallbackMissing) {
    fields.push({
      elementId: "profile-fallback-model",
      message: t("agents:unavailableModelRequired"),
    });
  }
  if (providerInvalidKey === "agents:providerBaseUrlInvalid") {
    fields.push({ elementId: "profile-provider-base-url", message: t(providerInvalidKey) });
  }
  return fields;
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
  const { isMobile } = useResponsiveBreakpoint();
  const [modelConfigResolutionPending, setModelConfigResolutionPending] = useState(false);
  const nativeCodexAvailable = useAppStore((state) => state.features?.codexAppServer ?? false);
  const nativeCodexUnavailable = agent.name === "codex-app-server" && !nativeCodexAvailable;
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
  const [fallbackMissing, setFallbackMissing] = useState(false);
  const [saveAttempted, setSaveAttempted] = useState(false);
  const [providerReveal, setProviderReveal] = useState(0);
  const invalidFields = profileInvalidFields({
    name: draft.name,
    fallbackMissing,
    providerInvalidKey,
    t,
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
      !providerInvalidKey &&
      !fallbackMissing,
    invalidFields,
    onInvalid: () => {
      setSaveAttempted(true);
      if (providerInvalidKey) setProviderReveal((token) => token + 1);
    },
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
  const handleProfileDeleted = useProfileDeletedHandler(agent.id, draft.id);
  const deleteState = useAgentProfileDelete({
    profileId: draft.id,
    onDeleted: handleProfileDeleted,
    toast,
  });
  const { handleDuplicate: handleDuplicateProfile, duplicating } = useProfileDuplicateAction({
    agent,
    draft,
    modelConfigResolutionPending,
    translate: t,
  });

  return (
    <div className="space-y-6">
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
      <ProfilePageHeader
        agentName={agent.name}
        profile={savedProfile}
        enabled={draft.enabled ?? true}
        onEnabledChange={(next) => updateDraft({ enabled: next })}
        onDuplicate={() => void handleDuplicateProfile()}
        duplicating={duplicating}
        disabled={nativeCodexUnavailable}
        deleteOpen={deleteState.showDeleteConfirm}
        onDelete={deleteState.requestDelete}
        onDeleteOpenChange={deleteState.setShowDeleteConfirm}
        onDeleteConfirm={() => void deleteState.handleDeleteProfile()}
      />

      <SecretOptionsStatus loading={secretsLoading} failed={secretsFailed} />
      <fieldset disabled={nativeCodexUnavailable} className="min-w-0 space-y-8">
        <ProfileEditorBody
          agent={agent}
          draft={draft}
          savedProfile={savedProfile}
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
          enabledRow={
            isMobile ? (
              <ProfileEnabledRow
                enabled={draft.enabled ?? true}
                onEnabledChange={(next) => updateDraft({ enabled: next })}
                disabled={nativeCodexUnavailable}
              />
            ) : undefined
          }
          fallback={{
            onFallbackMissingChange: setFallbackMissing,
            showFallbackError: saveAttempted,
          }}
          providerReveal={providerReveal}
          providerInvalid={Boolean(providerInvalidKey)}
        />
      </fieldset>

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
