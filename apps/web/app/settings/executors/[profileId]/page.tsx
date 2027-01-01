/* eslint-disable max-lines -- executor profile edit page owns its complete form composition. */
"use client";

import { removedWorkspaceSlotIDs } from "@/lib/profile-env-slots";

import { SecretOptionsStatus } from "@/components/settings/secret-options-status";

import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { Trans, useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { useRouter } from "@/lib/routing/client-router";
import { runWithNavigationBlockerBypassed } from "@/lib/routing/navigation-guard";
import { Button } from "@kandev/ui/button";
import { Card, CardContent } from "@kandev/ui/card";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import { useExecutorProfileAccess } from "@/hooks/domains/settings/use-executor-profile-access";
import {
  updateExecutorProfile,
  deleteExecutorProfile,
  removeDockerContainer,
} from "@/lib/api/domains/settings-api";
import { useScriptPlaceholders } from "@/hooks/domains/settings/use-script-placeholders";
import { ExecutorAccessGroup } from "@/components/settings/executor-ownership";
import { EnvironmentSetupSection } from "@/components/settings/environment-setup/environment-setup-section";
import { getExecutorDescription } from "@/components/settings/executor-description";
import {
  McpPolicyGroup,
  validateMcpPolicy,
} from "@/components/settings/profile-edit/mcp-policy-card";
import { useEnvVarRows, envVarsToRows } from "@/components/settings/profile-edit/env-vars-card";
import { EnvVarsGroup } from "@/components/settings/profile-edit/env-vars-group";
import { ProfileCredentialsGroups } from "@/components/settings/profile-edit/profile-credentials-groups";
import { ProfileScriptsGroup } from "@/components/settings/profile-edit/profile-scripts-group";
import {
  ProfileIdentityGroup,
  SpritesConnectionStatus,
  SpritesSandboxGroup,
  SpritesTokenRow,
} from "@/components/settings/profile-edit/profile-general-groups";
import { NetworkPoliciesGroup } from "@/components/settings/profile-edit/sprites-sections";
import { SpritesInstancesCard } from "@/components/settings/sprites-settings";
import { useSprites } from "@/hooks/domains/settings/use-sprites";
import { RemoteDockerConnectionSection } from "@/components/settings/remote-docker-connection-section";
import { SSHAgentReadinessCard } from "@/components/settings/ssh-agent-readiness-card";
import { SSHTaskDirReclamationCard } from "@/components/settings/ssh-task-dir-reclamation-card";
import { parseSpriteResources } from "@/components/settings/profile-edit/sprite-resources";
import { DockerSections } from "@/components/settings/profile-edit/profile-runtime-sections";
import { useDockerProfileContainers } from "@/components/settings/profile-edit/docker-sections";
import {
  ProfileHeader,
  DeleteProfileGroup,
  DeleteProfileDialog,
  upsertExecutorProfile,
  type SaveStatus,
} from "@/components/settings/profile-edit/profile-edit-page-chrome";
import { ProfileConnectionSettingsAction } from "@/components/settings/profile-edit/profile-connection-settings-action";
import type { ExecutorProfileSavePayload } from "@/components/settings/profile-edit/use-executor-profile-save-contributor";
import {
  useKubernetesProfileConnection,
  useProfileSettingsSave,
} from "@/components/settings/profile-edit/use-profile-settings-save";
import {
  buildProfileEnvVars,
  prepareScriptSaveFields,
  profileSaveValidation,
  type ProfileValidationResult,
} from "@/components/settings/profile-edit/profile-edit-form-helpers";
import { useToast } from "@/components/toast-provider";
import {
  deriveSpritesSecretId,
  hasSpriteGitHubToken,
  getGitIdentityBaseline,
  parseAgentConfigBundles,
  parseNetworkPolicyRules,
  parseRemoteAuthSecrets,
  parseRemoteCredentials,
} from "@/components/settings/profile-edit/executor-profile-baselines";
import type { Executor, ExecutorProfile } from "@/lib/types/http";
import { executorProfileDiscoveryTarget } from "@/lib/settings-discovery/dynamic-targets";
import { buildSaveConfig } from "@/components/settings/profile-edit/serialize-executor-config";
import { useUserNamespacesFormState } from "@/components/settings/profile-edit/use-user-namespaces-form-state";
import { useDockerNetworksFormState } from "@/components/settings/profile-edit/use-docker-networks-form-state";
import { useDockerStorageFormState } from "@/components/settings/profile-edit/use-docker-storage-form-state";
import { useProfileRuntimeFormState } from "@/components/settings/profile-edit/use-profile-runtime-form-state";
import { useGitIdentityState } from "@/components/settings/profile-edit/use-git-identity-state";
import { useProfileRemoteAuthState } from "@/components/settings/profile-edit/use-profile-remote-auth-state";
import { validateLLMProxyProfileBindings } from "@/components/settings/profile-edit/llm-proxy-binding-draft";
import { useProfileSaveWithProxyAck } from "@/components/settings/profile-edit/use-profile-save-with-proxy-ack";
import { KubernetesProfileSections } from "@/components/settings/kubernetes-profile-sections";
import { KubernetesReadOnlyNotice } from "@/components/settings/kubernetes-read-only-notice";
import { KubernetesProfileClusterSection } from "@/components/settings/kubernetes-profile-cluster-section";
import {
  parseKubernetesProfileConfig,
  replaceKubernetesProfileConfig,
} from "@/components/settings/kubernetes-config";
import {
  kubernetesExecutorInvalidFields,
  kubernetesExecutorInvalidReason,
} from "@/components/settings/kubernetes-validation";
import type { SettingsInvalidField } from "@/components/settings/settings-save-provider";
import { PluginExecutorProfilePage } from "@/components/settings/plugin-executor-profile-page";
import {
  useKubernetesAdminAccess,
  useKubernetesDiagnostics,
  useKubernetesSessions,
} from "@/hooks/domains/settings/use-kubernetes-settings";
import {
  SettingsTabs,
  SettingsSegmentedTabsList,
  type SettingsTabOption,
} from "@/components/settings/settings-tabs";
import { useSettingsTab } from "@/hooks/domains/settings/use-settings-tab";
import {
  profileTabsForExecutor,
  type ExecutorProfileEditorType,
  type ExecutorProfileTab,
} from "@/components/settings/profile-edit/profile-tabs";
import { useEnvironmentSetup } from "@/components/settings/environment-setup/use-environment-setup";
import {
  deriveSectionSetup,
  getSetupStatusBadge,
} from "@/components/settings/environment-setup/environment-setup-section-model";
import {
  isValidEnvironmentVariableName,
  profileSaveInvalidFields,
} from "@/components/settings/profile-edit/profile-edit-form-helpers";
import { ProfileSettingsTabPanel } from "@/components/settings/profile-edit/profile-settings-tab-panel";

const EXECUTORS_ROUTE = "/settings/executors";

export default function ProfileEditPage({ profileId }: { profileId: string }) {
  const { t } = useTranslation();
  const router = useRouter();
  const { result, checking } = useExecutorProfileAccess(profileId);

  if (!result) {
    return (
      <Card>
        <CardContent className="py-12 text-center">
          <p className="text-muted-foreground">{t("executors:profileNotFound")}</p>
          <Button className="mt-4 cursor-pointer" onClick={() => router.push(EXECUTORS_ROUTE)}>
            {t("executors:backToExecutors")}
          </Button>
        </CardContent>
      </Card>
    );
  }

  return (
    <div
      className={checking ? "hidden" : "contents"}
      hidden={checking}
      inert={checking}
      aria-busy={checking}
    >
      {result.executor.type === "plugin_remote" ? (
        <PluginExecutorProfilePage
          key={result.profile.id}
          executor={result.executor}
          profile={result.profile}
        />
      ) : (
        <ProfileEditForm
          key={result.profile.id}
          executor={result.executor}
          profile={result.profile}
        />
      )}
    </div>
  );
}

function useProfilePersistence(executor: Executor, profile: ExecutorProfile) {
  const { t } = useTranslation();
  const router = useRouter();
  const { toast } = useToast();
  const appStore = useAppStoreApi();
  const setExecutors = useAppStore((state) => state.setExecutors);
  const [saveStatus, setSaveStatus] = useState<SaveStatus>("idle");
  const [error, setError] = useState<string | null>(null);
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const save = useCallback(
    async (data: ExecutorProfileSavePayload) => {
      setSaveStatus("loading");
      setError(null);
      try {
        const requestPayload = { ...data };
        delete requestPayload.prepare_script;
        const prepareScriptFields =
          data.prepare_script === undefined
            ? undefined
            : prepareScriptSaveFields(data.prepare_script, profile.prepare_script ?? "");
        if (prepareScriptFields?.request !== undefined) {
          requestPayload.prepare_script = prepareScriptFields.request;
        }
        const updated = await updateExecutorProfile(executor.id, profile.id, {
          ...requestPayload,
          removed_workspace_secret_slot_ids: removedWorkspaceSlotIDs(
            profile.env_vars,
            data.env_vars,
          ),
        });
        const savedProfile = {
          ...profile,
          ...data,
          ...updated,
          env_vars: updated.env_vars ?? data.env_vars,
        };
        setSaveStatus("success");
        toast({ title: t("executors:profileSaved"), variant: "success" });
        setExecutors(
          upsertExecutorProfile(appStore.getState().executors.items, executor, savedProfile),
        );
        window.setTimeout(() => setSaveStatus("idle"), 1500);
      } catch (err) {
        const message = err instanceof Error ? err.message : t("executors:failedToSaveProfile");
        setError(message);
        setSaveStatus("error");
        toast({
          title: t("executors:failedToSaveProfile"),
          description: message,
          variant: "error",
        });
        throw err;
      }
    },
    [executor, profile, appStore, setExecutors, toast, t],
  );

  const remove = useCallback(
    async (beforeDelete?: () => Promise<void>) => {
      setDeleting(true);
      try {
        await beforeDelete?.();
        await deleteExecutorProfile(executor.id, profile.id);
        setExecutors(
          appStore
            .getState()
            .executors.items.map((e: Executor) =>
              e.id === executor.id
                ? { ...e, profiles: e.profiles?.filter((p) => p.id !== profile.id) }
                : e,
            ),
        );
        runWithNavigationBlockerBypassed(() => router.push(EXECUTORS_ROUTE));
      } catch {
        setDeleting(false);
        setDeleteDialogOpen(false);
      }
    },
    [executor.id, profile.id, appStore, setExecutors, router],
  );

  return { saveStatus, error, deleting, deleteDialogOpen, setDeleteDialogOpen, save, remove };
}

function useProfileDelete(
  persistence: ReturnType<typeof useProfilePersistence>,
  relatedContainers: ReturnType<typeof useDockerProfileContainers>,
) {
  return useCallback(
    (options?: { removeRelatedDockerContainers?: boolean }) => {
      const beforeDelete = options?.removeRelatedDockerContainers
        ? async () => {
            await Promise.all(
              relatedContainers.containers.map((container) => removeDockerContainer(container.id)),
            );
            await relatedContainers.refresh();
          }
        : undefined;
      void persistence.remove(beforeDelete);
    },
    [persistence.remove, relatedContainers],
  );
}

export function useProfileFormState(executor: Executor, profile: ExecutorProfile) {
  const { t } = useTranslation();
  const [name, setName] = useState(profile.name);
  const [mcpPolicy, setMcpPolicy] = useState(profile.mcp_policy ?? "");
  const [prepareScript, setPrepareScript] = useState(profile.prepare_script ?? "");
  const [cleanupScript, setCleanupScript] = useState(profile.cleanup_script ?? "");
  const runtime = useProfileRuntimeFormState(executor, profile);
  const userNamespaces = useUserNamespacesFormState(profile.config);
  const dockerNetworks = useDockerNetworksFormState(profile.config);
  const dockerStorage = useDockerStorageFormState(profile.config);
  const { envVarRows, addEnvVar, removeEnvVar, updateEnvVar, resetEnvVars } = useEnvVarRows(
    profile.env_vars,
  );
  const placeholders = useScriptPlaceholders();
  const [spritesSecretId, setSpritesSecretId] = useState<string | null>(() =>
    deriveSpritesSecretId(profile.env_vars),
  );
  const remoteAuth = useProfileRemoteAuthState(profile);
  const gitIdentity = useGitIdentityState(runtime.isRemote, profile);
  const mcpPolicyErrorKey = useMemo(() => validateMcpPolicy(mcpPolicy), [mcpPolicy]);

  const buildEnvVars = useCallback(
    () => buildProfileEnvVars(envVarRows, runtime.isSprites, spritesSecretId),
    [envVarRows, runtime.isSprites, spritesSecretId],
  );

  const prepareDesc = runtime.isRemote
    ? t("executors:prepareScriptDescriptionRemote", { trigger: "{{" })
    : t("executors:prepareScriptDescriptionLocal");

  const reset = useCallback(() => {
    setName(profile.name);
    setMcpPolicy(profile.mcp_policy ?? "");
    setPrepareScript(profile.prepare_script ?? "");
    setCleanupScript(profile.cleanup_script ?? "");
    runtime.resetRuntime();
    userNamespaces.resetUserNamespaces();
    resetEnvVars(profile.env_vars);
    setSpritesSecretId(deriveSpritesSecretId(profile.env_vars));
    remoteAuth.reset();
    gitIdentity.reset();
    dockerNetworks.resetDockerNetworks();
    dockerStorage.resetDockerStorage();
  }, [
    dockerNetworks,
    dockerStorage,
    gitIdentity,
    profile,
    remoteAuth,
    resetEnvVars,
    runtime,
    userNamespaces,
  ]);

  return {
    ...runtime,
    name,
    setName,
    mcpPolicy,
    setMcpPolicy,
    prepareScript,
    setPrepareScript,
    cleanupScript,
    setCleanupScript,
    allowUserNamespaces: userNamespaces.allowUserNamespaces,
    setAllowUserNamespaces: userNamespaces.setAllowUserNamespaces,
    resetUserNamespaces: userNamespaces.resetUserNamespaces,
    ...dockerNetworks,
    ...dockerStorage,
    isLocalDocker: executor.type === "local_docker",
    envVarRows,
    addEnvVar,
    removeEnvVar,
    updateEnvVar,
    placeholders,
    spritesSecretId,
    setSpritesSecretId,
    ...remoteAuth,
    localGitIdentity: gitIdentity.localGitIdentity,
    gitIdentityLoaded: gitIdentity.loaded,
    gitIdentityMode: gitIdentity.gitIdentityMode,
    setGitIdentityMode: gitIdentity.setGitIdentityMode,
    gitUserName: gitIdentity.gitUserName,
    setGitUserName: gitIdentity.setGitUserName,
    gitUserEmail: gitIdentity.gitUserEmail,
    setGitUserEmail: gitIdentity.setGitUserEmail,
    mcpPolicyErrorKey,
    buildEnvVars,
    prepareDesc,
    reset,
  };
}

type ProfileEditSectionsProps = {
  executor: Executor;
  profile: ExecutorProfile;
  form: ReturnType<typeof useProfileFormState>;
  secrets: ReturnType<typeof useSecrets>["items"];
};

function ExecutorConnectionSections({
  executor,
  profile,
  form,
}: Omit<ProfileEditSectionsProps, "secrets">) {
  return (
    <>
      {executor.type === "remote_docker" && <RemoteDockerConnectionSection executor={executor} />}
      {executor.type === "ssh" && (
        <SSHAgentReadinessCard
          executorId={executor.id}
          shell={form.sshShell}
          baselineShell={profile.config?.ssh_shell ?? ""}
          onShellChange={form.setSshShell}
        />
      )}
      {executor.type === "ssh" && (
        <SSHTaskDirReclamationCard
          executor={executor}
          profile={profile}
          enabled={form.sshReclaimTaskDir}
          onEnabledChange={form.setSshReclaimTaskDir}
        />
      )}
    </>
  );
}

function ExecutorSpecificSections({
  executor,
  profile,
  form,
  secrets,
  tab,
}: ProfileEditSectionsProps & { tab: ExecutorProfileTab }) {
  const canManageKubernetes = useKubernetesAdminAccess();
  return (
    <>
      {form.isDocker && (tab === "general" || tab === "advanced") && (
        <DockerSections
          section={tab}
          profile={profile}
          dockerfile={form.dockerfile}
          onDockerfileChange={form.setDockerfile}
          imageTag={form.imageTag}
          onImageTagChange={form.setImageTag}
          remoteExecutorId={executor.type === "remote_docker" ? executor.id : undefined}
          allowsUserNamespaces={form.isLocalDocker}
          allowUserNamespaces={form.allowUserNamespaces}
          onAllowUserNamespacesChange={form.setAllowUserNamespaces}
          networks={form}
          storage={form}
        />
      )}
      {tab === "general" && form.isKubernetes && (
        <KubernetesProfileSections
          form={form.kubernetesProfile}
          baseline={parseKubernetesProfileConfig(profile.config)}
          onChange={form.setKubernetesProfile}
          canManage={canManageKubernetes}
        />
      )}
      {tab === "general" && form.isSprites && form.spritesSecretId && (
        <RunningSprites secretId={form.spritesSecretId} />
      )}
      {tab === "credentials" && form.isRemote && (
        <ProfileCredentials executor={executor} profile={profile} form={form} secrets={secrets} />
      )}
      {tab === "advanced" && form.isSprites && (
        <NetworkPoliciesGroup
          rules={form.networkPolicyRules}
          baselineRules={parseNetworkPolicyRules(profile.config)}
          onRulesChange={form.setNetworkPolicyRules}
        />
      )}
    </>
  );
}

/** The header already says when none run, so the table appears only with sprites or a load error. */
function RunningSprites({ secretId }: { secretId: string }) {
  const { instances, loadFailed } = useSprites(secretId);
  return instances.length > 0 || loadFailed ? <SpritesInstancesCard secretId={secretId} /> : null;
}

function ProfileCredentials({ executor, profile, form, secrets }: ProfileEditSectionsProps) {
  const gitIdentityBaseline = getGitIdentityBaseline(profile, form.localGitIdentity);
  return (
    <ProfileCredentialsGroups
      isRemote
      executorType={executor.type}
      authMode={form.authMode}
      authModeInvalid={form.authModeInvalid}
      baselineAuthMode={form.baselineAuthMode}
      onAuthModeChange={form.setAuthMode}
      selectedIds={form.remoteCredentials}
      baselineSelectedIds={parseRemoteCredentials(profile.config)}
      onChange={form.setRemoteCredentials}
      configBundleIds={form.configBundleIds}
      baselineConfigBundleIds={parseAgentConfigBundles(profile.config)}
      onConfigBundleChange={form.setConfigBundleIds}
      isSSH={form.isSSH}
      agentEnvVars={form.agentEnvVars}
      hasGitHubToken={hasSpriteGitHubToken(form.envVarRows)}
      baselineAgentEnvVars={parseRemoteAuthSecrets(profile.config)}
      onAgentEnvVarChange={form.handleAgentEnvVarChange}
      secrets={secrets}
      gitIdentityMode={form.gitIdentityMode}
      baselineGitIdentityMode={gitIdentityBaseline.mode}
      onGitIdentityModeChange={form.setGitIdentityMode}
      gitUserName={form.gitUserName}
      gitUserEmail={form.gitUserEmail}
      baselineGitUserName={gitIdentityBaseline.userName}
      baselineGitUserEmail={gitIdentityBaseline.userEmail}
      onGitUserNameChange={form.setGitUserName}
      onGitUserEmailChange={form.setGitUserEmail}
      localGitIdentity={form.localGitIdentity}
      llmProxy={llmProxyConfig(form)}
      discoveryTargetId={executorProfileDiscoveryTarget(profile.id, "remote-credentials")}
    />
  );
}

function llmProxyConfig(form: ReturnType<typeof useProfileFormState>) {
  return {
    bindings: form.llmProxyBindings,
    baselineBindings: form.baselineLLMProxyBindings,
    invalid: form.llmProxyInvalid,
    conflict: form.llmProxyConflict,
    onUseObservedConflict: form.useObservedLLMProxyConflict,
    onKeepLocalConflict: form.keepLocalLLMProxyConflict,
    catalog: form.llmProxyCatalog,
    catalogState: form.llmProxyCatalogState,
    retryCatalog: form.retryLLMProxyCatalog,
    referenceStatus: form.llmProxyReferenceStatus,
    disabled: false,
    selectedIds: form.remoteCredentials,
    agentEnvVars: form.agentEnvVars,
    onChange: form.setLLMProxyBinding,
    onRemove: form.removeLLMProxyBinding,
    onClearAll: form.clearLLMProxyBindings,
    onReplaceLegacySelections: form.replaceLegacySelections,
  };
}

function ProfileEditSections({
  executor,
  profile,
  form,
  secrets,
  tab,
  cluster,
}: ProfileEditSectionsProps & { tab: ExecutorProfileTab; cluster: ReactNode }) {
  return (
    <>
      {tab === "general" && (
        <ProfileGeneralSection {...{ executor, profile, form, secrets, cluster }} />
      )}
      {tab === "environment" && (
        <ProfileEnvironmentSection {...{ executor, profile, form, secrets }} />
      )}
      <ExecutorSpecificSections
        executor={executor}
        profile={profile}
        form={form}
        secrets={secrets}
        tab={tab}
      />
      {tab === "advanced" && (
        <McpPolicyGroup
          mcpPolicy={form.mcpPolicy}
          baselinePolicy={profile.mcp_policy ?? ""}
          mcpPolicyErrorKey={form.mcpPolicyErrorKey}
          onPolicyChange={form.setMcpPolicy}
          discoveryTargetId={executorProfileDiscoveryTarget(profile.id, "mcp-policy")}
        />
      )}
    </>
  );
}

function ProfileGeneralSection({
  executor,
  profile,
  form,
  secrets,
  cluster,
}: ProfileEditSectionsProps & { cluster: ReactNode }) {
  return (
    <>
      <ProfileIdentityGroup
        name={form.name}
        baselineName={profile.name}
        onNameChange={form.setName}
        discoveryTargetId={executorProfileDiscoveryTarget(profile.id, "profile-details")}
      >
        {form.isSprites && (
          <SpritesTokenRow
            secretId={form.spritesSecretId}
            baselineSecretId={deriveSpritesSecretId(profile.env_vars)}
            onSecretIdChange={form.setSpritesSecretId}
            secrets={secrets.filter((secret) => secret.owner_kind !== "org")}
            discoveryTargetId={executorProfileDiscoveryTarget(profile.id, "sprites-api-key")}
          />
        )}
      </ProfileIdentityGroup>
      {form.isSprites && (
        <SpritesSandboxGroup
          value={form.spriteResources}
          baseline={parseSpriteResources(profile.config)}
          onChange={form.setSpriteResources}
        />
      )}
      {cluster}
      <ExecutorConnectionSections executor={executor} profile={profile} form={form} />
    </>
  );
}

function ProfileEnvironmentSection({ executor, profile, form, secrets }: ProfileEditSectionsProps) {
  return (
    <>
      <EnvironmentSetupSection
        profileId={profile.id}
        profileName={profile.name}
        executorType={executor.type}
      />
      <EnvVarsGroup
        rows={form.envVarRows}
        baselineRows={envVarsToRows(profile.env_vars)}
        secrets={secrets}
        onAdd={form.addEnvVar}
        onUpdate={form.updateEnvVar}
        onRemove={form.removeEnvVar}
        hiddenKeys={form.isSprites ? ["SPRITES_API_TOKEN"] : undefined}
        hiddenRowNote={
          form.isSprites ? (
            <Trans
              i18nKey="executors:spritesApiTokenSetInGeneral"
              components={{
                general: (
                  <Link
                    href={`/settings/executors/${profile.id}?tab=general#${executorProfileDiscoveryTarget(profile.id, "sprites-api-key")}`}
                  />
                ),
              }}
            />
          ) : undefined
        }
        invalidRowIndex={form.envVarRows.findIndex(
          (row) => row.key.trim() !== "" && !isValidEnvironmentVariableName(row.key.trim()),
        )}
        discoveryTargetId={executorProfileDiscoveryTarget(profile.id, "environment-variables")}
      />
      <ProfileScriptsGroup
        executorType={executor.type}
        shell={form.isSSH ? form.sshShell : undefined}
        profileId={profile.id}
        scripts={{
          isRemote: form.isRemote,
          prepareDescription: form.prepareDesc,
          prepareValue: form.prepareScript,
          prepareBaseline: profile.prepare_script ?? "",
          onPrepareChange: form.setPrepareScript,
          cleanupValue: form.cleanupScript,
          cleanupBaseline: profile.cleanup_script ?? "",
          onCleanupChange: form.setCleanupScript,
          placeholders: form.placeholders,
        }}
      />
    </>
  );
}

function buildProfileSavePayload(
  form: ReturnType<typeof useProfileFormState>,
  profile: ExecutorProfile,
): ExecutorProfileSavePayload {
  const sharedConfig = buildSaveConfig(
    form,
    profile.config,
    {
      baseline: form.baselineAuthMode,
      draft: form.authMode,
    },
    {
      storedRaw: form.llmProxyStoredRaw,
      storedPresent: form.llmProxyStoredPresent,
      baseline: form.baselineLLMProxyBindings,
      draft: form.llmProxyBindings,
    },
  );
  return {
    name: form.name.trim(),
    mcp_policy: form.mcpPolicy || undefined,
    config: form.isKubernetes
      ? replaceKubernetesProfileConfig(sharedConfig, form.kubernetesProfile)
      : sharedConfig,
    prepare_script: prepareScriptSaveFields(form.prepareScript, profile.prepare_script ?? "")
      .revision,
    cleanup_script: form.cleanupScript,
    env_vars: form.buildEnvVars(),
  };
}

function profileEditValidation(
  form: ReturnType<typeof useProfileFormState>,
  canManageKubernetes: boolean,
  t: (key: string) => string,
): ProfileValidationResult | undefined {
  if (form.llmProxyInvalid) {
    return { message: t("executors:llmProxySavedInvalid"), tab: "credentials" };
  }
  const validation = validateLLMProxyProfileBindings({
    bindings: form.llmProxyBindings,
    authMode: form.authMode,
    selectedIds: form.remoteCredentials,
    agentEnvVars: form.agentEnvVars,
    catalog: form.llmProxyCatalog,
    isRemote: form.isRemote,
    referenceStatus: form.llmProxyReferenceStatus,
    conflict: form.llmProxyConflict,
    baseline: form.baselineLLMProxyBindings,
  });
  if (validation)
    return { message: t(`executors:llmProxyError_${validation}`), tab: "credentials" };
  return profileSaveValidation(form, canManageKubernetes, t);
}

function useProfileEditTabs({
  profile,
  tabIds,
  setupState,
  t,
}: {
  profile: ExecutorProfile;
  tabIds: ExecutorProfileTab[];
  setupState: ReturnType<typeof useEnvironmentSetup>;
  t: (key: string) => string;
}) {
  const targetToTab = useMemo(
    () => ({
      [executorProfileDiscoveryTarget(profile.id, "profile-details")]: "general",
      [executorProfileDiscoveryTarget(profile.id, "sprites-api-key")]: "general",
      [executorProfileDiscoveryTarget(profile.id, "environment-variables")]: "environment",
      [executorProfileDiscoveryTarget(profile.id, "prepare-script")]: "environment",
      [executorProfileDiscoveryTarget(profile.id, "mcp-policy")]: "advanced",
      [executorProfileDiscoveryTarget(profile.id, "remote-credentials")]: "credentials",
      [executorProfileDiscoveryTarget(profile.id, "docker")]: "general",
    }),
    [profile.id],
  );
  const { value: activeTab, selectTab } = useSettingsTab({
    tabs: tabIds,
    defaultTab: "general",
    targetToTab,
  });
  const [dirtyTabs, setDirtyTabs] = useState<ReadonlySet<string>>(() => new Set());
  const changeTabDirty = useCallback((tab: string, dirty: boolean) => {
    setDirtyTabs((current) => {
      const hasTab = current.has(tab);
      if (hasTab === dirty) return current;
      const next = new Set(current);
      if (dirty) next.add(tab);
      else next.delete(tab);
      return next;
    });
  }, []);
  const setupBadge = setupState.loaded
    ? getSetupStatusBadge(t, deriveSectionSetup(setupState.snapshot))
    : undefined;
  const tabOptions: SettingsTabOption[] = tabIds.map((tab) => {
    const labelKey =
      tab === "advanced"
        ? "executors:advanced"
        : `executors:profileTab${tab[0].toUpperCase()}${tab.slice(1)}`;
    const label = t(labelKey);
    const dirty = dirtyTabs.has(tab);
    const status = tab === "environment" ? setupBadge : undefined;
    return {
      id: tab,
      label: (
        <span className="inline-flex items-center gap-2">
          {label}
          {dirty && <span aria-hidden="true" className="size-1.5 rounded-full bg-primary" />}
          {status?.tone === "attention" && (
            <span aria-hidden="true" className="size-1.5 rounded-full bg-warning" />
          )}
        </span>
      ),
      ariaLabel: [label, dirty ? t("executors:profileTabHasUnsavedChanges") : "", status?.label]
        .filter(Boolean)
        .join(", "),
    };
  });
  useEffect(() => {
    if (new URLSearchParams(window.location.search).has("setup_script")) {
      selectTab("environment");
    }
  }, [selectTab]);
  return { activeTab, selectTab, tabOptions, changeTabDirty };
}

function useProfileEditValidation({
  form,
  connection,
  canManageKubernetes,
  activeTab,
  selectTab,
  t,
}: {
  form: ReturnType<typeof useProfileFormState>;
  connection: ReturnType<typeof useKubernetesProfileConnection>;
  canManageKubernetes: boolean;
  activeTab: string;
  selectTab: (tab: string) => void;
  t: (key: string) => string;
}) {
  const profileValidation = profileEditValidation(form, canManageKubernetes, t);
  const connectionInvalidReason = form.isKubernetes
    ? kubernetesExecutorInvalidReason(connection.form, canManageKubernetes, t)
    : undefined;
  const connectionFields = form.isKubernetes
    ? kubernetesExecutorInvalidFields(connection.form, canManageKubernetes, t)
    : [];
  const profileFields = connectionFields.length
    ? []
    : profileSaveInvalidFields(form, canManageKubernetes, t);
  const invalidFields: SettingsInvalidField[] = connectionFields.length
    ? connectionFields
    : profileFields;
  const invalidReason = invalidFields.length
    ? undefined
    : (connectionInvalidReason ?? profileValidation?.message);
  const onInvalidSave = useCallback(() => {
    const invalidTab = connectionFields.length ? "general" : profileValidation?.tab;
    if (invalidTab && invalidTab !== activeTab) selectTab(invalidTab);
  }, [activeTab, connectionFields.length, profileValidation?.tab, selectTab]);
  return { invalidReason, invalidFields, onInvalidSave };
}

function ProfileEditForm({ executor, profile }: { executor: Executor; profile: ExecutorProfile }) {
  const { t } = useTranslation();
  const secretOptions = useSecrets("global", undefined, undefined, true);
  const secrets = secretOptions.items;
  const persistence = useProfilePersistence(executor, profile);
  const form = useProfileFormState(executor, profile);
  const canManageKubernetes = useKubernetesAdminAccess();
  const connection = useKubernetesProfileConnection(executor, form.isKubernetes);
  const diagnostics = useKubernetesDiagnostics();
  const sessions = useKubernetesSessions(executor.id, form.isKubernetes);
  const relatedContainers = useDockerProfileContainers(profile.id, form.isDocker);
  const handleDelete = useProfileDelete(persistence, relatedContainers);
  const setupState = useEnvironmentSetup(profile.id, true);
  const tabIds = useMemo(
    () => profileTabsForExecutor(executor.type as ExecutorProfileEditorType),
    [executor.type],
  );
  const tabModel = useProfileEditTabs({ profile, tabIds, setupState, t });
  const { activeTab, selectTab, tabOptions, changeTabDirty } = tabModel;
  const memberReadOnly = form.isKubernetes && !canManageKubernetes;
  const savePayload = buildProfileSavePayload(form, profile);
  const { invalidReason, invalidFields, onInvalidSave } = useProfileEditValidation({
    form,
    connection,
    canManageKubernetes,
    activeTab: tabModel.activeTab,
    selectTab: tabModel.selectTab,
    t,
  });
  const saveProfileWithProxyAck = useProfileSaveWithProxyAck(form, persistence.save);
  const baselineReady = useProfileSettingsSave({
    executorId: executor.id,
    profileId: profile.id,
    payload: savePayload,
    authMode: { draft: form.authMode, baseline: form.baselineAuthMode },
    isKubernetes: form.isKubernetes,
    isRemote: form.isRemote,
    gitIdentityLoaded: form.gitIdentityLoaded,
    canManageKubernetes,
    invalidReason,
    invalidFields,
    onInvalid: onInvalidSave,
    saveProfile: saveProfileWithProxyAck,
    discardProfile: form.reset,
    clearDiagnostics: diagnostics.clear,
    connection,
  });

  return (
    <div className="min-w-0 space-y-6 overflow-x-clip">
      <SettingsTabs tabs={tabOptions} value={activeTab} onValueChange={selectTab}>
        <ProfileHeader
          executor={executor}
          profileName={profile.name}
          description={
            form.isSprites ? (
              <SpritesConnectionStatus secretId={form.spritesSecretId} />
            ) : (
              getExecutorDescription(executor.type)
            )
          }
          tabs={<SettingsSegmentedTabsList ariaLabel={t("executors:profileSettingsTabs")} />}
          actions={<ProfileConnectionSettingsAction executor={executor} />}
        />
        {memberReadOnly && <KubernetesReadOnlyNotice />}
        <SecretOptionsStatus loading={secretOptions.loading} failed={secretOptions.failed} />
        <fieldset
          disabled={!baselineReady || persistence.saveStatus === "loading" || memberReadOnly}
          className="min-w-0"
        >
          <ProfileEditTabPanels
            executor={executor}
            profile={profile}
            form={form}
            secrets={secrets}
            tabIds={tabIds}
            connection={connection}
            diagnostics={diagnostics}
            sessions={sessions}
            memberReadOnly={memberReadOnly}
            canManageKubernetes={canManageKubernetes}
            onDelete={() => persistence.setDeleteDialogOpen(true)}
            onDirtyChange={changeTabDirty}
          />
        </fieldset>
        {persistence.error && <p className="text-sm text-destructive">{persistence.error}</p>}
      </SettingsTabs>
      <DeleteProfileDialog
        open={persistence.deleteDialogOpen}
        onOpenChange={persistence.setDeleteDialogOpen}
        onDelete={handleDelete}
        deleting={persistence.deleting}
        relatedDockerContainerCount={form.isDocker ? relatedContainers.containers.length : 0}
      />
    </div>
  );
}

function ProfileEditTabPanels({
  executor,
  profile,
  form,
  secrets,
  tabIds,
  connection,
  diagnostics,
  sessions,
  memberReadOnly,
  canManageKubernetes,
  onDelete,
  onDirtyChange,
}: {
  executor: Executor;
  profile: ExecutorProfile;
  form: ReturnType<typeof useProfileFormState>;
  secrets: ReturnType<typeof useSecrets>["items"];
  tabIds: ExecutorProfileTab[];
  connection: ReturnType<typeof useKubernetesProfileConnection>;
  diagnostics: ReturnType<typeof useKubernetesDiagnostics>;
  sessions: ReturnType<typeof useKubernetesSessions>;
  memberReadOnly: boolean;
  canManageKubernetes: boolean;
  onDelete: () => void;
  onDirtyChange: (tab: string, dirty: boolean) => void;
}) {
  return tabIds.map((tab) => (
    <ProfileSettingsTabPanel
      key={tab}
      value={tab}
      onDirtyChange={(dirty) => onDirtyChange(tab, dirty)}
    >
      <ProfileEditSections
        executor={executor}
        profile={profile}
        form={form}
        secrets={secrets}
        tab={tab}
        cluster={
          form.isKubernetes && (
            <KubernetesProfileClusterSection
              executor={executor}
              form={form.kubernetesProfile}
              connectionForm={connection.form}
              connectionBaseline={connection.baseline}
              onConnectionChange={connection.setForm}
              canManage={canManageKubernetes}
              diagnosticsState={diagnostics}
              sessionsState={sessions}
            />
          )
        }
      />
      {tab === "general" && <ExecutorAccessGroup executor={executor} profile={profile} />}
      {tab === "advanced" && <DeleteProfileGroup onDelete={onDelete} disabled={memberReadOnly} />}
    </ProfileSettingsTabPanel>
  ));
}
