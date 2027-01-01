"use client";

import { SecretOptionsStatus } from "@/components/settings/secret-options-status";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { executorProfileSettingsPath } from "@/lib/settings/executor-settings-routes";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import { runWithNavigationBlockerBypassed } from "@/lib/routing/navigation-guard";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Card, CardContent } from "@kandev/ui/card";
import { Separator } from "@kandev/ui/separator";
import { useAppStoreApi } from "@/components/state-provider";
import { fetchExecutor } from "@/lib/api/domains/executor-api";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import {
  createExecutorProfile,
  fetchDefaultScripts,
  listScriptPlaceholders,
} from "@/lib/api/domains/settings-api";
import type { ScriptPlaceholder } from "@/lib/api/domains/settings-api";
import { EXECUTOR_ICON_MAP, getExecutorLabel } from "@/lib/executor-icons";
import { useSettingsSaveContributor } from "@/components/settings/settings-save-provider";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { serializeSettingsRevision } from "@/components/settings/settings-save-revision";
import type { SettingsInvalidField } from "@/components/settings/settings-save-provider";
import { ExecutorOwnerChoice } from "@/components/settings/executor-ownership";
import { ProfileDetailsCard } from "@/components/settings/profile-edit/profile-details-card";
import { upsertExecutorProfile } from "@/components/settings/profile-edit/profile-edit-page-chrome";
import {
  McpPolicyCard,
  validateMcpPolicy,
} from "@/components/settings/profile-edit/mcp-policy-card";
import {
  EnvVarsCard,
  useEnvVarRows,
  rowsToEnvVars,
} from "@/components/settings/profile-edit/env-vars-card";
import { ScriptCard } from "@/components/settings/profile-edit/script-card";
import {
  DockerfileBuildCard,
  UserNamespacesCard,
  type DockerBuildSuccess,
} from "@/components/settings/profile-edit/docker-sections";
import { SpritesApiKeyCard } from "@/components/settings/profile-edit/sprites-api-key-card";
import { DockerNetworkCard } from "@/components/settings/profile-edit/docker-network-card";
import { buildProfileConfig } from "@/components/settings/profile-edit/build-create-profile-config";
import { dockerNetworksInvalidReasonKey } from "@/components/settings/profile-edit/build-docker-network-config";
import { useDockerNetworksFormState } from "@/components/settings/profile-edit/use-docker-networks-form-state";
import { SpriteResourcesCard } from "@/components/settings/profile-edit/sprite-resources-card";
import { parseSpriteResources } from "@/components/settings/profile-edit/sprite-resources";
import { NetworkPoliciesCard } from "@/components/settings/profile-edit/sprites-sections";
import { RemoteCredentialsCard } from "@/components/settings/profile-edit/remote-credentials-card";
import {
  remoteCredentialsCardProps,
  useCreateRemoteCredentials,
} from "@/components/settings/profile-edit/use-create-remote-credentials";
import type { ExecutorType, ProfileEnvVar } from "@/lib/types/http";

import { EXECUTOR_TYPE_MAP, executorTypeLabel, type ExecutorTypeInfo } from "./executor-types";
import { RemoteDockerCreatePage } from "./remote-docker-create-page";
import { SSHCreatePage } from "./ssh-create-page";
import { KubernetesCreatePage } from "./kubernetes-create-page";

const EXECUTORS_ROUTE = "/settings/executors";
const SPRITES_TOKEN_KEY = "SPRITES_API_TOKEN";

const DefaultIcon = EXECUTOR_ICON_MAP.local;

function ExecutorTypeIcon({ type }: { type: string }) {
  const Icon = EXECUTOR_ICON_MAP[type] ?? DefaultIcon;
  return <Icon className="h-5 w-5 text-muted-foreground" />;
}

export default function CreateProfilePage({ executorType }: { executorType: string }) {
  const typeInfo = EXECUTOR_TYPE_MAP[executorType];

  if (!typeInfo) {
    return <InvalidTypeFallback />;
  }

  if (executorType === "remote_docker") {
    return <RemoteDockerCreatePage />;
  }
  if (executorType === "ssh") {
    return <SSHCreatePage />;
  }

  if (executorType === "k8s") {
    return <KubernetesCreatePage />;
  }

  return <CreateProfileForm executorType={executorType as ExecutorType} typeInfo={typeInfo} />;
}

function InvalidTypeFallback() {
  const { t } = useTranslation();
  const router = useRouter();
  return (
    <Card>
      <CardContent className="py-12 text-center">
        <p className="text-muted-foreground">{t("executors:unknownExecutorType")}</p>
        <Button className="mt-4 cursor-pointer" onClick={() => router.push(EXECUTORS_ROUTE)}>
          {t("executors:backToExecutors")}
        </Button>
      </CardContent>
    </Card>
  );
}

function CreateProfileHeader({ type, typeInfo }: { type: string; typeInfo: ExecutorTypeInfo }) {
  const { t } = useTranslation();
  const router = useRouter();
  return (
    <>
      <div className="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
        <div className="min-w-0">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <ExecutorTypeIcon type={type} />
            <h2 className="min-w-0 break-words text-2xl font-bold">
              {t("executors:newTypeProfile", { type: executorTypeLabel(typeInfo, t) })}
            </h2>
            <Badge variant="outline" className="text-[10px]">
              {getExecutorLabel(type)}
            </Badge>
          </div>
          <p className="mt-1 text-sm text-muted-foreground">{t(typeInfo.descriptionKey)}</p>
        </div>
        <Button
          variant="outline"
          onClick={() => router.push(EXECUTORS_ROUTE)}
          className={settingsActionClassName("w-full cursor-pointer text-sm md:w-auto md:text-xs")}
        >
          {t("executors:backToExecutors")}
        </Button>
      </div>
      <Separator />
    </>
  );
}

function useDefaultScripts(executorType: string, setPrepareScript: (v: string) => void) {
  useEffect(() => {
    fetchDefaultScripts(executorType)
      .then((res) => {
        if (res.prepare_script) setPrepareScript(res.prepare_script);
      })
      .catch(() => {});
  }, [executorType, setPrepareScript]);
}

function useCreateRemoteFlags(executorType: ExecutorType) {
  const isRemote =
    executorType === "local_docker" ||
    executorType === "remote_docker" ||
    executorType === "sprites";
  return {
    isRemote,
    isDocker: executorType === "local_docker" || executorType === "remote_docker",
    isLocalDocker: executorType === "local_docker",
    isSprites: executorType === "sprites",
  };
}

function useCreateProfileFormState(executorType: ExecutorType) {
  const { t } = useTranslation();
  const [name, setName] = useState(() => (executorType === "local_docker" ? "Docker" : ""));
  const [mcpPolicy, setMcpPolicy] = useState("");
  const [prepareScript, setPrepareScript] = useState("");
  const [cleanupScript, setCleanupScript] = useState("");
  const [owner, setOwner] = useState("");
  const { envVarRows, addEnvVar, removeEnvVar, updateEnvVar } = useEnvVarRows([]);
  const [placeholders, setPlaceholders] = useState<ScriptPlaceholder[]>([]);
  const [spritesSecretId, setSpritesSecretId] = useState<string | null>(null);
  const flags = useCreateRemoteFlags(executorType);
  const remote = useCreateRemoteCredentials(executorType);
  const [dockerfile, setDockerfile] = useState("");
  const [imageTag, setImageTag] = useState("");
  const [allowUserNamespaces, setAllowUserNamespaces] = useState(false);
  const [spriteResources, setSpriteResources] = useState(() => parseSpriteResources());
  const dockerNetworks = useDockerNetworksFormState(undefined);
  const [builtDockerImage, setBuiltDockerImage] = useState<DockerBuildSuccess | null>(null);
  const mcpPolicyErrorKey = useMemo(() => validateMcpPolicy(mcpPolicy), [mcpPolicy]);

  useEffect(() => {
    listScriptPlaceholders()
      .then((res) => setPlaceholders(res.placeholders ?? []))
      .catch(() => {});
  }, []);

  useDefaultScripts(executorType, setPrepareScript);

  const buildEnvVars = useCallback((): ProfileEnvVar[] => {
    const vars = rowsToEnvVars(envVarRows).filter((ev) => ev.key !== SPRITES_TOKEN_KEY);
    if (flags.isSprites && spritesSecretId) {
      vars.push({ key: SPRITES_TOKEN_KEY, secret_id: spritesSecretId });
    }
    return vars;
  }, [envVarRows, flags.isSprites, spritesSecretId]);

  const recordDockerBuildSuccess = useCallback((result: DockerBuildSuccess) => {
    setBuiltDockerImage(result);
  }, []);

  const dockerImageBuilt =
    !flags.isDocker ||
    (Boolean(dockerfile.trim()) &&
      Boolean(imageTag.trim()) &&
      builtDockerImage?.dockerfile === dockerfile &&
      builtDockerImage?.imageTag === imageTag.trim());

  const prepareDesc = flags.isRemote
    ? t("executors:prepareScriptDescriptionRemote", { trigger: "{{" })
    : t("executors:prepareScriptDescriptionLocal");

  return {
    name,
    setName,
    owner,
    setOwner,
    mcpPolicy,
    setMcpPolicy,
    prepareScript,
    setPrepareScript,
    cleanupScript,
    setCleanupScript,
    envVarRows,
    addEnvVar,
    removeEnvVar,
    updateEnvVar,
    placeholders,
    spritesSecretId,
    setSpritesSecretId,
    remote,
    authMode: remote.authMode,
    setAuthMode: remote.setAuthMode,
    gitIdentityLoaded: remote.gitIdentityLoaded,
    networkPolicyRules: remote.networkPolicyRules,
    setNetworkPolicyRules: remote.setNetworkPolicyRules,
    remoteCredentials: remote.remoteCredentials,
    setRemoteCredentials: remote.setRemoteCredentials,
    configBundleIds: remote.configBundleIds,
    setConfigBundleIds: remote.setConfigBundleIds,
    agentEnvVars: remote.agentEnvVars,
    handleAgentEnvVarChange: remote.handleAgentEnvVarChange,
    llmProxyBindings: remote.llmProxyBindings,
    llmProxyValidation: remote.llmProxyValidation,
    localGitIdentity: remote.localGitIdentity,
    gitIdentityMode: remote.gitIdentityMode,
    setGitIdentityMode: remote.setGitIdentityMode,
    dockerfile,
    setDockerfile,
    imageTag,
    setImageTag,
    allowUserNamespaces,
    setAllowUserNamespaces,
    spriteResources,
    setSpriteResources,
    ...dockerNetworks,
    recordDockerBuildSuccess,
    dockerImageBuilt,
    gitUserName: remote.gitUserName,
    setGitUserName: remote.setGitUserName,
    gitUserEmail: remote.gitUserEmail,
    setGitUserEmail: remote.setGitUserEmail,
    ...flags,
    mcpPolicyErrorKey,
    buildEnvVars,
    prepareDesc,
  };
}

function useCreateProfileSave(executorId: string, executorType: ExecutorType) {
  const { t } = useTranslation();
  const router = useRouter();
  const store = useAppStoreApi();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSave = useCallback(
    async (payload: ReturnType<typeof buildCreateProfilePayload>) => {
      setSaving(true);
      setError(null);
      try {
        if (executorType === "sprites") {
          const owner = await fetchExecutor(executorId);
          if (owner.type !== "sprites") throw new Error(t("executors:unknownExecutorType"));
        }
        const profile = await createExecutorProfile(executorId, payload);
        const current = store.getState().executors.items;
        const owner = current.find((executor) => executor.id === executorId);
        if (owner) {
          store.getState().setExecutors(upsertExecutorProfile(current, owner, profile));
        }
        runWithNavigationBlockerBypassed(() =>
          router.push(executorProfileSettingsPath(profile.id)),
        );
      } catch (err) {
        setError(err instanceof Error ? err.message : t("executors:failedToCreateProfile"));
        throw err;
      } finally {
        setSaving(false);
      }
    },
    [executorId, executorType, store, router, t],
  );

  return { saving, error, handleSave };
}

function CreateProfileSections({
  executorType,
  form,
  secrets,
}: {
  executorType: ExecutorType;
  form: ReturnType<typeof useCreateProfileFormState>;
  secrets: ReturnType<typeof useSecrets>["items"];
}) {
  const { t } = useTranslation();
  return (
    <>
      <ExecutorOwnerChoice value={form.owner} onChange={form.setOwner} creating baseline="" />
      <ProfileDetailsCard name={form.name} baselineName="" onNameChange={form.setName} />
      <CreateSpritesSections form={form} secrets={secrets} />
      {form.isDocker && (
        <>
          <DockerfileBuildCard
            dockerfile={form.dockerfile}
            baselineDockerfile=""
            onDockerfileChange={form.setDockerfile}
            imageTag={form.imageTag}
            baselineImageTag=""
            onImageTagChange={form.setImageTag}
            onBuildSuccess={form.recordDockerBuildSuccess}
          />
          <DockerNetworkCard
            primaryNetwork={form.primaryNetwork}
            onPrimaryNetworkChange={form.setPrimaryNetwork}
            primaryGwPriority={form.primaryGwPriority}
            onPrimaryGwPriorityChange={form.setPrimaryGwPriority}
            additionalNetworks={form.additionalNetworks}
            onAddAdditionalNetwork={form.addAdditionalNetwork}
            onUpdateAdditionalNetwork={form.updateAdditionalNetwork}
            onRemoveAdditionalNetwork={form.removeAdditionalNetwork}
          />
          {form.isLocalDocker && (
            <UserNamespacesCard
              enabled={form.allowUserNamespaces}
              baselineEnabled={false}
              onChange={form.setAllowUserNamespaces}
            />
          )}
        </>
      )}
      <CreateRemoteCredentialsSection executorType={executorType} form={form} secrets={secrets} />
      {form.isSprites && (
        <NetworkPoliciesCard
          rules={form.networkPolicyRules}
          baselineRules={[]}
          onRulesChange={form.setNetworkPolicyRules}
        />
      )}
      <EnvVarsCard
        rows={form.envVarRows}
        baselineRows={[]}
        secrets={secrets}
        onAdd={form.addEnvVar}
        onUpdate={form.updateEnvVar}
        onRemove={form.removeEnvVar}
      />
      <ScriptCard
        title={t("executors:prepareScript")}
        description={form.prepareDesc}
        value={form.prepareScript}
        baselineValue=""
        onChange={form.setPrepareScript}
        height="300px"
        placeholders={form.placeholders}
        executorType={executorType}
      />
      {form.isRemote && (
        <ScriptCard
          title={t("executors:cleanupScript")}
          description={t("executors:runsAfterTheAgentSessionEnds")}
          value={form.cleanupScript}
          baselineValue=""
          onChange={form.setCleanupScript}
          height="200px"
          placeholders={form.placeholders}
          executorType={executorType}
        />
      )}
      <McpPolicyCard
        mcpPolicy={form.mcpPolicy}
        baselinePolicy=""
        mcpPolicyErrorKey={form.mcpPolicyErrorKey}
        onPolicyChange={form.setMcpPolicy}
      />
    </>
  );
}

function CreateSpritesSections({
  form,
  secrets,
}: {
  form: ReturnType<typeof useCreateProfileFormState>;
  secrets: ReturnType<typeof useSecrets>["items"];
}) {
  if (!form.isSprites) return null;
  return (
    <>
      <SpritesApiKeyCard
        secretId={form.spritesSecretId}
        baselineSecretId={null}
        onSecretIdChange={form.setSpritesSecretId}
        secrets={secrets.filter((secret) => secret.owner_kind !== "org")}
      />
      <SpriteResourcesCard
        value={form.spriteResources}
        baseline={parseSpriteResources()}
        onChange={form.setSpriteResources}
      />
    </>
  );
}

function CreateRemoteCredentialsSection({
  executorType,
  form,
  secrets,
}: {
  executorType: ExecutorType;
  form: ReturnType<typeof useCreateProfileFormState>;
  secrets: ReturnType<typeof useSecrets>["items"];
}) {
  if (!form.isRemote) return null;
  return (
    <RemoteCredentialsCard
      {...remoteCredentialsCardProps(executorType, form.remote)}
      secrets={secrets}
    />
  );
}

// Returns a catalog key (or null when the form is submittable) so the reason
// resolves at render rather than at module load.
function getCreateDisabledReasonKey(
  form: ReturnType<typeof useCreateProfileFormState>,
  spritesTokenMissing: boolean,
  saving: boolean,
) {
  if (saving) return "executors:creatingProfile";
  if (form.isRemote && !form.gitIdentityLoaded) return "executors:loadingExecutor";
  if (!form.name.trim()) return "executors:enterAProfileName";
  if (form.mcpPolicyErrorKey) return form.mcpPolicyErrorKey;
  if (form.llmProxyValidation) return `executors:llmProxyError_${form.llmProxyValidation}`;
  if (spritesTokenMissing) return "executors:addASpritesApiKeyBeforeCreating";
  if (form.isDocker) {
    if (!form.imageTag.trim()) return "executors:enterAnImageTagBeforeCreating";
    if (!form.dockerfile.trim()) return "executors:addDockerfileContentBeforeCreating";
    if (!form.dockerImageBuilt) return "executors:buildThisDockerImageBeforeCreating";
  }
  return dockerNetworksInvalidReasonKey(form);
}

function getCreateInvalidFields(
  form: ReturnType<typeof useCreateProfileFormState>,
  spritesTokenMissing: boolean,
  t: (key: string) => string,
): SettingsInvalidField[] {
  const fields: SettingsInvalidField[] = [];
  if (!form.name.trim()) {
    fields.push({ elementId: "profile-name", message: t("executors:enterAProfileName") });
  }
  if (form.mcpPolicyErrorKey) {
    fields.push({ elementId: "mcp-policy", message: t(form.mcpPolicyErrorKey) });
  }
  if (spritesTokenMissing) {
    fields.push({
      elementId: "profile-sprites-api-key",
      message: t("executors:addASpritesApiKeyBeforeCreating"),
    });
  }
  if (form.isDocker) {
    if (!form.imageTag.trim()) {
      fields.push({
        elementId: "image-tag",
        message: t("executors:enterAnImageTagBeforeCreating"),
      });
    }
    const networkReason = dockerNetworksInvalidReasonKey(form);
    if (networkReason) {
      fields.push({ elementId: "docker-primary-gw-priority", message: t(networkReason) });
    }
  }
  return fields;
}

function buildCreateProfilePayload(form: ReturnType<typeof useCreateProfileFormState>) {
  return {
    ...(form.owner ? { owner_user_id: form.owner } : {}),
    name: form.name.trim(),
    mcp_policy: form.mcpPolicy || undefined,
    config: buildProfileConfig({
      isRemote: form.isRemote,
      isSprites: form.isSprites,
      isDocker: form.isDocker,
      isLocalDocker: form.isLocalDocker,
      authMode: form.authMode,
      networkPolicyRules: form.networkPolicyRules,
      spriteResources: form.spriteResources,
      remoteCredentials: form.remoteCredentials,
      configBundleIds: form.configBundleIds,
      agentEnvVars: form.agentEnvVars,
      llmProxyBindings: form.llmProxyBindings,
      gitIdentityMode: form.gitIdentityMode,
      localGitIdentity: form.localGitIdentity,
      gitUserName: form.gitUserName,
      gitUserEmail: form.gitUserEmail,
      dockerfile: form.dockerfile,
      imageTag: form.imageTag,
      allowUserNamespaces: form.allowUserNamespaces,
      primaryNetwork: form.primaryNetwork,
      primaryGwPriority: form.primaryGwPriority,
      additionalNetworks: form.additionalNetworks,
    }),
    prepare_script: form.prepareScript,
    cleanup_script: form.cleanupScript,
    env_vars: form.buildEnvVars(),
  };
}

function CreateProfileForm({
  executorType,
  typeInfo,
}: {
  executorType: ExecutorType;
  typeInfo: ExecutorTypeInfo;
}) {
  const { t } = useTranslation();
  const {
    items: secrets,
    loading: secretsLoading,
    failed: secretsFailed,
  } = useSecrets("global", undefined, undefined, true);
  const form = useCreateProfileFormState(executorType);
  const requestedExecutorId = useSearchParams().get("executorId");
  const executorId =
    executorType === "sprites" && requestedExecutorId ? requestedExecutorId : typeInfo.executorId;
  const { saving, error, handleSave } = useCreateProfileSave(executorId, executorType);
  const spritesTokenMissing = form.isSprites && !form.spritesSecretId;
  const disabledReasonKey = getCreateDisabledReasonKey(form, spritesTokenMissing, saving);
  const invalidFields = getCreateInvalidFields(form, spritesTokenMissing, t);
  const savePayload = buildCreateProfilePayload(form);
  const saveRevision = serializeSettingsRevision(savePayload);
  useSettingsSaveContributor({
    ownsSaveError: true,
    id: `executor-profile:new:${executorId}`,
    revision: saveRevision,
    isDirty: true,
    canSave: !disabledReasonKey && invalidFields.length === 0,
    invalidReason:
      invalidFields.length === 0 && disabledReasonKey ? t(disabledReasonKey) : undefined,
    invalidFields,
    save: () => handleSave(savePayload),
    discard: () => {
      form.setOwner("");
      form.remote.reset();
    },
  });

  return (
    <div className="space-y-8">
      <CreateProfileHeader type={executorType} typeInfo={typeInfo} />
      <SecretOptionsStatus loading={secretsLoading} failed={secretsFailed} />
      <fieldset disabled={saving} className="space-y-8">
        <CreateProfileSections executorType={executorType} form={form} secrets={secrets} />
      </fieldset>
      {spritesTokenMissing && (
        <p className="text-sm text-destructive">{t("executors:spritesApiKeyIsRequired")}</p>
      )}
      {error && <p className="text-sm text-destructive">{error}</p>}
    </div>
  );
}
