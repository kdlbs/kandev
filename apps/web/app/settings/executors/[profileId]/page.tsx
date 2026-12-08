"use client";

import { SecretOptionsStatus } from "@/components/settings/secret-options-status";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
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
  listScriptPlaceholders,
} from "@/lib/api/domains/settings-api";
import type { ScriptPlaceholder } from "@/lib/api/domains/settings-api";
import { ExecutorOwnershipCard } from "@/components/settings/executor-ownership";
import { ProfileDetailsCard } from "@/components/settings/profile-edit/profile-details-card";
import { getExecutorDescription } from "@/components/settings/executor-description";
import {
  McpPolicyCard,
  validateMcpPolicy,
} from "@/components/settings/profile-edit/mcp-policy-card";
import {
  EnvVarsCard,
  useEnvVarRows,
  envVarsToRows,
} from "@/components/settings/profile-edit/env-vars-card";
import { ProfileScriptCards } from "@/components/settings/profile-edit/profile-script-cards";
import { RemoteDockerConnectionSection } from "@/components/settings/remote-docker-connection-section";
import { SSHAgentReadinessCard } from "@/components/settings/ssh-agent-readiness-card";
import { SSHTaskDirReclamationCard } from "@/components/settings/ssh-task-dir-reclamation-card";
import { SpritesApiKeyCard } from "@/components/settings/profile-edit/sprites-api-key-card";
import {
  DockerSections,
  SpritesSections,
} from "@/components/settings/profile-edit/profile-runtime-sections";
import { useDockerProfileContainers } from "@/components/settings/profile-edit/docker-sections";
import {
  ProfileHeader,
  ProfileFormActions,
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
  profileSaveInvalidReason,
} from "@/components/settings/profile-edit/profile-edit-form-helpers";
import { useToast } from "@/components/toast-provider";
import {
  deriveSpritesSecretId,
  getGitIdentityBaseline,
  parseAgentConfigBundles,
  parseAuthModeDraft,
  parseNetworkPolicyRules,
  parseRemoteAuthSecrets,
  parseRemoteCredentials,
} from "@/components/settings/profile-edit/executor-profile-baselines";
import { useSettingsDraft } from "@/components/settings/use-settings-draft";
import type { Executor, ExecutorProfile } from "@/lib/types/http";
import type { NetworkPolicyRule } from "@/lib/api/domains/settings-api";
import { executorProfileDiscoveryTarget } from "@/lib/settings-discovery/dynamic-targets";
import { buildSaveConfig } from "@/components/settings/profile-edit/serialize-executor-config";
import { useUserNamespacesFormState } from "@/components/settings/profile-edit/use-user-namespaces-form-state";
import { useDockerNetworksFormState } from "@/components/settings/profile-edit/use-docker-networks-form-state";
import { useDockerStorageFormState } from "@/components/settings/profile-edit/use-docker-storage-form-state";
import { useProfileRuntimeFormState } from "@/components/settings/profile-edit/use-profile-runtime-form-state";
import { useGitIdentityState } from "@/components/settings/profile-edit/use-git-identity-state";
import { KubernetesProfileSections } from "@/components/settings/kubernetes-profile-sections";
import { KubernetesReadOnlyNotice } from "@/components/settings/kubernetes-read-only-notice";
import { KubernetesProfileClusterSection } from "@/components/settings/kubernetes-profile-cluster-section";
import {
  parseKubernetesProfileConfig,
  replaceKubernetesProfileConfig,
} from "@/components/settings/kubernetes-config";
import { kubernetesExecutorInvalidReason } from "@/components/settings/kubernetes-validation";
import { PluginExecutorProfilePage } from "@/components/settings/plugin-executor-profile-page";
import {
  useKubernetesAdminAccess,
  useKubernetesDiagnostics,
  useKubernetesSessions,
} from "@/hooks/domains/settings/use-kubernetes-settings";

const EXECUTORS_ROUTE = "/settings/executors";

function useRemoteAuthState(profile: ExecutorProfile) {
  const authModeDraft = useSettingsDraft(parseAuthModeDraft(profile.config));
  const [networkPolicyRules, setNetworkPolicyRules] = useState<NetworkPolicyRule[]>(() =>
    parseNetworkPolicyRules(profile.config),
  );
  const [remoteCredentials, setRemoteCredentials] = useState<string[]>(() =>
    parseRemoteCredentials(profile.config),
  );
  const [configBundleIds, setConfigBundleIds] = useState<string[]>(() =>
    parseAgentConfigBundles(profile.config),
  );
  const [agentEnvVars, setAgentEnvVars] = useState<Record<string, string | null>>(() =>
    parseRemoteAuthSecrets(profile.config),
  );

  const handleAgentEnvVarChange = useCallback((agentId: string, secretId: string | null) => {
    setAgentEnvVars((prev) => ({ ...prev, [agentId]: secretId }));
  }, []);

  const reset = useCallback(() => {
    authModeDraft.setDraft(authModeDraft.saved);
    setNetworkPolicyRules(parseNetworkPolicyRules(profile.config));
    setRemoteCredentials(parseRemoteCredentials(profile.config));
    setConfigBundleIds(parseAgentConfigBundles(profile.config));
    setAgentEnvVars(parseRemoteAuthSecrets(profile.config));
  }, [authModeDraft, profile.config]);

  const invalidAuthMode = authModeDraft.draft === "invalid";
  const normalizeMode = (value: typeof authModeDraft.draft) => (value === "invalid" ? null : value);
  return {
    authMode: normalizeMode(authModeDraft.draft),
    authModeInvalid: invalidAuthMode,
    baselineAuthMode: normalizeMode(authModeDraft.saved),
    setAuthMode: authModeDraft.setDraft,
    networkPolicyRules,
    setNetworkPolicyRules,
    remoteCredentials,
    setRemoteCredentials,
    configBundleIds,
    setConfigBundleIds,
    agentEnvVars,
    handleAgentEnvVarChange,
    reset,
  };
}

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
        const updated = await updateExecutorProfile(executor.id, profile.id, data);
        setSaveStatus("success");
        toast({ title: t("executors:profileSaved"), variant: "success" });
        setExecutors(upsertExecutorProfile(appStore.getState().executors.items, executor, updated));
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
    [executor, profile.id, appStore, setExecutors, toast, t],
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

function useScriptPlaceholders() {
  const [placeholders, setPlaceholders] = useState<ScriptPlaceholder[]>([]);
  useEffect(() => {
    listScriptPlaceholders()
      .then((res) => setPlaceholders(res.placeholders ?? []))
      .catch(() => {});
  }, []);
  return placeholders;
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
  const remoteAuth = useRemoteAuthState(profile);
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
    authMode: remoteAuth.authMode,
    authModeInvalid: remoteAuth.authModeInvalid,
    baselineAuthMode: remoteAuth.baselineAuthMode,
    setAuthMode: remoteAuth.setAuthMode,
    networkPolicyRules: remoteAuth.networkPolicyRules,
    setNetworkPolicyRules: remoteAuth.setNetworkPolicyRules,
    remoteCredentials: remoteAuth.remoteCredentials,
    setRemoteCredentials: remoteAuth.setRemoteCredentials,
    configBundleIds: remoteAuth.configBundleIds,
    setConfigBundleIds: remoteAuth.setConfigBundleIds,
    agentEnvVars: remoteAuth.agentEnvVars,
    handleAgentEnvVarChange: remoteAuth.handleAgentEnvVarChange,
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

function ExecutorSpecificSections({ executor, profile, form, secrets }: ProfileEditSectionsProps) {
  const gitIdentityBaseline = getGitIdentityBaseline(profile, form.localGitIdentity);
  const canManageKubernetes = useKubernetesAdminAccess();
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
      {form.isSprites && (
        <SpritesApiKeyCard
          secretId={form.spritesSecretId}
          baselineSecretId={deriveSpritesSecretId(profile.env_vars)}
          onSecretIdChange={form.setSpritesSecretId}
          secrets={secrets.filter((secret) => secret.owner_kind !== "org")}
        />
      )}
      {form.isDocker && (
        <DockerSections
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
      {form.isKubernetes && (
        <KubernetesProfileSections
          form={form.kubernetesProfile}
          baseline={parseKubernetesProfileConfig(profile.config)}
          onChange={form.setKubernetesProfile}
          canManage={canManageKubernetes}
        />
      )}
      {form.isRemote && (
        <SpritesSections
          isRemote={form.isRemote}
          isSprites={form.isSprites}
          executorType={executor.type}
          authMode={form.authMode}
          authModeInvalid={form.authModeInvalid}
          baselineAuthMode={form.baselineAuthMode}
          onAuthModeChange={form.setAuthMode}
          secretId={form.spritesSecretId}
          networkRules={form.networkPolicyRules}
          baselineNetworkRules={parseNetworkPolicyRules(profile.config)}
          onNetworkRulesChange={form.setNetworkPolicyRules}
          remoteCredentials={form.remoteCredentials}
          baselineRemoteCredentials={parseRemoteCredentials(profile.config)}
          onRemoteCredentialsChange={form.setRemoteCredentials}
          configBundleIds={form.configBundleIds}
          baselineConfigBundleIds={parseAgentConfigBundles(profile.config)}
          onConfigBundleChange={form.setConfigBundleIds}
          isSSH={form.isSSH}
          agentEnvVars={form.agentEnvVars}
          baselineAgentEnvVars={parseRemoteAuthSecrets(profile.config)}
          onAgentEnvVarChange={form.handleAgentEnvVarChange}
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
          secrets={secrets}
        />
      )}
    </>
  );
}

function ProfileEditSections({ executor, profile, form, secrets }: ProfileEditSectionsProps) {
  return (
    <>
      <ProfileDetailsCard
        name={form.name}
        baselineName={profile.name}
        onNameChange={form.setName}
        discoveryTargetId={executorProfileDiscoveryTarget(profile.id, "profile-details")}
      />
      <ExecutorSpecificSections
        executor={executor}
        profile={profile}
        form={form}
        secrets={secrets}
      />
      <EnvVarsCard
        rows={form.envVarRows}
        baselineRows={envVarsToRows(profile.env_vars)}
        secrets={secrets}
        onAdd={form.addEnvVar}
        onUpdate={form.updateEnvVar}
        onRemove={form.removeEnvVar}
        discoveryTargetId={executorProfileDiscoveryTarget(profile.id, "environment-variables")}
      />
      <ProfileScriptCards
        executorType={executor.type}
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
      <McpPolicyCard
        mcpPolicy={form.mcpPolicy}
        baselinePolicy={profile.mcp_policy ?? ""}
        mcpPolicyErrorKey={form.mcpPolicyErrorKey}
        onPolicyChange={form.setMcpPolicy}
        discoveryTargetId={executorProfileDiscoveryTarget(profile.id, "mcp-policy")}
      />
    </>
  );
}

function buildProfileSavePayload(
  form: ReturnType<typeof useProfileFormState>,
  profile: ExecutorProfile,
): ExecutorProfileSavePayload {
  const sharedConfig = buildSaveConfig(form, profile.config, {
    baseline: form.baselineAuthMode,
    draft: form.authMode,
  });
  return {
    name: form.name.trim(),
    mcp_policy: form.mcpPolicy || undefined,
    config: form.isKubernetes
      ? replaceKubernetesProfileConfig(sharedConfig, form.kubernetesProfile)
      : sharedConfig,
    prepare_script: form.prepareScript,
    cleanup_script: form.cleanupScript,
    env_vars: form.buildEnvVars(),
  };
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
  const spritesTokenMissing = form.isSprites && !form.spritesSecretId;
  const memberReadOnly = form.isKubernetes && !canManageKubernetes;
  const savePayload = buildProfileSavePayload(form, profile);
  const profileInvalidReason = profileSaveInvalidReason(form, canManageKubernetes, t);
  const connectionInvalidReason = form.isKubernetes
    ? kubernetesExecutorInvalidReason(connection.form, canManageKubernetes, t)
    : undefined;
  const invalidReason = connectionInvalidReason ?? profileInvalidReason;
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
    saveProfile: persistence.save,
    discardProfile: form.reset,
    clearDiagnostics: diagnostics.clear,
    connection,
  });

  const handleDelete = (options?: { removeRelatedDockerContainers?: boolean }) => {
    const beforeDelete = options?.removeRelatedDockerContainers
      ? async () => {
          await Promise.all(
            relatedContainers.containers.map((container) => removeDockerContainer(container.id)),
          );
          await relatedContainers.refresh();
        }
      : undefined;
    void persistence.remove(beforeDelete);
  };

  return (
    <div className="min-w-0 space-y-8 overflow-x-clip">
      <ProfileHeader
        executor={executor}
        profileName={profile.name}
        description={getExecutorDescription(executor.type)}
        actions={<ProfileConnectionSettingsAction executor={executor} />}
      />
      {memberReadOnly && <KubernetesReadOnlyNotice />}
      {!executor.is_system && <ExecutorOwnershipCard executor={executor} />}
      <ExecutorOwnershipCard executor={executor} profile={profile} />
      {form.isKubernetes && (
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
      )}
      <SecretOptionsStatus loading={secretOptions.loading} failed={secretOptions.failed} />
      <fieldset
        disabled={!baselineReady || persistence.saveStatus === "loading" || memberReadOnly}
        className="min-w-0 space-y-8"
      >
        <ProfileEditSections executor={executor} profile={profile} form={form} secrets={secrets} />
      </fieldset>
      {spritesTokenMissing && (
        <p className="text-sm text-destructive">{t("executors:spritesApiKeyIsRequired")}</p>
      )}
      {persistence.error && <p className="text-sm text-destructive">{persistence.error}</p>}
      <ProfileFormActions
        onDelete={() => persistence.setDeleteDialogOpen(true)}
        disabled={memberReadOnly}
      />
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
